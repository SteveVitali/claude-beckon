// Package daemon is the resident single writer (spec §3, REQ-AR-2): it folds
// hook events, commands and polls into the state engine, runs the policy,
// posts and clears banners through the notifier, and writes state.json,
// mutes.json and events.log. It also installs itself as a launchd service
// (service.go). T6 owns its loop, its timers and the command channel
// (ADR-013).
//
// Durability: an event or command file is deleted only after the snapshot
// holding its effect is written, and that snapshot names it, so a daemon
// killed at any instant restarts from the snapshot, deletes what it already
// folded and replays the rest. Banners posted before a crash are recognised
// from the notifier's own list, so none posts twice (ADR-013).
package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/policy"
	"github.com/SteveVitali/claude-beckon/internal/presence"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// Intervals (§3.2, §3.3).
const (
	HeartbeatEvery = 5 * time.Second
	HealthEvery    = 10 * time.Minute
	// WakeGap is the wall-clock jump between two steps that means the
	// machine slept (REQ-AR-8).
	WakeGap = 30 * time.Second
	// scanEvery is the fallback spool scan behind kqueue/inotify (REQ-AR-5).
	scanEvery = time.Second
)

// Options wire a daemon to its world; tests inject every part.
type Options struct {
	StateDir string
	// LoadConfig reads the configuration (config.Load bound to the
	// environment); it runs again whenever the file changes (REQ-CF-3).
	LoadConfig func() (config.Config, config.Report)
	Agents     *agent.Registry
	// Notifier delivers banners; CLAUDE_BECKON_NO_NOTIFY replaces it with
	// notify.None.
	Notifier notify.Notifier
	// Suppress is the post-time presence check (REQ-D-6) and Presence the
	// seen poll (REQ-D-7, REQ-D-19); presence.Checker is both. nil: none.
	Suppress policy.Suppressor
	Presence Looker
	// Usage reads the process's resource use, logged to events.log as
	// "usage" once started and at a clean stop, so its budget (REQ-PR-6) can
	// be read off a running daemon; nil logs none.
	Usage func() any
	// Alive is the liveness check; nil is proc.Alive.
	Alive func(pid int, start time.Time) bool
	// Procs lists every process for the process poll of agents whose Stop
	// does not report background work (REQ-AG-5); nil polls none.
	Procs func() ([]agent.Proc, error)
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Exe is the claude-beckon the hooks run, for the hook-health check;
	// empty skips it.
	Exe     string
	Version string
	PID     int
	// Service is the launchd label that started this process (REQ-F-9).
	Service string
	// Stderr receives the daemon's own failures; nil is io.Discard.
	Stderr io.Writer
	// Rewire rebuilds, from a reloaded configuration, the parts built from
	// the configuration once at start: the delivery adapter ([notifier]),
	// the agents and their config dirs (sources.config_dirs) and the presence
	// check ([focus]). A reload applies each part whose table changed
	// (REQ-CF-3, ADR-028); nil keeps them as they were.
	Rewire func(config.Config) Wiring

	// crash, set by tests, is called at each durability point of a step.
	crash func(point string)
}

// Wiring is what Rewire builds from a configuration: the Options fields of
// the same names.
type Wiring struct {
	Notifier notify.Notifier
	Agents   *agent.Registry
	Suppress policy.Suppressor
	Presence Looker
}

// Looker answers the seen poll: which of these sessions the operator is
// looking at now.
type Looker interface {
	Looking(ss []state.Session, now time.Time) []string
}

// Daemon is one running daemon.
type Daemon struct {
	opt      Options
	lock     *Lock
	spoolDir string
	log      *eventsLog

	cfg      config.Config
	cfgPath  string
	cfgStamp stamp
	cfgErr   string

	engine *state.Engine
	src    *state.Sources
	pol    *policy.Policy
	mutes  store.Mutes
	// mutesDirty: mutes.json differs from mutes and is written with the
	// next snapshot.
	mutesDirty bool

	// applied are the spool files folded since the last snapshot; they are
	// deleted once it is written.
	applied []string
	dirty   bool

	lastPoll, lastAgents, lastBeat, lastHealth, lastCfg, lastSeen, lastStep time.Time

	// notifierCheck carries the result of the notifier's health check, which
	// runs off the loop (it execs terminal-notifier -diagnose, which may take
	// up to its 10 s limit) so a slow answer never delays a banner;
	// checking is true while one runs.
	notifierCheck chan string
	checking      bool
	// checkStale: the running check is of an adapter a reload replaced.
	checkStale bool
	// retired are delivery adapters a reload replaced, closed once no
	// notifier check still runs on them.
	retired []io.Closer
	// seen carries the seen poll's answer, read off the loop like the
	// notifier check (each read may take ~0.7 s); looking is true while
	// one runs.
	seen    chan seenPoll
	looking bool
}

type seenPoll struct {
	at   time.Time
	keys []string
}

// Open takes the lock and restores the last snapshot. It does not touch the
// spool or the notifier yet: Start does.
func Open(opt Options) (*Daemon, error) {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Alive == nil {
		opt.Alive = proc.Alive
	}
	if opt.Stderr == nil {
		opt.Stderr = io.Discard
	}
	if opt.Notifier == nil {
		opt.Notifier = notify.None{}
	}
	d := &Daemon{opt: opt, spoolDir: spool.Dir(opt.StateDir)}
	if err := os.MkdirAll(d.spoolDir, 0o700); err != nil {
		return nil, err
	}
	lock, err := Acquire(filepath.Join(opt.StateDir, LockName), Holder{PID: opt.PID, Service: opt.Service})
	if err != nil {
		return nil, err
	}
	d.lock = lock
	d.log = &eventsLog{path: filepath.Join(opt.StateDir, EventsLogName)}

	cfg, rep := opt.LoadConfig()
	d.cfg, d.cfgPath, d.cfgStamp, d.cfgErr = cfg, rep.Path, stampOf(rep.Path), fileErrors(rep)
	if cfg.NoNotify {
		d.opt.Notifier = notify.None{}
	}

	snap, err := store.Read(store.Path(opt.StateDir))
	eopt := state.Options{RegistryPoll: cfg.Sources.RegistryPoll, Alive: opt.Alive, Probed: d.probed}
	var psnap *policy.Snapshot
	switch {
	case err == nil:
		d.engine = state.Restore(eopt, snap.Sessions, snap.Sources)
		psnap = snap.Policy
		for _, name := range snap.Applied {
			if e, ok := spool.EntryOf(d.spoolDir, name); ok {
				if err := os.Remove(e.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
					d.fail("drop folded %s: %v", name, err)
				}
			}
		}
	default:
		if !errors.Is(err, os.ErrNotExist) {
			d.fail("state.json not restored, starting from the sources: %v", err)
		}
		d.engine = state.New(eopt)
	}
	d.src = &state.Sources{Engine: d.engine, Procs: opt.Procs, Start: procStart}
	d.pol = policy.New(policy.Options{Notify: cfg.Notify, Notifier: d.opt.Notifier, Suppress: opt.Suppress,
		Seen:  func(key string, at time.Time) []state.Change { return d.engine.Seen(key, at, state.SeenPresence) },
		Muted: d.muted,
		Log:   func(dec policy.Decision) { d.log.write(opt.Now(), "decision", dec) }}, psnap)
	if d.mutes, err = store.ReadMutes(store.MutesPath(opt.StateDir)); err != nil {
		d.fail("mutes.json not restored: %v", err)
	}
	return d, nil
}

// Close writes a final snapshot and releases the lock.
func (d *Daemon) Close() error {
	d.usage(d.opt.Now(), "stop")
	err := d.write(d.opt.Now())
	if rerr := d.lock.Release(); err == nil {
		err = rerr
	}
	return err
}

// abandon releases the lock and nothing else: what a killed process leaves.
func (d *Daemon) abandon() { d.lock.Release() }

// Start is the start sequence (REQ-AR-7, REQ-A-10): seed every session from
// the registries and agent listings, replay the spool, check liveness,
// reconcile the banners with the notifier's list, then notify.
func (d *Daemon) Start(ctx context.Context) error {
	now := d.opt.Now()
	d.discover()
	cs := d.src.Seed(ctx, now)
	d.lastPoll, d.lastAgents = now, now
	cs = append(cs, d.fold(now)...)
	cs = append(cs, d.engine.CheckLiveness(now)...)
	cs = append(cs, d.engine.Tick(now)...)
	d.logChanges(now, cs)
	listed, err := d.opt.Notifier.List()
	if err != nil {
		d.fail("list the notifier's banners: %v", err)
	}
	d.pol.Reconcile(listed, d.engine.Sessions(), now)
	d.endSnoozes(cs)
	d.pol.Step(cs, d.engine.Session, now)
	d.checkHooks(now)
	d.dirty, d.lastStep, d.lastSeen = true, now, now
	return d.commit(now)
}

// Step is one turn of the loop at now: reload a changed config, fold the
// spool, run the polls that are due, advance time, act on the changes and
// make it all durable.
func (d *Daemon) Step(ctx context.Context) error {
	now := d.opt.Now()
	// wall clock, not the monotonic one: that stops while the machine sleeps
	wake := !d.lastStep.IsZero() && now.Round(0).Sub(d.lastStep.Round(0)) > WakeGap
	if wake {
		d.log.write(now, "wake", map[string]string{"gap": now.Round(0).Sub(d.lastStep.Round(0)).Round(time.Second).String()})
	}
	d.lastStep = now
	d.reload(now)
	cs := d.fold(now)
	switch {
	case wake: // a full reconciliation before any banner (REQ-AR-8)
		d.discover()
		cs = append(cs, d.src.Seed(ctx, now)...)
		cs = append(cs, d.engine.CheckLiveness(now)...)
		d.lastPoll, d.lastAgents = now, now
	default:
		if !now.Before(d.lastPoll.Add(d.cfg.Sources.RegistryPoll)) {
			cs = append(cs, d.src.PollRegistry(now)...)
			d.lastPoll = now
		}
		if !now.Before(d.lastAgents.Add(d.agentsEvery())) {
			d.discover()
			cs = append(cs, d.src.Reconcile(ctx, now)...)
			d.lastAgents = now
		}
	}
	cs = append(cs, d.engine.Tick(now)...)
	cs = append(cs, d.seenPoll(now)...)
	d.logChanges(now, cs)
	d.crashAt("folded")
	edits := d.pol.Edits()
	d.notifierHealth(now)
	if wake {
		listed, err := d.opt.Notifier.List()
		if err != nil {
			d.fail("list the notifier's banners: %v", err)
		}
		d.pol.Reconcile(listed, d.engine.Sessions(), now)
	}
	// everything deferred across a sleep posts in this one call (Step
	// flushes once), so it meets the storm guard together (REQ-AR-8, REQ-PO-8)
	d.endSnoozes(cs)
	d.pol.Step(cs, d.engine.Session, now)
	if !now.Before(d.lastHealth.Add(HealthEvery)) {
		d.checkHooks(now)
	}
	if len(cs) > 0 || d.pol.Edits() != edits {
		d.dirty = true
	}
	d.crashAt("posted")
	return d.commit(now)
}

// commit writes the snapshot when something changed or the heartbeat is due,
// then deletes the spool files it holds.
func (d *Daemon) commit(now time.Time) error {
	if !d.dirty && now.Before(d.lastBeat.Add(HeartbeatEvery)) {
		return nil
	}
	if err := d.write(now); err != nil {
		return err
	}
	d.crashAt("written")
	for _, name := range d.applied {
		if e, ok := spool.EntryOf(d.spoolDir, name); ok {
			if err := os.Remove(e.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
				d.fail("delete folded %s: %v", name, err)
			}
		}
	}
	d.applied, d.dirty = nil, false
	return nil
}

func (d *Daemon) write(now time.Time) error {
	for k, m := range d.mutes.Mutes {
		if !m.Active(now) {
			delete(d.mutes.Mutes, k)
			d.mutesDirty = true
		}
	}
	if d.mutesDirty {
		if err := store.WriteMutes(store.MutesPath(d.opt.StateDir), d.mutes); err != nil {
			return err
		}
		d.mutesDirty = false
	}
	ps := d.pol.Snapshot()
	snap := &store.Snapshot{Written: now, Sources: d.engine.Health, Sessions: d.engine.Sessions(), Policy: &ps,
		Applied: slices.Clone(d.applied),
		Daemon: store.Daemon{PID: d.opt.PID, Version: d.opt.Version, Heartbeat: now, Service: d.opt.Service,
			Config: d.cfgPath, ConfigError: d.cfgErr}}
	if err := store.Write(store.Path(d.opt.StateDir), snap); err != nil {
		return err
	}
	if err := touch(filepath.Join(d.opt.StateDir, store.HeartbeatName), now); err != nil {
		return err
	}
	d.lastBeat = now
	return nil
}

// fold applies every spooled event and command in name order (REQ-AR-6,
// REQ-AR-11). Applied files wait for the snapshot; ignored ones are deleted
// and bad ones moved aside at once, since neither changes state.
func (d *Daemon) fold(now time.Time) []state.Change {
	es, err := spool.ListAll(d.spoolDir)
	if err != nil {
		d.fail("list the spool: %v", err)
		return nil
	}
	var out []state.Change
	for _, ent := range es {
		if slices.Contains(d.applied, ent.Name) {
			continue
		}
		var cs []state.Change
		disp, err := state.Applied, error(nil)
		if ent.IsCommand() {
			cs, err = d.command(ent)
			if err != nil {
				disp = state.Bad
				d.engine.Health.SpoolBad++
			}
		} else {
			cs, disp, err = state.FoldEntry(ent, d.opt.Agents, d.engine)
		}
		if errors.Is(err, os.ErrNotExist) {
			continue // folded by a daemon that just died, or swept
		}
		switch disp {
		case state.Applied:
			d.applied = append(d.applied, ent.Name)
			d.dirty = true
		default:
			d.log.write(now, "spool", map[string]string{"file": ent.Name, "disposition": dispName(disp), "error": errText(err)})
			if ferr := disp.Finish(ent); ferr != nil {
				d.fail("finish %s: %v", ent.Name, ferr)
			}
		}
		out = append(out, cs...)
	}
	return out
}

func dispName(d state.Disposition) string {
	if d == state.Bad {
		return "bad"
	}
	return "ignored"
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// command applies one command file (REQ-AR-11).
func (d *Daemon) command(ent spool.Entry) ([]state.Change, error) {
	c, err := spool.ReadCommand(ent)
	if err != nil {
		return nil, err
	}
	at := time.Unix(0, ent.UnixNano).UTC()
	now := d.opt.Now()
	d.log.write(now, "command", c)
	switch c.Cmd {
	case spool.CmdSeen:
		for _, s := range d.engine.Sessions() {
			if s.Banner == c.Banner {
				return d.engine.Seen(s.Key, at, state.SeenFocus), nil
			}
		}
		d.pol.ClearBanner(c.Banner, now) // the session is gone; its banner goes too
	case spool.CmdClearBanner:
		d.pol.ClearBanner(c.Banner, now)
	case spool.CmdMute, spool.CmdSnooze:
		d.mutes.Mutes[c.Banner] = store.Mute{Snooze: c.Cmd == spool.CmdSnooze, Until: c.Until, Since: at}
		d.mutesDirty = true
	case spool.CmdUnmute:
		delete(d.mutes.Mutes, c.Banner)
		d.mutesDirty = true
	}
	return nil, nil
}

// agentsEvery spreads `agents --json` over sources.agents_poll: one config
// dir per turn, so every dir is listed once per agents_poll and never two at
// a time (REQ-AR-5, §3.4).
func (d *Daemon) agentsEvery() time.Duration {
	return d.cfg.Sources.AgentsPoll / time.Duration(max(len(d.src.Dirs), 1))
}

// probed reports an agent whose background work the process poll reads
// (REQ-AG-5): one that implements agent.WorkReporter.
func (d *Daemon) probed(id string) bool {
	if d.opt.Agents == nil {
		return false
	}
	a, ok := d.opt.Agents.Lookup(id)
	if !ok {
		return false
	}
	_, ok = a.(agent.WorkReporter)
	return ok
}

// procStart is a process's start time, zero when it cannot be read.
func procStart(pid int) time.Time {
	p, err := proc.Lookup(pid)
	if err != nil {
		return time.Time{}
	}
	return p.Start
}

// discover refreshes the config dirs to poll: every agent's dirs that exist.
func (d *Daemon) discover() {
	var dirs []state.Dir
	for _, a := range d.opt.Agents.All() {
		ds, err := a.DiscoverConfigDirs()
		if err != nil {
			d.fail("discover %s config dirs: %v", a.ID(), err)
		}
		for _, p := range ds {
			if fi, err := os.Stat(p); err == nil && fi.IsDir() {
				dirs = append(dirs, state.Dir{Agent: a, Path: p})
			}
		}
	}
	d.src.Dirs = dirs
}

// reload applies a changed config file (REQ-CF-3). A file with errors keeps
// the last good configuration and records why, for doctor.
func (d *Daemon) reload(now time.Time) {
	if now.Sub(d.lastCfg) < scanEvery {
		return
	}
	d.lastCfg = now
	st := stampOf(d.cfgPath)
	if st == d.cfgStamp {
		return
	}
	d.cfgStamp = st
	cfg, rep := d.opt.LoadConfig()
	if msg := fileErrors(rep); msg != "" {
		d.cfgErr, d.dirty = msg, true
		d.log.write(now, "config", map[string]string{"kept": "last good", "error": msg})
		return
	}
	cfg.NoNotify = d.cfg.NoNotify
	old := d.cfg
	d.cfg, d.cfgErr, d.dirty = cfg, "", true
	d.pol.SetNotify(cfg.Notify)
	d.engine.SetRegistryPoll(cfg.Sources.RegistryPoll)
	d.log.write(now, "config", map[string]string{"reloaded": rep.Path})
	d.rewire(now, old, cfg)
}

// rewire applies the reloaded tables whose parts were built at start
// (REQ-CF-3, ADR-028): a changed [notifier] swaps the delivery adapter, a
// changed sources.config_dirs the agents (listed again on this step), a
// changed [focus] the presence check. Banners already showing stay on
// screen; the policy replaces or removes them through the new adapter where
// it can address them (terminal-notifier by group; D-Bus by the ids in the
// shared id file), and osascript can remove none.
func (d *Daemon) rewire(now time.Time, old, cfg config.Config) {
	notifier := old.Notifier != cfg.Notifier
	dirs := !slices.Equal(old.Sources.ConfigDirs, cfg.Sources.ConfigDirs)
	focus := old.Focus != cfg.Focus
	if d.opt.Rewire == nil || !notifier && !dirs && !focus {
		return
	}
	w := d.opt.Rewire(cfg)
	var applied []string
	if notifier && w.Notifier != nil && !cfg.NoNotify {
		if c, ok := d.opt.Notifier.(io.Closer); ok {
			d.retired = append(d.retired, c)
		}
		d.opt.Notifier = w.Notifier
		d.pol.SetNotifier(w.Notifier)
		d.closeRetired()
		// check the new adapter at once: a check connects it (D-Bus listens
		// for clicks only once connected), and one still running is of the
		// old adapter, so its answer is dropped and this check follows it
		d.checkStale = d.checking
		d.checkNotifier()
		applied = append(applied, "notifier")
	}
	if dirs && w.Agents != nil {
		d.opt.Agents = w.Agents
		d.discover()
		d.lastAgents = time.Time{} // list the new dirs on this step
		applied = append(applied, "sources.config_dirs")
	}
	if focus {
		d.opt.Suppress, d.opt.Presence = w.Suppress, w.Presence
		d.pol.SetSuppressor(w.Suppress)
		applied = append(applied, "focus")
	}
	if len(applied) > 0 {
		d.log.write(now, "config", map[string]string{"rewired": strings.Join(applied, ", ")})
	}
}

// closeRetired closes the replaced adapters unless a notifier check may
// still be using one.
func (d *Daemon) closeRetired() {
	if d.checking {
		return
	}
	for _, c := range d.retired {
		if err := c.Close(); err != nil {
			d.fail("close the replaced notifier: %v", err)
		}
	}
	d.retired = nil
}

// fileErrors are the config file's own errors: those make it invalid.
func fileErrors(rep config.Report) string {
	var msgs []string
	for _, p := range rep.Problems {
		if p.Severity == config.Error && p.Source == rep.Path {
			msgs = append(msgs, p.String())
		}
	}
	return strings.Join(msgs, "; ")
}

// Next is when the loop next has timed work: a poll, a policy or engine
// timer, the heartbeat or the health check. The loop also wakes on spool
// changes and scans at least every second.
func (d *Daemon) Next() time.Time {
	next := d.lastBeat.Add(HeartbeatEvery)
	note := func(t time.Time) {
		if t.Before(next) {
			next = t
		}
	}
	note(d.lastPoll.Add(d.cfg.Sources.RegistryPoll))
	note(d.lastAgents.Add(d.agentsEvery()))
	note(d.lastHealth.Add(HealthEvery))
	if d.opt.Presence != nil {
		note(d.lastSeen.Add(presence.SeenEvery))
	}
	if t, ok := d.engine.Due(); ok {
		note(t)
	}
	if t, ok := d.pol.Due(); ok {
		note(t)
	}
	return next
}

// Run is the daemon: Start, then Step on every spool change, timer or scan
// until ctx ends, then Close.
func (d *Daemon) Run(ctx context.Context) error {
	if err := d.Start(ctx); err != nil {
		d.lock.Release()
		return err
	}
	d.usage(d.opt.Now(), "started")
	wake, stop, err := watch(d.spoolDir)
	if err != nil {
		d.fail("watch the spool (scanning every %s instead): %v", scanEvery, err)
	}
	defer stop()
	for {
		wait := min(time.Until(d.Next()), scanEvery)
		t := time.NewTimer(max(wait, 0))
		select {
		case <-ctx.Done():
			t.Stop()
			return d.Close()
		case <-wake:
			t.Stop()
		case <-t.C:
		}
		if err := d.Step(ctx); err != nil {
			d.fail("%v", err)
		}
	}
}

// usage logs the process's resource use at this point (REQ-PR-6).
func (d *Daemon) usage(now time.Time, at string) {
	if d.opt.Usage != nil {
		d.log.write(now, "usage", map[string]any{"at": at, "usage": d.opt.Usage()})
	}
}

// logChanges records the changes, their times in UTC (registry readings
// arrive in the local zone).
func (d *Daemon) logChanges(now time.Time, cs []state.Change) {
	for _, c := range cs {
		c.At = c.At.UTC()
		d.log.write(now, "change", c)
	}
}

// muted is the policy's mute check (REQ-PO-10): a mute or snooze on the
// session's banner key that has not expired.
func (d *Daemon) muted(s state.Session, now time.Time) bool {
	m, ok := d.mutes.Mutes[s.Banner]
	return ok && m.Active(now)
}

// endSnoozes ends each snooze at its session's next state change after it
// was asked for (REQ-PO-10), before the policy acts on the change: the
// change's own banner is no longer snoozed.
func (d *Daemon) endSnoozes(cs []state.Change) {
	for _, c := range cs {
		b := state.BannerKey(c.Key)
		if m, ok := d.mutes.Mutes[b]; ok && m.Snooze && c.From != c.To && c.At.After(m.Since) {
			delete(d.mutes.Mutes, b)
			d.mutesDirty, d.dirty = true, true
			d.log.write(d.opt.Now(), "command", map[string]string{"snooze-ended": b, "by": string(c.Cause)})
		}
	}
}

// seenPoll is REQ-D-7/REQ-D-19: every presence.SeenEvery it asks, off the
// loop, which sessions waiting on the operator — done or error, or blocked
// with a banner showing — are in front of an active operator, and marks the
// answered ones seen on a later step.
func (d *Daemon) seenPoll(now time.Time) []state.Change {
	if d.opt.Presence == nil {
		return nil
	}
	var cs []state.Change
	select {
	case r := <-d.seen:
		d.looking = false
		for _, k := range r.keys {
			if s, ok := d.engine.Session(k); ok && seenCandidate(s, d.pol) {
				cs = append(cs, d.engine.Seen(k, r.at, state.SeenPresence)...)
			}
		}
	default:
	}
	if d.looking || now.Round(0).Sub(d.lastSeen.Round(0)) < presence.SeenEvery {
		return cs
	}
	d.lastSeen = now
	var cand []state.Session
	for _, s := range d.engine.Sessions() {
		if seenCandidate(s, d.pol) {
			cand = append(cand, s)
		}
	}
	if len(cand) == 0 {
		return cs
	}
	if d.seen == nil {
		d.seen = make(chan seenPoll, 1)
	}
	d.looking = true
	go func(ch chan<- seenPoll, p Looker) { ch <- seenPoll{now, p.Looking(cand, now)} }(d.seen, d.opt.Presence)
	return cs
}

func seenCandidate(s state.Session, pol *policy.Policy) bool {
	switch s.State {
	case state.Done, state.Error:
		return !s.Seen && s.Kind == agent.Interactive
	case state.Blocked:
		r, ok := pol.Banner(s.Key)
		return ok && !r.Suppressed && s.Kind == agent.Interactive
	}
	return false
}

func (d *Daemon) crashAt(point string) {
	if d.opt.crash != nil {
		d.opt.crash(point)
	}
}

func (d *Daemon) fail(format string, args ...any) {
	fmt.Fprintf(d.opt.Stderr, "claude-beckon daemon: "+format+"\n", args...)
}

// stamp identifies a file version by size and mtime.
type stamp struct {
	size int64
	mod  time.Time
	ok   bool
}

func stampOf(path string) stamp {
	fi, err := os.Stat(path)
	if err != nil {
		return stamp{}
	}
	return stamp{fi.Size(), fi.ModTime(), true}
}

func touch(path string, now time.Time) error {
	if err := os.Chtimes(path, now, now); err == nil {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	f.Close()
	return os.Chtimes(path, now, now)
}

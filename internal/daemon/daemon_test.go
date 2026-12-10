package daemon

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/hook"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// rig is a throwaway HOME (with a space in it) and state dir, a fake clock,
// a fake notifier and the real Claude Code adapter.
type rig struct {
	t        *testing.T
	home     string
	stateDir string
	now      time.Time
	fake     *notify.Fake
	agents   *agent.Registry
	env      map[string]string
	extra    []agent.Agent
	exe      string
	sup      bool
	crash    func(string)
}

var t0 = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func newRig(t *testing.T) *rig {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	r := &rig{t: t, home: filepath.Join(root, "Steve V's home"), now: t0}
	r.stateDir = filepath.Join(r.home, ".local", "state", "claude-beckon")
	r.env = map[string]string{paths.EnvStateDir: r.stateDir}
	r.fake = &notify.Fake{Now: func() time.Time { return r.now }}
	return r
}

func (r *rig) getenv(k string) (string, bool) { v, ok := r.env[k]; return v, ok }

func (r *rig) registry() *agent.Registry {
	if r.agents == nil {
		as := append([]agent.Agent{claudecode.New(claudecode.WithHome(r.home), claudecode.WithEnv(r.getenv),
			claudecode.WithClaude("/nonexistent/claude"))}, r.extra...)
		reg, err := agent.NewRegistry(as...)
		if err != nil {
			r.t.Fatal(err)
		}
		r.agents = reg
	}
	return r.agents
}

func (r *rig) options() Options {
	return Options{
		StateDir:   r.stateDir,
		LoadConfig: func() (config.Config, config.Report) { return config.Load(config.Options{Env: r.getenv, Home: r.home}) },
		Agents:     r.registry(),
		Notifier:   r.fake,
		Alive:      func(int, time.Time) bool { return true },
		Now:        func() time.Time { return r.now },
		Exe:        r.exe,
		Version:    "test",
		PID:        4321,
		crash:      r.crash,
	}
}

// open opens and starts a daemon.
func (r *rig) open() *Daemon {
	r.t.Helper()
	d, err := Open(r.options())
	if err != nil {
		r.t.Fatal(err)
	}
	if err := d.Start(context.Background()); err != nil {
		r.t.Fatal(err)
	}
	return d
}

func (r *rig) step(d *Daemon) {
	r.t.Helper()
	if err := d.Step(context.Background()); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) snapshot() *store.Snapshot {
	r.t.Helper()
	s, err := store.Read(store.Path(r.stateDir))
	if err != nil {
		r.t.Fatal(err)
	}
	return s
}

type traceEvent struct {
	DT      float64           `json:"dt"`
	Env     map[string]string `json:"env"`
	Payload json.RawMessage   `json:"payload"`
}

func readTrace(t *testing.T, name string) []traceEvent {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../testdata/traces", name, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var out []traceEvent
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		var e traceEvent
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		if claudecode.Delivered(e.Payload) {
			out = append(out, e)
		}
	}
	return out
}

// spool runs one trace event through the real hook (hook.Run) at the rig's
// clock, as Claude Code would, from process 57990 started at t0 − 10 s.
func (r *rig) spool(e traceEvent, n int) {
	r.t.Helper()
	env := map[string]string{paths.EnvStateDir: r.stateDir}
	for k, v := range e.Env {
		env[k] = strings.Replace(v, "/Users/u", r.home, 1)
	}
	start := t0.Add(-10 * time.Second)
	hook.Run(hook.Input{
		Stdin: bytes.NewReader(e.Payload), Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		Home: r.home, Agent: claudecode.New(claudecode.WithHome(r.home)), AgentID: claudecode.ID,
		PID: 9000 + n, PPID: 57990, Now: func() time.Time { return r.now },
		Getwd:    func() (string, error) { return "/private/tmp/beckon-spike/proj", nil },
		Lookup:   func(pid int) (proc.Info, error) { return proc.Info{PID: pid, Start: start}, nil },
		Ancestry: func(int) []proc.Info { return nil },
		Write:    spool.Write,
	}, time.Minute)
}

// timeline is the I1 trace's steps: each event at its time and a tick every
// second, in order; events are the indexes to spool at each step.
type tstep struct {
	at     time.Time
	events []int
}

func timeline(evs []traceEvent) []tstep {
	end := evs[len(evs)-1].DT + 5
	var out []tstep
	next := 0
	for s := 0.0; s <= end; s++ {
		for next < len(evs) && evs[next].DT < s {
			at := t0.Add(time.Duration(math.Round(evs[next].DT * 1e9)))
			out = append(out, tstep{at, []int{next}})
			next++
		}
		out = append(out, tstep{t0.Add(time.Duration(s) * time.Second), nil})
	}
	return out
}

// run drives d through steps[from:], spooling each step's events, then
// stepping it — or, when onStep is given, letting onStep step it — and
// returns the daemon left at the end (a crash test swaps it).
func (r *rig) run(d *Daemon, evs []traceEvent, steps []tstep, from int, onStep func(i int, d *Daemon) *Daemon) *Daemon {
	for i := from; i < len(steps); i++ {
		r.now = steps[i].at
		for _, n := range steps[i].events {
			r.spool(evs[n], n)
		}
		if onStep != nil {
			d = onStep(i, d)
			continue
		}
		r.step(d)
	}
	return d
}

func posts(f *notify.Fake) []string {
	var out []string
	for _, b := range f.Posts() {
		out = append(out, string(b.Kind)+": "+b.Subtitle)
	}
	return out
}

var i1Banners = []string{
	"blocked: Needs your permission · Bash",
	"done: Finished · 32s",
	"blocked: Asked you a question",
	"done: Finished · 44s · all background work done",
}

// The whole I1 trace through the real hook into the daemon, without any
// registry (the fallback confirmation, REQ-ST-10): the same banners as the
// golden replay, the spool emptied, and state.json holding the outcome.
func TestDaemonI1(t *testing.T) {
	r := newRig(t)
	evs := readTrace(t, "I1-interactive")
	d := r.open()
	d = r.run(d, evs, timeline(evs), 0, nil)
	if got := posts(r.fake); strings.Join(got, "|") != strings.Join(i1Banners, "|") {
		t.Errorf("posts %q, want %q", got, i1Banners)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if es, _ := spool.ListAll(spool.Dir(r.stateDir)); len(es) != 0 {
		t.Errorf("%d spool files left", len(es))
	}
	snap := r.snapshot()
	if len(snap.Sessions) != 1 || snap.Sessions[0].State != state.Exited || snap.Daemon.PID != 4321 || len(snap.Applied) != 0 {
		t.Errorf("snapshot %+v", snap)
	}
	if b, err := os.ReadFile(filepath.Join(r.stateDir, EventsLogName)); err != nil || !bytes.Contains(b, []byte(`"kind":"decision"`)) {
		t.Errorf("events.log: %v", err)
	}
}

// AC2: the daemon killed at each durability point of every step that
// spools or posts something, through I1's permission, finished and question
// banners, then restarted: the final state is the uninterrupted run's
// (nothing lost, nothing applied twice) and every banner posted once.
func TestCrashAndRestartLosesNothingPostsOnce(t *testing.T) {
	evs := readTrace(t, "I1-interactive")
	var steps []tstep
	for _, s := range timeline(evs) {
		if s.at.Sub(t0) <= 125*time.Second && (s.events != nil || s.at.Second()%2 == 0) {
			steps = append(steps, s)
		}
	}
	want := i1Banners[:3]

	ref := newRig(t)
	busy := map[int]bool{}
	dref := ref.open()
	ref.run(dref, evs, steps, 0, func(i int, d *Daemon) *Daemon {
		calls := len(ref.fake.Calls())
		ref.step(d)
		if len(steps[i].events) > 0 || len(ref.fake.Calls()) != calls {
			busy[i] = true
		}
		return d
	})
	dref.Close()
	wantState := ref.sessionsJSON()
	if got := posts(ref.fake); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("reference posts %q", got)
	}

	type killed struct{ point string }
	runs := 0
	for _, point := range []string{"folded", "posted", "written"} {
		for k := range busy {
			r := newRig(t)
			armed := false
			r.crash = func(p string) {
				if armed && p == point {
					armed = false
					panic(killed{p})
				}
			}
			d := r.open()
			d = r.run(d, evs, steps, 0, func(i int, d *Daemon) *Daemon {
				if i != k {
					r.step(d)
					return d
				}
				armed = true
				func() {
					defer func() {
						if v := recover(); v != nil {
							if _, ok := v.(killed); !ok {
								panic(v)
							}
						}
					}()
					r.step(d)
				}()
				if armed {
					t.Fatalf("step %d never reached %s", k, point)
				}
				d.abandon() // kill -9: the lock goes with the process, nothing else is written
				return r.open()
			})
			d.Close()
			runs++
			if got := posts(r.fake); strings.Join(got, "|") != strings.Join(want, "|") {
				t.Errorf("killed at %s in step %d: posts %q", point, k, got)
			}
			if got := r.sessionsJSON(); got != wantState {
				t.Errorf("killed at %s in step %d: final state differs\n got %s\nwant %s", point, k, got, wantState)
			}
		}
	}
	if runs < 3*20 {
		t.Errorf("only %d crash runs", runs)
	}
}

// sessionsJSON is state.json's sessions and source counts (events applied
// among them) with this rig's paths and banner keys masked, to compare runs
// in different HOMEs.
func (r *rig) sessionsJSON() string {
	s := r.snapshot()
	b, err := json.Marshal([]any{s.Sessions, s.Sources})
	if err != nil {
		r.t.Fatal(err)
	}
	out := strings.ReplaceAll(string(b), r.home, "HOME")
	for _, ss := range s.Sessions {
		out = strings.ReplaceAll(out, ss.Banner, "BANNER")
	}
	return out
}

// AC3: a second daemon is refused while one holds the lock, and names it;
// once the first is gone the lock is free.
func TestSecondDaemonRefused(t *testing.T) {
	r := newRig(t)
	d := r.open()
	o := r.options()
	o.PID, o.Service = 777, BrewLabel
	_, err := Open(o)
	var held *HeldError
	if !errors.As(err, &held) || !errors.Is(err, ErrHeld) || held.Holder.PID != 4321 {
		t.Fatalf("second Open: %v", err)
	}
	if h, ok := Held(filepath.Join(r.stateDir, LockName)); !ok || h.PID != 4321 {
		t.Errorf("Held: %+v %v", h, ok)
	}
	if st := Inspect(r.stateDir, r.now); !st.Running || st.PID != 4321 || !st.Fresh {
		t.Errorf("Inspect: %+v", st)
	}
	d.Close()
	if _, ok := Held(filepath.Join(r.stateDir, LockName)); ok {
		t.Error("lock still held after Close")
	}
	d2, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	if h, _ := Held(filepath.Join(r.stateDir, LockName)); h.PID != 777 || h.Service != BrewLabel {
		t.Errorf("holder %+v", h)
	}
}

// AC4: commands written while the daemon is down wait in the spool, and apply
// at its next start: seen sees the session and removes its banner; mute is
// recorded in mutes.json; an invalid command is moved aside.
func TestCommandsWaitForTheDaemon(t *testing.T) {
	r := newRig(t)
	evs := readTrace(t, "I1-interactive")
	steps := timeline(evs)
	d := r.open()
	// Through I2's finished banner (Stop at dt 65.834, confirmed 3 s later).
	var cut int
	for i, s := range steps {
		if s.at.Sub(t0) > 70*time.Second {
			cut = i
			break
		}
	}
	d = r.run(d, evs, steps[:cut], 0, nil)
	d.Close()
	snap := r.snapshot()
	s := snap.Sessions[0]
	if s.State != state.Done || len(r.fake.Posts()) != 2 {
		t.Fatalf("before: %s, posts %q", s.State, posts(r.fake))
	}
	until := r.now.Add(2 * time.Hour)
	other := "beckon.0123456789ab"
	dir := spool.Dir(r.stateDir)
	for i, c := range []spool.Command{{Cmd: spool.CmdSeen, Banner: s.Banner}, {Cmd: spool.CmdMute, Banner: other, Until: &until},
		{Cmd: spool.CmdSnooze, Banner: s.Banner}} {
		if _, err := spool.WriteCommand(dir, c, r.now.Add(time.Duration(i)), 55); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "cmd-1-1.json"), []byte(`{"v":1,"cmd":"reboot","banner":"x"}`), 0o600)
	if st := Inspect(r.stateDir, r.now); st.Running || st.Pending != 4 {
		t.Errorf("while down: %+v", st)
	}

	r.now = r.now.Add(time.Minute)
	d = r.open()
	defer d.Close()
	snap = r.snapshot()
	if s := snap.Sessions[0]; s.State != state.Idle || !s.Seen {
		t.Errorf("after seen: %s seen=%v", s.State, s.Seen)
	}
	calls := r.fake.Calls()
	if last := calls[len(calls)-1]; last.Op != "remove" || last.Banner.Key != s.Banner {
		t.Errorf("last call %+v, want the banner removed", last)
	}
	m, err := store.ReadMutes(store.MutesPath(r.stateDir))
	if err != nil || len(m.Mutes) != 2 || !m.Mutes[other].Until.Equal(until) || !m.Mutes[s.Banner].Snooze {
		t.Errorf("mutes %+v %v", m, err)
	}
	if es, _ := spool.ListCommands(dir); len(es) != 0 {
		t.Errorf("%d commands left", len(es))
	}
	if bad, _ := os.ReadDir(filepath.Join(dir, "bad")); len(bad) != 1 {
		t.Errorf("bad/: %d files", len(bad))
	}

	// unmute, and an expired mute drops out at the next write.
	spool.WriteCommand(dir, spool.Command{Cmd: spool.CmdUnmute, Banner: s.Banner}, r.now, 56)
	r.now = until.Add(time.Second)
	r.step(d)
	if m, _ := store.ReadMutes(store.MutesPath(r.stateDir)); len(m.Mutes) != 0 {
		t.Errorf("mutes after unmute and expiry: %+v", m.Mutes)
	}
}

// REQ-CF-3: a changed config applies without a restart; an invalid one keeps
// the last good config and says why in state.json, for doctor.
func TestConfigHotReload(t *testing.T) {
	r := newRig(t)
	cfgFile := filepath.Join(r.home, ".config", "claude-beckon", "config.toml")
	write := func(body string, mod time.Duration) {
		os.MkdirAll(filepath.Dir(cfgFile), 0o700)
		os.WriteFile(cfgFile, []byte(body), 0o600)
		os.Chtimes(cfgFile, t0.Add(mod), t0.Add(mod))
	}
	write("[notify]\nmin_turn = \"1m\"\n", 0)
	d := r.open()
	defer d.Close()
	if d.cfg.Notify.MinTurn != time.Minute {
		t.Fatalf("min_turn %v", d.cfg.Notify.MinTurn)
	}
	write("[notify]\nmin_turn = \"5s\"\nblocked_grace = \"4s\"\n[sources]\nregistry_poll = \"1s\"\n", time.Second)
	r.now = r.now.Add(2 * time.Second)
	r.step(d)
	if d.cfg.Notify.MinTurn != 5*time.Second || d.pol.Snapshot().Banners == nil || d.cfg.Sources.RegistryPoll != time.Second {
		t.Fatalf("not reloaded: %+v", d.cfg.Notify)
	}
	write("[notify\nmin_turn = ", 2*time.Second)
	r.now = r.now.Add(2 * time.Second)
	r.step(d)
	if d.cfg.Notify.MinTurn != 5*time.Second {
		t.Errorf("an invalid file replaced the config: min_turn %v", d.cfg.Notify.MinTurn)
	}
	if e := r.snapshot().Daemon.ConfigError; !strings.Contains(e, "not valid configuration TOML") {
		t.Errorf("config_error %q", e)
	}
	if st := Inspect(r.stateDir, r.now); st.ConfigError == "" {
		t.Error("Inspect does not report the config error")
	}
	write("[notify]\nmin_turn = \"7s\"\n", 3*time.Second)
	r.now = r.now.Add(2 * time.Second)
	r.step(d)
	if d.cfg.Notify.MinTurn != 7*time.Second || r.snapshot().Daemon.ConfigError != "" {
		t.Errorf("fixed file not applied: %v %q", d.cfg.Notify.MinTurn, r.snapshot().Daemon.ConfigError)
	}
}

// closingFake is a delivery adapter that records being closed, as the D-Bus
// adapter's connection is when a reload replaces it.
type closingFake struct {
	*notify.Fake
	closed bool
}

func (c *closingFake) Close() error { c.closed = true; return nil }

// checkingFake is an adapter with a health check that counts its runs.
type checkingFake struct {
	*notify.Fake
	checks atomic.Int32
}

func (c *checkingFake) Check() string { c.checks.Add(1); return "" }

type stubPresence struct{}

func (stubPresence) Suppress(state.Session, time.Time) bool      { return false }
func (stubPresence) Looking([]state.Session, time.Time) []string { return nil }

// REQ-CF-3 (CAP.1 seam S3, ADR-028): every table the daemon reads applies
// without a restart. A changed [notifier] swaps the delivery adapter (the
// old one closed), a changed sources.config_dirs the agents and the dirs
// polled, a changed [focus] the presence check; a reload that changes none
// of those rebuilds nothing, and CLAUDE_BECKON_NO_NOTIFY still wins.
func TestConfigReloadRewires(t *testing.T) {
	r := newRig(t)
	cfgFile := filepath.Join(r.home, ".config", "claude-beckon", "config.toml")
	mod := time.Duration(0)
	write := func(body string) {
		mod += time.Second
		os.MkdirAll(filepath.Dir(cfgFile), 0o700)
		os.WriteFile(cfgFile, []byte(body), 0o600)
		os.Chtimes(cfgFile, t0.Add(mod), t0.Add(mod))
		r.now = r.now.Add(2 * time.Second)
	}
	extra := filepath.Join(r.home, "extra config")
	os.MkdirAll(extra, 0o700)
	first := &closingFake{Fake: r.fake}
	second := &notify.Fake{Now: func() time.Time { return r.now }}
	third := &checkingFake{Fake: &notify.Fake{Now: func() time.Time { return r.now }}}
	fourth := &checkingFake{Fake: &notify.Fake{Now: func() time.Time { return r.now }}}
	var rewired []config.Config
	o := r.options()
	o.Notifier = first
	o.Rewire = func(cfg config.Config) Wiring {
		rewired = append(rewired, cfg)
		reg, err := agent.NewRegistry(claudecode.New(claudecode.WithHome(r.home), claudecode.WithEnv(r.getenv),
			claudecode.WithClaude("/nonexistent/claude"), claudecode.WithConfigDirs(cfg.Sources.ConfigDirs)))
		if err != nil {
			t.Fatal(err)
		}
		w := Wiring{Notifier: second, Agents: reg}
		switch cfg.Notifier.TerminalNotifierPath {
		case "/x/terminal-notifier":
			w.Notifier = third
		case "/y/terminal-notifier":
			w.Notifier = fourth
		}
		if cfg.Focus.AppleScriptTimeout == 3*time.Second {
			w.Suppress, w.Presence = stubPresence{}, stubPresence{}
		}
		return w
	}
	write("[notify]\nmin_turn = \"1m\"\n")
	d, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	post := func() {
		r.now = r.now.Add(25 * time.Hour) // one health banner a day
		d.pol.Health("test", notify.Banner{Title: "claude-beckon", Subtitle: "reload"}, r.now)
	}

	write("[notify]\nmin_turn = \"2m\"\n")
	r.step(d)
	if d.cfg.Notify.MinTurn != 2*time.Minute || len(rewired) != 0 {
		t.Fatalf("[notify] alone: min_turn %v, rewired %d", d.cfg.Notify.MinTurn, len(rewired))
	}

	write("[notifier]\nmacos = \"osascript\"\n")
	r.step(d)
	if len(rewired) != 1 || d.opt.Notifier != notify.Notifier(second) || !first.closed {
		t.Fatalf("[notifier]: rewired %d, notifier %T, old closed %v", len(rewired), d.opt.Notifier, first.closed)
	}
	before := len(first.Posts())
	post()
	if len(second.Posts()) != 1 || len(first.Posts()) != before {
		t.Errorf("after the swap: new adapter %d posts, old %d more", len(second.Posts()), len(first.Posts())-before)
	}

	dirsBefore := len(d.src.Dirs)
	write("[notifier]\nmacos = \"osascript\"\n[sources]\nconfig_dirs = [" + strconv.Quote(extra) + "]\n")
	r.step(d)
	if len(rewired) != 2 || d.opt.Agents == r.agents || !slices.ContainsFunc(d.src.Dirs, func(x state.Dir) bool { return x.Path == extra }) ||
		len(d.src.Dirs) != dirsBefore+1 {
		t.Errorf("sources.config_dirs: rewired %d, dirs %+v", len(rewired), d.src.Dirs)
	}

	write("[notifier]\nmacos = \"osascript\"\n[sources]\nconfig_dirs = [" + strconv.Quote(extra) + "]\n[focus]\napplescript_timeout = \"3s\"\n")
	r.step(d)
	if len(rewired) != 3 || d.opt.Suppress == nil || d.opt.Presence == nil {
		t.Errorf("[focus]: rewired %d, suppress %v, presence %v", len(rewired), d.opt.Suppress, d.opt.Presence)
	}
	log, _ := os.ReadFile(filepath.Join(r.stateDir, EventsLogName))
	for _, want := range []string{`"rewired":"notifier"`, `"rewired":"sources.config_dirs"`, `"rewired":"focus"`} {
		if !bytes.Contains(log, []byte(want)) {
			t.Errorf("events.log lacks %s", want)
		}
	}

	// a notifier check still running may use the replaced adapter: it is
	// closed when the check's result arrives, not at the swap; that result
	// is not about the new adapter, so it posts nothing and the new adapter
	// is checked (connected) instead
	held := &closingFake{Fake: r.fake}
	d.opt.Notifier = held
	d.pol.SetNotifier(held)
	d.checking, d.notifierCheck = true, make(chan string, 1)
	write("[notifier]\nmacos = \"osascript\"\nterminal_notifier_path = \"/x/terminal-notifier\"\n[sources]\nconfig_dirs = [" + strconv.Quote(extra) + "]\n[focus]\napplescript_timeout = \"3s\"\n")
	r.step(d)
	if len(rewired) != 4 || held.closed {
		t.Errorf("check in flight: rewired %d, replaced adapter closed %v", len(rewired), held.closed)
	}
	healthBefore := len(third.Posts())
	d.notifierCheck <- "terminal-notifier is not allowed to post"
	d.notifierHealth(r.now)
	if !held.closed || !d.checking || len(third.Posts()) != healthBefore {
		t.Errorf("after the old check: replaced adapter closed %v, new check running %v, %d health posts",
			held.closed, d.checking, len(third.Posts())-healthBefore)
	}
	for end := time.Now().Add(5 * time.Second); third.checks.Load() == 0 && time.Now().Before(end); time.Sleep(time.Millisecond) {
	}
	if third.checks.Load() != 1 {
		t.Errorf("the new adapter was checked %d times", third.checks.Load())
	}
	for end := time.Now().Add(5 * time.Second); d.checking && time.Now().Before(end); time.Sleep(time.Millisecond) {
		d.notifierHealth(r.now) // the new check's answer
	}
	// no check running: the new adapter is checked (connected) at the swap
	write("[notifier]\nmacos = \"osascript\"\nterminal_notifier_path = \"/y/terminal-notifier\"\n[sources]\nconfig_dirs = [" + strconv.Quote(extra) + "]\n[focus]\napplescript_timeout = \"3s\"\n")
	r.step(d)
	for end := time.Now().Add(5 * time.Second); fourth.checks.Load() == 0 && time.Now().Before(end); time.Sleep(time.Millisecond) {
	}
	if d.opt.Notifier != notify.Notifier(fourth) || fourth.checks.Load() != 1 {
		t.Errorf("swap with no check running: notifier %T, checked %d times", d.opt.Notifier, fourth.checks.Load())
	}
	for end := time.Now().Add(5 * time.Second); d.checking && time.Now().Before(end); time.Sleep(time.Millisecond) {
		d.notifierHealth(r.now)
	}

	// CLAUDE_BECKON_NO_NOTIFY: a changed [notifier] posts nothing still
	d.cfg.NoNotify, d.opt.Notifier = true, notify.None{}
	d.pol.SetNotifier(notify.None{})
	write("[notifier]\nmacos = \"terminal-notifier\"\n[sources]\nconfig_dirs = [" + strconv.Quote(extra) + "]\n[focus]\napplescript_timeout = \"3s\"\n")
	r.step(d)
	if _, ok := d.opt.Notifier.(notify.None); !ok {
		t.Errorf("NO_NOTIFY: notifier %T after a [notifier] change", d.opt.Notifier)
	}
}

// REQ-AR-9: a settings file that lost beckon's handlers gets one health
// banner a day; a file that has them, or a dir that does not exist, none.
func TestHookHealth(t *testing.T) {
	r := newRig(t)
	r.exe = "/opt/beckon/bin/claude-beckon"
	ad := claudecode.New(claudecode.WithHome(r.home))
	write := func(dir string, install bool) {
		os.MkdirAll(filepath.Join(r.home, dir), 0o700)
		src := []byte("{}")
		if install {
			e, err := ad.EditHooks(src, r.exe, true, false)
			if err != nil {
				t.Fatal(err)
			}
			src = e.Out
		}
		os.WriteFile(filepath.Join(r.home, dir, "settings.json"), src, 0o600)
	}
	write(".claude", true)
	write(".claude-work", false)
	os.WriteFile(filepath.Join(r.home, ".claude-work", ".claude-as"), nil, 0o600) // a claude-as profile
	d := r.open()
	defer d.Close()
	var health []notify.Banner
	for _, b := range r.fake.Posts() {
		if b.Key == notify.HealthKey {
			health = append(health, b)
		}
	}
	if len(health) != 1 || !strings.Contains(health[0].Body, filepath.Join(".claude-work", "settings.json")) {
		t.Fatalf("health banners %+v", health)
	}
	r.now = r.now.Add(HealthEvery)
	r.step(d)
	if n := len(r.fake.Posts()); n != 1 {
		t.Errorf("%d posts: the same file the same day posts once", n)
	}
	if missing := MissingHooks(r.registry(), r.exe); len(missing) != 1 {
		t.Errorf("MissingHooks %v", missing)
	}
	// Another path to the same binary (Homebrew's opt link) counts.
	link := filepath.Join(r.home, "opt-link")
	os.MkdirAll(filepath.Join(r.home, "real"), 0o700)
	os.WriteFile(filepath.Join(r.home, "real", "claude-beckon"), nil, 0o700)
	os.Symlink(filepath.Join(r.home, "real", "claude-beckon"), link)
	e, _ := ad.EditHooks([]byte("{}"), filepath.Join(r.home, "real", "claude-beckon"), true, false)
	os.WriteFile(filepath.Join(r.home, ".claude-work", "settings.json"), e.Out, 0o600)
	if missing := MissingHooks(r.registry(), link); len(missing) != 1 || !strings.HasSuffix(missing[0], filepath.Join(".claude", "settings.json")) {
		t.Errorf("MissingHooks via a link: %v", missing)
	}
}

// fakeAgent polls hand-made observations from one config dir.
type fakeAgent struct {
	agent.Agent
	dir string
	obs []agent.Observation
}

func (f *fakeAgent) ID() string                            { return "fake" }
func (f *fakeAgent) DiscoverConfigDirs() ([]string, error) { return []string{f.dir}, nil }
func (f *fakeAgent) PollSessions(string) ([]agent.Observation, error) {
	return f.obs, nil
}

// REQ-AR-7 / REQ-A-10: the start sequence seeds every live session from the
// registry before any event; a session waiting on the operator when the
// daemon starts posts once its grace (from the reading's status time) has run.
func TestStartSeedsFromTheRegistry(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(r.home, "cfg")
	os.MkdirAll(dir, 0o700)
	start := t0.Add(-time.Hour)
	fa := &fakeAgent{dir: dir, obs: []agent.Observation{{Agent: "fake", Source: agent.FromRegistry,
		Session: agent.SessionRef{ConfigDir: dir, PID: 77, Start: start}, SessionKind: agent.Interactive,
		Status: agent.StatusWaiting, Block: agent.BlockPermission, UpdatedAt: t0.Add(-time.Second), Name: "seeded"}}}
	r.extra = []agent.Agent{fa}
	d := r.open()
	defer d.Close()
	ss := r.snapshot().Sessions
	if len(ss) != 1 || ss[0].State != state.Blocked || ss[0].Name != "seeded" {
		t.Fatalf("seeded %+v", ss)
	}
	if len(r.fake.Posts()) != 0 {
		t.Fatal("posted before the grace")
	}
	r.now = t0.Add(time.Second)
	r.step(d)
	if got := posts(r.fake); len(got) != 1 || got[0] != "blocked: Needs your permission" {
		t.Errorf("posts %q", got)
	}
	if !d.Next().After(r.now) {
		t.Errorf("Next %v is not after now", d.Next())
	}
}

// Every banner the daemon posts is the policy's, and a suppressed one is
// only recorded (REQ-PO-7): wired through Options.Suppress.
func TestSuppressorWired(t *testing.T) {
	r := newRig(t)
	o := r.options()
	o.Suppress = always{}
	d, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.Start(context.Background())
	evs := readTrace(t, "I1-interactive")
	r.run(d, evs, timeline(evs)[:120], 0, nil)
	if n := len(r.fake.Posts()); n != 0 {
		t.Errorf("%d posts with every banner suppressed", n)
	}
}

type always struct{}

func (always) Suppress(state.Session, time.Time) bool { return true }

// CLAUDE_BECKON_NO_NOTIFY: nothing is posted, every decision still logged.
func TestNoNotify(t *testing.T) {
	r := newRig(t)
	r.env["CLAUDE_BECKON_NO_NOTIFY"] = "1"
	d := r.open()
	evs := readTrace(t, "I1-interactive")
	r.run(d, evs, timeline(evs), 0, nil)
	d.Close()
	if n := len(r.fake.Calls()); n != 0 {
		t.Errorf("%d notifier calls with NO_NOTIFY", n)
	}
	b, _ := os.ReadFile(filepath.Join(r.stateDir, EventsLogName))
	if !bytes.Contains(b, []byte(`"op":"post"`)) {
		t.Error("decisions not logged")
	}
}

// A state.json from another schema is not trusted: the daemon starts from
// the sources and rewrites it.
func TestUnreadableSnapshotStartsFresh(t *testing.T) {
	r := newRig(t)
	os.MkdirAll(r.stateDir, 0o700)
	os.WriteFile(store.Path(r.stateDir), []byte(`{"schema":9}`), 0o600)
	d := r.open()
	d.Close()
	if s := r.snapshot(); s.Schema != store.Schema {
		t.Errorf("schema %d", s.Schema)
	}
}

// The spool watcher wakes the loop when a file lands (kqueue / inotify).
func TestWatchSignalsNewFiles(t *testing.T) {
	dir := t.TempDir()
	ch, stop, err := watch(dir)
	if err != nil {
		t.Skip("no file-system notification here:", err)
	}
	defer stop()
	if ch == nil {
		t.Skip("no file-system notification on this platform")
	}
	os.WriteFile(filepath.Join(dir, "1-1.json"), []byte("{}"), 0o600)
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("no signal for a new spool file")
	}
}

// Run starts, steps on spool changes and closes when its context ends.
func TestRunLoop(t *testing.T) {
	r := newRig(t)
	o := r.options()
	o.Now = nil // the real clock
	d, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- d.Run(ctx) }()
	r.now = time.Now()
	evs := readTrace(t, "I1-interactive")
	r.spool(evs[0], 0)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if es, _ := spool.List(spool.Dir(r.stateDir)); len(es) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if ss := r.snapshot().Sessions; len(ss) != 1 {
		t.Errorf("sessions %d", len(ss))
	}
	if _, ok := Held(filepath.Join(r.stateDir, LockName)); ok {
		t.Error("lock held after Run returned")
	}
}

// REQ-AR-7's order: liveness is checked after the spool is replayed, so a
// session that ended cleanly while the daemon was down is exited, not a
// crash; one that died without ending is a crash, posted at start.
func TestStartChecksLivenessAfterTheReplay(t *testing.T) {
	evs := readTrace(t, "I1-interactive")
	for _, c := range []struct {
		name  string
		ended bool
		state state.Name
		posts int
	}{{"clean exit", true, state.Exited, 0}, {"crash", false, state.Error, 1}} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			d := r.open()
			r.spool(evs[0], 0) // SessionStart
			r.spool(evs[1], 1) // a prompt: working
			r.step(d)
			d.Close()
			if c.ended {
				r.now = r.now.Add(time.Second)
				r.spool(evs[len(evs)-1], len(evs)-1) // SessionEnd, spooled while the daemon is down
			}
			o := r.options()
			o.Alive = func(int, time.Time) bool { return false } // the process is gone
			d, err := Open(o)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Start(context.Background()); err != nil {
				t.Fatal(err)
			}
			d.Close()
			if s := r.snapshot().Sessions[0]; s.State != c.state {
				t.Errorf("state %s, want %s", s.State, c.state)
			}
			if got := posts(r.fake); len(got) != c.posts {
				t.Errorf("posts %q", got)
			}
		})
	}
}

// REQ-AR-5 / §3.4: `agents --json` runs for one config dir at a time, each
// dir once per agents_poll.
func TestAgentsListingSpread(t *testing.T) {
	r := newRig(t)
	var dirs []string
	var calls []string
	for _, n := range []string{"a", "b", "c"} {
		dirs = append(dirs, filepath.Join(r.home, n))
		os.MkdirAll(dirs[len(dirs)-1], 0o700)
	}
	r.extra = []agent.Agent{&listerAgent{dirs: dirs, calls: &calls}}
	d := r.open()
	defer d.Close()
	if len(calls) != 3 {
		t.Fatalf("seed listed %v, want every dir", calls)
	}
	calls = calls[:0]
	for i := 0; i < 30; i++ { // a minute, every 2 s
		r.now = r.now.Add(2 * time.Second)
		r.step(d)
	}
	if len(calls) != 6 || calls[0] != dirs[0] || calls[1] != dirs[1] || calls[2] != dirs[2] {
		t.Errorf("a minute of agents_poll 30 s over 3 dirs: %v", calls)
	}
}

type listerAgent struct {
	fakeAgent
	dirs  []string
	calls *[]string
}

func (l *listerAgent) DiscoverConfigDirs() ([]string, error) { return l.dirs, nil }
func (l *listerAgent) ListSessions(_ context.Context, dir string) ([]agent.Observation, error) {
	*l.calls = append(*l.calls, dir)
	return nil, nil
}

// D-T6-2, REQ-PO-6, REQ-C-12: a terminal-notifier macOS does not let post
// is one health banner a day, which the osascript fallback carries; and the
// start reconciles with terminal-notifier's own list (REQ-C-8). Shims stand
// in for both programs (REQ-TS-3).
func TestNotifierHealth(t *testing.T) {
	r := newRig(t)
	tn, osa := shim.New(t, "", "terminal-notifier"), shim.New(t, "", "osascript")
	tn.Answer("-diagnose", "terminal-notifier 3.1.0\n\n  authorization       denied\n", 3)
	tn.Answer("-list", "", 0)
	tn.Answer("", "", 3)
	tn.Stderr("", "Notifications are turned off for this application.")
	opt := r.options()
	opt.Notifier = notify.NewMac(&notify.TerminalNotifier{Path: tn.Path, Exe: "/opt/beckon/bin/claude-beckon"}, notify.Osascript{Path: osa.Path}, "")
	d, err := Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if l := tn.CallsOf("-list"); len(l) != 1 || !slices.Equal(l[0], []string{"-list", "ALL"}) {
		t.Errorf("start reconciles with -list ALL: %q", tn.Argvs())
	}
	health := func() (n int, body string) {
		for _, a := range osa.Argvs() {
			if i := slices.Index(a, "--"); i >= 0 && a[i+3] == "Notifications need you" {
				n, body = n+1, a[i+1]
			}
		}
		return n, body
	}
	// The check runs off the loop: Start returns before -diagnose answers,
	// and a later step posts its result.
	settle := func() {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); d.checking; {
			if time.Now().After(deadline) {
				t.Fatal("the notifier check never finished")
			}
			time.Sleep(5 * time.Millisecond)
			r.step(d)
		}
	}
	settle()
	if n, body := health(); n != 1 || body != notify.ProblemDenied {
		t.Fatalf("%d health posts through osascript at start (body %q):\n%q", n, body, osa.Argvs())
	}
	r.now = r.now.Add(HealthEvery)
	r.step(d)
	settle()
	if n, _ := health(); n != 1 || len(tn.CallsOf("-diagnose")) != 2 {
		t.Errorf("%d posts: once a day (%d checks)", n, len(tn.CallsOf("-diagnose")))
	}
	r.now = r.now.Add(24 * time.Hour)
	r.step(d)
	settle()
	if n, _ := health(); n != 2 {
		t.Errorf("%d posts: the next day posts again", n)
	}
}

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/policy"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// Degraded mode (§3.5, REQ-AR-10, REQ-PR-5; ADR-021). While the daemon is
// down — its heartbeat older than 30 s — the hook still spools, and for a
// PermissionRequest or a Stop it also starts `claude-beckon hook-post <spool
// file>` as a detached child it does not wait for. The child folds the
// daemon's last snapshot and the spool, as the daemon would, and posts the
// session's banner through the configured delivery adapter (terminal-
// notifier, then osascript), honouring the session's mute; grace, the storm
// guard, escalation and presence do not apply. The daemon, when it returns,
// adopts the banner from the notifier's list (REQ-AR-7) instead of posting it
// again.

// degradedAfter is the hook's After: it starts hook-post for a critical
// event while the daemon is down, unless CLAUDE_BECKON_NO_NOTIFY is set.
func (g *globals) degradedAfter(stateDir string, a agent.HookCapturer) func(string, *spool.Record) {
	ce, ok := a.(agent.CriticalEvents)
	if !ok || g.spawn == nil || g.goos != "darwin" && g.goos != "linux" {
		return nil
	}
	return func(path string, r *spool.Record) {
		// cheapest first: with the daemon up (the usual case) one stat, no parse
		if store.DaemonUp(stateDir, time.Now()) || noNotify(g.env) || !ce.Critical(r.Payload) {
			return
		}
		g.spawn("hook-post", filepath.Base(path))
	}
}

// noNotify is CLAUDE_BECKON_NO_NOTIFY as config reads it: set means off
// unless it is explicitly false.
func noNotify(env paths.Env) bool {
	v, ok := paths.Lookup(env, config.EnvNoNotify)
	if !ok {
		return false
	}
	b, err := strconv.ParseBool(v)
	return err != nil || b
}

func newHookPostCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:         "hook-post SPOOLFILE",
		Short:       "Post a spooled event's banner while the daemon is down (degraded mode)",
		Hidden:      true,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{annotAlwaysZero: "true", annotSilent: "true", annotNative: "true"},
		RunE: func(_ *cobra.Command, args []string) error {
			g.hookPost(args[0])
			return nil
		},
	}
}

// hookPost is the degraded post for one spooled event.
func (g *globals) hookPost(name string) {
	defer func() { _ = recover() }()
	now := g.clock()
	dir := paths.StateDir(g.env, g.home)
	cfg, _ := g.loadConfig()
	ent, ok := spool.EntryOf(spool.Dir(dir), name)
	if cfg.NoNotify || !ok || store.DaemonUp(dir, now) {
		return // the daemon is back: it posts
	}
	rec, err := spool.Read(ent)
	if err != nil {
		return // folded by a daemon that just returned
	}
	exe, err := g.executable()
	if err != nil {
		return
	}
	agents := newAgents(g.agentOptions(cfg, exe)...)
	ev, err := state.ToEvent(rec, agents)
	if err != nil {
		return
	}
	s, ok := degradedSession(dir, agents, cfg, ev)
	if !ok {
		return
	}
	mutes, _ := store.ReadMutes(store.MutesPath(dir))
	if m, ok := mutes.Mutes[s.Banner]; ok && m.Active(now) && !m.Snooze { // a snooze ends at this change
		return
	}
	b, ok := policy.New(policy.Options{Notify: cfg.Notify}, nil).Degraded(s, ev.Time)
	n := g.degradedDelivery(cfg, exe)
	if _, none := n.(notify.None); !ok || none {
		return
	}
	d := policy.Decision{At: now.UTC(), Key: s.Key, Op: "post", Reason: "degraded mode: the daemon is down", Banner: &b}
	if err := n.Post(b); err != nil {
		d.Op, d.Reason = "error", "degraded mode: "+err.Error()
	}
	daemon.AppendEvent(dir, now, "decision", d)
	if ns, ok := n.(*notify.NotifySend); ok {
		ns.Wait() // notify-send hears the click; this detached child outlives it (NotifySendWait)
	}
}

// degradedSession is ev's session as the daemon would hold it: its last
// snapshot, then every spooled event it had not folded, in order.
func degradedSession(dir string, agents *agent.Registry, cfg config.Config, ev agent.Event) (state.Session, bool) {
	opt := state.Options{RegistryPoll: cfg.Sources.RegistryPoll, Alive: func(int, time.Time) bool { return true }}
	e := state.New(opt)
	var applied []string
	if snap, err := store.Read(store.Path(dir)); err == nil {
		e, applied = state.Restore(opt, snap.Sessions, snap.Sources), snap.Applied
	}
	es, _ := spool.List(spool.Dir(dir))
	for _, ent := range es {
		if !slices.Contains(applied, ent.Name) {
			state.FoldEntry(ent, agents, e) // reads only: the daemon finishes the files
		}
	}
	return e.Session(state.Key(ev.Session.ConfigDir, ev.Session.PID, ev.Session.Start))
}

// osSpawn is the real detached start of this binary, for osGlobals.
func osSpawn(args ...string) {
	if exe, err := os.Executable(); err == nil {
		spawnDetached(exe, args...)
	}
}

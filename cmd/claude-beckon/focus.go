package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/ui"
)

const focusLong = "focus brings you to a session's terminal: the exact iTerm2, Ghostty, WezTerm or\n" +
	"kitty pane, the Terminal.app tab, the tmux pane in the terminal showing it, or the\n" +
	"editor window (Zed, VS Code, Cursor) that has the session's project open. For a\n" +
	"background session it is the tab attached to it (opening one in the main terminal,\n" +
	"focus.attach_terminal, when none is attached). A banner's click runs\n" +
	"`focus --banner <key>`. Where the exact pane cannot be reached it activates the\n" +
	"terminal application instead, and a session that has exited brings up the main\n" +
	"terminal. It also marks the session seen and takes its banner away. It always\n" +
	"exits 0; what it did is recorded for `claude-beckon doctor`."

// focusPSTimeout bounds the process listing focus reads for background
// attach and terminal discovery.
const focusPSTimeout = 2 * time.Second

func newFocusCmd(g *globals) *cobra.Command {
	var sel focusSel
	cmd := &cobra.Command{
		Use:         "focus [NAME]",
		Short:       "Bring you to a session's terminal",
		Long:        focusLong,
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{annotNative: "true", annotAlwaysZero: "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				sel.name = args[0]
			}
			if n := sel.count(); n != 1 {
				return usageErrorf("focus needs one of --banner, --key, --pid or a session name")
			}
			return g.runFocus(cmd.OutOrStdout(), sel)
		},
	}
	cmd.Flags().StringVar(&sel.banner, "banner", "", "the session whose banner was clicked (banner key)")
	cmd.Flags().StringVar(&sel.key, "key", "", "the session with this live-session key")
	cmd.Flags().IntVar(&sel.pid, "pid", 0, "the session with this process id")
	cmd.MarkFlagsMutuallyExclusive("banner", "key", "pid")
	return cmd
}

// focusSel is how focus names its session (REQ-CL-4).
type focusSel struct {
	banner, key, name string
	pid               int
}

func (s focusSel) count() int {
	n := 0
	for _, set := range []bool{s.banner != "", s.key != "", s.name != "", s.pid != 0} {
		if set {
			n++
		}
	}
	return n
}

func (s focusSel) String() string {
	switch {
	case s.banner != "":
		return "--banner " + s.banner
	case s.key != "":
		return "--key " + s.key
	case s.pid != 0:
		return "--pid " + strconv.Itoa(s.pid)
	}
	return strconv.Quote(s.name)
}

// runFocus is REQ-CL-4: load the session (state.json, else the spool and
// the registry), run its adapter, then ask the daemon to mark it seen and
// take its banner away (REQ-D-5). Nothing here fails the command (exit 0,
// REQ-CL-6); what happened is recorded in focus.json for doctor.
func (g *globals) runFocus(out io.Writer, sel focusSel) (err error) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintln(out, "focus failed:", p)
			err = nil
		}
	}()
	start := time.Now()
	cfg, _ := g.loadConfig()
	stateDir := paths.StateDir(g.env, g.home)
	v, err := g.loadView(cfg)
	if err != nil {
		fmt.Fprintln(out, "cannot read the sessions:", err)
	}
	f, on := g.focuser(cfg, v.sessions)
	s, how := resolveFocus(v.sessions, v.held, sel)
	var t *focus.Target
	if s != nil && !gone(*s) {
		t = targetOf(*s)
	} else if s != nil {
		how += " (exited)"
	}
	if how == "" && sel.banner != "" {
		how, t = f.TestTerminal(sel.banner)
	}
	res := focus.Result{Adapter: "none", Level: focus.None, Steps: []string{"no focus adapters on " + g.goos}}
	if on {
		res = f.Focus(t)
	}
	elapsed := time.Since(start)
	if s != nil { // seen also clears an exited session's banner
		c := spool.Command{Cmd: spool.CmdSeen, Banner: s.Banner}
		if _, err := spool.WriteCommand(spool.Dir(stateDir), c, g.clock(), os.Getpid()); err != nil {
			res.Steps = append(res.Steps, "ask the daemon to mark it seen: "+err.Error())
		}
	}
	if sel.banner == notify.DigestKey { // the digest is gone: its sessions are no longer held
		c := spool.Command{Cmd: spool.CmdClearBanner, Banner: notify.DigestKey}
		at := g.clock().Add(time.Nanosecond) // after seen; a distinct command file name
		if _, err := spool.WriteCommand(spool.Dir(stateDir), c, at, os.Getpid()); err != nil {
			res.Steps = append(res.Steps, "ask the daemon to clear the digest: "+err.Error())
		}
	}
	// the clicked banner, and the session's own, go now: the daemon may
	// be down (invariant 2 lets focus remove them)
	var gone []string
	for _, k := range []string{sel.banner, bannerOf(s)} {
		if notify.ValidKey(k) && !slices.Contains(gone, k) {
			gone = append(gone, k)
		}
	}
	if len(gone) > 0 {
		exe, _ := g.executable()
		n := g.delivery(cfg, exe)
		for _, k := range gone {
			if err := n.Remove(k); err != nil {
				res.Steps = append(res.Steps, "remove the banner: "+err.Error())
			}
		}
	}
	if how == "" {
		how = "no live session matches " + sel.String()
	}
	rec := focus.LoadRecord(stateDir)
	rec.Add(res, focus.Last{At: g.clock().UTC(), Selector: sel.String(), Session: how, Millis: elapsed.Milliseconds()})
	if err := rec.Save(stateDir); err != nil {
		fmt.Fprintln(out, "cannot record the focus for doctor:", err)
	}
	fmt.Fprintf(out, "%s: %s\n", how, res.Summary())
	return nil
}

// resolveFocus finds the session sel names, first in the legend order (so
// a live session wins over an exited one). For a banner key it matches the
// session's banner, then `notify --test`'s key for the session (ADR-017).
// how describes the match, "" for none.
func resolveFocus(ss []state.Session, held map[string]bool, sel focusSel) (*state.Session, string) {
	ordered := slices.Clone(ss)
	ui.Order(ordered)
	match := func(ok func(s state.Session) bool) *state.Session {
		for i := range ordered {
			if ok(ordered[i]) {
				return &ordered[i]
			}
		}
		return nil
	}
	var s *state.Session
	how := "session "
	switch {
	case sel.banner == notify.DigestKey: // the storm guard's digest (REQ-PO-8)
		how = "the most urgent session, "
		s = mostUrgent(ordered, held)
	case sel.banner != "":
		if s = match(func(s state.Session) bool { return s.Banner == sel.banner }); s == nil {
			how = "test banner for session "
			s = match(func(s state.Session) bool { return state.TestBannerKey(s.Key) == sel.banner })
		}
	case sel.key != "":
		s = match(func(s state.Session) bool { return s.Key == sel.key })
	case sel.pid != 0:
		s = match(func(s state.Session) bool { return s.PID == sel.pid })
	default:
		s = match(func(s state.Session) bool { return s.Name == sel.name })
		if s == nil {
			s = match(func(s state.Session) bool { return sessionLabel(s) == sel.name })
		}
	}
	if s == nil {
		return nil, ""
	}
	return s, how + sessionLabel(*s)
}

// gone reports whether focus takes REQ-CL-4's exited fallback for s: it
// has exited, or it is a background session whose process has ended —
// crashed or parked — so `claude attach` would show a stale view at best
// (operator decision 2026-12-10T08:34:53Z, "Follow spec: activate").
func gone(s state.Session) bool {
	return s.State == state.Exited || s.Kind == agent.Background && s.Ended != nil
}

// mostUrgent is the session a digest's click focuses (REQ-PO-8): of the
// sessions the digest holds (all of them when the daemon's record is not
// readable), blocked, oldest block first, then error, then done; never a
// headless one.
func mostUrgent(ss []state.Session, held map[string]bool) *state.Session {
	holds := slices.ContainsFunc(ss, func(s state.Session) bool { return held[s.Key] })
	var best *state.Session
	rank := map[state.Name]int{state.Blocked: 1, state.Error: 2, state.Done: 3}
	since := func(s *state.Session) time.Time {
		if s.Block != nil {
			return s.Block.Since
		}
		return s.Since
	}
	for i := range ss {
		s := &ss[i]
		if rank[s.State] == 0 || s.Kind == agent.Headless || holds && !held[s.Key] {
			continue
		}
		if best == nil || rank[s.State] < rank[best.State] || rank[s.State] == rank[best.State] && since(s).Before(since(best)) {
			best = s
		}
	}
	return best
}

// targetOf is a session's focus target.
func targetOf(s state.Session) *focus.Target {
	t := &focus.Target{Label: sessionLabel(s), Kind: s.Kind, PID: s.PID, Agent: s.Agent, ConfigDir: s.ConfigDir,
		SessionID: s.SessionID, Job: s.Job, Cwd: s.Cwd}
	if s.Start != nil {
		t.Start = *s.Start
	}
	if s.Terminal != nil {
		t.Env, t.TTY = s.Terminal.Env, s.Terminal.TTY
	}
	return t
}

// focuser is the focus adapters this process may run, and whether there
// are any: only osGlobals sets the macOS programs, so no test drives a real
// terminal.
func (g *globals) focuser(cfg config.Config, ss []state.Session) (*focus.Focuser, bool) {
	f := &focus.Focuser{AttachTerminal: cfg.Focus.AttachTerminal, Now: g.clock}
	for _, s := range ss {
		if s.State != state.Exited {
			f.Hosts = append(f.Hosts, *targetOf(s))
		}
	}
	if g.goos == "linux" && g.linux != nil {
		f.Linux, f.Tools = true, g.linux.apps.Tools()
		f.OSA = osa.Runner{Timeout: cfg.Focus.AppleScriptTimeout} // its Limit bounds each CLI
		return f, true
	}
	if g.mac == nil || g.goos != "darwin" {
		return f, false
	}
	m := g.mac
	f.OSA = osa.Runner{Path: m.osascript, Timeout: cfg.Focus.AppleScriptTimeout}
	f.Open, f.IT2, f.Installed, f.Tools = m.open, m.apps.IT2(), m.apps.Installed, m.apps.Tools()
	f.Procs = func() ([]focus.Proc, error) { return focus.PS(m.ps, focusPSTimeout) }
	opts := append([]claudecode.Option{claudecode.WithHome(g.home), claudecode.WithEnv(g.env)}, m.agentOpts...)
	agents := newAgents(opts...)
	f.Attach = func(t focus.Target) ([]string, error) {
		a, ok := agents.Lookup(t.Agent)
		if !ok {
			return nil, fmt.Errorf("no agent %q in this build", t.Agent)
		}
		return a.AttachCommand(agent.SessionRef{ConfigDir: t.ConfigDir, PID: t.PID, Start: t.Start,
			SessionID: t.SessionID, Job: t.Job})
	}
	return f, true
}

func bannerOf(s *state.Session) string {
	if s == nil {
		return ""
	}
	return s.Banner
}

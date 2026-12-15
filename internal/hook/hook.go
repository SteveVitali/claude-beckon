// Package hook is the hook hot path (spec §4.2): read one hook payload, enrich
// it with process and terminal identity, spool it, and return within the
// deadline whatever happens. It prints nothing, never touches /dev/tty and
// never waits on the daemon (REQ-A-2, REQ-A-23, REQ-CL-2).
package hook

import (
	"errors"
	"io"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// Deadline is when the hook abandons its work (REQ-A-23: at most 50 ms). It
// leaves 10 ms of the budget for process exit, so the whole in-process run
// ends inside 50 ms (ADR-005).
const Deadline = 40 * time.Millisecond

// MaxPayload is how much of stdin the hook reads (REQ-CL-2).
const MaxPayload = 4 << 20

// TerminalEnv is the allowlist of terminal environment keys the hook records
// (REQ-CL-3). No other environment variable is ever written (REQ-AR-4).
var TerminalEnv = []string{
	"TERM_PROGRAM", "TERM_PROGRAM_VERSION", "ITERM_SESSION_ID", "TERM_SESSION_ID",
	"TMUX", "TMUX_PANE", "WEZTERM_PANE", "KITTY_WINDOW_ID", "KITTY_LISTEN_ON", "ZED_TERM",
	"__CFBundleIdentifier",
}

// Input is everything one hook run reads, injected so tests never touch the
// developer's real environment, processes or state dir.
type Input struct {
	Stdin   io.Reader
	Env     paths.Env
	Home    string
	Agent   agent.HookCapturer
	AgentID string
	// PID is the hook's own process (it names the spool file); PPID its
	// parent, the agent unless the agent says otherwise.
	PID, PPID int

	Now      func() time.Time
	Getwd    func() (string, error)
	Lookup   func(pid int) (proc.Info, error)
	Ancestry func(pid int) []proc.Info
	Write    func(dir string, r *spool.Record, pid int) (string, error)
	// After, when set, runs once the record is spooled at path: degraded
	// mode's check (REQ-AR-10). It must not wait on anything.
	After func(path string, r *spool.Record)
}

// Run spools one event and returns when that is done or deadline has passed,
// whichever is first. It never panics. Work still running at the deadline is
// abandoned: the process exits under it, and a half-written temp file is
// never renamed into place (spool.SweepTemps removes it later). The channel
// returned closes when the work ends, abandoned or not: a test waits on it
// before removing the directories the work writes into.
func Run(in Input, deadline time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = recover() }()
		if r := Capture(in); r != nil {
			path, err := in.Write(spool.Dir(paths.StateDir(in.Env, in.Home)), r, in.PID)
			if err == nil && in.After != nil {
				in.After(path, r)
			}
		}
	}()
	t := time.NewTimer(deadline)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
	}
	return done
}

// Capture builds the spool record for one invocation (REQ-CL-3). A payload
// that is not JSON still yields a record, without a payload, so the daemon
// learns that the hook fired and for which process. A run the adapter refuses
// as another agent's yields none (REQ-AG-6).
func Capture(in Input) *spool.Record {
	raw, _ := io.ReadAll(io.LimitReader(in.Stdin, MaxPayload))
	c, err := in.Agent.CaptureHook(raw, in.Env)
	if errors.Is(err, agent.ErrForeign) {
		return nil
	}
	r := &spool.Record{V: spool.Version, TS: in.Now().UTC(), Agent: in.AgentID, Payload: c.Payload}
	if err != nil {
		r.Error = err.Error()
	}
	e := &r.Enrich
	e.PID, e.PIDFrom = c.PID, "env"
	if e.PID <= 0 {
		e.PID, e.PIDFrom = in.PPID, "ppid"
		if n, ok := in.Agent.(agent.ProcessNamer); ok {
			if pid := named(in, n.ProcessName()); pid > 0 {
				e.PID, e.PIDFrom = pid, "ancestor"
			}
		}
	}
	e.ConfigDir, e.Profile, e.Background = c.ConfigDir, c.Profile, c.Background
	if len(c.Markers) > 0 {
		e.Markers = c.Markers
	}
	e.Cwd, _ = in.Getwd()
	p, perr := in.Lookup(e.PID)
	if perr == nil {
		start := p.Start.UTC()
		e.Start = &start
	}
	// A background session has no terminal of its own: what it inherited
	// from the shell that started it is stale, so none of it is kept (REQ-D-8).
	if c.Background {
		return r
	}
	e.Terminal = terminalEnv(in.Env)
	if perr == nil {
		e.TTY = p.TTY
	}
	for _, a := range in.Ancestry(e.PID) {
		e.Ancestry = append(e.Ancestry, spool.Proc{PID: a.PID, Name: a.Name})
	}
	return r
}

// named is the nearest of the hook's parent and its ancestors whose process
// name is name; 0 for none.
func named(in Input, name string) int {
	if p, err := in.Lookup(in.PPID); err == nil && p.Name == name {
		return p.PID
	}
	for _, a := range in.Ancestry(in.PPID) {
		if a.Name == name {
			return a.PID
		}
	}
	return 0
}

func terminalEnv(env paths.Env) map[string]string {
	var m map[string]string
	for _, k := range TerminalEnv {
		if v, ok := paths.Lookup(env, k); ok {
			if m == nil {
				m = map[string]string{}
			}
			m[k] = v
		}
	}
	return m
}

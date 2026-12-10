package presence

import (
	"errors"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// term is a fake terminal adapter counting its reads.
type term struct {
	p     Pane
	err   error
	reads int
}

func (t *term) Current() (Pane, error) { t.reads++; return t.p, t.err }

type inputs struct {
	idle      time.Duration
	idleErr   error
	locked    bool
	lockErr   error
	idleReads int
	lockReads int
}

func checker(in *inputs, terms map[string]*term) *Checker {
	return &Checker{
		Locate: func(env map[string]string, _ string) (string, Terminal, string, bool) {
			t, ok := terms[env["T"]]
			return env["T"], t, env["ID"], ok
		},
		Idle:   func() (time.Duration, error) { in.idleReads++; return in.idle, in.idleErr },
		Locked: func() (bool, error) { in.lockReads++; return in.locked, in.lockErr },
	}
}

func sess(key, t, id, tty string) state.Session {
	return state.Session{Key: key, Kind: agent.Interactive,
		Terminal: &state.Terminal{TTY: tty, Env: map[string]string{"T": t, "ID": id}}}
}

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

// REQ-D-6: suppression needs all four: frontmost, current pane, active,
// unlocked. REQ-D-20: an input that cannot be read counts against it.
func TestSuppressNeedsAllFour(t *testing.T) {
	s := sess("a", "it", "U1", "/dev/ttys001")
	front := Pane{Front: true, ID: "U1", TTY: "/dev/ttys009"}
	for name, c := range map[string]struct {
		in   inputs
		p    Pane
		perr error
		want bool
	}{
		"looking":             {p: front, want: true},
		"by tty":              {p: Pane{Front: true, ID: "U2", TTY: "/dev/ttys001"}, want: true},
		"other pane":          {p: Pane{Front: true, ID: "U2", TTY: "/dev/ttys002"}},
		"not frontmost":       {p: Pane{}},
		"idle a minute":       {in: inputs{idle: ActiveWithin}, p: front},
		"locked":              {in: inputs{locked: true}, p: front},
		"idle unreadable":     {in: inputs{idleErr: errors.New("x")}, p: front},
		"lock unreadable":     {in: inputs{lockErr: errors.New("x")}, p: front},
		"terminal unreadable": {p: front, perr: errors.New("-1743")},
	} {
		in := c.in
		c := checker(&in, map[string]*term{"it": {p: c.p, err: c.perr}})
		if got := c.Suppress(s, t0); got != map[string]bool{"looking": true, "by tty": true}[name] {
			t.Errorf("%s: suppress %v", name, got)
		}
	}
	// No terminal identity, no adapter, or not interactive: never present.
	c := checker(&inputs{}, map[string]*term{"it": {p: front}})
	bg := s
	bg.Kind = agent.Background
	noTerm := s
	noTerm.Terminal = nil
	for _, s := range []state.Session{bg, noTerm, sess("b", "ghostty", "U1", "")} {
		if c.Suppress(s, t0) {
			t.Errorf("%+v present", s)
		}
	}
}

// REQ-D-7/D-19: the seen poll answers for many sessions with one read per
// input; an away operator costs no terminal query, and the lock is read only
// for a pane the operator is at (REQ-PR-6: each read is a process); readings
// refresh after a second.
func TestLookingReadsOncePerPoll(t *testing.T) {
	in := &inputs{}
	it := &term{p: Pane{Front: true, ID: "U1"}}
	tm := &term{p: Pane{}}
	c := checker(in, map[string]*term{"it": it, "tm": tm})
	ss := []state.Session{sess("a", "it", "U1", ""), sess("b", "it", "U2", ""), sess("c", "tm", "", "/dev/ttys5")}
	if got := c.Looking(ss, t0); len(got) != 1 || got[0] != "a" {
		t.Errorf("looking %v", got)
	}
	if it.reads != 1 || tm.reads != 1 || in.idleReads != 1 || in.lockReads != 1 {
		t.Errorf("reads it %d tm %d idle %d lock %d", it.reads, tm.reads, in.idleReads, in.lockReads)
	}
	c.Suppress(ss[0], t0.Add(500*time.Millisecond))
	if it.reads != 1 {
		t.Error("a reading inside a second was not reused")
	}
	if c.Looking(ss[1:], t0.Add(1500*time.Millisecond)); in.lockReads != 1 {
		t.Error("the lock was read with no pane the operator is at")
	}
	in.idle = time.Hour
	if got := c.Looking(ss, t0.Add(3*time.Second)); len(got) != 0 || it.reads != 2 {
		t.Errorf("away: looking %v, %d terminal reads", got, it.reads)
	}
}

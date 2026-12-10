// Package presence reports whether the operator is looking at a session
// (spec §5.2 and §7, REQ-D-6, REQ-D-7, REQ-D-18…REQ-D-20): the session's
// terminal is the frontmost application, its current pane is the session's,
// the operator is active (HID idle under a minute) and the screen is
// unlocked. T9 owns the inputs' interface (ADR-021) and implements the
// machine inputs here and the iTerm2 and Terminal.app inputs in
// internal/focus, where T10 added the other terminals' Terminal implementations.
//
// Every input that cannot be read counts against presence (REQ-D-20): the
// banner posts, and the session is not marked seen.
package presence

import (
	"sync"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

const (
	// ActiveWithin: the operator is active while HID idle is under this (REQ-D-6).
	ActiveWithin = 60 * time.Second
	// SeenEvery is the seen poll's interval (REQ-D-7: at least 5 s). Ten,
	// not five: a poll while the operator is at the machine costs ~46 ms of
	// CPU in ioreg and osascript (measured 2026-12-10), ~0.9 % of a core at
	// 5 s against REQ-PR-6's 1 % for the whole daemon (ADR-021).
	SeenEvery = 10 * time.Second
	// fresh is how long one reading answers for: the post-time checks of
	// one daemon step, and the seen poll, share it (each input costs up to
	// ~0.7 s, note 11).
	fresh = time.Second
)

// Pane is what a terminal says about itself: whether it is the frontmost
// application and, when it is, its current pane.
type Pane struct {
	Front bool
	// ID is the adapter's pane id (iTerm2's session unique id); TTY the
	// pane's terminal device.
	ID, TTY string
}

// Terminal is one terminal adapter's presence input (REQ-D-18).
type Terminal interface {
	// Current reads whether the terminal is frontmost and, if so, its
	// current pane. It never starts the application.
	Current() (Pane, error)
}

// Locate finds the adapter for a session's terminal identity: its name (the
// cache key), the Terminal, and the pane id the adapter reports for the
// session ("" matches by tty alone). ok is false for a terminal with no
// presence adapter: such a session is never present.
type Locate func(env map[string]string, tty string) (name string, t Terminal, paneID string, ok bool)

// Checker answers the presence questions. It implements policy.Suppressor.
// Safe for concurrent use: the daemon's seen poll runs off its loop.
type Checker struct {
	Locate Locate
	// Idle is the HID idle time; Locked whether the screen is locked.
	Idle   func() (time.Duration, error)
	Locked func() (bool, error)

	mu       sync.Mutex
	at       time.Time
	active   *bool
	unlocked *bool
	panes    map[string]paneRead
}

type paneRead struct {
	p   Pane
	err error
}

// Suppress is REQ-D-6, evaluated once at post time.
func (c *Checker) Suppress(s state.Session, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.looking(s, now)
}

// Looking returns the keys of the sessions in ss the operator is looking at
// now: the seen poll (REQ-D-7, REQ-D-19).
func (c *Checker) Looking(ss []state.Session, now time.Time) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, s := range ss {
		if c.looking(s, now) {
			out = append(out, s.Key)
		}
	}
	return out
}

func (c *Checker) looking(s state.Session, now time.Time) bool {
	if s.Kind != agent.Interactive || s.Terminal == nil || c.Locate == nil {
		return false
	}
	name, t, id, ok := c.Locate(s.Terminal.Env, s.Terminal.TTY)
	if !ok {
		return false
	}
	if now.Sub(c.at) >= fresh || c.at.Sub(now) >= fresh {
		c.at, c.active, c.unlocked, c.panes = now, nil, nil, map[string]paneRead{}
	}
	if !c.isActive() {
		return false
	}
	r, ok := c.panes[name]
	if !ok {
		r.p, r.err = t.Current()
		c.panes[name] = r
	}
	if r.err != nil || !r.p.Front {
		return false
	}
	at := id != "" && r.p.ID == id || s.Terminal.TTY != "" && r.p.TTY == s.Terminal.TTY
	return at && c.isUnlocked()
}

// isActive: HID idle under ActiveWithin. Read first, so an away operator
// costs no terminal query.
func (c *Checker) isActive() bool {
	if c.active == nil {
		active := false
		if c.Idle != nil {
			idle, err := c.Idle()
			active = err == nil && idle < ActiveWithin
		}
		c.active = &active
	}
	return *c.active
}

// isUnlocked: the screen known to be unlocked. Read last, only for a pane
// the operator would otherwise be at.
func (c *Checker) isUnlocked() bool {
	if c.unlocked == nil {
		unlocked := false
		if c.Locked != nil {
			locked, err := c.Locked()
			unlocked = err == nil && !locked
		}
		c.unlocked = &unlocked
	}
	return *c.unlocked
}

package notify

import (
	"errors"
	"sync"
	"time"
)

// Checker is an adapter that can tell whether its banners reach the screen
// with their click action. The daemon asks at start and with every health
// check, and posts the answer as a health banner once a day (REQ-PO-6).
type Checker interface {
	// Check returns the problem, or "" when banners post as they should.
	Check() string
}

// Mac is macOS delivery (REQ-C-1, REQ-C-12): terminal-notifier while it is
// installed and allowed to post, else the osascript fallback, which has no
// click action. A post terminal-notifier refuses for want of permission goes
// through osascript, and so does every post after it until Check finds
// terminal-notifier authorised again. Safe for concurrent use.
type Mac struct {
	// TN is terminal-notifier; nil when it is not installed.
	TN  *TerminalNotifier
	Osa Osascript

	mu sync.Mutex
	// fallback is why osascript posts instead of terminal-notifier; "" while
	// terminal-notifier does. missing is the problem while TN is nil.
	fallback, missing string
}

// Problem texts, shown in health banners, notify --test and doctor.
const (
	ProblemMissing = "terminal-notifier is not installed, so banners come from osascript and clicking " +
		"one cannot bring you to its session. Install it: brew install terminal-notifier"
	ProblemDenied = "terminal-notifier may not post notifications, so banners come from osascript and " +
		"clicking one cannot bring you to its session. Allow it in System Settings > Notifications > " +
		"terminal-notifier"
	ProblemUnasked = "terminal-notifier has not been allowed to post notifications yet. " +
		"Run `claude-beckon notify --test` and allow it when macOS asks"
)

// ProblemOld is the problem with a terminal-notifier older than 3.0, whose
// click actions do not run on current macOS (REQ-C-6).
func ProblemOld(version string) string {
	return "terminal-notifier " + version + " is older than 3.0, so clicking a banner cannot bring you to " +
		"its session. Upgrade it: brew upgrade terminal-notifier"
}

// MissingProblem is the problem when no terminal-notifier was found: not
// installed, or the configured path (notifier.terminal_notifier_path) is not
// an executable file.
func MissingProblem(configured string) string {
	if configured == "" {
		return ProblemMissing
	}
	return "notifier.terminal_notifier_path (" + configured + ") is not an executable file, so banners come " +
		"from osascript and clicking one cannot bring you to its session. Fix the path, or remove it to use " +
		"the installed terminal-notifier"
}

// NewMac is delivery through tn with osa as fallback; tn is nil when none was
// found, configured naming the path that was asked for ("" for discovery).
func NewMac(tn *TerminalNotifier, osa Osascript, configured string) *Mac {
	m := &Mac{TN: tn, Osa: osa}
	if tn == nil {
		m.missing = MissingProblem(configured)
		m.fallback = m.missing
	}
	return m
}

// Fallback is why osascript posts instead of terminal-notifier, "" when it
// does not.
func (m *Mac) Fallback() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fallback
}

func (m *Mac) setFallback(why string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.TN != nil {
		m.fallback = why
	}
}

// Post shows b through terminal-notifier, or osascript (see Mac).
func (m *Mac) Post(b Banner) error {
	_, _, err := m.PostWaiting(b, PostWait)
	return err
}

// PostWaiting is Post with a wait of its own (notify --test waits for the
// operator to answer the permission prompt). via names the adapter that
// posted; finished is false when terminal-notifier was still running at the
// wait's end.
func (m *Mac) PostWaiting(b Banner, wait time.Duration) (via string, finished bool, err error) {
	if m.Fallback() == "" {
		finished, err = m.TN.PostWaiting(b, wait)
		if !errors.Is(err, ErrNotAuthorized) {
			return "terminal-notifier", finished, err
		}
		m.setFallback(ProblemDenied)
	}
	return "osascript", true, m.Osa.Post(b)
}

// Remove takes the banner away; osascript's cannot be.
func (m *Mac) Remove(key string) error {
	if m.TN == nil {
		return nil
	}
	return m.TN.Remove(key)
}

// List reports terminal-notifier's banners of beckon's.
func (m *Mac) List() ([]Listed, error) {
	if m.TN == nil {
		return nil, nil
	}
	return m.TN.List()
}

// Check reads terminal-notifier's authorisation (-diagnose): denied switches
// posting to osascript, authorised back to terminal-notifier. A report it
// cannot read changes nothing and is the problem.
func (m *Mac) Check() string {
	if m.TN == nil {
		return m.missing
	}
	d, err := m.TN.Diagnose()
	switch {
	case err != nil:
		if v, verr := m.TN.Version(); verr == nil && !AtLeast(v, MinTerminalNotifier) {
			return ProblemOld(v)
		}
		return err.Error()
	case d.Authorized():
		m.setFallback("")
		return ""
	case d.Authorization() == "not requested yet":
		// Posting through terminal-notifier is what asks for permission.
		m.setFallback("")
		return ProblemUnasked
	}
	m.setFallback(ProblemDenied)
	return ProblemDenied
}

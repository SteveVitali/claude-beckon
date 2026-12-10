// Package notify is the delivery-adapter layer: terminal-notifier and
// osascript on macOS, D-Bus and notify-send on Linux (spec §6). T6 owns the
// Notifier interface, the Banner and the banner key + click-command schema
// (ADR-014) and ships the in-memory Fake and the None adapter; T7 adds
// terminal-notifier and osascript, T12 the Linux adapters.
package notify

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// Notifier is one delivery adapter (REQ-C-1). Every banner is replaceable by
// key: posting a key that is showing replaces it (REQ-C-2). Nothing in the
// interface assumes a GUI notification centre, so an adapter that writes a
// terminal escape sequence (terminal-osc, S-11) fits it too.
type Notifier interface {
	// Post shows b, replacing the banner with b.Key if one is showing.
	Post(b Banner) error
	// Remove takes the banner with this key away; a key not showing is not
	// an error.
	Remove(key string) error
	// List reports the banners the adapter is showing, for the daemon's
	// reconciliation at start (REQ-AR-7, REQ-C-8). An adapter that cannot
	// list returns nil, nil.
	List() ([]Listed, error)
}

// Kind is what a banner is about; adapters pick a sound and policy rules key
// on it.
type Kind string

const (
	KindBlocked Kind = "blocked"
	KindDone    Kind = "done"
	KindError   Kind = "error"
	KindHealth  Kind = "health"
)

// Banner is one notification (REQ-PO-13). Title, Subtitle and Body are local,
// session-derived text: adapters pass them as data, never as program source
// (REQ-AR-12).
type Banner struct {
	// Key is the banner key: the group a replacement targets and the only
	// thing the click command carries.
	Key      string `json:"key"`
	Kind     Kind   `json:"kind"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Body     string `json:"body,omitempty"`
	// Sound is the sound name; empty is silent.
	Sound string `json:"sound,omitempty"`
}

// Listed is one banner an adapter reports showing.
type Listed struct {
	Key      string    `json:"key"`
	Subtitle string    `json:"subtitle"`
	At       time.Time `json:"at"`
	// Precision is how coarse At is: the banner was delivered in
	// [At, At+Precision). terminal-notifier lists times to the second.
	Precision time.Duration `json:"precision,omitempty"`
}

// Reserved banner groups (Appendix D) beside the per-session keys.
const (
	DigestKey = "beckon.digest"
	HealthKey = "beckon.health"
)

// ValidKey reports whether key is a banner key a click command may carry: a
// session's beckon.<12 hex>, or a reserved group (REQ-AR-12).
func ValidKey(key string) bool {
	return spool.ValidBanner(key) || key == DigestKey || key == HealthKey
}

// ClickCommand is the stored click action (REQ-C-3, REQ-C-11, REQ-AR-12): the
// POSIX-quoted absolute path of claude-beckon and `focus --banner <key>`,
// nothing else. ok is false for a relative exe or an invalid key, which no
// adapter may then post a click for.
func ClickCommand(exe, key string) (cmd string, ok bool) {
	if !strings.HasPrefix(exe, "/") || !ValidKey(key) {
		return "", false
	}
	return "'" + strings.ReplaceAll(exe, "'", `'\''`) + "' focus --banner " + key, true
}

// Fake is an in-memory adapter for tests: it records every call and shows
// what a notification centre would. Safe for concurrent use.
type Fake struct {
	// Now stamps posts; nil is time.Now.
	Now func() time.Time

	mu      sync.Mutex
	calls   []Call
	showing map[string]Listed
}

// Call is one recorded Post or Remove.
type Call struct {
	Op     string // "post" or "remove"
	Banner Banner // the banner posted; for a remove only its Key
	At     time.Time
}

func (f *Fake) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

func (f *Fake) Post(b Banner) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	at := f.now()
	f.calls = append(f.calls, Call{"post", b, at})
	if f.showing == nil {
		f.showing = map[string]Listed{}
	}
	f.showing[b.Key] = Listed{Key: b.Key, Subtitle: b.Subtitle, At: at}
	return nil
}

func (f *Fake) Remove(key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, Call{"remove", Banner{Key: key}, f.now()})
	delete(f.showing, key)
	return nil
}

func (f *Fake) List() ([]Listed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Listed, 0, len(f.showing))
	for _, l := range f.showing {
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b Listed) int { return strings.Compare(a.Key, b.Key) })
	return out, nil
}

// Calls returns every recorded call, oldest first.
func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Posts returns the posted banners, oldest first.
func (f *Fake) Posts() []Banner {
	var out []Banner
	for _, c := range f.Calls() {
		if c.Op == "post" {
			out = append(out, c.Banner)
		}
	}
	return out
}

// None posts nothing: CLAUDE_BECKON_NO_NOTIFY, and the daemon's adapter until
// a delivery adapter is configured. The daemon still logs every decision.
type None struct{}

func (None) Post(Banner) error       { return nil }
func (None) Remove(string) error     { return nil }
func (None) List() ([]Listed, error) { return nil, nil }

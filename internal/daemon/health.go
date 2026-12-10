package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/fileedit"
	"github.com/SteveVitali/claude-beckon/internal/notify"
)

// checkHooks is the hook-health check (REQ-AR-9): every resolved settings
// file of every existing config dir must still hold beckon's handlers. A file
// that lost them gets one health banner a day (REQ-PO-6), in group
// beckon.health.
//
// The same pass asks the notifier whether its banners reach the screen with
// their click action (notify.Checker), off the loop; notifierHealth applies
// the answer on a later step.
func (d *Daemon) checkHooks(now time.Time) {
	d.lastHealth = now
	d.checkNotifier()
	if d.opt.Exe == "" {
		return
	}
	for _, f := range MissingHooks(d.opt.Agents, d.opt.Exe) {
		b := notify.Banner{Title: "claude-beckon", Subtitle: "Hooks missing",
			Body: "beckon's hooks are gone from " + f + "; run `claude-beckon init`"}
		d.pol.Health("hooks "+f, b, now)
	}
}

// checkNotifier starts a notifier check off the loop unless one runs.
func (d *Daemon) checkNotifier() {
	if c, ok := d.opt.Notifier.(notify.Checker); ok && !d.checking {
		if d.notifierCheck == nil {
			d.notifierCheck = make(chan string, 1)
		}
		d.checking = true
		go func(ch chan<- string) { ch <- c.Check() }(d.notifierCheck)
	}
}

// notifierHealth applies a finished notifier check: terminal-notifier
// missing, or not allowed to post, is one health banner a day (REQ-PO-6),
// which the osascript fallback carries when terminal-notifier cannot
// (REQ-C-12).
func (d *Daemon) notifierHealth(now time.Time) {
	select {
	case p := <-d.notifierCheck:
		d.checking = false
		d.closeRetired()
		if d.checkStale {
			// the check was of an adapter a reload replaced: its answer is
			// not about the current one, which is checked now instead
			d.checkStale = false
			d.checkNotifier()
			return
		}
		if p != "" {
			d.pol.Health("notifier", notify.Banner{Title: "claude-beckon", Subtitle: "Notifications need you", Body: p}, now)
		}
	default:
	}
}

// MissingHooks lists the real settings files, of config dirs that exist,
// that do not hold beckon's handlers for exe (or for another path to the same
// binary, such as Homebrew's opt link). A file whose hooks are switched off
// still holds them: doctor reports that, not a health banner.
func MissingHooks(agents *agent.Registry, exe string) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range agents.All() {
		h, ok := a.(agent.HookInstaller)
		if !ok {
			continue
		}
		dirs, err := h.ConfigDirs()
		if err != nil {
			continue
		}
		for _, dir := range dirs {
			if !dir.Exists {
				continue
			}
			f, err := fileedit.Resolve(h.HookFile(dir.Path))
			if err != nil || seen[f.Real] {
				continue
			}
			seen[f.Real] = true
			if !hooksPresent(h, f.Real, exe) {
				out = append(out, f.Real)
			}
		}
	}
	return out
}

func hooksPresent(h agent.HookInstaller, file, exe string) bool {
	src, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	st, err := h.InspectHooks(src, exe)
	if err != nil {
		return false
	}
	if !st.Empty() && st.Complete() {
		return true
	}
	for _, other := range st.Others {
		if sameFile(other, exe) {
			if o, err := h.InspectHooks(src, other); err == nil && !o.Empty() && o.Complete() {
				return true
			}
		}
	}
	return false
}

func sameFile(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

// EventsLogName is the daemon's ring of folded events and decisions (§3.2).
const EventsLogName = "events.log"

// eventsLogMax bounds events.log and its one rotated predecessor together
// (≤ 5 MB, §3.2).
const eventsLogMax = 5 << 20

// AppendEvent adds one line to the state dir's events.log, for a process
// that posts while the daemon is down (degraded mode, REQ-AR-10).
func AppendEvent(stateDir string, now time.Time, kind string, v any) {
	(&eventsLog{path: filepath.Join(stateDir, EventsLogName)}).write(now, kind, v)
}

// eventsLog is events.log: one JSON line per change, decision, command or
// spool disposition, for doctor and bug reports. A full file rotates to
// events.log.1.
type eventsLog struct {
	path string
	mu   sync.Mutex
}

func (l *eventsLog) write(now time.Time, kind string, v any) {
	if l == nil {
		return
	}
	b, err := json.Marshal(map[string]any{"t": now.UTC(), "kind": kind, kind: v})
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if fi, err := os.Stat(l.path); err == nil && fi.Size()+int64(len(b)) > eventsLogMax/2 {
		_ = os.Rename(l.path, l.path+".1")
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// syncBuffer is the screen watch draws on, read while it draws.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// watchRig runs `watch` on a pipe (the keys) and a buffer (the screen), at
// 100×30, with no focus adapters and no notifier (g.mac is nil): as over
// SSH.
type watchRig struct {
	*macRig
	keys   *io.PipeWriter
	screen *syncBuffer
	done   chan result
	width  atomic.Int64
}

func startWatch(t *testing.T, r *macRig) *watchRig {
	t.Helper()
	r.g.mac, r.g.now = nil, nil
	w := &watchRig{macRig: r, screen: &syncBuffer{}, done: make(chan result, 1)}
	w.width.Store(100)
	r.g.watchSize = func() (int, int) { return int(w.width.Load()), 30 }
	r.g.watchTick = 20 * time.Millisecond
	in, keys := io.Pipe()
	w.keys = keys
	go func() {
		var errOut bytes.Buffer
		code := runWith(r.g, []string{"watch"}, in, w.screen, &errOut)
		w.done <- result{code: code, stderr: errOut.String()}
	}()
	t.Cleanup(func() { keys.Close() })
	w.waitFor(t, "drive build", time.Second)
	return w
}

// waitFor waits until the screen has shown text, and says how long it took.
func (w *watchRig) waitFor(t *testing.T, text string, within time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	for !strings.Contains(w.screen.String(), text) {
		if time.Since(start) > within {
			t.Fatalf("%q not on the screen after %s; screen:\n%s", text, within, w.screen.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	return time.Since(start)
}

func (w *watchRig) press(t *testing.T, keys string) {
	t.Helper()
	if _, err := w.keys.Write([]byte(keys)); err != nil {
		t.Fatal(err)
	}
}

func (w *watchRig) quit(t *testing.T, key string) {
	t.Helper()
	w.press(t, key)
	select {
	case res := <-w.done:
		if res.code != 0 {
			t.Errorf("watch exit %d: %s", res.code, res.stderr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not quit")
	}
}

// REQ-UI-4: watch shows status's rows and redraws within a second of a
// state.json change, and at once on a resize; it names commands waiting for
// the daemon; with the daemon down it computes the state itself and says
// so, needing no notifier (it works over SSH); q quits.
func TestWatchRefreshesOnStateChange(t *testing.T) {
	r := newMacRig(t)
	w := startWatch(t, r)
	second := state.Session{Key: "/c:77:1", Banner: state.BannerKey("/c:77:1"), PID: 77, Name: "second job",
		State: state.Working, Since: time.Now()}
	r.writeState(time.Now(), r.session, second)
	if took := w.waitFor(t, "second job", 2*time.Second); took > time.Second {
		t.Errorf("redrawn %s after the change, want ≤ 1 s", took)
	}
	// A command the daemon has not applied yet is named under the rows.
	spool.WriteCommand(spool.Dir(r.stateDir), spool.Command{Cmd: spool.CmdSeen, Banner: second.Banner}, time.Now(), 1)
	w.waitFor(t, "(1 command waiting for the daemon)", 2*time.Second)
	// A resize redraws at once, not at the next once-a-second reload: wait
	// for a reload's frame, then narrow the screen.
	frames := func() int { return strings.Count(w.screen.String(), "\x1b[H") }
	for n := frames(); frames() == n; {
		time.Sleep(5 * time.Millisecond)
	}
	w.width.Store(41)
	w.waitFor(t, "up/down select - enter focus - a attach \x1b[K", 400*time.Millisecond) // no UTF-8 locale: ASCII
	w.width.Store(100)
	os.Remove(filepath.Join(r.stateDir, store.HeartbeatName))
	w.waitFor(t, "(daemon not running: computed from the spool and the session registry)", 2*time.Second)
	w.quit(t, "q")
}

// REQ-UI-4 / REQ-AR-11: m mutes the selected session for an hour and s
// snoozes it until its next change, enter focuses it (and asks for seen),
// each through the command channel only; a on an interactive session asks
// nothing; ctrl-C quits. watch never writes state.json or mutes.json.
func TestWatchKeysUseTheCommandChannel(t *testing.T) {
	r := newMacRig(t)
	r.session.State = state.Blocked
	bg := state.Session{Key: "/c:88:1", Banner: state.BannerKey("/c:88:1"), PID: 88, Name: "night job",
		Kind: agent.Background, Job: "5d705e9a", State: state.Background, Since: time.Now()}
	r.writeState(time.Now(), r.session, bg)
	before, _ := os.Stat(store.Path(r.stateDir))
	w := startWatch(t, r)
	dir := spool.Dir(r.stateDir)
	expect := func(n int, verb, banner string, until time.Duration) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		cs, _ := spool.ListCommands(dir)
		for len(cs) < n && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
			cs, _ = spool.ListCommands(dir)
		}
		if len(cs) != n {
			t.Fatalf("%d commands, want %d; screen:\n%s", len(cs), n, w.screen.String())
		}
		c, err := spool.ReadCommand(cs[n-1])
		if err != nil || c.Cmd != verb || c.Banner != banner || (until == 0) != (c.Until == nil) ||
			until > 0 && c.Until.Sub(time.Now()) > until || until > 0 && c.Until.Sub(time.Now()) < until-time.Minute {
			t.Errorf("command %d: %+v %v, want %s %s for %s", n, c, err, verb, banner, until)
		}
	}
	w.press(t, "m")
	expect(1, spool.CmdMute, r.session.Banner, time.Hour)
	w.waitFor(t, "muted drive build until ", time.Second)
	w.press(t, "s")
	expect(2, spool.CmdSnooze, r.session.Banner, 0)
	w.press(t, "a")
	w.waitFor(t, "a attaches to a background session", time.Second)
	w.press(t, "\r")
	expect(3, spool.CmdSeen, r.session.Banner, 0)
	w.waitFor(t, "session drive build: ", time.Second)
	w.press(t, "\x1b[B") // down to the background session
	w.press(t, "a")
	expect(4, spool.CmdSeen, bg.Banner, 0)
	w.quit(t, "\x03")
	after, _ := os.Stat(store.Path(r.stateDir))
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("watch wrote state.json")
	}
	if _, err := os.Stat(filepath.Join(r.stateDir, "mutes.json")); err == nil {
		t.Error("watch wrote mutes.json")
	}
}

// watch needs a terminal to draw on; given anything else it says to use
// status, and the end of its input ends it.
func TestWatchNeedsATerminal(t *testing.T) {
	res := cli(t, "watch")
	if res.code != 1 || !strings.Contains(res.stderr, "watch needs a terminal") {
		t.Errorf("watch on a pipe: %+v", res)
	}
	w := startWatch(t, newMacRig(t))
	w.keys.Close()
	select {
	case res := <-w.done:
		if res.code != 0 {
			t.Errorf("end of input: %+v", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watch outlived its input")
	}
}

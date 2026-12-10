package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

const tnBundle = "/opt/homebrew/Cellar/terminal-notifier/3.1.0/terminal-notifier.app"

const diagnoseOK = "terminal-notifier 3.1.0\n  bundle path         " + tnBundle + "\n\n" +
	"  authorization       authorized\n  alert style         banners\n  previews            when unlocked\n\nNo problems found.\n"

// macRig is a darwin globals whose terminal-notifier, osascript and
// lsregister are shims, with a live session in the state dir.
type macRig struct {
	g            *globals
	tn, osa, lsr *shim.Shim
	stateDir     string
	session      state.Session
}

func newMacRig(t *testing.T) *macRig {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	bin := filepath.Join(root, "bin")
	os.MkdirAll(bin, 0o755)
	r := &macRig{tn: shim.New(t, bin, "terminal-notifier"), osa: shim.New(t, bin, "osascript"),
		lsr: shim.New(t, bin, "lsregister")}
	r.tn.Answer("-version", "terminal-notifier 3.1.0.\n", 0)
	r.tn.Answer("-diagnose", diagnoseOK, 0)
	r.lsr.Answer("-dump", "path:                       "+tnBundle+" (0xc23c)\n", 0)
	home := filepath.Join(root, "Steve V's home")
	r.stateDir = filepath.Join(home, "state")
	env := map[string]string{paths.EnvStateDir: r.stateDir}
	now := time.Now()
	r.g = &globals{env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, home: home, goos: "darwin",
		exe: "/opt/beckon/bin/claude-beckon", now: func() time.Time { return now },
		mac:  &macTools{search: []string{filepath.Join(bin, "none"), r.tn.Path}, osascript: r.osa.Path, lsregister: r.lsr.Path},
		self: func() ([]int, string) { return []int{4242, 99}, "/dev/ttys009" }}
	r.session = state.Session{Key: "/c:99:1", Banner: state.BannerKey("/c:99:1"), PID: 99, Name: "drive build", State: state.Done,
		Terminal: &state.Terminal{TTY: "/dev/ttys003"}}
	r.writeState(now, r.session)
	return r
}

// writeState is a running daemon's state.json holding sessions.
func (r *macRig) writeState(now time.Time, ss ...state.Session) {
	os.MkdirAll(r.stateDir, 0o700)
	store.Write(store.Path(r.stateDir), &store.Snapshot{Written: now, Sessions: ss, Daemon: store.Daemon{PID: 1, Heartbeat: now}})
	os.WriteFile(filepath.Join(r.stateDir, store.HeartbeatName), nil, 0o600)
	os.Chtimes(filepath.Join(r.stateDir, store.HeartbeatName), now, now)
}

func (r *macRig) run(args ...string) result {
	var out, errOut bytes.Buffer
	code := runWith(r.g, args, strings.NewReader(""), &out, &errOut)
	return result{code, out.String(), errOut.String()}
}

// notify --test posts through terminal-notifier a banner whose click runs
// the real `focus --banner` command, keyed to the session this process runs
// under, without replacing that session's own banner (REQ-CL-5, ADR-017).
func TestNotifyTestPostsTheClickPath(t *testing.T) {
	r := newMacRig(t)
	res := r.run("notify", "--test", "--kind", "done")
	if res.code != 0 {
		t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	key := state.TestBannerKey(r.session.Key)
	posts := r.tn.CallsOf("-title")
	if len(posts) != 1 || key == r.session.Banner {
		t.Fatalf("posts %q", r.tn.Argvs())
	}
	p := posts[0]
	click := "'/opt/beckon/bin/claude-beckon' focus --banner " + key
	if p[slices.Index(p, "-group")+1] != key || p[slices.Index(p, "-execute")+1] != `\`+click ||
		p[slices.Index(p, "-subtitle")+1] != `\Finished · 1m 05s` || p[slices.Index(p, "-sound")+1] != `\default` {
		t.Errorf("argv %q", p)
	}
	if !strings.Contains(res.stdout, "posted a test banner through terminal-notifier") ||
		!strings.Contains(res.stdout, "clicking it runs: "+click) || !strings.Contains(res.stdout, "session drive build") {
		t.Errorf("stdout:\n%s", res.stdout)
	}
	// Not under a session: the one on this tty; else this terminal.
	r.g.self = func() ([]int, string) { return []int{4242}, "/dev/ttys003" }
	r.run("notify", "--test")
	if p := r.tn.CallsOf("-title")[1]; p[slices.Index(p, "-group")+1] != key || p[slices.Index(p, "-subtitle")+1] != `\Needs your permission · Bash` {
		t.Errorf("by tty %q", p)
	}
	r.g.self = func() ([]int, string) { return []int{4242}, "/dev/ttys777" }
	if res := r.run("notify", "--test", "--kind", "error"); !strings.Contains(res.stdout, "brings you to this terminal") {
		t.Errorf("no session:\n%s", res.stdout)
	}
	if p := r.tn.CallsOf("-title")[2]; p[slices.Index(p, "-group")+1] != state.TestBannerKey("tty:/dev/ttys777") {
		t.Errorf("no session %q", p)
	}
	for _, bad := range [][]string{{"notify"}, {"notify", "--test", "--kind", "loud"}} {
		if res := r.run(bad...); res.code != exitUsage {
			t.Errorf("%v: exit %d", bad, res.code)
		}
	}
}

// Not authorised: the banner goes through osascript, and notify --test says
// what to do and exits 1 (REQ-C-12, REQ-C-4).
func TestNotifyTestUnauthorised(t *testing.T) {
	r := newMacRig(t)
	r.tn.Answer("", "Notifications are turned off for this application.", 3)
	res := r.run("notify", "--test")
	if res.code != exitFailure || len(r.osa.Argvs()) != 1 || !strings.Contains(res.stdout, notify.ProblemDenied) {
		t.Errorf("exit %d, osascript %d\n%s%s", res.code, len(r.osa.Argvs()), res.stdout, res.stderr)
	}
	r.g.env = func(k string) (string, bool) {
		return map[string]string{paths.EnvStateDir: r.stateDir, "CLAUDE_BECKON_NO_NOTIFY": "1"}[k], k != "HOME"
	}
	if res := r.run("notify", "--test"); res.code != exitUsage || !strings.Contains(res.stderr, "switched off") {
		t.Errorf("NO_NOTIFY: exit %d %s", res.code, res.stderr)
	}
	r.g.mac = nil
	r.g.env = func(string) (string, bool) { return "", false }
	if res := r.run("notify", "--test"); res.code != exitUsage {
		t.Errorf("no notifier: exit %d", res.code)
	}
}

// `daemon run` delivers through the adapter delivery chooses: on macOS it
// lists terminal-notifier's banners at start (REQ-C-8) and checks its
// authorisation (REQ-PO-6).
func TestDaemonRunUsesTerminalNotifier(t *testing.T) {
	r := newMacRig(t)
	r.writeState(time.Now()) // no session: nothing to post
	os.Remove(filepath.Join(r.stateDir, store.HeartbeatName))
	r.g.now = nil
	ctx, cancel := context.WithCancel(context.Background())
	r.g.daemonCtx = ctx
	done := make(chan result)
	go func() { done <- r.run("daemon", "run") }()
	for deadline := time.Now().Add(10 * time.Second); len(r.tn.CallsOf("-list")) == 0 || len(r.tn.CallsOf("-diagnose")) == 0; {
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	res := <-done
	if l := r.tn.CallsOf("-list"); res.code != 0 || len(l) != 1 || !slices.Equal(l[0], []string{"-list", "ALL"}) ||
		len(r.tn.CallsOf("-diagnose")) != 1 || len(r.osa.Argvs()) != 0 {
		t.Errorf("exit %d %s: terminal-notifier %q, osascript %q", res.code, res.stderr, r.tn.Argvs(), r.osa.Argvs())
	}
}

// A post still waiting on macOS's permission prompt is not reported as
// posted: exit 1, and init records no change.
func TestNotifyTestNotConfirmed(t *testing.T) {
	r := newMacRig(t)
	defer func(w time.Duration) { testWait = w }(testWait)
	testWait = 100 * time.Millisecond
	r.tn.Sleep("-title", "1")
	res := r.run("notify", "--test")
	if res.code != exitFailure || !strings.Contains(res.stdout, "still waiting") || !strings.Contains(res.stderr, "not confirmed") {
		t.Errorf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	cfg, _ := r.g.loadConfig()
	if a := r.g.bootstrapStep(cfg, r.g.exe).Test(false); a.Outcome != doctor.Info {
		t.Errorf("init's test post: %+v", a)
	}
}

// The daemon's adapter: terminal-notifier with the osascript fallback, or
// osascript alone, or nothing without tools or with NO_NOTIFY (REQ-C-1).
func TestDelivery(t *testing.T) {
	r := newMacRig(t)
	cfg, _ := r.g.loadConfig()
	if m, ok := r.g.delivery(cfg, r.g.exe).(*notify.Mac); !ok || m.TN == nil || m.TN.Path != r.tn.Path || m.Osa.Path != r.osa.Path {
		t.Errorf("default %+v", r.g.delivery(cfg, r.g.exe))
	}
	cfg.Notifier.TerminalNotifierPath = filepath.Join(filepath.Dir(r.tn.Path), "missing")
	if m := r.g.delivery(cfg, r.g.exe).(*notify.Mac); m.TN != nil || m.Fallback() != notify.MissingProblem(cfg.Notifier.TerminalNotifierPath) ||
		!strings.Contains(m.Check(), cfg.Notifier.TerminalNotifierPath) {
		t.Errorf("configured path missing: %+v", m)
	}
	cfg.Notifier.MacOS = "osascript"
	if _, ok := r.g.delivery(cfg, r.g.exe).(notify.Osascript); !ok {
		t.Error("notifier.macos = osascript")
	}
	cfg.NoNotify = true
	if _, ok := r.g.delivery(cfg, r.g.exe).(notify.None); !ok {
		t.Error("NO_NOTIFY")
	}
	cfg.NoNotify = false
	r.g.goos = "linux" // a Linux build without the Linux tools (TestLinuxDelivery has them)
	if _, ok := r.g.delivery(cfg, r.g.exe).(notify.None); !ok {
		t.Error("linux without its tools")
	}
}

// init's notifier step registers an unregistered bundle and posts the test
// banner; --dry-run does neither; uninstall removes beckon's banners
// (REQ-CL-7 step 5, REQ-C-5, REQ-CL-9).
func TestInitBootstrapsTheNotifier(t *testing.T) {
	r := newMacRig(t)
	r.lsr.Answer("-dump", "path: /Applications/Other.app (0x2)\n", 0)
	res := r.run("init", "--dry-run")
	if !strings.Contains(res.stdout, "would register "+tnBundle) || !strings.Contains(res.stdout, "would post a test banner") ||
		len(r.lsr.CallsOf("-f")) != 0 || len(r.tn.CallsOf("-title")) != 0 {
		t.Errorf("dry run:\n%s", res.stdout)
	}
	res = r.run("init")
	if f := r.lsr.CallsOf("-f"); len(f) != 1 || f[0][1] != tnBundle || len(r.tn.CallsOf("-title")) != 1 ||
		!strings.Contains(res.stdout, "registered "+tnBundle+" with LaunchServices") {
		t.Errorf("init:\n%s\n%q", res.stdout, r.lsr.Argvs())
	}
	r.tn.Answer("-list", "GroupID\tTitle\tSubtitle\tMessage\tDelivered At\n"+r.session.Banner+"\tt\ts\tm\t2026-12-09 06:47:19 +0000\n", 0)
	res = r.run("uninstall")
	if rm := r.tn.CallsOf("-remove"); len(rm) != 1 || rm[0][1] != r.session.Banner || !strings.Contains(res.stdout, "removed banner "+r.session.Banner) {
		t.Errorf("uninstall:\n%s", res.stdout)
	}
}

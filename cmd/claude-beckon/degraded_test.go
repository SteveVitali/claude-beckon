package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// degradedRig is a state dir whose daemon is down (its heartbeat a minute
// old), a session's events spooled at chosen times, and a fake notifier.
type degradedRig struct {
	g        *globals
	stateDir string
	cfgDir   string
	start    time.Time
	now      time.Time
	fake     *notify.Fake
}

func newDegradedRig(t *testing.T) *degradedRig {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	r := &degradedRig{stateDir: filepath.Join(root, "state"), cfgDir: filepath.Join(root, ".claude-x"),
		now: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC), fake: &notify.Fake{}}
	r.start = r.now.Add(-time.Hour)
	env := map[string]string{paths.EnvStateDir: r.stateDir}
	r.g = &globals{env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, home: root, goos: "darwin",
		exe: "/opt/beckon/bin/claude-beckon", now: func() time.Time { return r.now }, notifier: r.fake}
	os.MkdirAll(spool.Dir(r.stateDir), 0o700)
	r.heartbeat(r.now.Add(-time.Minute))
	return r
}

func (r *degradedRig) heartbeat(at time.Time) {
	p := filepath.Join(r.stateDir, store.HeartbeatName)
	os.WriteFile(p, nil, 0o600)
	os.Chtimes(p, at, at)
}

// event spools one hook event of process 4242 at r.now + dt.
func (r *degradedRig) event(t *testing.T, dt time.Duration, payload string) string {
	t.Helper()
	p, err := claudecode.TrimPayload([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	rec := &spool.Record{V: spool.Version, TS: r.now.Add(dt), Agent: claudecode.ID, Payload: p, Enrich: spool.Enrich{
		PID: 4242, PIDFrom: "env", Start: &r.start, ConfigDir: r.cfgDir, Profile: "x", Cwd: "/private/tmp/proj",
		Markers:  map[string]string{"CLAUDE_CODE_ENTRYPOINT": "cli", "CLAUDE_CODE_SESSION_ATTENDED": "1"},
		Terminal: map[string]string{"TERM_PROGRAM": "iTerm.app"}, TTY: "/dev/ttys004"}}
	path, err := spool.Write(spool.Dir(r.stateDir), rec, 4242)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Base(path)
}

func (r *degradedRig) post(t *testing.T, name string) []string {
	t.Helper()
	before := len(r.fake.Posts())
	var out, errOut bytes.Buffer
	if code := runWith(r.g, []string{"hook-post", name}, strings.NewReader(""), &out, &errOut); code != 0 || out.Len()+errOut.Len() > 0 {
		t.Fatalf("hook-post: exit %d %q %q", code, out.String(), errOut.String())
	}
	var got []string
	for _, b := range r.fake.Posts()[before:] {
		got = append(got, string(b.Kind)+": "+b.Subtitle)
	}
	return got
}

// i1 is one of I1's payloads (the second turn): 3 the prompt, 5 the
// PermissionRequest for `touch perm-test.txt`, 7 its PostToolUse, 9 the Stop.
func i1(t *testing.T, n int) string {
	t.Helper()
	return string(readTraces(t)["I1-interactive"][n].Payload)
}

// REQ-AR-10: with the daemon down, hook-post posts the session's banner as
// the daemon would have it — needs input at once (no grace), finished for a
// Stop whose episode lasted min_turn — keyed to the session (per-session
// replace), honouring mute; nothing when the event no longer stands, the
// daemon is back, or CLAUDE_BECKON_NO_NOTIFY is set.
func TestHookPostDegraded(t *testing.T) {
	prompt, perm, answered, stop := i1(t, 3), i1(t, 5), i1(t, 7), i1(t, 9)
	r := newDegradedRig(t)
	r.event(t, 0, prompt)
	name := r.event(t, time.Second, perm)
	if got := r.post(t, name); strings.Join(got, "|") != "blocked: Needs your permission · Bash" {
		t.Fatalf("posts %q", got)
	}
	b := r.fake.Posts()[0]
	key := state.Key(r.cfgDir, 4242, r.start)
	if b.Key != state.BannerKey(key) || b.Body != "touch perm-test.txt" || b.Sound != "Glass" || b.Title != "[x] proj" {
		t.Errorf("banner %+v", b)
	}
	log, _ := os.ReadFile(filepath.Join(r.stateDir, "events.log"))
	if !bytes.Contains(log, []byte(`"reason":"degraded mode: the daemon is down"`)) {
		t.Errorf("events.log: %s", log)
	}
	// Answered before the child ran: the block no longer stands.
	r.event(t, 2*time.Second, answered)
	if got := r.post(t, name); len(got) != 0 {
		t.Errorf("answered block posted %q", got)
	}
	// A Stop qualifies once the episode lasted min_turn (30 s).
	early := r.event(t, 5*time.Second, stop)
	if got := r.post(t, early); len(got) != 0 {
		t.Errorf("a 5 s episode posted %q", got)
	}
	r2 := newDegradedRig(t)
	r2.event(t, 0, prompt)
	late := r2.event(t, 40*time.Second, stop)
	if got := r2.post(t, late); strings.Join(got, "|") != "done: Finished · 40s" {
		t.Errorf("40 s episode: %q", got)
	}
	// Muted: nothing. Snoozed: the Stop is the change that ends the snooze.
	for _, snooze := range []bool{false, true} {
		store.WriteMutes(store.MutesPath(r2.stateDir), store.Mutes{Mutes: map[string]store.Mute{
			state.BannerKey(state.Key(r2.cfgDir, 4242, r2.start)): {Snooze: snooze, Since: r2.now}}})
		if got := r2.post(t, late); len(got) != map[bool]int{false: 0, true: 1}[snooze] {
			t.Errorf("snooze=%v: %q", snooze, got)
		}
	}
	os.Remove(store.MutesPath(r2.stateDir))
	// The daemon is back, or posting is off: it posts nothing.
	r2.heartbeat(r2.now)
	if got := r2.post(t, late); len(got) != 0 {
		t.Errorf("daemon up: %q", got)
	}
	r2.heartbeat(r2.now.Add(-time.Minute))
	r2.g.env = func(k string) (string, bool) {
		return map[string]string{paths.EnvStateDir: r2.stateDir, "CLAUDE_BECKON_NO_NOTIFY": "1"}[k], k != "HOME"
	}
	if got := r2.post(t, late); len(got) != 0 {
		t.Errorf("NO_NOTIFY: %q", got)
	}
}

// The hook starts hook-post only for a PermissionRequest or Stop spooled
// while the daemon is down (heartbeat > 30 s, or none), and never with
// CLAUDE_BECKON_NO_NOTIFY.
func TestHookStartsDegradedPost(t *testing.T) {
	prompt, perm, stop := i1(t, 3), i1(t, 5), i1(t, 9)
	for name, c := range map[string]struct {
		payload  string
		beat     time.Duration // heartbeat age; -1 = none
		noNotify bool
		spawned  bool
		goos     string
	}{
		"permission, daemon down": {perm, time.Minute, false, true, "darwin"},
		"stop, daemon down":       {stop, time.Minute, false, true, "darwin"},
		"no heartbeat":            {perm, -1, false, true, "darwin"},
		"daemon up":               {perm, 10 * time.Second, false, false, "darwin"},
		"not critical":            {prompt, time.Minute, false, false, "darwin"},
		"NO_NOTIFY":               {perm, time.Minute, true, false, "darwin"},
		// no delivery adapter off macOS until T12 (D-T9-1): no child, no false "post"
		"linux": {perm, time.Minute, false, false, "linux"},
	} {
		dir := t.TempDir()
		env := map[string]string{paths.EnvStateDir: dir, "CLAUDE_PID": "4242"}
		if c.noNotify {
			env["CLAUDE_BECKON_NO_NOTIFY"] = "yes"
		}
		if c.beat >= 0 {
			p := filepath.Join(dir, store.HeartbeatName)
			os.WriteFile(p, nil, 0o600)
			at := time.Now().Add(-c.beat)
			os.Chtimes(p, at, at)
		}
		g := hookGlobals(t, env)
		g.goos = c.goos
		var spawned [][]string
		g.spawn = func(args ...string) { spawned = append(spawned, args) }
		g.hookDeadline = time.Minute
		g.hookWait = func(done <-chan struct{}) { <-done }
		runWith(g, []string{"hook"}, strings.NewReader(c.payload), &bytes.Buffer{}, &bytes.Buffer{})
		es, _ := spool.List(spool.Dir(dir))
		if len(es) != 1 {
			t.Fatalf("%s: %d spooled", name, len(es))
		}
		want := [][]string(nil)
		if c.spawned {
			want = [][]string{{"hook-post", es[0].Name}}
		}
		if fmt.Sprint(spawned) != fmt.Sprint(want) {
			t.Errorf("%s: spawned %q, want %q", name, spawned, want)
		}
	}
}

// End to end on macOS (REQ-TS-2 degraded mode, through the real binary):
// with no daemon, the hook spools a PermissionRequest and a detached child
// posts its banner through terminal-notifier (a shim here), with the click
// command, while the hook itself returns at once and says nothing.
func TestDegradedModeEndToEnd(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("delivery adapters post on macOS only until T12")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	bin := filepath.Join(root, "bin", "claude-beckon")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	tn := shim.New(t, filepath.Join(root, "bin"), "terminal-notifier")
	home, state := filepath.Join(root, "home"), filepath.Join(root, "state")
	os.MkdirAll(home, 0o700)
	cfg := filepath.Join(root, "config.toml")
	os.WriteFile(cfg, []byte(fmt.Sprintf("[notifier]\nterminal_notifier_path = %q\n", tn.Path)), 0o600)
	cmd := exec.Command(bin, "hook")
	cmd.Stdin = strings.NewReader(i1(t, 5))
	cmd.Env = []string{"HOME=" + home, paths.EnvStateDir + "=" + state, "CLAUDE_BECKON_CONFIG=" + cfg, "PATH=/usr/bin:/bin",
		"CLAUDE_PID=" + strconv.Itoa(os.Getpid()), "CLAUDE_CODE_ENTRYPOINT=cli", "CLAUDE_CODE_SESSION_ATTENDED=1",
		"CLAUDE_CONFIG_DIR=" + filepath.Join(home, ".claude")}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil || out.Len() > 0 {
		t.Fatalf("hook: %v %q", err, out.String())
	}
	var posts [][]string
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end) && len(posts) == 0; time.Sleep(50 * time.Millisecond) {
		posts = tn.CallsOf("-title")
	}
	if len(posts) != 1 {
		t.Fatalf("terminal-notifier posts %q", tn.Argvs())
	}
	p := posts[0]
	at := func(flag string) string { return p[slices.Index(p, flag)+1] }
	if at("-subtitle") != `\Needs your permission · Bash` || !notify.ValidKey(at("-group")) ||
		at("-execute") != `\'`+bin+`' focus --banner `+at("-group") {
		t.Errorf("argv %q", p)
	}
	// the child's last act is its events.log line: wait for it before the
	// temp dirs go
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if b, _ := os.ReadFile(filepath.Join(state, "events.log")); bytes.Contains(b, []byte("degraded mode")) {
			return
		}
	}
	t.Error("no degraded decision in events.log")
}

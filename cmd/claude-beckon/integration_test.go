package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// TestMain lets this test binary also be the fake `claude` of the
// integration test (REQ-TS-5): run with BECKON_FAKE_CLAUDE set, it replays a
// trace through the real hook binary and exits.
func TestMain(m *testing.M) {
	if os.Getenv("BECKON_FAKE_CLAUDE") != "" {
		if err := fakeClaude(); err != nil {
			fmt.Fprintln(os.Stderr, "fake claude:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeClaude is Claude Code as far as hooks go: for each event of the trace
// it runs the hook command init installs (`<bin> hook`), synchronously, with
// the event's payload on stdin and the recorded environment (re-rooted under
// HOME) plus its own pid as CLAUDE_PID, as Claude Code exports it. Gaps under
// ten seconds shrink to a twentieth. A longer gap is the operator thinking: it
// lasts until the operator could have reacted — the daemon has folded what
// was spooled, a finished turn is confirmed or has moved on, a block has its
// banner — read from state.json as any reader would, so the replay keeps the
// trace's meaning however loaded the machine is.
func fakeClaude() error {
	b, err := os.ReadFile(os.Getenv("BECKON_FAKE_TRACE"))
	if err != nil {
		return err
	}
	home, bin := os.Getenv("HOME"), os.Getenv("BECKON_FAKE_BIN")
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 4<<20)
	last := 0.0
	for sc.Scan() {
		var ev struct {
			DT      float64           `json:"dt"`
			Env     map[string]string `json:"env"`
			Payload json.RawMessage   `json:"payload"`
		}
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			return err
		}
		if !claudecode.Delivered(ev.Payload) {
			continue
		}
		if d := time.Duration((ev.DT - last) * float64(time.Second)); d >= 10*time.Second {
			settle(os.Getenv(paths.EnvStateDir), os.Getpid())
		} else {
			time.Sleep(d / 20)
		}
		last = ev.DT
		if err := deliver(bin, home, ev.Env, ev.Payload); err != nil {
			return err
		}
	}
	return sc.Err()
}

// deliver runs the real hook for one event the way Claude Code does, with
// the spool of a staging state dir beside the daemon's, so that what it
// wrote can be checked before the daemon folds it: a dropped event (the
// hook's deadline under load) runs again, and the hook's own file then moves
// into the daemon's spool by an atomic rename, as the hook's write ends.
func deliver(bin, home string, env map[string]string, payload []byte) error {
	stateDir := os.Getenv(paths.EnvStateDir)
	staging := stateDir + " staging"
	for attempt := 1; ; attempt++ {
		cmd := exec.Command(bin, "hook")
		cmd.Stdin = bytes.NewReader(payload)
		// NO_NOTIFY: a hook that found the daemon's heartbeat stale would
		// otherwise start degraded mode's poster from the real binary
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", paths.EnvStateDir + "=" + staging,
			"CLAUDE_PID=" + strconv.Itoa(os.Getpid()), "CLAUDE_BECKON_NO_NOTIFY=1"}
		for k, v := range env {
			if k != "CLAUDE_PID" && k != "HOME" && k != "PATH" {
				cmd.Env = append(cmd.Env, k+"="+strings.ReplaceAll(v, "/Users/u", home))
			}
		}
		if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
			return fmt.Errorf("hook: %v %q", err, out)
		}
		if e, ok := spooledBy(staging, cmd.Process.Pid); ok {
			return os.Rename(e.Path, filepath.Join(spool.Dir(stateDir), e.Name))
		}
		if attempt == hookAttempts {
			return fmt.Errorf("the hook dropped the event %d times", attempt)
		}
		fmt.Fprintf(os.Stderr, "fake claude: the hook dropped its event (attempt %d); running it again\n", attempt)
	}
}

// settle waits, at most 10 s, until the daemon has folded the spool and the
// session of pid has settled: not a finished turn awaiting confirmation, and,
// when blocked, with its banner recorded.
func settle(stateDir string, pid int) {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if es, _ := spool.ListAll(spool.Dir(stateDir)); len(es) > 0 {
			continue
		}
		// An empty spool means the snapshot holding every folded file is
		// written: files go only after it.
		snap, err := store.Read(store.Path(stateDir))
		if err != nil {
			continue
		}
		settled := true
		for _, s := range snap.Sessions {
			if s.PID != pid {
				continue
			}
			_, banner := snap.Policy.Banners[s.Key]
			settled = !s.Provisional && (s.State != "blocked" || banner)
		}
		if settled {
			return
		}
	}
}

// spooledBy is the spool entry the hook process pid wrote into stateDir
// (spool files are named <unixnano>-<pid>.json), if it is there.
func spooledBy(stateDir string, pid int) (spool.Entry, bool) {
	es, _ := spool.List(spool.Dir(stateDir))
	for _, e := range es {
		if e.PID == pid {
			return e, true
		}
	}
	return spool.Entry{}, false
}

// hookAttempts bounds the re-runs of a hook whose event was dropped: under
// load the hook can pass its 40 ms deadline before its spool write, and then
// exits without the event, by design (REQ-A-23; TestRunEndsByTheDeadline).
// These tests are about what the daemon does with the events, so a dropped
// one is delivered again, never assumed.
const hookAttempts = 5

var (
	binOnce sync.Once
	binPath string
	binErr  error
)

// builtBinary is claude-beckon built once for the tests that run it as a
// separate process, in a directory with a space in its name.
func builtBinary(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	binOnce.Do(func() {
		dir, err := os.MkdirTemp("", "beckon bin")
		if err != nil {
			binErr = err
			return
		}
		binPath = filepath.Join(dir, "claude-beckon")
		if out, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput(); err != nil {
			binErr = fmt.Errorf("build: %v\n%s", err, out)
		}
	})
	if binErr != nil {
		t.Fatal(binErr)
	}
	return binPath
}

// REQ-TS-5: a fake `claude` replays the I1 trace through the real hook
// binary into a real daemon (`daemon run`) in a throwaway HOME with a space
// in it, and the fake notifier's posts are asserted. With min_turn 0 every
// episode a Stop closed finishes; the permission and the question post after
// their grace; the interrupted turn (I7) posts nothing.
func TestIntegrationFakeClaudeThroughHookIntoDaemon(t *testing.T) {
	if testing.Short() {
		t.Skip("replays a trace in real time")
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("the hook and daemon run on macOS and Linux")
	}
	t.Parallel()
	bin := builtBinary(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(root, "Steve V's home")
	stateDir := filepath.Join(home, ".local", "state", "claude-beckon")
	cfgFile := filepath.Join(home, ".config", "claude-beckon", "config.toml")
	os.MkdirAll(filepath.Dir(cfgFile), 0o700)
	os.WriteFile(cfgFile, []byte("[notify]\nmin_turn = \"0s\"\nblocked_grace = \"100ms\"\n[sources]\nregistry_poll = \"50ms\"\n"), 0o600)
	env := map[string]string{paths.EnvStateDir: stateDir}

	fake := &notify.Fake{}
	ctx, cancel := context.WithCancel(context.Background())
	g := &globals{env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, home: home, goos: runtime.GOOS,
		exe: bin, notifier: fake, daemonCtx: ctx}
	done := make(chan int)
	var errOut bytes.Buffer
	go func() { done <- runWith(g, []string{"daemon", "run"}, strings.NewReader(""), &bytes.Buffer{}, &errOut) }()
	// started, not just locked: the heartbeat is first written at the end of
	// the start sequence, so no event races the daemon's seeding
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if st := daemon.Inspect(stateDir, time.Now()); st.Running && st.Fresh {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the daemon did not start in 30 s")
		}
	}

	trace, _ := filepath.Abs("../../testdata/traces/I1-interactive/events.jsonl")
	cl := exec.Command(os.Args[0], "-test.run=^$")
	cl.Env = append(os.Environ(), "BECKON_FAKE_CLAUDE=1", "BECKON_FAKE_TRACE="+trace,
		"BECKON_FAKE_BIN="+bin, "HOME="+home, paths.EnvStateDir+"="+stateDir)
	if out, err := cl.CombinedOutput(); err != nil {
		t.Fatalf("fake claude: %v\n%s", err, out)
	}
	// The last event is the final SessionEnd: wait for the daemon to fold it.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if es, _ := spool.ListAll(spool.Dir(stateDir)); len(es) == 0 {
			if s, err := store.Read(store.Path(stateDir)); err == nil && len(s.Sessions) == 1 && s.Sessions[0].State == "exited" {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("daemon run: exit %d\n%s", code, errOut.String())
	}

	snap, err := store.Read(store.Path(stateDir))
	if err != nil || len(snap.Sessions) != 1 {
		t.Fatalf("state.json: %v %+v", err, snap)
	}
	s := snap.Sessions[0]
	if s.PID == os.Getpid() || s.State != "exited" || s.Kind != "interactive" || !strings.HasPrefix(s.ConfigDir, home) {
		t.Errorf("session %+v", s)
	}
	var got []string
	for _, b := range fake.Posts() {
		if b.Key != s.Banner {
			continue // a health banner: the throwaway HOME holds no hooks
		}
		item := string(b.Kind)
		switch {
		case b.Kind == notify.KindBlocked:
			item += ": " + b.Subtitle
		case strings.HasSuffix(b.Subtitle, "all background work done"):
			item += " (all background work done)"
		case strings.HasPrefix(b.Subtitle, "Turn ended"): // I5's Stop with its shell in flight (REQ-PO-3)
			item += " (turn ended)"
		}
		got = append(got, item)
	}
	want := []string{"done", "blocked: Needs your permission · Bash", "done", "blocked: Asked you a question",
		"done", "done", "done", "done (turn ended)", "done (all background work done)"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("posts\n got %q\nwant %q", got, want)
		for _, c := range fake.Calls() {
			t.Logf("%s %s %s %q", c.At.Format("15:04:05.000"), c.Op, c.Banner.Key, c.Banner.Subtitle)
		}
	}
	if b := fake.Posts()[1]; b.Body != "touch perm-test.txt" || b.Title != "[episteme] proj" { // no registry here, so the cwd leaf, not the session name
		t.Errorf("permission banner %+v", b)
	}
}

// AC2–AC4 with real processes: `daemon run` is killed with SIGKILL between
// events; a second `daemon run` is refused while the first holds the lock;
// what the hooks spool and the commands written while it is down are all
// applied when it comes back, and none twice.
func TestDaemonProcessKillAndRestart(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("the hook and daemon run on macOS and Linux")
	}
	bin := builtBinary(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(root, "Steve V's home")
	stateDir := filepath.Join(home, "state dir")
	// A real `daemon run` would post through the machine's terminal-notifier:
	// nothing is posted from a test.
	base := []string{"HOME=" + home, "PATH=/usr/bin:/bin", paths.EnvStateDir + "=" + stateDir, "CLAUDE_BECKON_NO_NOTIFY=1"}
	evs := readTraces(t)["I1-interactive"]

	// Waits are bounded by time, not by a count of sleeps a loaded machine
	// stretches; folded's lasts past the heartbeat (5 s), the write that
	// empties the snapshot's applied list once the folded files are gone.
	start := func() *exec.Cmd {
		cmd := exec.Command(bin, "daemon", "run")
		cmd.Env = base
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if st := daemon.Inspect(stateDir, time.Now()); st.Running && st.PID == cmd.Process.Pid {
				return cmd
			}
		}
		t.Fatal("the daemon did not take the lock")
		return nil
	}
	// hookEvent runs the real hook for event n and makes sure its event is in
	// the spool: the daemon, if one runs, is stopped (SIGSTOP) meanwhile so
	// it cannot fold the file first, and a dropped event runs again
	// (hookAttempts). blocked, when set, makes the first attempt's spool
	// write fail, as a hook past its deadline drops the event.
	hookEvent := func(n int, running *exec.Cmd, blocked bool) {
		t.Helper()
		if running != nil {
			running.Process.Signal(syscall.SIGSTOP)
			defer running.Process.Signal(syscall.SIGCONT)
		}
		for attempt := 1; ; attempt++ {
			dir := spool.Dir(stateDir)
			if blocked && attempt == 1 {
				os.MkdirAll(dir, 0o700)
				os.Chmod(dir, 0o500)
			}
			cmd := exec.Command(bin, "hook")
			cmd.Stdin = bytes.NewReader(evs[n].Payload)
			cmd.Env = append(base[:len(base):len(base)], "CLAUDE_PID="+strconv.Itoa(os.Getpid()))
			for k, v := range evs[n].Env {
				if k != "CLAUDE_PID" && k != "HOME" && k != "PATH" {
					cmd.Env = append(cmd.Env, k+"="+strings.ReplaceAll(v, "/Users/u", home))
				}
			}
			out, err := cmd.CombinedOutput()
			os.Chmod(dir, 0o700)
			if err != nil || len(out) > 0 {
				t.Fatalf("hook: %v %q", err, out)
			}
			if _, ok := spooledBy(stateDir, cmd.Process.Pid); ok {
				if blocked && attempt == 1 {
					t.Fatal("the hook spooled into a spool it cannot write")
				}
				return
			}
			if attempt == hookAttempts {
				t.Fatalf("the hook dropped event %d %d times", n, attempt)
			}
			t.Logf("event %d: the hook dropped it (attempt %d); running it again", n, attempt)
		}
	}
	folded := func() *store.Snapshot {
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if es, _ := spool.ListAll(spool.Dir(stateDir)); len(es) == 0 {
				if s, err := store.Read(store.Path(stateDir)); err == nil && len(s.Applied) == 0 && len(s.Sessions) == 1 {
					return s
				}
			}
		}
		t.Fatal("the spool was not folded")
		return nil
	}

	first := start()
	second := exec.Command(bin, "daemon", "run")
	second.Env = base
	out, err := second.CombinedOutput()
	if code := second.ProcessState.ExitCode(); code != exitUsage ||
		!strings.Contains(string(out), fmt.Sprintf("another claude-beckon daemon is running (pid %d)", first.Process.Pid)) {
		t.Fatalf("second daemon: exit %d, %v, %s", code, err, out)
	}
	for _, n := range []int{0, 1, 2} { // SessionStart, the I1 prompt, its Stop
		hookEvent(n, first, false)
	}
	s := folded().Sessions[0]
	if s.State != "done" {
		t.Fatalf("before the kill: %s", s.State)
	}
	first.Process.Kill()
	first.Wait()

	dir := spool.Dir(stateDir)
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	spool.WriteCommand(dir, spool.Command{Cmd: spool.CmdSeen, Banner: s.Banner}, time.Now(), 1)
	spool.WriteCommand(dir, spool.Command{Cmd: spool.CmdMute, Banner: s.Banner, Until: &until}, time.Now(), 1)
	// the I2 prompt, its PreToolUse; the prompt's first run is dropped, as
	// under load, and delivered again
	hookEvent(3, nil, os.Geteuid() != 0) // root writes through a read-only dir
	hookEvent(4, nil, false)
	st := exec.Command(bin, "status")
	st.Env = base
	if out, _ := st.CombinedOutput(); !strings.Contains(string(out), "(2 commands waiting for the daemon to apply)") {
		t.Errorf("status while down:\n%s", out)
	}

	again := start()
	snap := folded()
	again.Process.Signal(syscall.SIGTERM)
	if err := again.Wait(); err != nil {
		t.Errorf("SIGTERM: %v", err)
	}
	s = snap.Sessions[0]
	if s.State != "working" || s.Detail != "Bash: touch perm-test.txt" || !s.Seen || snap.Sources.EventsApplied != 5 {
		t.Errorf("after the restart: %s %q seen=%v applied=%d", s.State, s.Detail, s.Seen, snap.Sources.EventsApplied)
	}
	m, _ := store.ReadMutes(store.MutesPath(stateDir))
	if mu, ok := m.Mutes[s.Banner]; !ok || !mu.Until.Equal(until) {
		t.Errorf("mutes %+v", m)
	}
	if daemon.Inspect(stateDir, time.Now()).Running {
		t.Error("the lock outlived the daemon")
	}
}

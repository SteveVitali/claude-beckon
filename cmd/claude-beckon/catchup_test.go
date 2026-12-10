package main

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// REQ-AR-10 composed end to end (CAP.1 seam S2): with the daemon down, the
// real hook spools a PermissionRequest and degraded mode's child posts its
// banner through terminal-notifier (a shim); terminal-notifier then lists
// that banner (-list), and a returning `daemon run`, posting through the real
// terminal-notifier adapter to the same shim, adopts it instead of posting a
// second one, and takes it away when the session is answered.
func TestDegradedBannerAdoptedByReturningDaemon(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("terminal-notifier lists its banners; Linux's protocol has no list (ADR-024)")
	}
	bin := builtBinary(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	os.MkdirAll(filepath.Join(root, "bin"), 0o755)
	tn := shim.New(t, filepath.Join(root, "bin"), "terminal-notifier")
	home, stateDir := filepath.Join(root, "a home"), filepath.Join(root, "state dir")
	os.MkdirAll(home, 0o700)
	cfg := filepath.Join(root, "config.toml")
	os.WriteFile(cfg, []byte(fmt.Sprintf("[notifier]\nterminal_notifier_path = %q\n", tn.Path)), 0o600)
	hookEnv := []string{"HOME=" + home, paths.EnvStateDir + "=" + stateDir, "CLAUDE_BECKON_CONFIG=" + cfg, "PATH=/usr/bin:/bin",
		"CLAUDE_PID=" + strconv.Itoa(os.Getpid()), "CLAUDE_CODE_ENTRYPOINT=cli", "CLAUDE_CODE_SESSION_ATTENDED=1",
		"CLAUDE_CONFIG_DIR=" + filepath.Join(home, ".claude")}
	hook := func(payload string) int {
		cmd := exec.Command(bin, "hook")
		cmd.Stdin, cmd.Env = strings.NewReader(payload), hookEnv
		if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("hook: %v %q", err, out)
		}
		return cmd.Process.Pid
	}
	groupPosts := func(group string) int {
		n := 0
		for _, a := range tn.CallsOf("-title") {
			if i := slices.Index(a, "-group"); i >= 0 && a[i+1] == group {
				n++
			}
		}
		return n
	}

	// 1. degraded mode: no daemon; the hook's child posts the banner
	for attempt := 1; ; attempt++ { // a hook past its deadline drops the event (REQ-A-23): run it again
		pid := hook(i1(t, 5))
		if _, ok := spooledBy(stateDir, pid); ok {
			break
		}
		if attempt == hookAttempts {
			t.Fatal("the hook dropped the PermissionRequest every time")
		}
	}
	var post []string
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end) && post == nil; time.Sleep(50 * time.Millisecond) {
		if ps := tn.CallsOf("-title"); len(ps) > 0 {
			post = ps[0]
		}
	}
	if post == nil {
		t.Fatalf("no degraded post: %q", tn.Argvs())
	}
	group := post[slices.Index(post, "-group")+1]
	// when degraded mode posted it, from its decision in events.log
	var listed time.Time
	for end := time.Now().Add(10 * time.Second); listed.IsZero() && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		b, _ := os.ReadFile(filepath.Join(stateDir, "events.log"))
		for _, line := range bytes.Split(b, []byte("\n")) {
			var e struct {
				Decision struct {
					At     time.Time `json:"at"`
					Reason string    `json:"reason"`
				} `json:"decision"`
			}
			if json.Unmarshal(line, &e) == nil && strings.HasPrefix(e.Decision.Reason, "degraded mode") {
				listed = e.Decision.At
			}
		}
	}
	if listed.IsZero() {
		t.Fatal("events.log has no degraded-mode post")
	}
	// terminal-notifier now shows it: its -list row (group, title, subtitle,
	// message, delivered at), to the second, like the real one. The block
	// began a moment before the post, mostly inside the same second: the
	// case a second-precision list time must not read as older than the
	// block (TestReconcileAdoptsASecondPrecisionListing pins it exactly).
	sub := strings.TrimPrefix(post[slices.Index(post, "-subtitle")+1], `\`)
	tn.Answer("-list", "GroupID\tTitle\tSubtitle\tMessage\tDelivered At\n"+
		group+"\t[proj]\t"+sub+"\ttouch perm-test.txt\t"+listed.Local().Format("2006-01-02 15:04:05 -0700")+"\n", 0)

	// 2. the daemon returns, posting through the real adapter to the same shim
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	env := map[string]string{paths.EnvStateDir: stateDir, "CLAUDE_BECKON_CONFIG": cfg}
	g := &globals{env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, home: home, goos: "darwin", exe: bin,
		notifier:  notify.NewMac(&notify.TerminalNotifier{Path: tn.Path, Exe: bin}, notify.Osascript{Path: filepath.Join(root, "no-osascript")}, tn.Path),
		daemonCtx: ctx}
	done := make(chan int, 1)
	var errOut bytes.Buffer
	go func() { done <- runWith(g, []string{"daemon", "run"}, strings.NewReader(""), &bytes.Buffer{}, &errOut) }()
	var snap *store.Snapshot
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if es, _ := spool.ListAll(spool.Dir(stateDir)); len(es) > 0 {
			continue
		}
		if s, err := store.Read(store.Path(stateDir)); err == nil && len(s.Sessions) == 1 && s.Policy != nil {
			if _, ok := s.Policy.Banners[s.Sessions[0].Key]; ok {
				snap = s
				break
			}
		}
	}
	if snap == nil {
		cancel()
		t.Fatalf("the daemon did not take over the session: exit %v\n%s", <-done, errOut.String())
	}
	if s := snap.Sessions[0]; s.State != "blocked" || s.Banner != group {
		t.Errorf("session %s with banner %s, want blocked with the degraded banner %s", s.State, s.Banner, group)
	}
	if len(tn.CallsOf("-list")) == 0 {
		t.Error("the daemon did not list terminal-notifier's banners at start")
	}
	if n := groupPosts(group); n != 1 {
		b, _ := os.ReadFile(filepath.Join(stateDir, "events.log"))
		t.Logf("events.log:\n%s", b)
		t.Errorf("%d posts for %s: the returning daemon posted the degraded banner again", n, group)
	}

	// 3. the operator answers, after the second the list dates the banner
	// to (an answer inside it reads as replayed from before the post): the
	// daemon takes the adopted banner away
	time.Sleep(time.Until(listed.Truncate(time.Second).Add(time.Second + 50*time.Millisecond)))
	removed := false
	for attempt := 1; attempt <= hookAttempts && !removed; attempt++ { // the answer is idempotent: re-run a dropped one
		hook(i1(t, 7))
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && !removed; time.Sleep(50 * time.Millisecond) {
			for _, a := range tn.CallsOf("-remove") {
				removed = removed || slices.Contains(a, group)
			}
		}
	}
	cancel()
	if code := <-done; code != 0 {
		t.Errorf("daemon run: exit %d\n%s", code, errOut.String())
	}
	if !removed {
		b, _ := os.ReadFile(filepath.Join(stateDir, "events.log"))
		t.Logf("events.log:\n%s", b)
		t.Errorf("the adopted banner %s was not removed at the answer: %q", group, tn.Argvs())
	}
	if n := groupPosts(group); n != 1 {
		t.Errorf("%d posts for %s after the answer", n, group)
	}
}

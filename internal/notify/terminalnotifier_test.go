package notify

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/shim"
)

const key = "beckon.0123456789ab"

// diagnosed is terminal-notifier 3.1.0's -diagnose as captured on the
// operator's Mac (macOS 14.4, authorised).
const diagnosed = `terminal-notifier 3.1.0
  bundle id           fr.julienxx.oss.terminal-notifier
  bundle path         /opt/homebrew/Cellar/terminal-notifier/3.1.0/terminal-notifier.app
  macOS               Version 14.4 (Build 23E214)
  NotificationCenter  running

  authorization       authorized
  alerts              enabled
  alert style         banners
  sounds              enabled
  notification centre enabled
  lock screen         enabled
  previews            never
  critical alerts     not supported
  time sensitive      not supported
  scheduled delivery  not supported

No problems found.
`

// denied is a stand-in for a refused terminal-notifier, shaped after 3.1.0's
// printDiagnostics (AppDelegate.m): not a capture.
const denied = `terminal-notifier 3.1.0
  bundle id           fr.julienxx.oss.terminal-notifier
  bundle path         /opt/homebrew/Cellar/terminal-notifier/3.1.0/terminal-notifier.app

  authorization       denied
  alert style         none
  previews            when unlocked

Problems found:
  - Notifications are turned off. Enable them in System Settings > Notifications,
    or reset the permission with:
  - Scheduled Summary is on, so notifications may be held back for a digest.
`

// Session text — quotes, $(…), back-ticks, line breaks, AppleScript, a
// leading '-' or '(' — reaches terminal-notifier as data, intact, and nothing
// of it runs (REQ-AR-12, REQ-C-11; T7 AC1).
func TestArgsCarrySessionTextIntact(t *testing.T) {
	tn := shim.New(t, "", "terminal-notifier")
	dir := filepath.Dir(tn.Path)
	pwned := filepath.Join(dir, "pwned")
	exe := filepath.Join(dir, "Steve's bin", "claude-beckon")
	texts := []string{
		`"proj" $(touch ` + pwned + `) ` + "`touch " + pwned + "`",
		"-execute evil\nsecond line\r\tand a tab",
		`(a, b) " & (do shell script "touch ` + pwned + `") & "`,
		`{"k": 1} <data> \already escaped; rm -rf ~`,
	}
	b := Banner{Key: key, Kind: KindBlocked, Title: texts[0], Subtitle: texts[1], Body: texts[2], Sound: texts[3]}
	n := &TerminalNotifier{Path: tn.Path, Exe: exe}
	if err := n.Post(b); err != nil {
		t.Fatal(err)
	}
	calls := tn.Argvs()
	if len(calls) != 1 {
		t.Fatalf("calls %q", calls)
	}
	click := `'` + strings.ReplaceAll(exe, "'", `'\''`) + `' focus --banner ` + key
	want := []string{"-title", `\` + texts[0], "-subtitle", `\` + texts[1], "-message", `\` + texts[2],
		"-group", key, "-sound", `\` + texts[3], "-execute", `\` + click}
	if !slices.Equal(calls[0], want) {
		t.Errorf("argv\n got %q\nwant %q", calls[0], want)
	}
	// terminal-notifier drops one leading backslash from every value: what
	// it shows is the text itself.
	for i := 1; i < len(want); i += 2 {
		if want[i-1] != "-group" && strings.TrimPrefix(calls[0][i], `\`) != map[string]string{
			"-title": b.Title, "-subtitle": b.Subtitle, "-message": b.Body, "-sound": b.Sound, "-execute": click}[want[i-1]] {
			t.Errorf("%s does not unescape to the text: %q", want[i-1], calls[0][i])
		}
	}
	if _, err := os.Stat(pwned); err == nil {
		t.Error("session text was executed")
	}
	// No body: the subtitle is the message; silent: no -sound.
	tn2 := shim.New(t, "", "terminal-notifier")
	n.Path = tn2.Path
	n.Post(Banner{Key: key, Title: "t", Subtitle: "Finished · 45s"})
	if got := tn2.Argvs()[0]; !slices.Equal(got, []string{"-title", `\t`, "-message", `\Finished · 45s`, "-group", key, "-execute", `\` + click}) {
		t.Errorf("no body, silent: %q", got)
	}
	// A key outside the banner charset, or a relative exe, posts nothing.
	for _, bad := range []*TerminalNotifier{{Path: tn2.Path, Exe: exe}, {Path: tn2.Path, Exe: "claude-beckon"}} {
		k := key
		if bad.Exe == exe {
			k = "beckon.x; rm -rf ~"
		}
		if err := bad.Post(Banner{Key: k, Title: "t"}); err == nil {
			t.Errorf("posted %q from %q", k, bad.Exe)
		}
	}
	if len(tn2.Argvs()) != 1 {
		t.Error("a refused banner ran terminal-notifier")
	}
	if err := (&TerminalNotifier{Path: "terminal-notifier", Exe: exe}).Post(b); !errors.Is(err, ErrRelative) {
		t.Errorf("relative terminal-notifier: %v", err)
	}
}

// The osascript fallback is static source: every piece of text comes in
// through argv after `--` (REQ-AR-12, REQ-C-12).
func TestOsascriptArgs(t *testing.T) {
	osa := shim.New(t, "", "osascript")
	b := Banner{Key: key, Title: `x" & (do shell script "id") & "`, Subtitle: "-e", Body: "end run\nbody", Sound: "Glass"}
	if err := (Osascript{Path: osa.Path}).Post(b); err != nil {
		t.Fatal(err)
	}
	got := osa.Argvs()[0]
	i := slices.Index(got, "--")
	if i < 0 || !slices.Equal(got[i+1:], []string{b.Body, b.Title, b.Subtitle, b.Sound}) {
		t.Fatalf("argv %q", got)
	}
	for j := 0; j < i; j += 2 {
		if got[j] != "-e" || !slices.Contains(osaSource, got[j+1]) {
			t.Errorf("source line %d %q is not the static program", j, got[j+1])
		}
	}
	if (Osascript{}).Args(Banner{Subtitle: "s"})[len(osaSource)*2+1] != "s" {
		t.Error("no body: the subtitle is the text")
	}
	if l, err := (Osascript{}).List(); l != nil || err != nil || (Osascript{}).Remove(key) != nil {
		t.Error("osascript cannot list or remove")
	}
}

// Fire-and-forget: a post waits at most PostWait (REQ-C-11); a query that
// hangs is killed.
func TestPostWaitsAtMostPostWait(t *testing.T) {
	tn := shim.New(t, "", "terminal-notifier")
	tn.Sleep("", "5")
	n := &TerminalNotifier{Path: tn.Path, Exe: "/bin/claude-beckon"}
	start := time.Now()
	if err := n.Post(Banner{Key: key, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < PostWait || d > PostWait+time.Second {
		t.Errorf("post returned after %s", d)
	}
	if fin, err := n.PostWaiting(Banner{Key: key, Title: "t"}, 100*time.Millisecond); fin || err != nil {
		t.Errorf("still running: finished=%v %v", fin, err)
	}
	start = time.Now()
	if _, err := run(tn.Path, 200*time.Millisecond, 200*time.Millisecond, "-list", "ALL"); err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("a hung query: %v after %s", err, time.Since(start))
	}
	// A limit beyond the wait (osascript, REQ-D-12): the caller goes on at
	// the wait, and the program is killed at the limit.
	dir := t.TempDir()
	marker := filepath.Join(dir, "finished")
	slow := filepath.Join(dir, "slow")
	os.WriteFile(slow, []byte("#!/bin/sh\nsleep 1\ntouch '"+marker+"'\n"), 0o755)
	if r, err := run(slow, 100*time.Millisecond, 300*time.Millisecond); err != nil || r.done {
		t.Errorf("left running: %+v %v", r, err)
	}
	for i := 0; i < 15; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("not killed at the limit")
	}
	os.Remove(slow)
	os.WriteFile(slow, []byte("#!/bin/sh\nsleep 1\ntouch '"+marker+"'\n"), 0o755)
	run(slow, 100*time.Millisecond, 0)
	for i := 0; i < 15 && !exists(marker); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !exists(marker) {
		t.Error("without a limit a post is left to finish")
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// Exit 3 is "not authorised"; other failures carry terminal-notifier's words.
func TestPostFailures(t *testing.T) {
	tn := shim.New(t, "", "terminal-notifier")
	n := &TerminalNotifier{Path: tn.Path, Exe: "/bin/claude-beckon"}
	tn.Answer("", "Notifications are turned off for this application.", 3)
	if err := n.Post(Banner{Key: key, Title: "t"}); !errors.Is(err, ErrNotAuthorized) || !strings.Contains(err.Error(), "turned off") {
		t.Errorf("exit 3: %v", err)
	}
	tn.Answer("", "Failed to deliver", 5)
	if err := n.Post(Banner{Key: key, Title: "t"}); err == nil || errors.Is(err, ErrNotAuthorized) {
		t.Errorf("exit 5: %v", err)
	}
	if err := n.Remove(key); err == nil {
		t.Error("remove exit 5")
	}
}

// -remove and -list ALL (REQ-C-8): only beckon's banners are listed.
func TestRemoveAndList(t *testing.T) {
	tn := shim.New(t, "", "terminal-notifier")
	n := &TerminalNotifier{Path: tn.Path, Exe: "/bin/claude-beckon"}
	tn.Answer("-list", "GroupID\tTitle\tSubtitle\tMessage\tDelivered At\n"+
		key+"\tproj (main)\tNeeds your permission · Bash\tmake test\t2026-12-09 06:47:19 +0000\n"+
		"other.tool\tx\ty\tz\t2026-12-09 06:47:20 +0000\n"+
		"beckon.health\tclaude-beckon\t\tHooks missing\t2026-12-09 07:00:00 +0000\n", 0)
	ls, err := n.List()
	if err != nil {
		t.Fatal(err)
	}
	// terminal-notifier lists delivery times to the second (CAP.3, seam S2)
	want := []Listed{{key, "Needs your permission · Bash", time.Date(2026, 12, 9, 6, 47, 19, 0, time.UTC), time.Second},
		{HealthKey, "Hooks missing", time.Date(2026, 12, 9, 7, 0, 0, 0, time.UTC), time.Second}}
	if !slices.Equal(ls, want) {
		t.Errorf("list %+v", ls)
	}
	if err := n.Remove(key); err != nil {
		t.Fatal(err)
	}
	if c := tn.Argvs(); !slices.Equal(c[0], []string{"-list", "ALL"}) || !slices.Equal(c[1], []string{"-remove", key}) {
		t.Errorf("argv %q", c)
	}
	tn.Answer("-list", "", 0)
	if ls, err := n.List(); ls != nil || err != nil {
		t.Errorf("nothing showing: %v %v", ls, err)
	}
}

func TestDiagnoseAndVersion(t *testing.T) {
	tn := shim.New(t, "", "terminal-notifier")
	n := &TerminalNotifier{Path: tn.Path}
	tn.Answer("-diagnose", diagnosed, 0)
	tn.Answer("-version", "terminal-notifier 3.1.0.\n", 0)
	d, err := n.Diagnose()
	if err != nil || !d.Authorized() || d.Version != "3.1.0" || d.BundleID != "fr.julienxx.oss.terminal-notifier" ||
		d.BundlePath != "/opt/homebrew/Cellar/terminal-notifier/3.1.0/terminal-notifier.app" ||
		d.Fields["alert style"] != "banners" || d.Fields["previews"] != "never" ||
		d.Fields["notification centre"] != "enabled" || len(d.Problems) != 0 {
		t.Errorf("%v %+v", err, d)
	}
	if v, err := n.Version(); v != "3.1.0" || err != nil || !AtLeast(v, 3) || AtLeast("2.0.0", 3) || AtLeast("", 3) {
		t.Errorf("version %q %v", v, err)
	}
	tn.Answer("-diagnose", denied, 3)
	d, err = n.Diagnose()
	if err != nil || d.Authorized() || d.Authorization() != "denied" || len(d.Problems) != 2 ||
		!strings.HasSuffix(d.Problems[0], "or reset the permission with:") {
		t.Errorf("%v %+v", err, d)
	}
	tn.Answer("-diagnose", "usage: terminal-notifier …", 1) // 2.x has no -diagnose
	if _, err := n.Diagnose(); err == nil {
		t.Error("no report is an error")
	}
}

// REQ-F-8: the configured path, else $HOMEBREW_PREFIX, Homebrew's defaults,
// ~/Applications, /Applications; only an executable file counts.
func TestDiscover(t *testing.T) {
	env := func(k string) (string, bool) {
		return map[string]string{"HOMEBREW_PREFIX": "/hb"}[k], k == "HOMEBREW_PREFIX"
	}
	sp := SearchPath("/Users/u", env)
	want := []string{"/hb/bin/terminal-notifier", "/opt/homebrew/bin/terminal-notifier", "/usr/local/bin/terminal-notifier",
		"/Users/u/Applications/terminal-notifier.app/Contents/MacOS/terminal-notifier",
		"/Applications/terminal-notifier.app/Contents/MacOS/terminal-notifier"}
	if !slices.Equal(sp, want) {
		t.Errorf("search %q", sp)
	}
	dir := t.TempDir()
	plain, exe := filepath.Join(dir, "plain"), filepath.Join(dir, "exe")
	os.WriteFile(plain, nil, 0o644)
	os.WriteFile(exe, nil, 0o755)
	if got := Discover("", []string{filepath.Join(dir, "none"), plain, dir, exe}); got != exe {
		t.Errorf("discover %q", got)
	}
	if got := Discover(plain, []string{exe}); got != "" {
		t.Errorf("a configured path is the only one tried: %q", got)
	}
	if got := Discover("relative/tn", nil); got != "" {
		t.Errorf("relative: %q", got)
	}
}

func TestBundle(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	cellar := filepath.Join(root, "Cellar", "terminal-notifier", "3.1.0")
	app := filepath.Join(cellar, "terminal-notifier.app")
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
	os.MkdirAll(filepath.Join(cellar, "bin"), 0o755)
	os.WriteFile(filepath.Join(cellar, "bin", "terminal-notifier"), nil, 0o755)
	os.Symlink(filepath.Join(cellar, "bin", "terminal-notifier"), filepath.Join(root, "tn"))
	if got := Bundle(filepath.Join(root, "tn"), ""); got != app {
		t.Errorf("Homebrew layout: %q", got)
	}
	os.WriteFile(filepath.Join(app, "Contents", "MacOS", "terminal-notifier"), nil, 0o755)
	if got := Bundle(filepath.Join(app, "Contents", "MacOS", "terminal-notifier"), ""); got != app {
		t.Errorf("in the bundle: %q", got)
	}
	if got := Bundle("/x", "/diag/terminal-notifier.app"); got != "/diag/terminal-notifier.app" {
		t.Errorf("diagnosed: %q", got)
	}
}

func TestLaunchServices(t *testing.T) {
	ls := shim.New(t, "", "lsregister")
	l := LaunchServices{Path: ls.Path}
	ls.Answer("-dump", "bundle id:   other (0x1)\npath:                       /Applications/Other.app (0x2)\n"+
		"path:                       /opt/tn/terminal-notifier.app (0xc23c)\n", 0)
	if reg, err := l.Registered("/opt/tn/terminal-notifier.app"); !reg || err != nil {
		t.Errorf("registered: %v %v", reg, err)
	}
	if reg, err := l.Registered("/opt/tn2/terminal-notifier.app"); reg || err != nil {
		t.Errorf("not registered: %v %v", reg, err)
	}
	if err := l.Register("/opt/tn2/terminal-notifier.app"); err != nil {
		t.Fatal(err)
	}
	c := ls.Argvs()
	if !slices.Equal(c[0], []string{"-dump", "Bundle"}) || !slices.Equal(c[2], []string{"-f", "/opt/tn2/terminal-notifier.app"}) {
		t.Errorf("argv %q", c)
	}
	ls.Answer("-dump", "", 1)
	if _, err := l.Registered("/x"); err == nil {
		t.Error("a failed dump is an error")
	}
	// A line too long to read stops the scan: the dump is killed, not waited
	// on, and the error says why.
	ls.Answer("-dump", strings.Repeat("x", 3<<20)+"\n", 0)
	start := time.Now()
	if _, err := l.Registered("/x"); err == nil || !strings.Contains(err.Error(), "too long") || time.Since(start) > 5*time.Second {
		t.Errorf("unreadable dump: %v after %s", err, time.Since(start))
	}
}

// REQ-C-12: osascript posts only while terminal-notifier is missing or not
// authorised, and terminal-notifier takes over again once it is.
func TestMacFallback(t *testing.T) {
	tn, osa := shim.New(t, "", "terminal-notifier"), shim.New(t, "", "osascript")
	m := NewMac(&TerminalNotifier{Path: tn.Path, Exe: "/bin/claude-beckon"}, Osascript{Path: osa.Path}, "")
	b := Banner{Key: key, Title: "t", Subtitle: "s"}
	if err := m.Post(b); err != nil || len(tn.Argvs()) != 1 || len(osa.Argvs()) != 0 || m.Fallback() != "" {
		t.Fatalf("authorised: %v", err)
	}
	tn.Answer("", "Notifications are turned off", 3)
	if via, _, err := m.PostWaiting(b, PostWait); err != nil || via != "osascript" || len(osa.Argvs()) != 1 || m.Fallback() != ProblemDenied {
		t.Fatalf("refused post: %s %v", via, err)
	}
	m.Post(b)
	if len(tn.Argvs()) != 2 || len(osa.Argvs()) != 2 {
		t.Errorf("after a refusal osascript posts directly: tn %d osa %d", len(tn.Argvs()), len(osa.Argvs()))
	}
	tn.Answer("-diagnose", denied, 3)
	if p := m.Check(); p != ProblemDenied {
		t.Errorf("check denied: %q", p)
	}
	tn.Answer("-diagnose", diagnosed, 0)
	tn.Answer("", "", 0)
	if p := m.Check(); p != "" || m.Fallback() != "" {
		t.Errorf("authorised again: %q, fallback %q", p, m.Fallback())
	}
	if m.Post(b); len(tn.Argvs()) != 5 || len(osa.Argvs()) != 2 {
		t.Errorf("terminal-notifier posts again: %q", tn.Argvs())
	}
	tn.Answer("-diagnose", denied, 3)
	m.Check()
	tn.Answer("-diagnose", strings.Replace(denied, "denied", "not requested yet", 1), 3)
	if p := m.Check(); p != ProblemUnasked || m.Fallback() != "" {
		t.Errorf("not asked yet: %q, fallback %q (posting is what asks)", p, m.Fallback())
	}
	tn.Answer("-diagnose", "usage: terminal-notifier …", 1)
	tn.Answer("-version", "terminal-notifier 2.0.0.\n", 0)
	if p := m.Check(); p != ProblemOld("2.0.0") {
		t.Errorf("2.x has no -diagnose: %q", p)
	}
	if bad := NewMac(nil, Osascript{Path: osa.Path}, "/opt/tn"); !strings.Contains(bad.Check(), "(/opt/tn) is not an executable file") ||
		bad.Fallback() != bad.Check() {
		t.Errorf("a configured path that is no terminal-notifier: %q", bad.Check())
	}
	none := NewMac(nil, Osascript{Path: osa.Path}, "")
	if err := none.Post(b); err != nil || len(osa.Argvs()) != 3 || none.Check() != ProblemMissing || none.Remove(key) != nil {
		t.Errorf("missing terminal-notifier: %v", err)
	}
	if l, err := none.List(); l != nil || err != nil {
		t.Error("nothing to list")
	}
}

// The bootstrap (REQ-C-5): registration only when LaunchServices does not
// know the bundle, then the test post; --dry-run runs neither.
func TestBootstrapInstall(t *testing.T) {
	tn, ls := shim.New(t, "", "terminal-notifier"), shim.New(t, "", "lsregister")
	tn.Answer("-version", "terminal-notifier 3.1.0.\n", 0)
	tn.Answer("-diagnose", diagnosed, 0)
	bundle := "/opt/homebrew/Cellar/terminal-notifier/3.1.0/terminal-notifier.app"
	tests := 0
	s := Bootstrap{GOOS: "darwin", Adapter: "terminal-notifier", TN: &TerminalNotifier{Path: tn.Path}, LS: LaunchServices{Path: ls.Path},
		Test: func(dry bool) doctor.Action {
			if !dry {
				tests++
			}
			return doctor.Action{Outcome: doctor.Changed, Text: "test"}
		}}
	registers := func() int {
		n := 0
		for _, c := range ls.Argvs() {
			if c[0] == "-f" {
				n++
			}
		}
		return n
	}
	ls.Answer("-dump", "path: /elsewhere.app (0x1)\n", 0)
	if r := s.Install(doctor.Options{DryRun: true}); r.Worst() != doctor.Changed || registers() != 0 || tests != 0 ||
		!strings.HasPrefix(r.Actions[0].Text, "would register "+bundle) {
		t.Errorf("dry run %+v", r)
	}
	if r := s.Install(doctor.Options{}); registers() != 1 || tests != 1 || r.Actions[0].Text != "registered "+bundle+" with LaunchServices (lsregister -f)" {
		t.Errorf("unregistered %+v", r)
	}
	ls.Answer("-dump", "path:   "+bundle+" (0x2)\n", 0)
	if r := s.Install(doctor.Options{}); registers() != 1 || tests != 2 || r.Actions[0].Outcome != doctor.Unchanged {
		t.Errorf("registered %+v", r)
	}
	if s.Install(doctor.Options{Force: true}); registers() != 2 {
		t.Error("--force registers again")
	}
	tn.Answer("-version", "terminal-notifier 2.0.0.\n", 0)
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Refused || tests != 3 {
		t.Errorf("2.x %+v (tests %d)", r, tests)
	}
	s.TN = nil
	if r := s.Install(doctor.Options{}); r.Actions[0].Text != ProblemMissing || tests != 4 {
		t.Errorf("missing %+v", r)
	}
	s.GOOS = "linux"
	if r := s.Install(doctor.Options{}); len(r.Actions) != 1 || r.Actions[0].Outcome != doctor.Skipped || tests != 4 {
		t.Errorf("linux %+v", r)
	}
}

// Uninstall removes beckon's banners and nothing else (REQ-CL-9).
func TestBootstrapUninstall(t *testing.T) {
	tn := shim.New(t, "", "terminal-notifier")
	tn.Answer("-list", "GroupID\tTitle\tSubtitle\tMessage\tDelivered At\n"+key+"\tt\ts\tm\t2026-12-09 06:47:19 +0000\n", 0)
	s := Bootstrap{GOOS: "darwin", TN: &TerminalNotifier{Path: tn.Path}}
	if r := s.Uninstall(doctor.Options{DryRun: true}); r.Actions[0].Text != "would remove banner "+key || len(tn.Argvs()) != 1 {
		t.Errorf("dry run %+v", r)
	}
	if r := s.Uninstall(doctor.Options{}); r.Actions[0].Text != "removed banner "+key || !slices.Equal(tn.Argvs()[2], []string{"-remove", key}) {
		t.Errorf("uninstall %+v %q", r, tn.Argvs())
	}
	// Switched to osascript, it still clears terminal-notifier's banners.
	s.Adapter = "osascript"
	if r := s.Uninstall(doctor.Options{}); r.Actions[0].Text != "removed banner "+key || len(tn.Argvs()) != 5 {
		t.Errorf("osascript adapter %+v %q", r, tn.Argvs())
	}
	s.TN = nil
	if r := s.Uninstall(doctor.Options{}); len(r.Actions) != 1 || r.Actions[0].Outcome != doctor.Info {
		t.Errorf("nothing to remove %+v", r)
	}
}

// doctor's notifier checks (REQ-C-4, REQ-C-6, REQ-C-12).
func TestBootstrapCheck(t *testing.T) {
	tn, ls := shim.New(t, "", "terminal-notifier"), shim.New(t, "", "lsregister")
	tn.Answer("-version", "terminal-notifier 3.1.0.\n", 0)
	tn.Answer("-diagnose", diagnosed, 0)
	ls.Answer("-dump", "path: /opt/homebrew/Cellar/terminal-notifier/3.1.0/terminal-notifier.app (0x2)\n", 0)
	s := Bootstrap{GOOS: "darwin", Adapter: "terminal-notifier", TN: &TerminalNotifier{Path: tn.Path}, LS: LaunchServices{Path: ls.Path}}
	status := func(fs []doctor.Finding) map[string]doctor.Status {
		m := map[string]doctor.Status{}
		for _, f := range fs {
			m[f.Check] = f.Status
		}
		return m
	}
	got := status(s.Check())
	want := map[string]doctor.Status{"notifier": doctor.OK, "notifier registration": doctor.OK, "notifier authorization": doctor.OK,
		"notifier alert style": doctor.OK, "notifier previews": doctor.Warn}
	if len(got) != len(want) {
		t.Errorf("checks %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %s, want %s", k, got[k], v)
		}
	}
	tn.Answer("-diagnose", denied, 3)
	ls.Answer("-dump", "", 0)
	fs := s.Check()
	got = status(fs)
	if got["notifier authorization"] != doctor.Fail || got["notifier registration"] != doctor.Fail ||
		got["notifier alert style"] != doctor.Warn || got["notifier diagnose"] != doctor.Warn {
		t.Errorf("denied, unregistered: %v", got)
	}
	for _, f := range fs {
		if f.Check == "notifier authorization" && !strings.Contains(f.Evidence, SettingsPath) {
			t.Errorf("the fix's path is named: %q", f.Evidence)
		}
	}
	tn.Answer("-version", "terminal-notifier 2.0.0.\n", 0)
	if got := s.Check(); len(got) != 1 || got[0].Status != doctor.Fail {
		t.Errorf("2.x %+v", got)
	}
	s.TN = nil
	if got := s.Check(); got[0].Status != doctor.Warn || got[0].Evidence != ProblemMissing {
		t.Errorf("missing %+v", got)
	}
	s.Adapter = "osascript"
	if got := s.Check(); !strings.Contains(got[0].Evidence, "no click action") {
		t.Errorf("osascript %+v", got)
	}
}

package daemon

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

// launchd is a fake launchctl: it keeps which labels are loaded and records
// every call. Nothing in these tests reaches the real launchctl.
type launchd struct {
	uid    string
	loaded map[string]int // label → pid (0: loaded, not running)
	calls  []string
	fail   string // a verb that fails
}

func (l *launchd) run(args ...string) ([]byte, error) {
	l.calls = append(l.calls, strings.Join(args, " "))
	if len(args) > 0 && args[0] == l.fail {
		return []byte("Boot-out failed: 5: Input/output error"), errors.New("exit status 5")
	}
	label := func(target string) string { return strings.TrimPrefix(target, "gui/"+l.uid+"/") }
	switch args[0] {
	case "print":
		pid, ok := l.loaded[label(args[1])]
		if !ok {
			return []byte("Could not find service"), errors.New("exit status 113")
		}
		if pid > 0 {
			return []byte("gui/501/x = {\n\tstate = running\n\tpid = " + strconv.Itoa(pid) + "\n}"), nil
		}
		return []byte("gui/501/x = {\n\tstate = not running\n}"), nil
	case "bootstrap":
		l.loaded[Label] = 900
	case "bootout":
		delete(l.loaded, label(args[1]))
	case "kickstart":
		l.loaded[label(args[1])] = 901
	}
	return nil, nil
}

func newService(t *testing.T) (Service, *launchd) {
	l := &launchd{uid: "501", loaded: map[string]int{}}
	home := t.TempDir()
	return Service{GOOS: "darwin", Home: home, UID: 501, Exe: "/opt/home brew/bin/claude-beckon",
		StateDir: home + "/state", Env: map[string]string{"CLAUDE_BECKON_STATE_DIR": home + "/state"}, Launchctl: l.run}, l
}

// REQ-F-9 / REQ-CL-7 step 4: init writes the LaunchAgent and loads it; a
// second run changes nothing; uninstall stops and removes it; a dry run
// touches nothing.
func TestServiceInstallUninstall(t *testing.T) {
	s, l := newService(t)
	if r := s.Install(doctor.Options{DryRun: true}); r.Worst() != doctor.Changed || exists(s.PlistPath(Label)) || len(l.loaded) != 0 {
		t.Fatalf("dry run: %+v, loaded %v", r, l.loaded)
	}
	r := s.Install(doctor.Options{})
	if r.Worst() != doctor.Changed || !strings.Contains(r.Actions[0].Text, "installed and loaded") {
		t.Fatalf("install: %+v", r)
	}
	b, _ := os.ReadFile(s.PlistPath(Label))
	for _, want := range []string{"<string>com.claude-beckon.daemon</string>", "<string>/opt/home brew/bin/claude-beckon</string>",
		"<string>daemon</string>", "<string>run</string>", "<key>CLAUDE_BECKON_STATE_DIR</key>", "<key>RunAtLoad</key>",
		"<key>SuccessfulExit</key>", "/state/daemon.log</string>"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("plist lacks %s:\n%s", want, b)
		}
	}
	if got := strings.Join(l.calls, "; "); !strings.Contains(got, "bootstrap gui/501 "+s.PlistPath(Label)) {
		t.Errorf("calls %s", got)
	}
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Unchanged {
		t.Errorf("second install: %+v", r)
	}
	n := len(l.calls)
	if r := s.Install(doctor.Options{Force: true}); r.Worst() != doctor.Changed || !strings.Contains(strings.Join(l.calls[n:], ";"), "bootout gui/501/"+Label) {
		t.Errorf("--force: %+v %v", r, l.calls[n:])
	}
	if r := s.Uninstall(doctor.Options{DryRun: true}); r.Worst() != doctor.Changed || !exists(s.PlistPath(Label)) {
		t.Errorf("uninstall dry run: %+v", r)
	}
	if r := s.Uninstall(doctor.Options{}); r.Worst() != doctor.Changed || exists(s.PlistPath(Label)) || len(l.loaded) != 0 {
		t.Errorf("uninstall: %+v, loaded %v", r, l.loaded)
	}
	if r := s.Uninstall(doctor.Options{}); r.Worst() != doctor.Unchanged {
		t.Errorf("second uninstall: %+v", r)
	}
}

// REQ-F-9: init declines its agent while Homebrew's service is loaded, and
// start/stop defer to `brew services`.
func TestServiceDefersToHomebrew(t *testing.T) {
	s, l := newService(t)
	l.loaded[BrewLabel] = 345
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Skipped || exists(s.PlistPath(Label)) {
		t.Errorf("install beside brew: %+v", r)
	}
	if msg, err := s.Start(); err != nil || !strings.Contains(msg, BrewLabel) {
		t.Errorf("start: %q %v", msg, err)
	}
	if _, err := s.Stop(); !errors.Is(err, ErrBrewManaged) {
		t.Errorf("stop: %v", err)
	}
	labels := s.Labels()
	if len(labels) != 2 || labels[0].Label != Label || labels[0].Loaded || labels[1].Label != BrewLabel || !labels[1].Loaded || labels[1].PID != 345 {
		t.Errorf("labels %+v", labels)
	}
	if f := s.Check(); f[0].Status != doctor.OK || !strings.Contains(f[0].Evidence, BrewLabel) {
		t.Errorf("check %+v", f)
	}
	l.loaded[Label] = 0
	// the FAIL names the remedy (CAP.3, ADR-027): launchd retries the refused one
	if f := s.Check(); f[0].Status != doctor.Fail || !strings.Contains(f[0].Evidence, "`brew services stop claude-beckon` keeps "+Label) {
		t.Errorf("both loaded: %+v", f)
	}
	r := s.Uninstall(doctor.Options{})
	if len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "brew services stop") {
		t.Errorf("uninstall notes %v", r.Notes)
	}
}

func TestServiceStartStop(t *testing.T) {
	s, l := newService(t)
	if _, err := s.Start(); err == nil || !strings.Contains(err.Error(), "claude-beckon init") {
		t.Errorf("start, not installed: %v", err)
	}
	if stopped, err := s.Stop(); stopped || err != nil {
		t.Errorf("stop, nothing loaded: %v %v", stopped, err)
	}
	s.Install(doctor.Options{})
	if msg, err := s.Start(); err != nil || msg != "started "+Label || l.loaded[Label] != 901 {
		t.Errorf("start, loaded: %q %v", msg, err)
	}
	if stopped, err := s.Stop(); !stopped || err != nil || len(l.loaded) != 0 {
		t.Errorf("stop: %v %v", stopped, err)
	}
	if msg, err := s.Start(); err != nil || !strings.HasPrefix(msg, "loaded and started") {
		t.Errorf("start, unloaded: %q %v", msg, err)
	}
	l.fail = "bootout"
	if _, err := s.Stop(); err == nil || !strings.Contains(err.Error(), "Input/output error") {
		t.Errorf("failing bootout: %v", err)
	}
}

// Without launchctl (macOS) or systemctl (Linux), nothing is touched and
// nothing fails.
func TestServiceUnsupported(t *testing.T) {
	for _, s := range []Service{{GOOS: "linux", Home: t.TempDir()}, {GOOS: "darwin", Home: t.TempDir()}} {
		if r := s.Install(doctor.Options{}); r.Worst() != doctor.Skipped || exists(s.PlistPath(Label)) {
			t.Errorf("%s install: %+v", s.GOOS, r)
		}
		if r := s.Uninstall(doctor.Options{}); r.Worst() != doctor.Skipped {
			t.Errorf("%s uninstall: %+v", s.GOOS, r)
		}
		if _, err := s.Start(); err == nil {
			t.Errorf("%s start succeeded", s.GOOS)
		}
		if stopped, err := s.Stop(); stopped || err != nil {
			t.Errorf("%s stop: %v %v", s.GOOS, stopped, err)
		}
		want := 2 // launchd's two labels; Linux's one unit (T12)
		if s.GOOS == "linux" {
			want = 1
		}
		if l := s.Labels(); len(l) != want || slices.ContainsFunc(l, func(l LabelStatus) bool { return l.Loaded }) {
			t.Errorf("%s labels %+v", s.GOOS, l)
		}
	}
}

// The plist escapes what it embeds.
func TestPlistEscapes(t *testing.T) {
	s, _ := newService(t)
	s.Exe = "/Users/a&b/<bin>/claude-beckon"
	if b := string(s.Plist()); !strings.Contains(b, "<string>/Users/a&amp;b/&lt;bin&gt;/claude-beckon</string>") {
		t.Errorf("plist:\n%s", b)
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/ui"
)

// The init/uninstall completeness audit (T12 deliverable 4, REQ-CL-7,
// REQ-CL-8, REQ-CL-9, invariant 8): in a throwaway HOME, every artifact of
// T3 (hook handlers), T6 (the LaunchAgent), T7 (the notifier registration and
// test banner, beckon's banners), T11 (the menubar plugin) and T12 (the
// systemd unit, the Linux notifier) is put in place by init (or, for the
// plugin, `menubar install`), reported by doctor, and taken away by
// uninstall, which leaves exactly what the spec keeps: the settings backups,
// beckon's state, and the standard directories the service files live in.

// contents is every entry under root by kind and content (not mtime).
func contents(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			l, _ := os.Readlink(p)
			out[p] = "link " + l
		case fi.IsDir():
			out[p] = "dir"
		default:
			b, _ := os.ReadFile(p)
			out[p] = "file " + string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// leftBehind checks after against before: settings files equal in meaning,
// nothing gone, and nothing new but what uninstall keeps.
func leftBehind(t *testing.T, home string, before, after map[string]string, keptDirs ...string) {
	t.Helper()
	state := filepath.Join(home, ".local", "state", "claude-beckon")
	for p, v := range before {
		a, ok := after[p]
		switch {
		case !ok:
			t.Errorf("%s disappeared", p)
		case a == v:
		case strings.HasSuffix(p, "settings.json"):
			var x, y any
			json.Unmarshal([]byte(strings.TrimPrefix(v, "file ")), &x)
			json.Unmarshal([]byte(strings.TrimPrefix(a, "file ")), &y)
			if !reflect.DeepEqual(x, y) {
				t.Errorf("%s differs in meaning after the round trip:\n%s\n%s", p, v, a)
			}
		default:
			t.Errorf("%s changed", p)
		}
	}
	for p, v := range after {
		if _, ok := before[p]; ok {
			continue
		}
		rel, _ := filepath.Rel(home, p)
		switch {
		case strings.HasSuffix(p, ".claude-beckon-backup"), p == state || strings.HasPrefix(p, state+"/"):
		case v == "dir" && contains(keptDirs, rel):
		default:
			t.Errorf("uninstall left %s (%.40q)", rel, v)
		}
	}
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// expectDoctor checks doctor's status for each named check.
func expectDoctor(t *testing.T, when string, out string, want map[string]string) {
	t.Helper()
	var d doctorJSON
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatalf("%s: doctor --json: %v\n%s", when, err, out)
	}
	for check, st := range want {
		if got := statusOf(d, check); got != st {
			t.Errorf("%s: doctor %q = %q, want %q", when, check, got, st)
		}
	}
}

func TestInitUninstallRoundTripDarwin(t *testing.T) {
	m := newMachine(t)
	root := filepath.Dir(m.home)
	bin := filepath.Join(root, "bin")
	apps := filepath.Join(root, "Applications")
	os.MkdirAll(filepath.Join(apps, "SwiftBar.app"), 0o755)
	plugins := filepath.Join(m.home, "Library", "Application Support", "SwiftBar", "Plugins")
	os.MkdirAll(plugins, 0o755) // SwiftBar made it when the operator chose it
	os.MkdirAll(bin, 0o755)
	tn, osa, lsr := shim.New(t, bin, "terminal-notifier"), shim.New(t, bin, "osascript"), shim.New(t, bin, "lsregister")
	defaults := shim.New(t, bin, "defaults")
	defaults.Answer("read", plugins+"\n", 0)
	tn.Answer("-version", "terminal-notifier 3.1.0.\n", 0)
	tn.Answer("-diagnose", diagnoseOK, 0)
	lsr.Answer("-dump", "path: /Applications/Other.app (0x2)\n", 0)
	ld := newLaunchd()
	g := &globals{env: func(k string) (string, bool) { return "", false }, home: m.home, goos: "darwin", exe: m.exe,
		launchctl: ld.run, uid: 501, self: func() ([]int, string) { return []int{4242}, "/dev/ttys009" },
		mac: &macTools{search: []string{tn.Path}, osascript: osa.Path, lsregister: lsr.Path, appDirs: []string{apps},
			defaults: defaults.Path}}
	run := func(args ...string) result {
		var out, errOut bytes.Buffer
		code := runWith(g, args, strings.NewReader(""), &out, &errOut)
		return result{code, out.String(), errOut.String()}
	}
	before := contents(t, m.home)
	plist := filepath.Join(m.home, "Library", "LaunchAgents", daemon.Label+".plist")
	plugin := filepath.Join(plugins, ui.PluginName)

	if r := run("menubar", "install"); r.code != 0 || !exists(plugin) {
		t.Fatalf("menubar install: %+v", r)
	}
	r := run("init")
	if r.code != 0 || !exists(plist) || len(lsr.CallsOf("-f")) != 1 || len(tn.CallsOf("-title")) != 1 {
		t.Fatalf("init: %+v\nlsregister %q", r, lsr.Argvs())
	}
	for _, f := range []string{".claude/settings.json", ".claude-solo/settings.json"} {
		if !strings.Contains(m.read(f), m.exe) {
			t.Errorf("init left no handler in %s", f)
		}
	}
	lsr.Answer("-dump", "path:                       "+tnBundle+" (0xc23c)\n", 0)
	expectDoctor(t, "after init", run("doctor", "--json").stdout, map[string]string{
		"hooks ~/.claude/settings.json": "ok", "hooks ~/.claude-solo/settings.json": "ok", "daemon service": "ok",
		"notifier": "ok", "notifier registration": "ok", "menubar plugin (SwiftBar)": "ok"})

	again := contents(t, m.home) // a second init changes nothing; it posts the test banner again (step 6)
	if r := run("init"); r.code != 0 || strings.Count(r.stdout, "\n  + ") != 1 ||
		!strings.Contains(r.stdout, "\n  + posted a test banner") || !reflect.DeepEqual(again, contents(t, m.home)) {
		t.Errorf("a second init changed something:\n%s", r.stdout)
	}

	key := "beckon.0123456789ab"
	tn.Answer("-list", "GroupID\tTitle\tSubtitle\tMessage\tDelivered At\n"+key+"\tt\ts\tm\t2026-12-09 06:47:19 +0000\n", 0)
	r = run("uninstall")
	if r.code != 0 || exists(plist) || exists(plugin) || len(ld.loaded) != 0 {
		t.Fatalf("uninstall: %+v", r)
	}
	if rm := tn.CallsOf("-remove"); len(rm) != 1 || rm[0][1] != key {
		t.Errorf("uninstall removed banners %q", rm)
	}
	if !strings.Contains(r.stdout, "terminal-notifier stays registered") {
		t.Errorf("uninstall's notes:\n%s", r.stdout)
	}
	tn.Answer("-list", "GroupID\tTitle\tSubtitle\tMessage\tDelivered At\n", 0)
	expectDoctor(t, "after uninstall", run("doctor", "--json").stdout, map[string]string{
		"hooks ~/.claude/settings.json": "FAIL", "daemon service": "warn", "menubar plugin (SwiftBar)": "info"})
	leftBehind(t, m.home, before, contents(t, m.home), "Library/LaunchAgents")
}

func TestInitUninstallRoundTripLinux(t *testing.T) {
	m := newMachine(t)
	r := newLinuxRig(t, "0.8.3")
	r.g.home, r.home = m.home, m.home
	r.g.exe = m.exe
	r.stateDir = filepath.Join(m.home, ".local", "state", "claude-beckon")
	r.g.linux.apps = focus.Apps{}
	before := contents(t, m.home)
	unit := filepath.Join(m.home, ".config", "systemd", "user", daemon.Unit)

	res := r.run("init")
	if res.code != 0 || !exists(unit) || r.sd.active != "active" || r.sd.enabled != "enabled" {
		t.Fatalf("init: %+v", res)
	}
	if !strings.Contains(res.stdout, "nothing to install: banners go to the desktop's notification server") {
		t.Errorf("init's notifier step:\n%s", res.stdout)
	}
	for _, f := range []string{".claude/settings.json", ".claude-solo/settings.json"} {
		if !strings.Contains(m.read(f), m.exe) {
			t.Errorf("init left no handler in %s", f)
		}
	}
	expectDoctor(t, "after init", r.run("doctor", "--json").stdout, map[string]string{
		"hooks ~/.claude/settings.json": "ok", "hooks ~/.claude-solo/settings.json": "ok", "daemon service": "ok",
		"notifier": "FAIL", "notifier fallback": "ok", "focus adapters": "warn"})

	again := contents(t, m.home)
	if res := r.run("init"); res.code != 0 || strings.Contains(res.stdout, "\n  + ") ||
		!reflect.DeepEqual(again, contents(t, m.home)) {
		t.Errorf("a second init changed something:\n%s", res.stdout)
	}

	res = r.run("uninstall")
	if res.code != 0 || exists(unit) || r.sd.enabled != "disabled" || r.sd.active != "inactive" {
		t.Fatalf("uninstall: %+v", res)
	}
	if !strings.Contains(res.stdout, "no banner of beckon's is known to be showing") {
		t.Errorf("uninstall's notifier step:\n%s", res.stdout)
	}
	expectDoctor(t, "after uninstall", r.run("doctor", "--json").stdout, map[string]string{
		"hooks ~/.claude/settings.json": "FAIL", "daemon service": "warn"})
	leftBehind(t, m.home, before, contents(t, m.home), ".config", ".config/systemd", ".config/systemd/user")
	if _, err := os.Stat(notify.IDFilePath(r.stateDir)); err == nil {
		t.Error("an id file appeared without a daemon")
	}
	// the daemon's banners (its kept ids) are closed through the session bus
	// — here there is none, and uninstall says it could not
	os.MkdirAll(r.stateDir, 0o700)
	os.WriteFile(notify.IDFilePath(r.stateDir), []byte(`{"bus":"g","server":":1.0","ids":{"beckon.0123456789ab":41}}`), 0o600)
	if res := r.run("uninstall"); !strings.Contains(res.stdout, "close beckon's banners: connect to the session bus") {
		t.Errorf("uninstall with kept banner ids and no bus: %+v", res)
	}
}

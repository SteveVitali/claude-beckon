package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/ui"
)

// fixtureNow is the clock the menubar fixture's ages are read at.
var fixtureNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// barRig is a Mac with SwiftBar in a throwaway Applications folder, its
// plugin folder (with a space in its path) behind a `defaults` shim, and no
// xbar.
type barRig struct {
	g                       *globals
	env                     map[string]string
	root, apps, swiftPlugin string
	defaults                *shim.Shim
}

func newBarRig(t *testing.T) *barRig {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	r := &barRig{root: root, apps: filepath.Join(root, "Applications"), swiftPlugin: filepath.Join(root, "Swift Bar plugins")}
	os.MkdirAll(filepath.Join(r.apps, "SwiftBar.app"), 0o755)
	os.MkdirAll(r.swiftPlugin, 0o755)
	os.MkdirAll(filepath.Join(root, "bin"), 0o755)
	r.defaults = shim.New(t, filepath.Join(root, "bin"), "defaults")
	r.defaults.Answer("read", r.swiftPlugin+"\n", 0)
	home := filepath.Join(root, "home")
	r.env = map[string]string{paths.EnvStateDir: filepath.Join(home, "state"), "SWIFTBAR": "1"}
	r.g = &globals{env: func(k string) (string, bool) { v, ok := r.env[k]; return v, ok }, home: home, goos: "darwin",
		exe: "/opt/beckon/bin/claude-beckon", now: func() time.Time { return fixtureNow },
		mac: &macTools{appDirs: []string{r.apps}, defaults: r.defaults.Path}}
	return r
}

func (r *barRig) run(args ...string) result {
	var out, errOut bytes.Buffer
	code := runWith(r.g, args, strings.NewReader(""), &out, &errOut)
	return result{code, out.String(), errOut.String()}
}

func (r *barRig) plugin() string { return filepath.Join(r.swiftPlugin, ui.PluginName) }

func (r *barRig) read() string {
	b, _ := os.ReadFile(r.plugin())
	return string(b)
}

// AC2 / REQ-UI-6: from a fixture `status --json`, the plugin text has the
// counts in the bar (legend order, background as in progress), one item per
// visible session whose click runs `focus --banner <its key>` with only the
// quoted binary path and the key (invariant 3), session text that cannot
// break the menu syntax, and a failure menu when status could not be read.
func TestMenubarRenderGolden(t *testing.T) {
	r := newBarRig(t)
	fixture, err := os.ReadFile("testdata/menubar/status.json")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := runWith(r.g, []string{"menubar", "render"}, bytes.NewReader(fixture), &out, &out); code != 0 {
		t.Fatalf("exit %d: %s", code, out.String())
	}
	if os.Getenv("BECKON_UPDATE_GOLDEN") != "" { // regenerate, then review the diff
		os.WriteFile("testdata/menubar/plugin.golden", out.Bytes(), 0o644)
	}
	want, err := os.ReadFile("testdata/menubar/plugin.golden")
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(want) {
		t.Errorf("render:\n%s\nwant:\n%s", out.String(), want)
	}
	var st statusJSON
	json.Unmarshal(fixture, &st)
	for _, s := range st.Sessions {
		click := `shell="/opt/beckon/bin/claude-beckon" param1=focus param2=--banner param3=` + s.Banner + " "
		if !strings.Contains(out.String(), click) {
			t.Errorf("no item runs focus --banner %s", s.Banner)
		}
	}
	for _, in := range []string{"", "{", `{"schema":2,"sessions":[]}`} {
		out.Reset()
		runWith(r.g, []string{"menubar", "render"}, strings.NewReader(in), &out, &out)
		if !strings.HasPrefix(out.String(), "✖ |") || !strings.Contains(out.String(), "claude-beckon status failed") {
			t.Errorf("status output %q: menu\n%s", in, out.String())
		}
	}
	// An executable path that cannot be quoted for the menu: no clicks.
	r.g.exe = `/opt/be"ckon/claude-beckon`
	out.Reset()
	runWith(r.g, []string{"menubar", "render"}, bytes.NewReader(fixture), &out, &out)
	if strings.Contains(out.String(), "shell=") || !strings.Contains(out.String(), "infra") {
		t.Errorf("unsafe executable:\n%s", out.String())
	}
}

// REQ-UI-6: install writes the plugin, executable, into SwiftBar's plugin
// folder (read from its preferences) and is idempotent; uninstall removes
// only beckon's file. beckon never installs the app: with none, both or the
// wrong one installed, install refuses.
func TestMenubarInstallUninstall(t *testing.T) {
	r := newBarRig(t)
	res := r.run("menubar", "install")
	if res.code != 0 || !strings.Contains(res.stdout, r.plugin()+": wrote") {
		t.Fatalf("install: %+v", res)
	}
	b, err := os.ReadFile(r.plugin())
	fi, _ := os.Stat(r.plugin())
	if err != nil || string(b) != ui.Plugin(doctor.ShellQuote(r.g.exe), doctor.ShellQuote(r.env[paths.EnvStateDir])) ||
		fi.Mode().Perm() != 0o755 {
		t.Fatalf("plugin %v %v:\n%s", err, fi.Mode(), b)
	}
	if es, _ := os.ReadDir(r.swiftPlugin); len(es) != 1 {
		t.Errorf("the plugin folder holds %d files", len(es))
	}
	if !strings.Contains(string(b), `"$beckon" status --json 2>/dev/null | "$beckon" menubar render`) {
		t.Errorf("the plugin does not run status --json:\n%s", b)
	}
	if got := r.defaults.CallsOf("read"); len(got) == 0 || strings.Join(got[0], " ") != "read com.ameba.SwiftBar PluginDirectory" {
		t.Errorf("defaults argv %q", got)
	}
	if res := r.run("menubar", "install"); res.code != 0 || !strings.Contains(res.stdout, "up to date") {
		t.Errorf("second install: %+v", res)
	}
	if res := r.run("menubar", "install", "--app", "xbar"); res.code != 1 || !strings.Contains(res.stderr, "xbar is not installed; beckon never installs it") {
		t.Errorf("--app xbar without xbar: %+v", res)
	}
	if res := r.run("menubar", "install", "--app", "other"); res.code != exitUsage {
		t.Errorf("--app other: %+v", res)
	}
	if res := r.run("menubar", "uninstall"); res.code != 0 || !strings.Contains(res.stdout, r.plugin()+": removed") || exists(r.plugin()) {
		t.Errorf("uninstall: %+v", res)
	}
	if res := r.run("menubar", "uninstall"); res.code != 0 || !strings.Contains(res.stdout, "no plugin installed") {
		t.Errorf("second uninstall: %+v", res)
	}
	// A file of the same name that is not beckon's is never touched.
	os.WriteFile(r.plugin(), []byte("#!/bin/sh\necho mine\n"), 0o755)
	if res := r.run("menubar", "install"); res.code != exitUsage || !strings.Contains(res.stdout, "not beckon's plugin; left alone") {
		t.Errorf("install over a foreign file: %+v", res)
	}
	if res := r.run("menubar", "uninstall"); res.code != 0 || !exists(r.plugin()) {
		t.Errorf("uninstall removed a foreign file: %+v", res)
	}
	os.Remove(r.plugin())
	// Both apps: the operator chooses; xbar's folder is its own.
	os.MkdirAll(filepath.Join(r.apps, "xbar.app"), 0o755)
	if res := r.run("menubar", "install"); res.code != exitUsage || !strings.Contains(res.stderr, "choose one with --app") {
		t.Errorf("both installed: %+v", res)
	}
	xbar := filepath.Join(r.g.home, "Library", "Application Support", "xbar", "plugins", ui.PluginName)
	if res := r.run("menubar", "install", "--app", "xbar"); res.code != 0 || !exists(xbar) || exists(r.plugin()) {
		t.Errorf("--app xbar: %+v", res)
	}
	// An executable path the menu syntax cannot carry is refused.
	r.g.exe = `/opt/be"ckon/claude-beckon`
	if res := r.run("menubar", "install", "--app", "xbar"); res.code != exitUsage || !strings.Contains(res.stdout, "cannot go into a xbar menu item") {
		t.Errorf("unsafe executable: %+v", res)
	}
	r.g.exe = "/opt/beckon/bin/claude-beckon"
	os.RemoveAll(filepath.Join(r.apps, "xbar.app"))
	os.RemoveAll(filepath.Join(r.apps, "SwiftBar.app"))
	if res := r.run("menubar", "install"); res.code != 1 || !strings.Contains(res.stderr, "neither SwiftBar nor xbar is installed") {
		t.Errorf("no app: %+v", res)
	}
	if res := r.run("menubar", "uninstall"); res.code != 0 || exists(xbar) {
		t.Errorf("uninstall without the app left %s: %+v", xbar, res)
	}
	// SwiftBar's preference may name the folder under ~.
	os.MkdirAll(filepath.Join(r.apps, "SwiftBar.app"), 0o755)
	os.MkdirAll(filepath.Join(r.g.home, "sb"), 0o755)
	r.defaults.Answer("read", "~/sb\n", 0)
	if res := r.run("menubar", "install", "--app", "swiftbar"); res.code != 0 || !exists(filepath.Join(r.g.home, "sb", ui.PluginName)) {
		t.Errorf("~ in SwiftBar's folder: %+v", res)
	}
	r.run("menubar", "uninstall")
	// SwiftBar never started: no plugin folder to write to.
	os.MkdirAll(filepath.Join(r.apps, "SwiftBar.app"), 0o755)
	r.defaults.Answer("read", "", 1)
	if res := r.run("menubar", "install"); res.code != 1 || !strings.Contains(res.stderr, "open SwiftBar once") {
		t.Errorf("no plugin folder: %+v", res)
	}
	r.g.goos = "linux"
	if res := r.run("menubar", "install"); res.code != exitUsage || !strings.Contains(res.stderr, "macOS apps") {
		t.Errorf("linux: %+v", res)
	}
}

// Deliverable 2 / invariant 8: the plugin is a registered step — init
// refreshes an installed plugin (and never adds one), uninstall removes it
// (REQ-CL-9), doctor reports SwiftBar/xbar presence and the plugin
// (REQ-CL-8).
func TestMenubarStepInInitUninstallDoctor(t *testing.T) {
	r := newBarRig(t)
	step := func() menubarStep {
		for _, s := range r.g.installSteps(config.Defaults(), r.g.exe, false) {
			if m, ok := s.(menubarStep); ok {
				return m
			}
		}
		t.Fatal("no menubar step in installSteps")
		return menubarStep{}
	}
	if res := step().Install(doctor.Options{}); res.Worst() != doctor.Info || exists(r.plugin()) {
		t.Errorf("init with no plugin: %+v", res)
	}
	checks := step().Check()
	if !hasFinding(checks, "menubar app", doctor.OK, "SwiftBar at ") ||
		!hasFinding(checks, "menubar plugin (SwiftBar)", doctor.Note, "menubar install") {
		t.Errorf("doctor before install: %+v", checks)
	}
	r.run("menubar", "install")
	r.g.exe = "/usr/local/bin/claude-beckon" // an upgrade moved the binary
	if c := step().Check(); !hasFinding(c, "menubar plugin (SwiftBar)", doctor.Warn, "runs another executable") {
		t.Errorf("doctor with a stale plugin: %+v", c)
	}
	if res := step().Install(doctor.Options{DryRun: true}); res.Worst() != doctor.Changed ||
		!strings.Contains(r.read(), "/opt/beckon/") {
		t.Errorf("dry-run init: %+v", res)
	}
	if res := step().Install(doctor.Options{}); res.Worst() != doctor.Changed ||
		!strings.Contains(r.read(), "beckon=/usr/local/bin/claude-beckon\n") {
		t.Errorf("init over a stale plugin: %+v", res)
	}
	if c := step().Check(); !hasFinding(c, "menubar plugin (SwiftBar)", doctor.OK, r.plugin()) {
		t.Errorf("doctor after init: %+v", c)
	}
	if res := step().Install(doctor.Options{Force: true}); res.Worst() != doctor.Changed || !strings.Contains(res.Actions[0].Text, "rewrote") {
		t.Errorf("init --force over a current plugin: %+v", res)
	}
	// The state dir is written into the plugin only when it is not the
	// default: the app's launchd environment does not carry the override.
	if !strings.Contains(r.read(), "CLAUDE_BECKON_STATE_DIR=") {
		t.Errorf("overridden state dir not in the plugin:\n%s", r.read())
	}
	delete(r.env, paths.EnvStateDir)
	step().Install(doctor.Options{})
	if strings.Contains(r.read(), "CLAUDE_BECKON_STATE_DIR") {
		t.Errorf("default state dir written into the plugin:\n%s", r.read())
	}
	if res := step().Uninstall(doctor.Options{DryRun: true}); res.Worst() != doctor.Changed || !exists(r.plugin()) {
		t.Errorf("dry-run uninstall: %+v", res)
	}
	if res := step().Uninstall(doctor.Options{}); res.Worst() != doctor.Changed || exists(r.plugin()) {
		t.Errorf("uninstall: %+v", res)
	}
	r.run("menubar", "install")
	os.RemoveAll(filepath.Join(r.apps, "SwiftBar.app")) // the app went, its plugin stayed
	if c := step().Check(); !hasFinding(c, "menubar app", doctor.Warn, "SwiftBar is not installed, but its plugin folder holds") {
		t.Errorf("doctor with an orphaned plugin: %+v", c)
	}
	step().Uninstall(doctor.Options{})
	if c := step().Check(); !hasFinding(c, "menubar app", doctor.Note, "neither SwiftBar nor xbar is installed") {
		t.Errorf("doctor with no app: %+v", c)
	}
	r.g.mac = nil // off macOS: nothing to report or do
	if c := step().Check(); len(c) != 0 {
		t.Errorf("no mac: %+v", c)
	}
}

func hasFinding(fs []doctor.Finding, check string, st doctor.Status, evidence string) bool {
	for _, f := range fs {
		if f.Check == check && f.Status == st && strings.Contains(f.Evidence, evidence) {
			return true
		}
	}
	return false
}

// The live path without SwiftBar (the compensating control for D-T11-1):
// the installed plugin script, run as SwiftBar runs it (without the shell's
// state-dir override, which the script carries), prints the menu for the
// daemon's state.json through the real binary (from a folder with a space
// in its name), and the click an item names focuses that session and asks
// the daemon to mark it seen (REQ-AR-11).
func TestMenubarPluginScriptRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the plugin is a POSIX shell script")
	}
	bin := builtBinary(t)
	r := newBarRig(t)
	r.g.exe = bin
	if res := r.run("menubar", "install"); res.code != 0 {
		t.Fatalf("install: %+v", res)
	}
	mr := &macRig{stateDir: filepath.Join(r.g.home, "state")}
	s := state.Session{Key: "/c:99:1", Banner: state.BannerKey("/c:99:1"), PID: 99, Name: "drive build",
		State: state.Blocked, Since: time.Now().Add(-time.Minute)}
	mr.writeState(time.Now(), s)
	cmd := exec.Command("/bin/sh", r.plugin())
	cmd.Env = []string{"HOME=" + r.g.home, "PATH=/usr/bin:/bin"} // as launchd starts the app: no override
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("plugin: %v\n%s", err, out)
	}
	lines := strings.Split(string(out), "\n")
	if !strings.HasPrefix(lines[0], "1▲ |") || !strings.Contains(string(out), "▲ drive build · blocked: input") {
		t.Fatalf("plugin output:\n%s", out)
	}
	var item string
	for _, l := range lines {
		if strings.Contains(l, "param1=focus") {
			item = l
		}
	}
	want := `shell="` + bin + `" param1=focus param2=--banner param3=` + s.Banner + " terminal=false"
	if !strings.Contains(item, want) {
		t.Fatalf("item %q, want %q", item, want)
	}
	// The click, in process with no focus adapters (no test drives a real
	// terminal): the item's params, as SwiftBar passes them to the binary.
	var argv []string
	for _, f := range strings.Fields(item[strings.Index(item, "param1="):]) {
		if k, v, ok := strings.Cut(f, "="); ok && strings.HasPrefix(k, "param") {
			argv = append(argv, v)
		}
	}
	r.g.mac = nil
	if res := r.run(argv...); res.code != 0 || !strings.Contains(res.stdout, "session drive build") {
		t.Fatalf("click %q: %+v", argv, res)
	}
	cs, _ := spool.ListCommands(spool.Dir(mr.stateDir))
	if len(cs) != 1 {
		t.Fatalf("%d commands after the click", len(cs))
	}
	if c, err := spool.ReadCommand(cs[0]); err != nil || c.Cmd != spool.CmdSeen || c.Banner != s.Banner {
		t.Errorf("click asked %+v %v", c, err)
	}
}

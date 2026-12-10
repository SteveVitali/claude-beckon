package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// userSystemd is a fake `systemctl --user`: the unit's active and enabled
// states, and every call. Nothing here reaches the real systemctl.
type userSystemd struct {
	active, enabled string
	pid             int
	calls           []string
	fail            string // a verb that fails
}

func (u *userSystemd) run(args ...string) ([]byte, error) {
	if len(args) < 2 || args[1] != "show-environment" { // the probe is not recorded
		u.calls = append(u.calls, strings.Join(args, " "))
	}
	if args[0] != "--user" {
		return nil, errors.New("not --user")
	}
	verb := args[1]
	if verb == u.fail {
		return []byte("Failed to connect to bus: No medium found"), errors.New("exit status 1")
	}
	switch verb {
	case "show":
		return []byte("ActiveState=" + u.active + "\nUnitFileState=" + u.enabled + "\nMainPID=" + strconv.Itoa(u.pid) + "\n"), nil
	case "enable":
		u.enabled = "enabled"
	case "start", "restart":
		u.active, u.pid = "active", u.pid+100
	case "stop":
		u.active, u.pid = "inactive", 0
	case "disable":
		u.enabled = "disabled"
		if len(args) > 2 && args[2] == "--now" {
			u.active, u.pid = "inactive", 0
		}
	}
	return nil, nil
}

func newUnitService(t *testing.T) (Service, *userSystemd) {
	u := &userSystemd{active: "inactive", enabled: "not-found"}
	home := filepath.Join(t.TempDir(), "a home")
	return Service{GOOS: "linux", Home: home, Exe: "/home/a b/.local/bin/claude-beckon", StateDir: home + "/state",
		Env: map[string]string{"CLAUDE_BECKON_STATE_DIR": home + "/50%/state"}, Systemctl: u.run}, u
}

// REQ-PL-2 / REQ-CL-7 step 4 on Linux: init writes the systemd user unit,
// enables and starts it; a second run changes nothing; a changed unit
// restarts the daemon; uninstall stops, disables and removes it; dry runs
// touch nothing.
func TestSystemdUnitInstallUninstall(t *testing.T) {
	s, u := newUnitService(t)
	if r := s.Install(doctor.Options{DryRun: true}); r.Worst() != doctor.Changed || exists(s.UnitPath()) || len(u.calls) != 1 {
		t.Fatalf("dry run: %+v %q", r, u.calls)
	}
	if f := s.Check(); f[0].Status != doctor.Warn || !strings.Contains(f[0].Evidence, "not installed") {
		t.Errorf("doctor before init: %+v", f[0])
	}
	r := s.Install(doctor.Options{})
	if r.Worst() != doctor.Changed || u.active != "active" || u.enabled != "enabled" {
		t.Fatalf("install: %+v %q", r, u.calls)
	}
	if want := []string{"--user show --property=ActiveState,UnitFileState,MainPID " + Unit, "--user daemon-reload",
		"--user enable " + Unit, "--user start " + Unit}; strings.Join(u.calls[2:], "|") != strings.Join(want, "|") {
		t.Errorf("install calls %q", u.calls[2:])
	}
	if got := s.UnitPath(); got != filepath.Join(s.Home, ".config", "systemd", "user", "claude-beckon.service") {
		t.Errorf("unit path %s", got)
	}
	if f := s.Check(); f[0].Status != doctor.OK || !strings.Contains(f[0].Evidence, "active and enabled") {
		t.Errorf("doctor after init: %+v", f[0])
	}
	if l := s.Labels(); len(l) != 1 || l[0].Label != Unit || !l[0].Installed || !l[0].Loaded || l[0].PID != 100 {
		t.Errorf("labels %+v", l)
	}
	u.calls = nil
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Unchanged || len(u.calls) != 1 {
		t.Errorf("second install: %+v %q", r, u.calls)
	}
	// an upgrade moved the binary: doctor says so, init rewrites and restarts
	s.Exe = "/usr/local/bin/claude-beckon"
	if f := s.Check(); f[0].Status != doctor.Warn || !strings.Contains(f[0].Evidence, "differs") {
		t.Errorf("doctor with a stale unit: %+v", f[0])
	}
	u.calls = nil
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Changed || !strings.Contains(strings.Join(u.calls, "|"), "--user restart "+Unit) {
		t.Errorf("install over a stale unit: %+v %q", r, u.calls)
	}
	u.calls = nil
	if r := s.Uninstall(doctor.Options{DryRun: true}); r.Worst() != doctor.Changed || !exists(s.UnitPath()) || len(u.calls) != 1 {
		t.Errorf("dry-run uninstall: %+v %q", r, u.calls)
	}
	if r := s.Uninstall(doctor.Options{}); r.Worst() != doctor.Changed || exists(s.UnitPath()) || u.active != "inactive" ||
		u.enabled != "disabled" || !strings.Contains(strings.Join(u.calls, "|"), "--user disable --now "+Unit+"|--user daemon-reload") {
		t.Errorf("uninstall: %+v %q", r, u.calls)
	}
	if r := s.Uninstall(doctor.Options{}); r.Worst() != doctor.Unchanged {
		t.Errorf("second uninstall: %+v", r)
	}
	// XDG_CONFIG_HOME, as init passes it into the unit, moves the file
	s.Env["XDG_CONFIG_HOME"] = filepath.Join(s.Home, "cfg")
	if got := s.UnitPath(); got != filepath.Join(s.Home, "cfg", "systemd", "user", Unit) {
		t.Errorf("unit path with XDG_CONFIG_HOME: %s", got)
	}
}

// daemon start / stop / doctor --fix's restart on Linux.
func TestSystemdUnitStartStop(t *testing.T) {
	s, u := newUnitService(t)
	if _, err := s.Start(); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("start before init: %v", err)
	}
	s.Install(doctor.Options{})
	if _, err := s.Restart(); err != nil {
		t.Errorf("restart: %v", err)
	}
	if stopped, err := s.Stop(); !stopped || err != nil || u.active != "inactive" {
		t.Errorf("stop: %v %v", stopped, err)
	}
	if stopped, err := s.Stop(); stopped || err != nil {
		t.Errorf("stop when stopped: %v %v", stopped, err)
	}
	if _, err := s.Restart(); err == nil {
		t.Error("restarted a daemon the service does not run")
	}
	if f := s.Check(); f[0].Status != doctor.Warn || !strings.Contains(f[0].Evidence, "daemon start") {
		t.Errorf("doctor with the unit stopped: %+v", f[0])
	}
	if msg, err := s.Start(); err != nil || msg != "started "+Unit || u.active != "active" {
		t.Errorf("start: %q %v", msg, err)
	}
	u.fail = "start"
	u.active = "failed"
	if _, err := s.Start(); err == nil || !strings.Contains(err.Error(), "Failed to connect to bus") {
		t.Errorf("a failing systemctl: %v", err)
	}
	u.fail = "enable"
	os.Remove(s.UnitPath())
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Failed {
		t.Errorf("install with a failing systemctl: %+v", r)
	}
	// systemctl without a user manager (WSL, a container): skipped, nothing
	// written, the way to run the daemon said
	u.fail = "show-environment"
	os.Remove(s.UnitPath())
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Skipped || exists(s.UnitPath()) ||
		!strings.Contains(r.Actions[0].Text, "no systemd user manager (systemctl --user: Failed to connect to bus") ||
		!strings.Contains(r.Actions[0].Text, "daemon run") {
		t.Errorf("install without a user manager: %+v", r)
	}
	if r := s.Uninstall(doctor.Options{}); r.Worst() != doctor.Skipped {
		t.Errorf("uninstall without a user manager: %+v", r)
	}
}

// The unit quotes what it embeds: systemd reads %, $, quotes and
// backslashes, and a path may hold spaces.
func TestSystemdUnitQuoting(t *testing.T) {
	s, _ := newUnitService(t)
	s.Exe = `/home/a b/$x/100%/"q"\bin/claude-beckon`
	unit := string(s.UnitFile())
	for _, want := range []string{
		`ExecStart="/home/a b/$$x/100%%/\"q\"\\bin/claude-beckon" daemon run`,
		`Environment="CLAUDE_BECKON_STATE_DIR=` + s.Home + `/50%%/state"`,
		"Restart=on-failure", "RestartPreventExitStatus=2", "WantedBy=default.target",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("unit lacks %s:\n%s", want, unit)
		}
	}
	if strings.Count(unit, "Environment=\"PATH=") != 1 {
		t.Errorf("unit PATH:\n%s", unit)
	}
}

// IsUnit names the units that run this daemon: init's, or another service
// manager's for the same formula (Homebrew's on Linux), never a terminal's.
func TestIsUnit(t *testing.T) {
	for name, want := range map[string]bool{
		Unit: true, "homebrew.claude-beckon.service": true, "sh.brew.claude-beckon.service": true,
		"": false, "gnome-terminal-server.service": false, "xclaude-beckon.service": false,
		"claude-beckon.scope": false, "session-3.scope": false, "a/b.claude-beckon.service": false,
	} {
		if got := IsUnit(name); got != want {
			t.Errorf("IsUnit(%q) = %v", name, got)
		}
	}
}

// REQ-CL-8 / REQ-F-9 on Linux (CAP.1 seam S5, ADR-027): while another service
// manager's unit (Homebrew's homebrew.claude-beckon.service) runs the daemon,
// doctor says so instead of advising init, init declines its own unit,
// `daemon stop` refuses to signal it, and the two-services and
// last-ran-elsewhere cases name the unit to act on.
func TestSystemdForeignUnit(t *testing.T) {
	const brew = "homebrew.claude-beckon.service"
	s, u := newUnitService(t)
	os.MkdirAll(s.StateDir, 0o700)
	lock, err := Acquire(filepath.Join(s.StateDir, LockName), Holder{PID: 3191, Service: brew})
	if err != nil {
		t.Fatal(err)
	}
	f := s.Check()
	if f[0].Status != doctor.OK || !strings.Contains(f[0].Evidence, brew+" runs the daemon (pid 3191)") ||
		strings.Contains(f[0].Evidence, "claude-beckon init") {
		t.Errorf("doctor under %s: %+v", brew, f[0])
	}
	u.calls = nil
	r := s.Install(doctor.Options{})
	if r.Worst() != doctor.Skipped || exists(s.UnitPath()) || len(u.calls) != 0 ||
		!strings.Contains(r.Actions[0].Text, brew+" runs the daemon (pid 3191), so "+Unit+" is not installed") {
		t.Errorf("init under %s: %+v %q", brew, r, u.calls)
	}
	if stopped, err := s.Stop(); stopped || !errors.Is(err, ErrForeignUnit) || !strings.Contains(err.Error(), "systemctl --user stop "+brew) {
		t.Errorf("stop under %s: %v %v", brew, stopped, err)
	}
	if _, err := s.Restart(); !errors.Is(err, ErrForeignUnit) || !strings.Contains(err.Error(), "brew services restart claude-beckon") {
		t.Errorf("restart under %s: %v", brew, err)
	}
	// both: init's unit installed (refused by the lock) beside the other
	writeFile(s.UnitPath(), s.UnitFile(), 0o644)
	u.active, u.enabled = "failed", "enabled"
	if f := s.Check(); f[0].Status != doctor.Warn || !strings.Contains(f[0].Evidence, "two services run the daemon: "+brew) {
		t.Errorf("doctor with both units: %+v", f[0])
	}
	os.Remove(s.UnitPath())
	// no daemon now; the last one ran under the other unit: restart that
	lock.Release()
	if err := store.Write(store.Path(s.StateDir), &store.Snapshot{Daemon: store.Daemon{PID: 3191, Service: brew}}); err != nil {
		t.Fatal(err)
	}
	// its unit file gone (`brew services stop` removes it): init is the way again
	if f := s.Check(); f[0].Status != doctor.Warn || !strings.Contains(f[0].Evidence, Unit+" is not installed; run `claude-beckon init`") {
		t.Errorf("doctor after %s was removed: %+v", brew, f[0])
	}
	if r := s.Install(doctor.Options{DryRun: true}); r.Worst() != doctor.Changed {
		t.Errorf("init after %s was removed: %+v", brew, r)
	}
	// its unit file still installed (the daemon died, or was stopped by
	// systemctl): restart that unit, and init (or doctor --fix) adds no other
	writeFile(filepath.Join(filepath.Dir(s.UnitPath()), brew), []byte("[Service]\n"), 0o644)
	if f := s.Check(); f[0].Status != doctor.Warn || !strings.Contains(f[0].Evidence, "the last one ran under "+brew) ||
		!strings.Contains(f[0].Evidence, "systemctl --user start "+brew) {
		t.Errorf("doctor after %s stopped: %+v", brew, f[0])
	}
	u.calls = nil
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Skipped || exists(s.UnitPath()) || len(u.calls) != 0 ||
		!strings.Contains(r.Actions[0].Text, brew+" ran the last daemon and is still installed") {
		t.Errorf("init after %s stopped: %+v %q", brew, r, u.calls)
	}
	os.Remove(filepath.Join(filepath.Dir(s.UnitPath()), brew))
	// a daemon run by hand (no unit) is not another service manager's
	lock, err = Acquire(filepath.Join(s.StateDir, LockName), Holder{PID: 77})
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	store.Write(store.Path(s.StateDir), &store.Snapshot{Daemon: store.Daemon{PID: 77}})
	if f := s.Check(); f[0].Status != doctor.Warn || !strings.Contains(f[0].Evidence, Unit+" is not installed; run `claude-beckon init`") {
		t.Errorf("doctor with a hand-run daemon: %+v", f[0])
	}
	if r := s.Install(doctor.Options{DryRun: true}); r.Worst() != doctor.Changed {
		t.Errorf("init beside a hand-run daemon: %+v", r)
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// userSystemd is a fake `systemctl --user` for one unit: nothing in these
// tests reaches the real systemd.
type userSystemd struct {
	mu              sync.Mutex
	active, enabled string
	calls           []string
}

func newUserSystemd() *userSystemd { return &userSystemd{active: "inactive", enabled: "not-found"} }

func (u *userSystemd) run(args ...string) ([]byte, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.calls = append(u.calls, strings.Join(args, " "))
	if len(args) < 2 || args[0] != "--user" {
		return nil, errors.New("not --user")
	}
	switch args[1] {
	case "show":
		return []byte("ActiveState=" + u.active + "\nUnitFileState=" + u.enabled + "\nMainPID=0\n"), nil
	case "enable":
		u.enabled = "enabled"
	case "start", "restart":
		u.active = "active"
	case "stop":
		u.active = "inactive"
	case "disable":
		u.enabled, u.active = "disabled", "inactive"
	}
	return nil, nil
}

// linuxRig is a Linux machine in a throwaway HOME: notify-send, tmux and the
// cgroup file are stand-ins, systemd is fake, the session bus absent, and a
// click is recorded instead of run.
type linuxRig struct {
	g        *globals
	env      map[string]string
	home     string
	stateDir string
	ns, tmux *shim.Shim
	sd       *userSystemd
	mu       sync.Mutex
	clicked  []string
}

func newLinuxRig(t *testing.T, notifySendVersion string) *linuxRig {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	bin := filepath.Join(root, "bin")
	os.MkdirAll(bin, 0o755)
	r := &linuxRig{home: filepath.Join(root, "a home"), ns: shim.New(t, bin, "notify-send"), tmux: shim.New(t, bin, "tmux"),
		sd: newUserSystemd()}
	r.ns.Answer("--version", "notify-send "+notifySendVersion+"\n", 0)
	r.stateDir = filepath.Join(r.home, ".local", "state", "claude-beckon")
	r.env = map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=" + filepath.Join(root, "no-bus")}
	cgroup := filepath.Join(root, "cgroup")
	os.WriteFile(cgroup, []byte("0::/user.slice/user-1000.slice/user@1000.service/app.slice/"+daemon.Unit+"\n"), 0o600)
	now := time.Now()
	r.g = &globals{env: func(k string) (string, bool) { v, ok := r.env[k]; return v, ok }, home: r.home, goos: "linux",
		exe: "/home/a b/.local/bin/claude-beckon", now: func() time.Time { return now }, systemctl: r.sd.run,
		linux: &linuxTools{notifySend: []string{filepath.Join(bin, "none"), r.ns.Path},
			apps: focus.Apps{Bins: map[string][]string{focus.Tmux: {r.tmux.Path}}}, cgroup: cgroup},
		click: func(key string) { r.mu.Lock(); r.clicked = append(r.clicked, key); r.mu.Unlock() },
		self:  func() ([]int, string) { return []int{4242}, "/dev/pts/3" }}
	return r
}

func (r *linuxRig) run(args ...string) result {
	var out, errOut bytes.Buffer
	code := runWith(r.g, args, strings.NewReader(""), &out, &errOut)
	return result{code, out.String(), errOut.String()}
}

func (r *linuxRig) clicks() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.clicked)
}

const firstNSArg = "--app-name=claude-beckon"

// REQ-C-9 / REQ-C-1: on Linux the adapter is D-Bus on the session bus, or
// notify-send with notifier.linux = "notify-send"; nothing without the Linux
// tools or with NO_NOTIFY. The daemon's D-Bus adapter clicks through focus
// and keeps its ids in the state dir; its label is the systemd unit.
func TestLinuxDelivery(t *testing.T) {
	r := newLinuxRig(t, "0.8.3")
	cfg, _ := r.g.loadConfig()
	if d, ok := r.g.delivery(cfg, r.g.exe).(*notify.DBus); !ok || d.Addr != r.env["DBUS_SESSION_BUS_ADDRESS"] || d.OnClick != nil {
		t.Errorf("default: %#v", r.g.delivery(cfg, r.g.exe))
	}
	cfg.Notifier.Linux = "notify-send"
	if n, ok := r.g.delivery(cfg, r.g.exe).(*notify.NotifySend); !ok || n.Path != r.ns.Path {
		t.Errorf("notifier.linux = notify-send: %#v", r.g.delivery(cfg, r.g.exe))
	}
	cfg.NoNotify = true
	if _, ok := r.g.delivery(cfg, r.g.exe).(notify.None); !ok {
		t.Error("NO_NOTIFY")
	}
	cfg.NoNotify = false
	lt := r.g.linux
	r.g.linux = nil
	if _, ok := r.g.delivery(cfg, r.g.exe).(notify.None); !ok {
		t.Error("no Linux tools: nothing posts")
	}
	r.g.linux = lt
	o := r.g.daemonOptions(r.g.exe, io.Discard)
	d, ok := o.Notifier.(*notify.DBus)
	if !ok || d.OnClick == nil || d.IDFile != filepath.Join(r.stateDir, notify.IDFileName) || o.Service != daemon.Unit {
		t.Fatalf("daemon options: %#v service %q", o.Notifier, o.Service)
	}
	d.OnClick("beckon.0123456789ab")
	if c := r.clicks(); !reflect.DeepEqual(c, []string{"beckon.0123456789ab"}) {
		t.Errorf("the daemon's click ran %v", c)
	}
	os.WriteFile(r.g.linux.cgroup, []byte("0::/user.slice/session-2.scope\n"), 0o600)
	if o := r.g.daemonOptions(r.g.exe, io.Discard); o.Service != "" {
		t.Errorf("run by hand, label %q", o.Service)
	}
}

// D-T9-1 / REQ-AR-10 on Linux: with the daemon down, hook-post posts the
// session's banner through notify-send — the D-Bus adapter needs the daemon —
// with the click action (libnotify ≥ 0.7.10), waits for the click and runs
// the session's focus.
func TestHookPostDegradedLinux(t *testing.T) {
	r := newDegradedRig(t)
	r.g.goos, r.g.notifier = "linux", nil
	ns := shim.New(t, "", "notify-send")
	ns.Answer("--version", "notify-send 0.8.3\n", 0)
	ns.Answer(firstNSArg, "default\n", 0)
	ns.Sleep(firstNSArg, "0.6") // clicked after the post returned: hook-post must wait for it
	r.g.linux = &linuxTools{notifySend: []string{ns.Path}}
	var clicked []string
	r.g.click = func(k string) { clicked = append(clicked, k) }
	r.event(t, 0, i1(t, 3))
	name := r.event(t, time.Second, i1(t, 5))
	key := state.BannerKey(state.Key(r.cfgDir, 4242, r.start))
	// the daemon's banner for this session, kept by its D-Bus adapter: with
	// no session bus to check it against, it is not replaced (another
	// server's id would name another application's banner)
	os.WriteFile(notify.IDFilePath(r.stateDir), []byte(`{"bus":"g","server":":1.0","ids":{"`+key+`":77}}`), 0o600)
	r.g.hookPost(name)
	want := []string{firstNSArg, "--urgency=normal", "--hint=string:sound-name:message-new-instant", "--action=default=Open session",
		"--wait", "--", "[x] proj", "Needs your permission · Bash\ntouch perm-test.txt"}
	if calls := ns.CallsOf(firstNSArg); len(calls) != 1 || !reflect.DeepEqual(calls[0], want) {
		t.Errorf("notify-send argv:\n got %q\nwant %q", calls, want)
	}
	if !reflect.DeepEqual(clicked, []string{key}) {
		t.Errorf("clicks %v, want %s", clicked, key)
	}
	log, _ := os.ReadFile(filepath.Join(r.stateDir, "events.log"))
	if !bytes.Contains(log, []byte(`"reason":"degraded mode: the daemon is down"`)) {
		t.Errorf("events.log: %s", log)
	}
	// libnotify before 0.7.10: a plain banner, no click to wait for
	ns.Answer("--version", "notify-send 0.7.9\n", 0)
	r2 := newDegradedRig(t)
	r2.g.goos, r2.g.notifier, r2.g.linux, r2.g.click = "linux", nil, &linuxTools{notifySend: []string{ns.Path}}, r.g.click
	r2.event(t, 0, i1(t, 3))
	key2 := state.BannerKey(state.Key(r2.cfgDir, 4242, r2.start))
	os.WriteFile(notify.IDFilePath(r2.stateDir), []byte(`{"`+key2+`":77}`), 0o600) // no --replace-id before 0.8
	r2.g.hookPost(r2.event(t, time.Second, i1(t, 5)))
	if calls := ns.CallsOf(firstNSArg); len(calls) != 2 || slices.Contains(calls[1], "--wait") ||
		slices.ContainsFunc(calls[1], func(a string) bool { return strings.HasPrefix(a, "--replace-id") }) {
		t.Errorf("old notify-send argv %q", calls)
	}
	// no notify-send: the decision says why
	r3 := newDegradedRig(t)
	r3.g.goos, r3.g.notifier, r3.g.linux = "linux", nil, &linuxTools{}
	r3.event(t, 0, i1(t, 3))
	r3.g.hookPost(r3.event(t, time.Second, i1(t, 5)))
	if log, _ := os.ReadFile(filepath.Join(r3.stateDir, "events.log")); !bytes.Contains(log, []byte("notify-send is not installed")) {
		t.Errorf("events.log without notify-send: %s", log)
	}
}

// A click runs `<exe> focus --banner <key>` by absolute path, and only for a
// key that is one of beckon's (REQ-C-3, REQ-AR-12).
func TestClickFocusRunsFocus(t *testing.T) {
	exe := shim.New(t, "", "claude-beckon")
	g := &globals{}
	click := g.clickFocus(exe.Path)
	click("beckon.0123456789ab")
	click("--help")
	click("beckon.0123456789ab; rm -rf ~")
	if a := exe.Argvs(); !reflect.DeepEqual(a, [][]string{{"focus", "--banner", "beckon.0123456789ab"}}) {
		t.Errorf("clicks ran %q", a)
	}
}

// notify --test on Linux posts the sample banner and, when it is clicked,
// runs the same focus a real banner's click runs; a notify-send without
// actions is reported.
func TestLinuxNotifyTest(t *testing.T) {
	defer func(w time.Duration) { testWait = w }(testWait)
	testWait = 5 * time.Second
	r := newLinuxRig(t, "0.8.3")
	r.env[config.EnvNotifier] = "notify-send"
	r.ns.Answer(firstNSArg, "default\n", 0)
	res := r.run("notify", "--test")
	if res.code != 0 || !strings.Contains(res.stdout, "posted a test banner through notify-send") ||
		!strings.Contains(res.stdout, "clicked: bringing you to this terminal") {
		t.Fatalf("notify --test: %+v", res)
	}
	want := state.TestBannerKey("tty:/dev/pts/3")
	if c := r.clicks(); !reflect.DeepEqual(c, []string{want}) {
		t.Errorf("clicks %v, want %s", c, want)
	}
	if a := r.ns.CallsOf(firstNSArg); len(a) != 1 || a[0][len(a[0])-2] != "claude-beckon test" {
		t.Errorf("argv %q", a)
	}
	testWait = 300 * time.Millisecond
	r.ns.Answer(firstNSArg, "", 0)
	if res := r.run("notify", "--test"); res.code != 0 || !strings.Contains(res.stdout, "not clicked within 300ms") {
		t.Errorf("unclicked: %+v", res)
	}
	old := newLinuxRig(t, "0.7.9")
	old.env[config.EnvNotifier] = "notify-send"
	if res := old.run("notify", "--test"); res.code != exitFailure || !strings.Contains(res.stdout, notify.ProblemOldNotifySend) {
		t.Errorf("old notify-send: %+v", res)
	}
	// D-Bus without a bus: the post fails and says so
	if res := newLinuxRig(t, "0.8.3").run("notify", "--test"); res.code == 0 || !strings.Contains(res.stderr, "session bus") {
		t.Errorf("no bus: %+v", res)
	}
}

// REQ-PL-2 / REQ-CL-7 step 4: init installs the systemd user unit, doctor
// reports it and the Linux notifier and focus rows, --fix starts a stopped
// unit, daemon stop/start drive it, and uninstall removes it.
func TestInitInstallsTheSystemdUnit(t *testing.T) {
	r := newLinuxRig(t, "0.8.3")
	unit := filepath.Join(r.home, ".config", "systemd", "user", daemon.Unit)
	if res := r.run("init", "--dry-run"); res.code != 0 || exists(unit) || !strings.Contains(res.stdout, "would write it, enable it and start it") {
		t.Fatalf("dry run: %+v", res)
	}
	if res := r.run("init"); res.code != 0 || !exists(unit) || r.sd.active != "active" || r.sd.enabled != "enabled" {
		t.Fatalf("init: %+v %q", res, r.sd.calls)
	}
	b, _ := os.ReadFile(unit)
	if !strings.Contains(string(b), `ExecStart="/home/a b/.local/bin/claude-beckon" daemon run`) {
		t.Errorf("unit:\n%s", b)
	}
	var d doctorJSON
	json.Unmarshal([]byte(r.run("doctor", "--json").stdout), &d)
	for check, want := range map[string]string{"daemon service": "ok", "notifier": "FAIL", "notifier fallback": "ok",
		"focus adapters": "ok"} {
		if got := statusOf(d, check); !strings.HasPrefix(got, want) {
			t.Errorf("doctor %s = %q, want %s", check, got, want)
		}
	}
	r.sd.active = "failed"
	res := r.run("doctor", "--fix")
	if !slices.Contains(r.sd.calls, "--user start "+daemon.Unit) || !strings.Contains(res.stdout, "started "+daemon.Unit) {
		t.Errorf("doctor --fix with the unit failed: %q\n%s", r.sd.calls, res.stdout)
	}
	if res := r.run("daemon", "stop"); res.code != 0 || r.sd.active != "inactive" {
		t.Errorf("daemon stop: %+v", res)
	}
	if res := r.run("daemon", "start"); res.code != 0 || r.sd.active != "active" {
		t.Errorf("daemon start: %+v", res)
	}
	if res := r.run("uninstall"); res.code != 0 || exists(unit) || r.sd.enabled != "disabled" {
		t.Errorf("uninstall: %+v", res)
	}
}

// focus on Linux goes through the Linux adapters (here tmux), records the
// result for doctor, and never raises a window.
func TestFocusOnLinux(t *testing.T) {
	r := newLinuxRig(t, "0.8.3")
	r.tmux.Answer("-S", "/dev/pts/9\n5 0 /dev/pts/4\n", 0)
	s := state.Session{Key: "/c:77:1", Banner: state.BannerKey("/c:77:1"), PID: 77, Name: "linux-session", State: state.Blocked,
		Kind: agent.Interactive, Terminal: &state.Terminal{TTY: "/dev/pts/9",
			Env: map[string]string{"TMUX": "/tmp/tmux-1000/default,99,0", "TMUX_PANE": "%2"}}}
	os.MkdirAll(r.stateDir, 0o700)
	store.Write(store.Path(r.stateDir), &store.Snapshot{Written: time.Now(), Sessions: []state.Session{s}})
	os.WriteFile(filepath.Join(r.stateDir, store.HeartbeatName), nil, 0o600) // a running daemon
	res := r.run("focus", "--banner", s.Banner)
	if res.code != 0 || !strings.Contains(res.stdout, "pane (tmux)") {
		t.Fatalf("focus: %+v", res)
	}
	if a := r.tmux.Argvs(); len(a) != 2 || !slices.Contains(a[1], "switch-client") {
		t.Errorf("tmux %q", a)
	}
	var d doctorJSON
	json.Unmarshal([]byte(r.run("doctor", "--json").stdout), &d)
	if !slices.ContainsFunc(d.Checks, func(f doctor.Finding) bool {
		return f.Check == "focus last" && strings.Contains(f.Evidence, "pane (tmux)")
	}) {
		t.Errorf("doctor's last focus: %+v", d.Checks)
	}
}

// REQ-PL-2 (CAP.1 seam S4): on Linux `daemon status` reports the systemd user
// unit's real state, never launchd's; elsewhere it says there is no service.
func TestLinuxDaemonStatus(t *testing.T) {
	r := newLinuxRig(t, "0.8.3")
	if res := r.run("daemon", "status"); res.code != 0 || res.stdout != "daemon: not running\nservice "+daemon.Unit+": not installed\n" {
		t.Errorf("before init: %+v", res)
	}
	r.run("init")
	if res := r.run("daemon", "status"); res.code != 0 || !strings.Contains(res.stdout, "service "+daemon.Unit+": active\n") {
		t.Errorf("after init: %+v", res)
	}
	r.sd.active = "failed"
	if res := r.run("daemon", "status"); res.code != 0 || !strings.Contains(res.stdout, "service "+daemon.Unit+": installed, not active\n") {
		t.Errorf("unit failed: %+v", res)
	}
	for _, c := range []struct {
		goos string
		l    daemon.LabelStatus
		want string
	}{
		{"linux", daemon.LabelStatus{Installed: true, Loaded: true, PID: 31}, "active, pid 31"},
		{"darwin", daemon.LabelStatus{Installed: true, Loaded: true, PID: 31}, "loaded, pid 31"},
		{"darwin", daemon.LabelStatus{Installed: true}, "installed, not loaded"},
		{"windows", daemon.LabelStatus{}, "no daemon service on windows"},
	} {
		if got := serviceState(c.goos, c.l); got != c.want {
			t.Errorf("serviceState(%s, %+v) = %q, want %q", c.goos, c.l, got, c.want)
		}
	}
}

// `daemon stop` under Homebrew's unit is refused (exit 2, REQ-CL-6) with the
// command that stops it, and signals nothing (ADR-027).
func TestLinuxDaemonStopUnderHomebrew(t *testing.T) {
	const brew = "homebrew.claude-beckon.service"
	r := newLinuxRig(t, "0.8.3")
	os.MkdirAll(r.stateDir, 0o700)
	lock, err := daemon.Acquire(filepath.Join(r.stateDir, daemon.LockName), daemon.Holder{PID: 3191, Service: brew})
	if err != nil {
		t.Fatal(err)
	}
	res := r.run("daemon", "stop")
	if res.code != 2 || !strings.Contains(res.stderr, "systemctl --user stop "+brew) || !strings.Contains(res.stderr, "brew services stop claude-beckon") {
		t.Errorf("daemon stop under %s: %+v", brew, res)
	}
	// its daemon gone, its unit still installed: doctor --fix neither
	// installs nor starts init's unit beside it
	lock.Release()
	if err := store.Write(store.Path(r.stateDir), &store.Snapshot{Daemon: store.Daemon{PID: 3191, Service: brew}}); err != nil {
		t.Fatal(err)
	}
	units := filepath.Join(r.home, ".config", "systemd", "user")
	os.MkdirAll(units, 0o755)
	os.WriteFile(filepath.Join(units, brew), []byte("[Service]\n"), 0o644)
	r.sd.calls = nil
	res = r.run("doctor", "--fix")
	for _, c := range r.sd.calls {
		if strings.Contains(c, "start") || strings.Contains(c, "enable") {
			t.Errorf("doctor --fix ran systemctl %s", c)
		}
	}
	if _, err := os.Stat(filepath.Join(units, daemon.Unit)); err == nil || !strings.Contains(res.stdout, brew+" ran the last daemon and is still installed") ||
		strings.Contains(res.stdout, "start the daemon:") {
		t.Errorf("doctor --fix after %s stopped: unit file %v\n%s%s", brew, err, res.stdout, res.stderr)
	}
}

// The daemon's lock names the claude-beckon unit that started it, init's or
// Homebrew's (ADR-027), from its cgroup; a terminal's cgroup names none.
func TestServiceUnitFromCgroup(t *testing.T) {
	dir := t.TempDir()
	for line, want := range map[string]string{
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/" + daemon.Unit:                       daemon.Unit,
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/homebrew.claude-beckon.service":       "homebrew.claude-beckon.service",
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/gnome-terminal-server.service":        "",
		"0::/user.slice/user-1000.slice/session-3.scope":                                                  "",
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/app-org.gnome.Terminal.slice/x.scope": "",
	} {
		f := filepath.Join(dir, "cgroup")
		os.WriteFile(f, []byte(line+"\n"), 0o600)
		if got := serviceUnit(f); got != want {
			t.Errorf("serviceUnit(%s) = %q, want %q", line, got, want)
		}
	}
	if got := serviceUnit(filepath.Join(dir, "none")); got != "" {
		t.Errorf("no cgroup file: %q", got)
	}
}

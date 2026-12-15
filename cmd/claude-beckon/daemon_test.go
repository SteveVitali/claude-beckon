package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// launchd is a fake launchctl: which labels are loaded, and every call.
type launchd struct {
	loaded map[string]int
	calls  []string
}

func newLaunchd() *launchd { return &launchd{loaded: map[string]int{}} }

func (l *launchd) run(args ...string) ([]byte, error) {
	l.calls = append(l.calls, strings.Join(args, " "))
	label := func(i int) string { return args[i][strings.LastIndex(args[i], "/")+1:] }
	switch args[0] {
	case "print":
		pid, ok := l.loaded[label(1)]
		if !ok {
			return []byte("Could not find service"), errors.New("exit status 113")
		}
		return []byte("\tpid = " + strconv.Itoa(pid) + "\n"), nil
	case "bootstrap":
		l.loaded[daemon.Label] = 900
	case "bootout":
		delete(l.loaded, label(1))
	case "kickstart":
		l.loaded[label(len(args)-1)] = 901
	}
	return nil, nil
}

// cliBox runs the CLI with a fake launchd in a throwaway HOME.
type cliBox struct {
	t       *testing.T
	home    string
	env     map[string]string
	ld      *launchd
	signals []int
}

func newCLIBox(t *testing.T) *cliBox {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(root, "a home")
	return &cliBox{t: t, home: home, env: map[string]string{}, ld: newLaunchd()}
}

func (c *cliBox) globals() *globals {
	return &globals{env: func(k string) (string, bool) { v, ok := c.env[k]; return v, ok }, home: c.home, goos: "darwin",
		exe: "/opt/homebrew/bin/claude-beckon", launchctl: c.ld.run, uid: 501,
		signal: func(pid int) error { c.signals = append(c.signals, pid); return nil }}
}

func (c *cliBox) run(args ...string) result {
	c.t.Helper()
	var out, errOut bytes.Buffer
	code := runWith(c.globals(), args, strings.NewReader(""), &out, &errOut)
	return result{code, out.String(), errOut.String()}
}

func (c *cliBox) stateDir() string {
	return paths.StateDir(func(k string) (string, bool) { v, ok := c.env[k]; return v, ok }, c.home)
}

// holdLock runs a daemon (opened, not looping) on the box's state dir.
func (c *cliBox) holdLock(pid int, service string) *daemon.Daemon {
	c.t.Helper()
	agents := newAgents(agentSpec{home: c.home, env: func(string) (string, bool) { return "", false },
		claude: []claudecode.Option{claudecode.WithClaude("/nonexistent/claude")}})
	d, err := daemon.Open(daemon.Options{StateDir: c.stateDir(), PID: pid, Service: service, Agents: agents,
		LoadConfig: func() (config.Config, config.Report) { return config.Defaults(), config.Report{} }})
	if err != nil {
		c.t.Fatal(err)
	}
	if err := d.Start(context.Background()); err != nil {
		c.t.Fatal(err)
	}
	return d
}

// AC3: `daemon status` reports the daemon and both service labels; a second
// `daemon run` is refused (exit 2) while one holds the lock.
func TestDaemonStatusAndRefusal(t *testing.T) {
	c := newCLIBox(t)
	r := c.run("daemon", "status")
	want := "daemon: not running\nservice " + daemon.Label + ": not installed\nservice " + daemon.BrewLabel + ": not installed\n"
	if r.code != 0 || r.stdout != want {
		t.Fatalf("status, nothing: %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	d := c.holdLock(4242, daemon.BrewLabel)
	defer d.Close()
	c.ld.loaded[daemon.BrewLabel] = 4242
	c.ld.loaded[daemon.Label] = 0
	os.MkdirAll(filepath.Join(c.home, "Library", "LaunchAgents"), 0o755)
	os.WriteFile(filepath.Join(c.home, "Library", "LaunchAgents", daemon.Label+".plist"), nil, 0o644)
	r = c.run("daemon", "status")
	lines := strings.Split(r.stdout, "\n")
	if r.code != 0 || !strings.HasPrefix(lines[0], "daemon: running (pid 4242, service "+daemon.BrewLabel+", heartbeat ") ||
		lines[1] != "service "+daemon.Label+": loaded, not running" || lines[2] != "service "+daemon.BrewLabel+": loaded, pid 4242" {
		t.Errorf("status:\n%s", r.stdout)
	}
	r = c.run("daemon", "status", "--json")
	var st daemonStatusJSON
	if err := json.Unmarshal([]byte(r.stdout), &st); err != nil || !st.Daemon.Running || st.Daemon.PID != 4242 ||
		len(st.Services) != 2 || !st.Services[0].Installed || st.Services[1].PID != 4242 {
		t.Errorf("--json: %v\n%s", err, r.stdout)
	}

	g := c.globals()
	g.daemonCtx = context.Background()
	var out, errOut bytes.Buffer
	code := runWith(g, []string{"daemon", "run"}, strings.NewReader(""), &out, &errOut)
	if code != exitUsage || !strings.Contains(errOut.String(), "another claude-beckon daemon is running (pid 4242, service "+daemon.BrewLabel+")") {
		t.Errorf("second daemon run: exit %d, stderr %q", code, errOut.String())
	}
}

// `daemon run` folds, then stops cleanly when told to.
func TestDaemonRunStops(t *testing.T) {
	c := newCLIBox(t)
	c.env[paths.EnvStateDir] = filepath.Join(c.home, "st ate")
	ctx, cancel := context.WithCancel(context.Background())
	g := c.globals()
	g.daemonCtx = ctx
	done := make(chan int)
	go func() {
		var out, errOut bytes.Buffer
		done <- runWith(g, []string{"daemon", "run"}, strings.NewReader(""), &out, &errOut)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for !daemon.Inspect(c.stateDir(), time.Now()).Running && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if st := daemon.Inspect(c.stateDir(), time.Now()); !st.Running || st.PID != os.Getpid() {
		t.Fatalf("not running: %+v", st)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Errorf("exit %d", code)
	}
	if daemon.Inspect(c.stateDir(), time.Now()).Running {
		t.Error("still holding the lock")
	}
}

// `daemon run` re-wires what a reload changes (REQ-CF-3, ADR-028): the CLI
// hands the daemon its own wiring for the new config.
func TestDaemonRunRewiresOnReload(t *testing.T) {
	c := newCLIBox(t)
	c.env[paths.EnvStateDir] = filepath.Join(c.home, "st ate")
	c.env[config.EnvNoNotify] = "1" // posts nothing; [focus] is re-wired all the same
	cfg := filepath.Join(c.home, "config.toml")
	c.env[paths.EnvConfig] = cfg
	os.MkdirAll(c.home, 0o700)
	os.WriteFile(cfg, []byte("[focus]\napplescript_timeout = \"2s\"\n"), 0o600)
	ctx, cancel := context.WithCancel(context.Background())
	g := c.globals()
	g.daemonCtx = ctx
	done := make(chan int)
	go func() {
		var out, errOut bytes.Buffer
		done <- runWith(g, []string{"daemon", "run"}, strings.NewReader(""), &out, &errOut)
	}()
	defer func() { cancel(); <-done }()
	for end := time.Now().Add(30 * time.Second); !daemon.Inspect(c.stateDir(), time.Now()).Running && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	os.WriteFile(cfg, []byte("[focus]\napplescript_timeout = \"3s\"\n"), 0o600)
	later := time.Now().Add(2 * time.Second)
	os.Chtimes(cfg, later, later)
	log := filepath.Join(c.stateDir(), daemon.EventsLogName)
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if b, _ := os.ReadFile(log); bytes.Contains(b, []byte(`"rewired":"focus"`)) {
			return
		}
	}
	b, _ := os.ReadFile(log)
	t.Errorf("no re-wiring after a [focus] change:\n%s", b)
}

func TestDaemonStartStop(t *testing.T) {
	c := newCLIBox(t)
	if r := c.run("daemon", "start"); r.code != 1 || !strings.Contains(r.stderr, "run `claude-beckon init`") {
		t.Errorf("start, not installed: %+v", r)
	}
	if r := c.run("daemon", "stop"); r.code != 0 || r.stdout != "the daemon is not running\n" {
		t.Errorf("stop, nothing: %+v", r)
	}
	if r := c.run("init"); r.code != 0 || !strings.Contains(r.stdout, "daemon service\n  + ~/Library/LaunchAgents/"+daemon.Label+".plist: installed and loaded") {
		t.Fatalf("init:\n%s%s", r.stdout, r.stderr)
	}
	if r := c.run("daemon", "start"); r.code != 0 || r.stdout != "started "+daemon.Label+"\n" {
		t.Errorf("start: %+v", r)
	}
	if r := c.run("daemon", "stop"); r.code != 0 || r.stdout != "stopped "+daemon.Label+"\n" || len(c.ld.loaded) != 0 {
		t.Errorf("stop: %+v", r)
	}
	c.ld.loaded[daemon.BrewLabel] = 77
	if r := c.run("daemon", "stop"); r.code != exitUsage || !strings.Contains(r.stderr, "brew services stop claude-beckon") {
		t.Errorf("stop under brew: %+v", r)
	}
	delete(c.ld.loaded, daemon.BrewLabel)
	// A daemon run by hand is asked to stop with a signal.
	d := c.holdLock(31337, "")
	defer d.Close()
	if r := c.run("daemon", "start"); r.code != 0 || !strings.Contains(r.stdout, "already running (pid 31337)") {
		t.Errorf("start beside a manual daemon: %+v", r)
	}
	if r := c.run("daemon", "stop"); r.code != 0 || len(c.signals) != 1 || c.signals[0] != 31337 {
		t.Errorf("stop a manual daemon: %+v, signals %v", r, c.signals)
	}
}

// REQ-CL-7 step 4 / REQ-F-9 through init and uninstall: the agent is written
// and loaded once, removed by uninstall, and declined beside brew services.
func TestInitInstallsTheService(t *testing.T) {
	c := newCLIBox(t)
	plist := filepath.Join(c.home, "Library", "LaunchAgents", daemon.Label+".plist")
	if r := c.run("init"); r.code != 0 || !exists(plist) {
		t.Fatalf("init: %+v", r)
	}
	if r := c.run("init"); r.code != 0 || !strings.Contains(r.stdout, "installed and loaded; nothing to change") || !strings.Contains(r.stdout, "Nothing needed changing.") {
		t.Errorf("second init:\n%s", r.stdout)
	}
	if r := c.run("uninstall"); r.code != 0 || exists(plist) || len(c.ld.loaded) != 0 || !strings.Contains(r.stdout, "stopped and removed") {
		t.Errorf("uninstall:\n%s", r.stdout)
	}
	c.ld.loaded[daemon.BrewLabel] = 5
	if r := c.run("init"); r.code != 0 || exists(plist) || !strings.Contains(r.stdout, "Homebrew's service "+daemon.BrewLabel+" runs the daemon") {
		t.Errorf("init beside brew:\n%s", r.stdout)
	}
	if r := c.run("init", "--dry-run"); strings.Contains(strings.Join(c.ld.calls, " "), "bootstrap gui/501 "+plist+" bootstrap") {
		t.Errorf("dry run loaded: %+v", r)
	}
}

// REQ-AR-11: while the daemon is down, status says how many commands wait.
func TestStatusMarksPendingCommands(t *testing.T) {
	b := newBox(t)
	dir := spool.Dir(b.stateDir())
	for i, cmd := range []string{spool.CmdSeen, spool.CmdMute} {
		if _, err := spool.WriteCommand(dir, spool.Command{Cmd: cmd, Banner: "beckon.0123456789ab"}, b.now.Add(time.Duration(i)), 3); err != nil {
			t.Fatal(err)
		}
	}
	r := b.run("status")
	if !strings.HasSuffix(r.stdout, "(daemon not running: computed from the spool and the session registry)\n(2 commands waiting for the daemon to apply)\n") {
		t.Errorf("status:\n%s", r.stdout)
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

const paneUUID = "8BFB0233-0000-4000-8000-000000000001"

// focusRig is macRig with open, ps, claude and claude-as shims, a fake
// notifier, and three sessions: an iTerm2 one, a Terminal.app one and a
// background one in a claude-as profile.
type focusRig struct {
	*macRig
	open, ps, claudeAs *shim.Shim
	fake               *notify.Fake
	it, tm, bg         state.Session
}

func newFocusRig(t *testing.T) *focusRig {
	t.Helper()
	m := newMacRig(t)
	bin := filepath.Dir(m.osa.Path)
	r := &focusRig{macRig: m, open: shim.New(t, bin, "open"), ps: shim.New(t, bin, "ps"),
		claudeAs: shim.New(t, bin, "claude-as"), fake: &notify.Fake{}}
	m.g.notifier = r.fake
	m.g.mac.open, m.g.mac.ps = r.open.Path, r.ps.Path
	m.g.mac.agentOpts = []claudecode.Option{claudecode.WithClaudeAs(r.claudeAs.Path), claudecode.WithClaude("/nonexistent/claude")}
	session := func(key string, pid int, kind agent.SessionKind, st state.Name, term *state.Terminal) state.Session {
		return state.Session{Key: key, Banner: state.BannerKey(key), Agent: claudecode.ID, PID: pid, Kind: kind,
			State: st, Terminal: term, ConfigDir: filepath.Join(m.g.home, ".claude-episteme")}
	}
	r.it = session("/c:101:1", 101, agent.Interactive, state.Blocked, &state.Terminal{TTY: "/dev/ttys023",
		Env: map[string]string{"ITERM_SESSION_ID": "w0t2p1:" + paneUUID, "TERM_PROGRAM": "iTerm.app"}})
	r.it.Name = "beckon build"
	r.tm = session("/c:102:1", 102, agent.Interactive, state.Done, &state.Terminal{TTY: "/dev/ttys031",
		Env: map[string]string{"TERM_PROGRAM": "Apple_Terminal"}})
	r.bg = session("/c:103:1", 103, agent.Background, state.Done, &state.Terminal{TTY: "/dev/ttys025",
		Env: map[string]string{"ITERM_SESSION_ID": "w1t0p5:D1D77A4D-0000-4000-8000-000000000002"}})
	r.bg.Job = "5d705e9a"
	r.writeState(m.g.clock(), r.it, r.tm, r.bg)
	return r
}

// commands are the command files focus spooled.
func (r *focusRig) commands(t *testing.T) []spool.Command {
	t.Helper()
	es, _ := spool.ListCommands(spool.Dir(r.stateDir))
	var out []spool.Command
	for _, e := range es {
		c, err := spool.ReadCommand(e)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, *c)
	}
	return out
}

// A banner click: the session's pane (REQ-D-2), then `seen` through the
// command channel and the banner removed (REQ-CL-4, REQ-D-5), exit 0, and
// the focus recorded for doctor.
func TestFocusBannerClick(t *testing.T) {
	r := newFocusRig(t)
	r.osa.Answer("", "pane\n", 0)
	res := r.run("focus", "--banner", r.it.Banner)
	if res.code != 0 || !strings.Contains(res.stdout, "session beckon build: pane (iterm2)") {
		t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	if got := r.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(focus.ITermFocus, paneUUID, "/dev/ttys023")) {
		t.Errorf("osascript %q", got)
	}
	if cs := r.commands(t); len(cs) != 1 || cs[0].Cmd != spool.CmdSeen || cs[0].Banner != r.it.Banner {
		t.Errorf("commands %+v", cs)
	}
	if calls := r.fake.Calls(); len(calls) != 1 || calls[0].Op != "remove" || calls[0].Banner.Key != r.it.Banner {
		t.Errorf("notifier %+v", calls)
	}
	rec := focus.LoadRecord(r.stateDir)
	if rec.Last == nil || rec.Last.Level != focus.Pane || rec.Last.Selector != "--banner "+r.it.Banner ||
		rec.Scripts[focus.ITerm2].Code != 0 {
		t.Errorf("record %+v", rec)
	}
}

// notify --test's key resolves to the session it was posted for (D-T7-2,
// ADR-017); the test banner goes, the session is marked seen.
func TestFocusTestBannerKey(t *testing.T) {
	r := newFocusRig(t)
	r.osa.Answer("", "tab\n", 0)
	key := state.TestBannerKey(r.tm.Key)
	res := r.run("focus", "--banner", key)
	if res.code != 0 || !strings.Contains(res.stdout, "test banner for session") {
		t.Fatalf("%+v", res)
	}
	if got := r.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(focus.TerminalFocus, "/dev/ttys031")) {
		t.Errorf("osascript %q", got)
	}
	if cs := r.commands(t); len(cs) != 1 || cs[0].Banner != r.tm.Banner {
		t.Errorf("commands %+v", cs)
	}
	// the test banner and the session's own go (the operator is there)
	if calls := r.fake.Calls(); len(calls) != 2 || calls[0].Banner.Key != key || calls[1].Banner.Key != r.tm.Banner {
		t.Errorf("notifier %+v", calls)
	}
	// A terminal with no session: its tty's test key, through the process table.
	r.ps.Answer("", "  600     1 ??  /Applications/iTerm.app/Contents/MacOS/iTerm2\n"+
		" 6100   600 ttys044  -zsh\n", 0)
	r.osa.Answer("", "pane\n", 0)
	res = r.run("focus", "--banner", state.TestBannerKey("tty:/dev/ttys044"))
	if got := r.osa.Argvs(); len(got) != 2 || !slices.Equal(got[1], osa.Argv(focus.ITermFocus, "", "/dev/ttys044")) {
		t.Errorf("tty form: %q\n%s", got, res.stdout)
	}
	if got := r.ps.Argvs(); len(got) == 0 || !slices.Equal(got[0], []string{"-A", "-ww", "-o", "pid=,ppid=,tty=,args="}) {
		t.Errorf("ps %q", got)
	}
	if cs := r.commands(t); len(cs) != 1 {
		t.Errorf("a terminal without a session is marked seen: %+v", cs)
	}
}

// A background session's click opens its attach tab through claude-as in
// the main terminal; the session's hook env is never used (REQ-D-8, REQ-D-9).
func TestFocusBackgroundAttach(t *testing.T) {
	r := newFocusRig(t)
	r.osa.Answer("", "/dev/ttys030\n", 0)
	if res := r.run("focus", "--key", r.bg.Key); res.code != 0 || !strings.Contains(res.stdout, "tab (attach)") {
		t.Fatalf("%+v", res)
	}
	line := "'" + r.claudeAs.Path + "' 'episteme' 'attach' '5d705e9a'"
	if got := r.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(focus.ITermNewTab, line, "")) {
		t.Errorf("osascript %q\nwant line %s", got, line)
	}
}

// --pid and NAME select too; an exited session, or none, brings up the main
// terminal (focus.attach_terminal), and still exits 0
// (REQ-CL-4, REQ-D-17).
func TestFocusSelectorsAndFallback(t *testing.T) {
	r := newFocusRig(t)
	r.osa.Answer("", "pane\n", 0)
	if res := r.run("focus", "--pid", "101"); !strings.Contains(res.stdout, "session beckon build: pane") {
		t.Errorf("--pid: %s", res.stdout)
	}
	n := len(r.fake.Calls())
	if res := r.run("focus", "beckon build"); !strings.Contains(res.stdout, "session beckon build: pane") {
		t.Errorf("NAME: %s", res.stdout)
	}
	// not a click, yet its banner goes now: the daemon may be down
	if calls := r.fake.Calls()[n:]; len(calls) != 1 || calls[0].Op != "remove" || calls[0].Banner.Key != r.it.Banner {
		t.Errorf("NAME: notifier %+v", calls)
	}
	// An exited session of the same name loses to the live one.
	old := r.it
	old.Key, old.Banner, old.State, old.Terminal = "/c:90:1", state.BannerKey("/c:90:1"), state.Exited, &state.Terminal{TTY: "/dev/ttys090"}
	r.writeState(r.g.clock(), old, r.it)
	if res := r.run("focus", "beckon build"); !strings.Contains(res.stdout, "session beckon build: pane") ||
		!slices.Equal(r.osa.Argvs()[len(r.osa.Argvs())-1], osa.Argv(focus.ITermFocus, paneUUID, "/dev/ttys023")) {
		t.Errorf("live over exited: %s", res.stdout)
	}
	es, _ := spool.ListCommands(spool.Dir(r.stateDir))
	for _, e := range es {
		os.Remove(e.Path)
	}
	gone := r.it
	gone.State = state.Exited
	r.writeState(r.g.clock(), gone, r.tm)
	// auto: the only live interactive session runs in Terminal.app
	res := r.run("focus", "--banner", gone.Banner)
	if res.code != 0 || !strings.Contains(res.stdout, "(exited): app (app)") ||
		!slices.Equal(r.open.Argvs()[0], []string{"-b", "com.apple.Terminal"}) {
		t.Errorf("exited: %+v %q", res, r.open.Argvs())
	}
	// seen still goes to the daemon: it clears a gone session's banner
	if cs := r.commands(t); len(cs) != 1 || cs[0].Banner != gone.Banner {
		t.Errorf("exited: commands %+v", cs)
	}
	os.WriteFile(filepath.Join(r.g.home, "config.toml"), []byte("[focus]\nattach_terminal = \"iterm2\"\n"), 0o600)
	res = r.run("--config", filepath.Join(r.g.home, "config.toml"), "focus", "--key", "nobody")
	if res.code != 0 || !strings.Contains(res.stdout, "no live session matches --key nobody") ||
		!slices.Equal(r.open.Argvs()[1], []string{"-b", "com.googlecode.iterm2"}) {
		t.Errorf("no session: %+v %q", res, r.open.Argvs())
	}
	for _, bad := range [][]string{{"focus"}, {"focus", "a", "--pid", "3"}, {"focus", "a", "b"}} {
		if res := r.run(bad...); res.code != 0 || res.stderr == "" {
			t.Errorf("%v: %+v, want exit 0 and the usage error", bad, res)
		}
	}
}

// doctor reports what focus recorded: a refused Automation is a warn with
// the System Settings path (REQ-D-12, REQ-CL-8).
func TestDoctorReportsFocusAutomation(t *testing.T) {
	r := newFocusRig(t)
	r.osa.Answer("", "", 1)
	r.osa.Stderr("", "execution error: Not authorized to send Apple events to Terminal. (-1743)")
	if res := r.run("focus", "--key", r.tm.Key); res.code != 0 {
		t.Fatalf("%+v", res)
	}
	r.osa.Answer("", "", 0)
	res := r.run("doctor")
	if !strings.Contains(res.stdout, "warn  focus automation terminal: macOS refused Automation for Terminal (-1743)") {
		t.Errorf("doctor:\n%s", res.stdout)
	}
	if !strings.Contains(res.stdout, "info  focus last:") {
		t.Errorf("no last focus row:\n%s", res.stdout)
	}
}

// With the daemon down, focus finds the session in the spool and the
// registry (REQ-CL-4 step 1), and its seen waits in the spool (REQ-AR-7).
func TestFocusWhileTheDaemonIsDown(t *testing.T) {
	b := newBox(t)
	b.now = time.Now()
	b.env[paths.EnvStateDir] = filepath.Join(b.home, "state dir")
	var iterm string
	for _, l := range readTraces(t)["I1-interactive"][:34] {
		env := map[string]string{paths.EnvStateDir: b.env[paths.EnvStateDir]}
		for k, v := range l.Env {
			env[k] = strings.Replace(v, "/Users/u", b.home, 1)
		}
		delete(env, "CLAUDE_PID")
		if v := env["ITERM_SESSION_ID"]; v != "" {
			iterm = v
		}
		g := hookGlobals(t, env)
		g.home, g.hookDeadline = b.home, time.Minute
		runWith(g, []string{"hook"}, bytes.NewReader(l.Payload), &bytes.Buffer{}, &bytes.Buffer{})
	}
	b.heartbeat(time.Minute)
	bin, _ := filepath.EvalSymlinks(t.TempDir())
	o, open, ps := shim.New(t, bin, "osascript"), shim.New(t, bin, "open"), shim.New(t, bin, "ps")
	o.Answer("", "pane\n", 0)
	g := &globals{env: b.getenv, home: b.home, goos: "darwin", now: func() time.Time { return b.now },
		mac: &macTools{osascript: o.Path, open: open.Path, ps: ps.Path}, notifier: &notify.Fake{}}
	var out bytes.Buffer
	if code := runWith(g, []string{"focus", "proj"}, strings.NewReader(""), &out, &out); code != 0 ||
		!strings.Contains(out.String(), "session proj: pane (iterm2)") {
		t.Fatalf("exit %d: %s", code, out.String())
	}
	uuid := iterm[strings.LastIndexByte(iterm, ':')+1:]
	if got := o.Argvs(); iterm == "" || len(got) != 1 || got[0][len(got[0])-2] != uuid {
		t.Errorf("osascript %q, want the trace's session %s", got, uuid)
	}
	if cs, _ := spool.ListCommands(spool.Dir(b.stateDir())); len(cs) != 1 {
		t.Errorf("%d commands waiting, want the seen", len(cs))
	}
}

// A health banner's click has no session: it brings up the main terminal and
// takes the banner away, asking the daemon for nothing.
func TestFocusHealthBanner(t *testing.T) {
	r := newFocusRig(t)
	if res := r.run("focus", "--banner", notify.HealthKey); res.code != 0 || len(r.open.Argvs()) != 1 {
		t.Fatalf("%+v %q", res, r.open.Argvs())
	}
	if calls := r.fake.Calls(); len(calls) != 1 || calls[0].Banner.Key != notify.HealthKey {
		t.Errorf("notifier %+v", calls)
	}
	if cs := r.commands(t); len(cs) != 0 {
		t.Errorf("commands %+v", cs)
	}
}

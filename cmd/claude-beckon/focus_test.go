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
	"github.com/SteveVitali/claude-beckon/internal/policy"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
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
		!slices.Equal(r.open.Argvs()[len(r.open.Argvs())-1], []string{"-b", "com.apple.Terminal"}) {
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

// Operator decision 2026-12-10T08:34:53Z ("Follow spec: activate"): a click
// on an ended background session's banner — crashed, or parked — takes
// REQ-CL-4's exited fallback and activates the main terminal; it never
// opens `claude attach`.
func TestFocusEndedBackgroundSessionActivates(t *testing.T) {
	for name, mut := range map[string]func(*state.Session){
		"crashed": func(s *state.Session) { s.State, s.Error = state.Error, "exited unexpectedly" },
		"parked":  func(s *state.Session) { s.State, s.Parked = state.Done, true },
	} {
		r := newFocusRig(t)
		ended := r.g.clock().Add(-time.Minute)
		bg := r.bg
		bg.Ended = &ended
		mut(&bg)
		r.writeState(r.g.clock(), r.it, bg)
		res := r.run("focus", "--banner", bg.Banner)
		if res.code != 0 || !strings.Contains(res.stdout, "(exited): app (app)") {
			t.Errorf("%s: %+v", name, res)
		}
		if got := r.osa.Argvs(); len(got) != 0 {
			t.Errorf("%s: osascript ran %q, want no attach", name, got)
		}
		if got := r.open.Argvs(); len(got) != 1 || !slices.Equal(got[0], []string{"-b", "com.googlecode.iterm2"}) {
			t.Errorf("%s: open %q, want the main terminal", name, got)
		}
		if cs := r.commands(t); len(cs) != 1 || cs[0].Cmd != spool.CmdSeen || cs[0].Banner != bg.Banner {
			t.Errorf("%s: commands %+v", name, cs)
		}
	}
}

// REQ-PO-8: the digest's click focuses the most urgent session — blocked,
// oldest first, then error, then done — and takes the digest away.
func TestFocusDigestClick(t *testing.T) {
	r := newFocusRig(t)
	now := r.g.clock()
	older := r.it
	older.Key, older.Banner = "/c:104:1", state.BannerKey("/c:104:1")
	older.Block = &state.Block{Kind: agent.BlockPermission, Since: now.Add(-time.Hour)}
	older.Terminal = &state.Terminal{TTY: "/dev/ttys040", Env: map[string]string{"TERM_PROGRAM": "Apple_Terminal"}}
	newer := r.it
	newer.Block = &state.Block{Kind: agent.BlockPermission, Since: now.Add(-time.Minute)}
	r.writeState(now, r.tm, newer, older)
	r.osa.Answer("", "tab\n", 0)
	res := r.run("focus", "--banner", notify.DigestKey)
	if res.code != 0 || !strings.Contains(res.stdout, "the most urgent session") {
		t.Fatalf("%+v", res)
	}
	if got := r.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(focus.TerminalFocus, "/dev/ttys040")) {
		t.Errorf("osascript %q, want the oldest block's tab", got)
	}
	cs := r.commands(t)
	if len(cs) != 2 || cs[0].Cmd != spool.CmdSeen || cs[0].Banner != older.Banner ||
		cs[1].Cmd != spool.CmdClearBanner || cs[1].Banner != notify.DigestKey {
		t.Errorf("commands %+v, want seen for the session, then clear-banner for the digest", cs)
	}
	if calls := r.fake.Calls(); len(calls) != 2 || calls[0].Banner.Key != notify.DigestKey || calls[1].Banner.Key != older.Banner {
		t.Errorf("notifier %+v", calls)
	}
	// with no one blocked, an error comes before a done
	all := []state.Session{{Key: "d", State: state.Done}, {Key: "h", State: state.Error, Kind: agent.Headless},
		{Key: "e", State: state.Error}, {Key: "i", State: state.Idle}}
	if got := mostUrgent(all, nil); got == nil || got.Key != "e" {
		t.Errorf("most urgent %+v", got)
	}
	// only the sessions the digest holds: a session that posted alone, or a
	// muted one, is not the digest's
	if got := mostUrgent(all, map[string]bool{"d": true, "e": false}); got == nil || got.Key != "d" {
		t.Errorf("most urgent of the held %+v, want d", got)
	}
}

// The daemon's record of which sessions a digest holds reaches focus.
func TestFocusDigestHeldFromState(t *testing.T) {
	r := newFocusRig(t)
	now := r.g.clock()
	blocked := r.it
	blocked.Block = &state.Block{Kind: agent.BlockPermission, Since: now.Add(-time.Hour)}
	done := r.tm
	done.State, done.Since = state.Done, now.Add(-time.Minute)
	os.MkdirAll(r.stateDir, 0o700)
	pol := &policy.Snapshot{Banners: map[string]policy.Record{
		blocked.Key: {Banner: blocked.Banner, Kind: notify.KindBlocked}, // posted alone
		done.Key:    {Banner: notify.DigestKey, Kind: notify.KindDone, Digest: true},
	}}
	store.Write(store.Path(r.stateDir), &store.Snapshot{Written: now, Sessions: []state.Session{blocked, done}, Policy: pol,
		Daemon: store.Daemon{PID: 1, Heartbeat: now}})
	os.WriteFile(filepath.Join(r.stateDir, store.HeartbeatName), nil, 0o600)
	os.Chtimes(filepath.Join(r.stateDir, store.HeartbeatName), now, now)
	cfg, _ := r.g.loadConfig()
	v, err := r.g.loadView(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := resolveFocus(v.sessions, v.held, focusSel{banner: notify.DigestKey})
	if s == nil || s.Key != done.Key {
		t.Fatalf("digest click focuses %+v, want the held done session", s)
	}
}

// An editor-terminal session (REQ-D-16): focus hands the session's working
// directory to the editor's CLI that DefaultApps-style lookup found, and
// reports the window level.
func TestFocusEditorWindow(t *testing.T) {
	r := newFocusRig(t)
	zed := shim.New(t, filepath.Dir(r.osa.Path), "zed")
	r.g.mac.apps = focus.Apps{Bins: map[string][]string{focus.Zed: {zed.Path}}}
	proj := filepath.Join(r.g.home, "proj")
	os.MkdirAll(proj, 0o755)
	s := r.tm
	s.Key, s.Banner, s.PID, s.Cwd = "/c:104:1", state.BannerKey("/c:104:1"), 104, proj
	s.Terminal = &state.Terminal{Env: map[string]string{"TERM_PROGRAM": "zed", "ZED_TERM": "true"}}
	r.writeState(r.g.clock(), s)
	res := r.run("focus", "--key", s.Key)
	if res.code != 0 || !strings.Contains(res.stdout, "window (zed)") {
		t.Fatalf("exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	if got := zed.Argvs(); len(got) != 1 || !slices.Equal(got[0], []string{proj}) {
		t.Errorf("zed %q", got)
	}
}

package focus

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

const uuid = "E3C0CE82-A799-49EF-977F-E3DE5CF6A9F7"

// rig is a Focuser whose osascript, open and it2 are shims and whose
// process table is fixed.
type rig struct {
	f             *Focuser
	osa, open, it *shim.Shim
	procs         []Proc
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	r := &rig{osa: shim.New(t, dir, "osascript"), open: shim.New(t, dir, "open"), it: shim.New(t, dir, "it2")}
	r.f = &Focuser{OSA: osa.Runner{Path: r.osa.Path, Timeout: osa.MaxTimeout}, Open: r.open.Path,
		Procs:     func() ([]Proc, error) { return r.procs, nil },
		Installed: func(string) bool { return true }, AttachTerminal: "auto"}
	return r
}

// focus runs one Focus with a fresh process listing.
func (r *rig) focus(t *Target) Result {
	r.f.listed = false
	return r.f.Focus(t)
}

// ran is every program the rig ran, in order, as "name argv…".
func (r *rig) ran() []string {
	var out []string
	for _, s := range []*shim.Shim{r.osa, r.open, r.it} {
		for _, a := range s.Argvs() {
			out = append(out, filepath.Base(s.Path)+" "+strings.Join(a, " "))
		}
	}
	return out
}

func iterm(tty string) *Target {
	return &Target{Kind: agent.Interactive, PID: 501, TTY: tty,
		Env: map[string]string{"ITERM_SESSION_ID": "w0t3p1:" + uuid, "TERM_PROGRAM": "iTerm.app"}}
}

// iTerm2 by the ITERM_SESSION_ID UUID (tty as fallback), through static
// AppleScript with both as argv, exact pane, then iTerm2 is activated by
// open, which switches to the window's Space (REQ-D-2).
func TestITerm2ByUUID(t *testing.T) {
	r := newRig(t)
	r.osa.Answer("", "pane\n", 0)
	res := r.focus(iterm("/dev/ttys023"))
	if res.Level != Pane || res.Adapter != ITerm2 {
		t.Fatalf("result %+v", res)
	}
	if got, want := r.osa.Argvs(), [][]string{osa.Argv(ITermFocus, uuid, "/dev/ttys023")}; !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("osascript %q", got)
	}
	if want := []string{r.ran()[0], "open -b com.googlecode.iterm2"}; !slices.Equal(r.ran(), want) {
		t.Errorf("ran %q", r.ran())
	}
	if s := res.Scripts[ITerm2]; s.Code != 0 || s.At.IsZero() {
		t.Errorf("script record %+v", s)
	}
}

// With it2 (iTerm2 ≥ 3.7), `it2 session focus <uuid>`, then iTerm2 is
// brought forward without AppleScript (REQ-B-3); a failing it2 falls back to
// AppleScript.
func TestITerm2PrefersIt2(t *testing.T) {
	r := newRig(t)
	r.f.IT2 = r.it.Path
	res := r.focus(iterm("/dev/ttys023"))
	want := []string{"open -b com.googlecode.iterm2", "it2 session focus " + uuid}
	if res.Level != Pane || res.Adapter != ITerm2 || !slices.Equal(r.ran(), want) {
		t.Fatalf("%+v ran %q", res, r.ran())
	}
	r.it.Answer("", "", 1)
	r.osa.Answer("", "pane", 0)
	res = r.focus(iterm("/dev/ttys023"))
	if res.Level != Pane || len(r.osa.Argvs()) != 1 {
		t.Errorf("fallback %+v ran %q", res, r.ran())
	}
}

// Terminal.app: the tab by tty (REQ-D-11).
func TestTerminalByTTY(t *testing.T) {
	r := newRig(t)
	r.osa.Answer("", "tab", 0)
	res := r.focus(&Target{Kind: agent.Interactive, TTY: "/dev/ttys031", Env: map[string]string{"TERM_PROGRAM": "Apple_Terminal"}})
	if res.Level != Tab || res.Adapter != Terminal {
		t.Fatalf("%+v", res)
	}
	if got := r.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(TerminalFocus, "/dev/ttys031")) {
		t.Errorf("osascript %q", got)
	}
	if got := r.open.Argvs(); len(got) != 1 || !slices.Equal(got[0], []string{"-b", "com.apple.Terminal"}) {
		t.Errorf("open %q", got)
	}
}

// A failing open after the script selected the pane keeps the pane: the
// script's own activate already brought the application forward.
func TestRaiseFailureKeepsLevel(t *testing.T) {
	r := newRig(t)
	r.osa.Answer("", "pane", 0)
	r.open.Answer("", "", 1)
	if res := r.focus(iterm("/dev/ttys023")); res.Level != Pane || res.Adapter != ITerm2 || len(r.open.Argvs()) != 1 {
		t.Errorf("%+v ran %q", res, r.ran())
	}
}

// The degrade ladder (REQ-D-1, REQ-D-12): the exact target, else the
// application, else nothing — never an error, whatever fails.
func TestDegradeLadder(t *testing.T) {
	zed := []Proc{{PID: 700, PPID: 650, TTY: "/dev/ttys018", Args: "claude"},
		{PID: 650, PPID: 600, TTY: "/dev/ttys018", Args: "/bin/zsh -l"},
		{PID: 600, PPID: 1, Args: "/Applications/Zed.app/Contents/MacOS/zed --foreground"}}
	cases := []struct {
		name   string
		setup  func(r *rig)
		target *Target
		level  Level
		code   int
		ran    []string
	}{
		{"pane missing → app", func(r *rig) { r.osa.Answer("", "missing", 0) }, iterm("/dev/ttys023"), App, 0,
			[]string{"osascript", "open -b com.googlecode.iterm2"}},
		{"not authorised → app", func(r *rig) {
			r.osa.Answer("", "", 1)
			r.osa.Stderr("", "execution error: Not authorized to send Apple events to iTerm. (-1743)")
		}, iterm("/dev/ttys023"), App, osa.ErrNotAuthorized, []string{"osascript", "open -b com.googlecode.iterm2"}},
		{"timeout → app", func(r *rig) { r.osa.Sleep("", "3"); r.f.OSA.Timeout = 500 * time.Millisecond }, iterm("/dev/ttys023"), App, osa.ErrTimeout,
			[]string{"osascript", "open -b com.googlecode.iterm2"}},
		{"app fails too → nothing", func(r *rig) { r.osa.Answer("", "missing", 0); r.open.Answer("", "", 1) },
			iterm("/dev/ttys023"), None, 0, []string{"osascript", "open -b com.googlecode.iterm2"}},
		{"Terminal tab missing → app", func(r *rig) { r.osa.Answer("", "missing", 0) },
			&Target{Kind: agent.Interactive, TTY: "/dev/ttys031", Env: map[string]string{"TERM_PROGRAM": "Apple_Terminal"}},
			App, 0, []string{"osascript", "open -b com.apple.Terminal"}},
		{"no session id or tty → app", nil, &Target{Kind: agent.Interactive, Env: map[string]string{"TERM_PROGRAM": "iTerm.app"}},
			App, 0, []string{"open -b com.googlecode.iterm2"}},
		{"no target → main terminal", nil, nil, App, 0, []string{"open -b com.googlecode.iterm2"}},
		{"headless → nothing", nil, &Target{Kind: agent.Headless, PID: 9}, None, 0, nil},
		{"unknown terminal → GUI ancestor", func(r *rig) { r.procs = zed },
			&Target{Kind: agent.Interactive, PID: 700, Env: map[string]string{"ZED_TERM": "true"}}, App, 0,
			[]string{"open -a /Applications/Zed.app"}},
		{"unknown terminal, no ancestor → nothing", nil, &Target{Kind: agent.Interactive, PID: 700}, None, 0, nil},
		{"tmux, no tmux program → GUI ancestor", func(r *rig) { r.procs = zed },
			&Target{Kind: agent.Interactive, PID: 700, Env: map[string]string{"TMUX": "/tmp/t,1,0", "ITERM_SESSION_ID": "w0t0p0:" + uuid}},
			App, 0, []string{"open -a /Applications/Zed.app"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			if c.setup != nil {
				c.setup(r)
			}
			res := r.focus(c.target)
			var ran []string
			for _, s := range r.ran() {
				if strings.HasPrefix(s, "osascript") {
					s = "osascript"
				}
				ran = append(ran, s)
			}
			slices.Sort(ran)
			want := slices.Clone(c.ran)
			slices.Sort(want)
			if res.Level != c.level || !slices.Equal(ran, want) {
				t.Errorf("level %s ran %q; want %s %q\n%s", res.Level, ran, c.level, want, res.Summary())
			}
			if c.code != 0 && res.Scripts[ITerm2].Code != c.code {
				t.Errorf("recorded %+v, want code %d", res.Scripts, c.code)
			}
		})
	}
}

// REQ-D-17: `auto` is the terminal hosting most live interactive sessions,
// else iTerm2 when installed, else Terminal.app; a configured one wins.
func TestMainTerminal(t *testing.T) {
	it := Target{Kind: agent.Interactive, Env: map[string]string{"ITERM_SESSION_ID": "x"}}
	tm := Target{Kind: agent.Interactive, Env: map[string]string{"TERM_PROGRAM": "Apple_Terminal"}}
	bg := Target{Kind: agent.Background, Env: map[string]string{"TERM_PROGRAM": "Apple_Terminal"}}
	for _, c := range []struct {
		conf    string
		hosts   []Target
		noITerm bool
		want    string
	}{
		{"auto", []Target{it, tm, tm}, false, Terminal},
		{"auto", []Target{it, tm}, false, ITerm2},
		{"auto", []Target{bg, bg}, false, ITerm2},
		{"auto", nil, true, Terminal},
		{"", nil, false, ITerm2},
		{"terminal", []Target{it}, false, Terminal},
		{"ghostty", nil, false, "ghostty"},
	} {
		f := &Focuser{AttachTerminal: c.conf, Hosts: c.hosts, Installed: func(term string) bool { return !c.noITerm || term != ITerm2 }}
		if got := f.MainTerminal(); got != c.want {
			t.Errorf("%q %d hosts noITerm=%v: %s, want %s", c.conf, len(c.hosts), c.noITerm, got, c.want)
		}
	}
}

func TestParsePSOddSpace(t *testing.T) {
	// fields split by a vertical tab that IndexAny does not see: no panic
	if got := ParsePS("12 1 ttys001\vclaude\n"); len(got) > 1 {
		t.Errorf("%+v", got)
	}
}

func TestParsePS(t *testing.T) {
	out := "    1     0 ??       /sbin/launchd\n" +
		"  600     1 ??       /Applications/iTerm.app/Contents/MacOS/iTerm2\n" +
		" 6129  6100 ttys030  /Users/s/.local/bin/claude attach 5d705e9a\n" +
		"  77    1 pts/3   bash -c echo  two  spaces\n" +
		"junk line\n" +
		"x 1 ?? y\n"
	got := ParsePS(out)
	want := []Proc{{1, 0, "", "/sbin/launchd"}, {600, 1, "", "/Applications/iTerm.app/Contents/MacOS/iTerm2"},
		{6129, 6100, "/dev/ttys030", "/Users/s/.local/bin/claude attach 5d705e9a"}, {77, 1, "/dev/pts/3", "bash -c echo  two  spaces"}}
	if !slices.Equal(got, want) {
		t.Errorf("ParsePS:\n got %+v\nwant %+v", got, want)
	}
}

// itermTree is an iTerm2 process tree with a claude attach client for job
// on tty, plus decoys that must not count.
func itermTree(job, tty string) []Proc {
	return []Proc{
		{PID: 600, PPID: 1, Args: "/Applications/iTerm.app/Contents/MacOS/iTerm2"},
		{PID: 610, PPID: 600, Args: "/Users/s/Library/Application Support/iTerm2/iTermServer-3.6.5 x"},
		{PID: 6100, PPID: 610, TTY: tty, Args: "-zsh"},
		{PID: 6129, PPID: 6100, TTY: tty, Args: "/Users/s/.local/bin/claude attach " + job},
		{PID: 6200, PPID: 6100, TTY: "/dev/ttys040", Args: "grep attach " + job},
		{PID: 6300, PPID: 6100, TTY: "/dev/ttys041", Args: "/Users/s/.local/bin/claude attach other123"},
		{PID: 6400, PPID: 1, Args: "/Users/s/.local/bin/claude attach " + job}, // no terminal
	}
}

func bgTarget() *Target {
	return &Target{Kind: agent.Background, PID: 24599, Agent: "claude-code", ConfigDir: "/Users/s/.claude-episteme",
		Job: "5d705e9a", TTY: "/dev/ttys025",
		// a background session's hook env names the tab that started the
		// supervisor, never its own (REQ-D-8, note 13 F1)
		Env: map[string]string{"ITERM_SESSION_ID": "w1t0p5:" + uuid}}
}

// A background session with no attach client: its attach command opens in a
// new tab of the main terminal, as one shell-quoted line passed as argv; with
// the client then running on that tab's tty, the next click focuses that tab
// instead of opening another (REQ-D-4, REQ-D-9, REQ-D-8).
func TestAttachOpensATabThenReusesIt(t *testing.T) {
	r := newRig(t)
	argv := []string{"/opt/homebrew/bin/claude-as", "episteme", "attach", "5d705e9a"}
	var asked []Target
	r.f.Attach = func(t Target) ([]string, error) { asked = append(asked, t); return argv, nil }
	r.osa.Answer("", "/dev/ttys030\n", 0)
	res := r.focus(bgTarget())
	line := "'/opt/homebrew/bin/claude-as' 'episteme' 'attach' '5d705e9a'"
	if res.Level != Tab || res.Adapter != "attach" || len(asked) != 1 || asked[0].Job != "5d705e9a" {
		t.Fatalf("first click %+v asked %+v", res, asked)
	}
	if got := r.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(ITermNewTab, line, "")) {
		t.Fatalf("new tab argv %q", got)
	}
	r.procs = itermTree("5d705e9a", "/dev/ttys030")
	r.osa.Answer("", "pane\n", 0)
	res = r.focus(bgTarget())
	if res.Level != Pane || res.Adapter != "attach" || len(asked) != 1 {
		t.Fatalf("second click %+v", res)
	}
	got := r.osa.Argvs()
	if len(got) != 2 || !slices.Equal(got[1], osa.Argv(ITermFocus, "", "/dev/ttys030")) {
		t.Errorf("second click argv %q", got)
	}
	for _, a := range got {
		if slices.Contains(a, uuid) {
			t.Errorf("the background session's hook env was used: %q", a)
		}
	}
}

// The attach tab opens in the configured main terminal: Terminal.app opens a
// window; a terminal focus cannot open tabs in is activated; a refused
// attach command activates the main terminal.
func TestAttachTerminals(t *testing.T) {
	argv := []string{"/usr/bin/env", "CLAUDE_CONFIG_DIR=/Users/s/.claude", "/Users/s/.local/bin/claude", "attach", "5d705e9a"}
	r := newRig(t)
	r.f.AttachTerminal = Terminal
	r.f.Attach = func(Target) ([]string, error) { return argv, nil }
	r.osa.Answer("", "/dev/ttys031", 0)
	line, _ := osa.CommandLine(argv)
	if res := r.focus(bgTarget()); res.Level != Tab || !slices.Equal(r.osa.Argvs()[0], osa.Argv(TerminalNewWindow, line)) {
		t.Errorf("Terminal %+v %q", res, r.osa.Argvs())
	}
	r = newRig(t)
	r.f.AttachTerminal = "ghostty"
	r.f.Attach = func(Target) ([]string, error) { return argv, nil }
	if res := r.focus(bgTarget()); res.Level != App || !slices.Equal(r.ran(), []string{"open -b com.mitchellh.ghostty"}) {
		t.Errorf("ghostty %+v %q", res, r.ran())
	}
	r = newRig(t)
	r.f.Attach = func(Target) ([]string, error) { return nil, errors.New("bad job") }
	if res := r.focus(bgTarget()); res.Level != App || !slices.Equal(r.ran(), []string{"open -b com.googlecode.iterm2"}) {
		t.Errorf("refused %+v %q", res, r.ran())
	}
	r = newRig(t)
	r.f.Attach = func(Target) ([]string, error) { return []string{"claude", "attach", "x"}, nil } // relative
	if res := r.focus(bgTarget()); res.Level != App || len(r.osa.Argvs()) != 0 {
		t.Errorf("relative %+v %q", res, r.ran())
	}
	r = newRig(t)
	r.f.AttachTerminal = Terminal
	r.procs = []Proc{{PID: 900, PPID: 1, Args: "/System/Applications/Utilities/Terminal.app/Contents/MacOS/Terminal"},
		{PID: 910, PPID: 900, TTY: "/dev/ttys031", Args: "/opt/homebrew/bin/claude-as episteme attach 5d705e9a"}}
	r.osa.Answer("", "tab", 0)
	if res := r.focus(bgTarget()); res.Level != Tab || res.Adapter != "attach" ||
		!slices.Equal(r.osa.Argvs()[0], osa.Argv(TerminalFocus, "/dev/ttys031")) {
		t.Errorf("Terminal client %+v %q", res, r.osa.Argvs())
	}
}

// notify --test's key for a terminal without a session resolves through the
// process table: "test:tty:<tty>", else "test:pid:<pid>" (ADR-017).
func TestTestTerminal(t *testing.T) {
	r := newRig(t)
	r.procs = itermTree("j", "/dev/ttys044")
	how, tg := r.f.TestTerminal(state.TestBannerKey("tty:/dev/ttys044"))
	if tg == nil || tg.TTY != "/dev/ttys044" || !strings.Contains(how, "ttys044") {
		t.Fatalf("tty form: %q %+v", how, tg)
	}
	r.osa.Answer("", "pane", 0)
	if res := r.focus(tg); res.Level != Pane || !slices.Equal(r.osa.Argvs()[0], osa.Argv(ITermFocus, "", "/dev/ttys044")) {
		t.Errorf("focus by tty %+v %q", res, r.osa.Argvs())
	}
	if how, tg := r.f.TestTerminal(state.TestBannerKey("pid:6100")); tg == nil || tg.PID != 6100 || tg.TTY != "/dev/ttys044" {
		t.Errorf("pid form: %q %+v", how, tg)
	}
	if how, tg := r.f.TestTerminal(state.TestBannerKey("tty:/dev/ttys999")); tg != nil || how != "" {
		t.Errorf("unknown: %q %+v", how, tg)
	}
}

func TestRecordRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if r := LoadRecord(dir); r.V != 1 || r.Last != nil {
		t.Fatalf("empty %+v", r)
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	rec := LoadRecord(dir)
	rec.Add(Result{Adapter: ITerm2, Level: App, Steps: []string{"a"}, Scripts: map[string]Script{ITerm2: {At: at, Code: -1743}}},
		Last{At: at, Selector: "--banner beckon.0123456789ab", Millis: 12})
	rec.Add(Result{Adapter: Terminal, Level: Tab, Scripts: map[string]Script{Terminal: {At: at}}}, Last{At: at, Selector: "--pid 9"})
	if err := rec.Save(dir); err != nil {
		t.Fatal(err)
	}
	got := LoadRecord(dir)
	if got.Last.Selector != "--pid 9" || got.Last.Level != Tab || got.Scripts[ITerm2].Code != -1743 || len(got.Scripts) != 2 {
		t.Errorf("%+v", got)
	}
	os.WriteFile(filepath.Join(dir, RecordFile), []byte("{"), 0o600)
	if r := LoadRecord(dir); r.V != 1 || r.Last != nil {
		t.Errorf("unreadable %+v", r)
	}
}

// doctor's focus rows: the adapters, it2, each application's last
// AppleScript result with the System Settings fix, the last focus
// (REQ-CL-8, REQ-D-12).
func TestChecks(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "iTerm.app")
	os.MkdirAll(filepath.Join(app, "Contents", "Resources", "utilities"), 0o755)
	plutil := shim.New(t, "", "plutil")
	plutil.Answer("", "3.6.5\n", 0)
	a := Apps{ITerm: app, Terminal: filepath.Join(root, "Terminal.app"), Plutil: plutil.Path}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	rec := Record{V: 1, Scripts: map[string]Script{ITerm2: {At: at, Code: osa.ErrNotAuthorized}, Terminal: {At: at, Code: osa.ErrTimeout}},
		Last: &Last{At: at, Selector: "--key k", Adapter: "app", Level: App, Steps: []string{"activated"}, Millis: 40}}
	byCheck := map[string]string{}
	for _, f := range Checks(a, rec, "iterm2") {
		byCheck[f.Check] = string(f.Status) + " " + f.Evidence
	}
	for check, want := range map[string]string{
		"focus adapters":            "ok iTerm2 3.6.5 (pane)",
		"focus it2":                 "info no it2",
		"focus automation iterm2":   "warn macOS refused Automation for iTerm2 (-1743)",
		"focus automation terminal": "warn Terminal did not answer AppleScript in time (-1712)",
		"focus last":                "info 2026-01-02T03:04:05Z --key k → app",
	} {
		if !strings.HasPrefix(byCheck[check], want) {
			t.Errorf("%s: %q, want prefix %q", check, byCheck[check], want)
		}
	}
	if !strings.Contains(byCheck["focus automation iterm2"], "Privacy & Security › Automation") {
		t.Errorf("no fix path: %q", byCheck["focus automation iterm2"])
	}
	it2 := filepath.Join(app, "Contents", "Resources", "utilities", "it2")
	os.WriteFile(it2, []byte("#!/bin/sh\n"), 0o755)
	if a.IT2() != "" {
		t.Error("it2 used on iTerm2 3.6.5")
	}
	plutil.Answer("", "3.7.1\n", 0)
	if a.IT2() != it2 {
		t.Errorf("it2 on 3.7.1: %q", a.IT2())
	}
	fs := Checks(Apps{}, Record{V: 1}, "terminal")
	if fs[0].Status != "warn" || !strings.HasPrefix(fs[2].Evidence, "no AppleScript call recorded") {
		t.Errorf("nothing installed: %+v", fs)
	}
	r := newRig(t)
	r.osa.Answer("", "", 1)
	r.osa.Stderr("", "iTerm got confused")
	res := r.focus(iterm("/dev/ttys023"))
	if s := res.Scripts[ITerm2]; s.Code != -1 || !strings.Contains(s.Msg, "iTerm got confused") {
		t.Errorf("unnumbered failure recorded as %+v", s)
	} else if f := scriptFinding(ITerm2, s); f.Status != "warn" || !strings.Contains(f.Evidence, "iTerm got confused") {
		t.Errorf("unnumbered failure reported as %+v", f)
	}
	ok := scriptFinding(ITerm2, Script{At: at})
	if ok.Status != "ok" {
		t.Errorf("worked: %+v", ok)
	}
}

// TERM_PROGRAM decides before an inherited ITERM_SESSION_ID: an editor or
// Terminal.app started from an iTerm2 shell is not that iTerm2 pane.
func TestTerminalOf(t *testing.T) {
	id := "w0t1p0:E3C0CE82-A799-49EF-977F-E3DE5CF6A9F7"
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"ITERM_SESSION_ID": id}, ITerm2},
		{map[string]string{"TERM_PROGRAM": "iTerm.app"}, ITerm2},
		{map[string]string{"ITERM_SESSION_ID": id, "TERM_PROGRAM": "vscode"}, VSCode},
		{map[string]string{"ITERM_SESSION_ID": id, "TERM_PROGRAM": "Apple_Terminal"}, Terminal},
		{map[string]string{"ITERM_SESSION_ID": id, "TERM_PROGRAM": "iTerm.app", "TMUX": "/tmp/t,1,0"}, Tmux},
		{nil, ""},
	} {
		if got := TerminalOf(c.env); got != c.want {
			t.Errorf("%v: %q, want %q", c.env, got, c.want)
		}
	}
	// a malformed id never reaches it2's argv
	for v, want := range map[string]string{id: "E3C0CE82-A799-49EF-977F-E3DE5CF6A9F7", "w0t1p0:-x": "", "--help": "", "": ""} {
		if got := sessionUUID(v); got != want {
			t.Errorf("sessionUUID(%q) = %q, want %q", v, got, want)
		}
	}
}

// Only a claude program's own `attach <job>` is the attach client.
func TestAttaches(t *testing.T) {
	for args, want := range map[string]bool{
		"/Users/s/.local/bin/claude attach 5d705e9a":                                           true,
		"/Users/s/.local/bin/claude --settings /Users/s/.claude-as/hooks.json attach 5d705e9a": true,
		"/bin/bash /opt/homebrew/bin/claude-as episteme attach 5d705e9a":                       true,
		"node /usr/local/lib/node_modules/claude attach 5d705e9a":                              true,
		"/Users/s/.local/bin/claude attach 5d705e9b":                                           false,
		"grep claude attach 5d705e9a":                                                          false,
		"/Users/s/.local/bin/claude -p x attach 5d705e9a":                                      false,
		"/usr/local/bin/claude-beckon focus attach 5d705e9a":                                   false,
		"/Users/s/.local/bin/claude agents":                                                    false,
		"":                                                                                     false,
	} {
		if got := attaches(args, "5d705e9a"); got != want {
			t.Errorf("attaches(%q) = %v, want %v", args, got, want)
		}
	}
}

// The GUI ancestor is the program's bundle, not one named in its arguments;
// iTerm2's session server stands for iTerm2 after a restart.
func TestGUIAncestor(t *testing.T) {
	ps := []Proc{
		{PID: 10, PPID: 1, Args: "/Applications/Visual Studio Code.app/Contents/MacOS/Electron"},
		{PID: 11, PPID: 10, Args: "/bin/zsh -c /Applications/Zed.app/Contents/MacOS/zed"},
		{PID: 12, PPID: 11, Args: "claude"},
		{PID: 20, PPID: 1, Args: "/Users/s/Library/Application Support/iTerm2/iTermServer-3.6.5 /Users/s/Library/Application Support/iTerm2/iterm2-daemon-1.socket"},
		{PID: 21, PPID: 20, Args: "-zsh"},
		{PID: 22, PPID: 21, Args: "claude"},
	}
	if got := guiAncestor(ps, 12); got != "/Applications/Visual Studio Code.app" {
		t.Errorf("editor: %q", got)
	}
	for args, want := range map[string]string{
		"/Applications/Visual Studio Code - Insiders.app/Contents/MacOS/Electron": "/Applications/Visual Studio Code - Insiders.app",
		"/usr/local/bin/run -a Some.app/Contents/MacOS/x":                         "",
	} {
		if got, _ := appBundle(args); got != want {
			t.Errorf("appBundle(%q) = %q, want %q", args, got, want)
		}
	}
	f := &Focuser{Procs: func() ([]Proc, error) { return ps, nil }}
	if term, _ := f.host(22); term != ITerm2 {
		t.Errorf("iTermServer: %q", term)
	}
}

// The iTerm2 and Terminal.app presence inputs (REQ-D-18): a static,
// read-only program each, located by the session's identity; iTerm2 reports
// its pane by unique id, Terminal by tty; other terminals have none.
func TestPresenceInputs(t *testing.T) {
	r := newRig(t)
	p := Presence{OSA: r.f.OSA}
	name, it, id, ok := p.Locate(iterm("/dev/ttys004").Env, "/dev/ttys004")
	if !ok || name != ITerm2 || id != uuid {
		t.Fatalf("iTerm2: %s %q %v", name, id, ok)
	}
	r.osa.Answer("", "front\t"+uuid+"\t/dev/ttys004\n", 0)
	if pane, err := it.Current(); err != nil || !pane.Front || pane.ID != uuid || pane.TTY != "/dev/ttys004" {
		t.Errorf("iTerm2 pane %+v %v", pane, err)
	}
	if got := r.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(ITermCurrent)) {
		t.Errorf("argv %q", got)
	}
	_, tm, id, ok := p.Locate(map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, "/dev/ttys031")
	if !ok || id != "" {
		t.Fatalf("Terminal: %q %v", id, ok)
	}
	for out, want := range map[string]string{"back": "{false  }", "off": "{false  }", "front\t\t/dev/ttys031": "{true  /dev/ttys031}"} {
		r.osa.Answer("", out, 0)
		if pane, err := tm.Current(); err != nil || fmt.Sprint(pane) != want {
			t.Errorf("%q: %v %v", out, pane, err)
		}
	}
	r.osa.Answer("", "", 1)
	if _, err := tm.Current(); err == nil {
		t.Error("a failed script read as an answer")
	}
	if _, _, _, ok := p.Locate(map[string]string{"TERM_PROGRAM": "Hyper"}, ""); ok {
		t.Error("an unknown terminal has a presence input")
	}
}

// Cursor installed as Grok Build.app (Homebrew's `cursor` cask, same bundle
// id) is still Cursor, by its GUI ancestor (live, D-V101-8).
func TestGrokBuildIsCursor(t *testing.T) {
	if hostApps["Grok Build.app"] != Cursor || hostApps["Cursor.app"] != Cursor {
		t.Errorf("host apps %v", hostApps)
	}
	if !slices.Contains(CursorApps, "/Applications/Grok Build.app") {
		t.Errorf("cursor apps %v", CursorApps)
	}
}

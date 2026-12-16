package focus

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/presence"
	"github.com/SteveVitali/claude-beckon/internal/shim"
)

// tools adds stand-ins for the further adapters' programs to a rig: wezterm,
// kitten and zed are shims; tmux is a script that answers by "<subcommand>:
// <7th argument>" (every tmux call starts with -S <socket>; the 7th is
// display-message's format) and logs each argv to tmux.argv.
type tools struct {
	*rig
	wez, kit, zed *shim.Shim
	tmuxLog       string
}

func newTools(t *testing.T, tmuxScript string) *tools {
	t.Helper()
	r := newRig(t)
	dir := filepath.Dir(r.osa.Path)
	x := &tools{rig: r, wez: shim.New(t, dir, "wezterm"), kit: shim.New(t, dir, "kitten"), zed: shim.New(t, dir, "zed"),
		tmuxLog: filepath.Join(dir, "tmux.argv")}
	tm := filepath.Join(dir, "tmux")
	script := "#!/bin/sh\nprintf '%s\\037' \"$@\" >> " + x.tmuxLog + "\nprintf '\\n' >> " + x.tmuxLog +
		"\ncase \"$3:$7\" in\n" + tmuxScript + "\nesac\n"
	if err := os.WriteFile(tm, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r.f.Tools = Tools{Tmux: tm, WezTerm: x.wez.Path, Kitten: x.kit.Path, Editors: map[string]string{Zed: x.zed.Path}}
	return x
}

// ran is every program run, CLIs first, as "name argv…".
func (x *tools) ran() []string {
	var out []string
	for _, s := range []*shim.Shim{x.wez, x.kit, x.zed} {
		for _, a := range s.Argvs() {
			out = append(out, filepath.Base(s.Path)+" "+strings.Join(a, " "))
		}
	}
	return append(out, x.rig.ran()...)
}

// tmuxRuns are the tmux argvs, each after the -S <socket> pair.
func (x *tools) tmuxRuns(t *testing.T) [][]string {
	b, _ := os.ReadFile(x.tmuxLog)
	var out [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if line == "" {
			continue
		}
		a := strings.Split(strings.TrimSuffix(line, "\037"), "\037")
		if len(a) < 2 || a[0] != "-S" || a[1] != "/private/tmp/tmux-501/default" {
			t.Errorf("tmux not addressed by the pane's socket: %q", a)
			continue
		}
		out = append(out, a[2:])
	}
	return out
}

func tmuxTarget() *Target {
	return &Target{Kind: agent.Interactive, PID: 7001, TTY: "/dev/ttys050",
		Env: map[string]string{"TMUX": "/private/tmp/tmux-501/default,6123,0", "TMUX_PANE": "%3",
			"TERM_PROGRAM": "tmux", "ITERM_SESSION_ID": "w0t0p0:" + uuid}}
}

var tmuxPick = []string{";", "select-window", "-t", "%3", ";", "select-pane", "-t", "%3"}

// paneAndClients answers the first tmux call: the pane's tty (the session's),
// then the clients as "activity control-mode tty".
func paneAndClients(clients string) string {
	return `display-message:#{pane_tty}) printf '/dev/ttys050\n` + clients + `' ;;`
}

var firstCall = []string{"display-message", "-p", "-t", "%3", "#{pane_tty}", ";", "list-clients", "-F", clientFormat}

// tmux (REQ-D-13): the most recently active client switches to the pane
// (and selects it), then the outer terminal showing that client is focused
// by the client's tty, never by the pane's inherited iTerm2 identity.
func TestTmuxSwitchesTheRecentClient(t *testing.T) {
	x := newTools(t, paneAndClients(`100 0 /dev/ttys005\n300 0 /dev/ttys007\n200 0 /dev/ttys006\n`))
	x.procs = []Proc{{PID: 600, PPID: 1, Args: "/Applications/iTerm.app/Contents/MacOS/iTerm2"},
		{PID: 610, PPID: 600, TTY: "/dev/ttys007", Args: "-zsh"}, {PID: 611, PPID: 610, TTY: "/dev/ttys007", Args: "tmux attach"}}
	x.osa.Answer("", "pane", 0)
	res := x.focus(tmuxTarget())
	if res.Adapter != Tmux || res.Level != Pane {
		t.Fatalf("%+v", res)
	}
	want := [][]string{firstCall, append([]string{"switch-client", "-c", "/dev/ttys007", "-t", "%3"}, tmuxPick...)}
	if got := x.tmuxRuns(t); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("tmux %q", got)
	}
	if got := x.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(ITermFocus, "", "/dev/ttys007")) {
		t.Errorf("outer terminal %q", got)
	}
	// a client in Terminal.app: its tab, and the pane inside it
	x = newTools(t, paneAndClients(`5 0 /dev/ttys008`))
	x.procs = []Proc{{PID: 900, PPID: 1, Args: "/System/Applications/Utilities/Terminal.app/Contents/MacOS/Terminal"},
		{PID: 910, PPID: 900, TTY: "/dev/ttys008", Args: "tmux attach"}}
	x.osa.Answer("", "tab", 0)
	if res := x.focus(tmuxTarget()); res.Adapter != Tmux || res.Level != Pane ||
		!slices.Equal(x.osa.Argvs()[0], osa.Argv(TerminalFocus, "/dev/ttys008")) {
		t.Errorf("Terminal.app client %+v %q", res, x.osa.Argvs())
	}
	// a client in a terminal with no tty adapter: that application; a
	// failed switch keeps the outer terminal's level and adapter
	x = newTools(t, paneAndClients(`5 0 /dev/ttys009`)+"\nswitch-client:*) exit 1 ;;")
	x.procs = []Proc{{PID: 800, PPID: 1, Args: "/Applications/WezTerm.app/Contents/MacOS/wezterm-gui"},
		{PID: 810, PPID: 800, TTY: "/dev/ttys009", Args: "tmux"}}
	if res := x.focus(tmuxTarget()); res.Adapter != "app" || res.Level != App ||
		!slices.Equal(x.ran(), []string{"open -a /Applications/WezTerm.app"}) {
		t.Errorf("other outer terminal %+v %q", res, x.ran())
	}
	// iTerm2's tmux integration (-CC): the control client's tty is its
	// gateway tab, so iTerm2 is only activated after the switch
	x = newTools(t, paneAndClients(`9 1 /dev/ttys011\n3 0 /dev/ttys012`))
	x.procs = []Proc{{PID: 600, PPID: 1, Args: "/Applications/iTerm.app/Contents/MacOS/iTerm2"},
		{PID: 620, PPID: 600, TTY: "/dev/ttys011", Args: "tmux -CC attach"}}
	if res := x.focus(tmuxTarget()); res.Level != App || len(x.tmuxRuns(t)) != 2 || len(x.osa.Argvs()) != 0 ||
		!slices.Equal(x.open.Argvs()[0], []string{"-b", "com.googlecode.iterm2"}) {
		t.Errorf("control-mode client %+v %q", res, x.ran())
	}
}

// A program started from a tmux shell inherits TMUX: when the pane is not on
// the session's tty, tmux is left alone and the session's own terminal
// (here Zed, by TERM_PROGRAM) is focused.
func TestTmuxInheritedVariables(t *testing.T) {
	x := newTools(t, `display-message:#{pane_tty}) printf '/dev/ttys099\n9 0 /dev/ttys007' ;;`)
	cwd, _ := filepath.EvalSymlinks(t.TempDir())
	tg := tmuxTarget()
	tg.Env["TERM_PROGRAM"], tg.Cwd = "zed", cwd
	res := x.focus(tg)
	if res.Adapter != Zed || len(x.tmuxRuns(t)) != 1 || !slices.Equal(x.zed.Argvs()[0], []string{cwd}) {
		t.Errorf("%+v tmux %q ran %q", res, x.tmuxRuns(t), x.ran())
	}
}

// With no client attached, a tab in the main terminal attaches to the pane's
// session after the pane is selected; the line is shell-quoted argv with
// tmux by absolute path.
func TestTmuxAttachesWithoutAClient(t *testing.T) {
	x := newTools(t, paneAndClients(``)+"\ndisplay-message:#{session_id}) echo '$2' ;;")
	x.osa.Answer("", "/dev/ttys060", 0)
	res := x.focus(tmuxTarget())
	if res.Adapter != Tmux || res.Level != Pane {
		t.Fatalf("%+v", res)
	}
	if got := x.tmuxRuns(t); len(got) != 2 || !slices.Equal(got[1], append([]string{"display-message", "-p", "-t", "%3", "#{session_id}"}, tmuxPick...)) {
		t.Errorf("tmux %q", got)
	}
	line := "'" + x.f.Tools.Tmux + "' '-S' '/private/tmp/tmux-501/default' 'attach-session' '-t' '$2'"
	if got := x.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(ITermNewTab, line, "")) {
		t.Errorf("attach tab %q", got)
	}
	// an answer that is not a session id never reaches the shell line
	x = newTools(t, paneAndClients(``)+"\ndisplay-message:#{session_id}) echo '$2; rm -rf ~' ;;")
	if res := x.focus(tmuxTarget()); res.Level != App || len(x.osa.Argvs()) != 0 {
		t.Errorf("odd session id %+v %q", res, x.ran())
	}
}

// A malformed identity, a missing tmux or a dead server degrade without
// running anything unsafe (REQ-D-1, REQ-AR-12): to the application above
// the session, else (a tmux pane's usual case) the main terminal.
func TestTmuxDegrades(t *testing.T) {
	zed := []Proc{{PID: 7001, PPID: 600, Args: "claude"}, {PID: 600, PPID: 1, Args: "/Applications/Zed.app/Contents/MacOS/zed"}}
	for name, c := range map[string]struct {
		env   map[string]string
		noBin bool
		procs []Proc
		runs  int
		open  string
	}{
		"pane id with shell text": {map[string]string{"TMUX": "/private/tmp/tmux-501/default,1,0", "TMUX_PANE": "%3;ls"}, false, zed, 0, "-a /Applications/Zed.app"},
		"relative socket":         {map[string]string{"TMUX": "default,1,0", "TMUX_PANE": "%3"}, false, nil, 0, "-b com.googlecode.iterm2"},
		"no tmux program":         {tmuxTarget().Env, true, nil, 0, "-b com.googlecode.iterm2"},
		"server gone":             {tmuxTarget().Env, false, nil, 1, "-b com.googlecode.iterm2"},
	} {
		t.Run(name, func(t *testing.T) {
			x := newTools(t, `display-message:*) exit 1 ;;`)
			x.procs = c.procs
			if c.noBin {
				x.f.Tools.Tmux = ""
			}
			tg := tmuxTarget()
			tg.Env = c.env
			res := x.focus(tg)
			if res.Level != App || len(x.tmuxRuns(t)) != c.runs || len(x.osa.Argvs()) != 0 ||
				strings.Join(x.open.Argvs()[0], " ") != c.open {
				t.Errorf("%+v tmux %q ran %q", res, x.tmuxRuns(t), x.ran())
			}
		})
	}
}

// Ghostty ≥ 1.4 (REQ-D-3, ADR-022: terminals have a tty from 1.4): the
// terminal on the session's tty, by static AppleScript with the tty as argv;
// an older Ghostty, a missing terminal or a refused script degrade to
// activating Ghostty.
func TestGhostty(t *testing.T) {
	tg := &Target{Kind: agent.Interactive, TTY: "/dev/ttys012", Env: map[string]string{"TERM_PROGRAM": "ghostty"}}
	for name, c := range map[string]struct {
		version, answer string
		code            int
		level           Level
		scripts         int
	}{
		"1.4 pane":        {"1.4.0", "pane", 0, Pane, 1},
		"unknown version": {"", "pane", 0, Pane, 1},
		"1.3 app":         {"1.3.1", "pane", 0, App, 0},
		"missing":         {"1.4.2", "missing", 0, App, 1},
		"refused":         {"1.4.2", "", 1, App, 1},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.f.Tools.Ghostty = c.version
			r.osa.Answer("", c.answer, c.code)
			res := r.focus(tg)
			if res.Level != c.level || len(r.osa.Argvs()) != c.scripts {
				t.Fatalf("%+v ran %q", res, r.ran())
			}
			if c.scripts == 1 && !slices.Equal(r.osa.Argvs()[0], osa.Argv(GhosttyFocus, "/dev/ttys012")) {
				t.Errorf("argv %q", r.osa.Argvs())
			}
			if !slices.Equal(r.open.Argvs()[0], []string{"-b", "com.mitchellh.ghostty"}) {
				t.Errorf("open %q", r.open.Argvs())
			}
		})
	}
	// an attach client in Ghostty is found by its tty
	r := newRig(t)
	r.procs = []Proc{{PID: 900, PPID: 1, Args: "/Applications/Ghostty.app/Contents/MacOS/ghostty"},
		{PID: 910, PPID: 900, TTY: "/dev/ttys033", Args: "/Users/s/.local/bin/claude attach 5d705e9a"}}
	r.osa.Answer("", "pane", 0)
	if res := r.focus(bgTarget()); res.Adapter != "attach" || res.Level != Pane ||
		!slices.Equal(r.osa.Argvs()[0], osa.Argv(GhosttyFocus, "/dev/ttys033")) {
		t.Errorf("attach in Ghostty %+v %q", res, r.osa.Argvs())
	}
}

// WezTerm (REQ-D-14) and kitty (REQ-D-15): the CLI selects the pane by the
// captured id, then the application is activated; without the id, the
// program or kitty's socket, the application only.
func TestWezTermAndKitty(t *testing.T) {
	wez := &Target{Kind: agent.Interactive, Env: map[string]string{"TERM_PROGRAM": "WezTerm", "WEZTERM_PANE": "4"}}
	kit := &Target{Kind: agent.Interactive, Env: map[string]string{"KITTY_WINDOW_ID": "7", "KITTY_LISTEN_ON": "unix:/tmp/kitty-88",
		"TERM_PROGRAM": "iTerm.app"}} // inherited from the shell kitty was started in
	x := newTools(t, "")
	if res := x.focus(wez); res.Adapter != WezTerm || res.Level != Pane ||
		!slices.Equal(x.wez.Argvs()[0], []string{"cli", "--no-auto-start", "activate-pane", "--pane-id", "4"}) ||
		!slices.Equal(x.open.Argvs()[0], []string{"-b", "com.github.wez.wezterm"}) {
		t.Errorf("wezterm %+v %q", res, x.ran())
	}
	if res := x.focus(kit); res.Adapter != Kitty || res.Level != Pane ||
		!slices.Equal(x.kit.Argvs()[0], []string{"@", "--to", "unix:/tmp/kitty-88", "focus-window", "--match", "id:7"}) ||
		!slices.Equal(x.open.Argvs()[1], []string{"-b", "net.kovidgoyal.kitty"}) {
		t.Errorf("kitty %+v %q", res, x.ran())
	}
	for name, c := range map[string]struct {
		tg   *Target
		prep func(x *tools)
		cli  func(x *tools) *shim.Shim
		bid  string
	}{
		"wezterm fails":       {wez, func(x *tools) { x.wez.Answer("", "", 1) }, func(x *tools) *shim.Shim { return x.wez }, "com.github.wez.wezterm"},
		"wezterm bad pane id": {&Target{Kind: agent.Interactive, Env: map[string]string{"WEZTERM_PANE": "4 --x"}}, nil, nil, "com.github.wez.wezterm"},
		"no wezterm program":  {wez, func(x *tools) { x.f.Tools.WezTerm = "" }, nil, "com.github.wez.wezterm"},
		"kitty no socket":     {&Target{Kind: agent.Interactive, Env: map[string]string{"KITTY_WINDOW_ID": "7"}}, nil, nil, "net.kovidgoyal.kitty"},
		"kitty over tcp":      {&Target{Kind: agent.Interactive, Env: map[string]string{"KITTY_WINDOW_ID": "7", "KITTY_LISTEN_ON": "tcp:10.0.0.9:5000"}}, nil, nil, "net.kovidgoyal.kitty"},
		"kitty refuses":       {kit, func(x *tools) { x.kit.Answer("", "", 1) }, func(x *tools) *shim.Shim { return x.kit }, "net.kovidgoyal.kitty"},
	} {
		t.Run(name, func(t *testing.T) {
			x := newTools(t, "")
			if c.prep != nil {
				c.prep(x)
			}
			res := x.focus(c.tg)
			want := []string{"open -b " + c.bid}
			if c.cli != nil {
				want = append([]string{filepath.Base(c.cli(x).Path)}, want...)
			}
			var ran []string
			for _, s := range x.ran() {
				if !strings.HasPrefix(s, "open") {
					s = strings.Fields(s)[0]
				}
				ran = append(ran, s)
			}
			if res.Level != App || !slices.Equal(ran, want) {
				t.Errorf("%+v ran %q, want %q", res, x.ran(), want)
			}
		})
	}
}

// Editor terminals (REQ-D-16): the editor's CLI opens the session's git work
// tree (a subdirectory would open as a new project), window level; without
// the CLI or a directory, the application above the session, else by
// bundle id. Cursor says vscode and is told apart by its bundle id.
func TestEditors(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(root, "proj")
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	os.MkdirAll(filepath.Join(repo, "pkg", "sub"), 0o755)
	plain := filepath.Join(root, "plain")
	os.MkdirAll(plain, 0o755)
	zedEnv := map[string]string{"TERM_PROGRAM": "zed", "ZED_TERM": "true", "__CFBundleIdentifier": "dev.zed.Zed"}
	x := newTools(t, "")
	for cwd, want := range map[string]string{filepath.Join(repo, "pkg", "sub"): repo, repo: repo, plain: plain} {
		res := x.focus(&Target{Kind: agent.Interactive, PID: 7, Cwd: cwd, Env: zedEnv})
		if got := x.zed.Argvs(); res.Adapter != Zed || res.Level != Window || !slices.Equal(got[len(got)-1], []string{want}) {
			t.Errorf("cwd %s: %+v zed %q", cwd, res, got)
		}
	}
	if len(x.open.Argvs()) != 0 {
		t.Errorf("the CLI raises the window itself: %q", x.open.Argvs())
	}
	// no editor variables at all: the application above the session is Zed
	x = newTools(t, "")
	x.procs = []Proc{{PID: 7, PPID: 600, Args: "claude"}, {PID: 600, PPID: 1, Args: "/Applications/Zed.app/Contents/MacOS/zed"}}
	if res := x.focus(&Target{Kind: agent.Interactive, PID: 7, Cwd: repo}); res.Adapter != Zed || res.Level != Window ||
		!slices.Equal(x.ran(), []string{"zed " + repo}) {
		t.Errorf("Zed by its process: %+v %q", res, x.ran())
	}
	insiders := []Proc{{PID: 7, PPID: 600, Args: "claude"}, {PID: 600, PPID: 1, Args: "/Applications/Visual Studio Code - Insiders.app/Contents/MacOS/Electron"}}
	zedProcs := []Proc{{PID: 7, PPID: 600, Args: "claude"}, {PID: 600, PPID: 1, Args: "/Applications/Zed Preview.app/Contents/MacOS/zed"}}
	for name, c := range map[string]struct {
		tg    *Target
		procs []Proc
		prep  func(x *tools)
		ran   []string
	}{
		"no cwd → ancestor":       {&Target{Kind: agent.Interactive, PID: 7, Env: zedEnv}, zedProcs, nil, []string{"open -a /Applications/Zed Preview.app"}},
		"cwd gone → bundle":       {&Target{Kind: agent.Interactive, PID: 7, Cwd: filepath.Join(root, "gone"), Env: zedEnv}, nil, nil, []string{"open -b dev.zed.Zed"}},
		"relative cwd → bundle":   {&Target{Kind: agent.Interactive, PID: 7, Cwd: "proj", Env: zedEnv}, nil, nil, []string{"open -b dev.zed.Zed"}},
		"CLI fails → bundle":      {&Target{Kind: agent.Interactive, PID: 7, Cwd: repo, Env: zedEnv}, nil, func(x *tools) { x.zed.Answer("", "", 1) }, []string{"zed " + repo, "open -b dev.zed.Zed"}},
		"Cursor without its CLI":  {&Target{Kind: agent.Interactive, PID: 7, Cwd: repo, Env: map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": BundleIDs[Cursor]}}, nil, nil, []string{"open -b " + BundleIDs[Cursor]}},
		"VS Code without its CLI": {&Target{Kind: agent.Interactive, PID: 7, Cwd: repo, Env: map[string]string{"TERM_PROGRAM": "vscode"}}, nil, nil, []string{"open -b com.microsoft.VSCode"}},
		"VS Code Insiders":        {&Target{Kind: agent.Interactive, PID: 7, Cwd: repo, Env: map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": "com.microsoft.VSCodeInsiders"}}, insiders, func(x *tools) { x.f.Tools.Editors[VSCode] = x.zed.Path }, []string{"open -a /Applications/Visual Studio Code - Insiders.app"}},
		"Warp → app":              {&Target{Kind: agent.Interactive, PID: 7, Cwd: repo, Env: map[string]string{"TERM_PROGRAM": "WarpTerminal"}}, nil, nil, []string{"open -b dev.warp.Warp-Stable"}},
	} {
		t.Run(name, func(t *testing.T) {
			x := newTools(t, "")
			x.procs = c.procs
			if c.prep != nil {
				c.prep(x)
			}
			res := x.focus(c.tg)
			if res.Level != App || !slices.Equal(x.ran(), c.ran) {
				t.Errorf("%+v ran %q, want %q", res, x.ran(), c.ran)
			}
		})
	}
	if ProjectDir("", "") != "" || ProjectDir("relative", "") != "" || ProjectDir(filepath.Join(repo, ".git", "x"), "") != "" {
		t.Error("ProjectDir accepted a non-directory")
	}
	// a repository at home (dotfiles) is not a project's work tree
	if got := ProjectDir(filepath.Join(repo, "pkg"), repo); got != filepath.Join(repo, "pkg") {
		t.Errorf("ProjectDir climbed to home: %s", got)
	}
	if got := ProjectDir(repo, repo); got != repo {
		t.Errorf("ProjectDir of home itself: %s", got)
	}
}

// Which adapter a captured environment selects: tmux first, then a terminal
// that sets its own TERM_PROGRAM, then kitty's window id over an inherited
// iTerm2 or Terminal.app identity, then the other ids.
func TestTerminalOfAdapters(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"TMUX": "/tmp/t,1,0", "TERM_PROGRAM": "ghostty"}, Tmux},
		{map[string]string{"TMUX_PANE": "%1"}, Tmux},
		{map[string]string{"TERM_PROGRAM": "ghostty", "ITERM_SESSION_ID": "w0t0p0:x"}, Ghostty},
		{map[string]string{"TERM_PROGRAM": "WezTerm", "KITTY_WINDOW_ID": "3"}, WezTerm},
		{map[string]string{"WEZTERM_PANE": "2"}, WezTerm},
		{map[string]string{"KITTY_WINDOW_ID": "3", "TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w0t0p0:x"}, Kitty},
		{map[string]string{"KITTY_WINDOW_ID": "3", "TERM_PROGRAM": "Apple_Terminal"}, Kitty},
		{map[string]string{"TERM_PROGRAM": "zed"}, Zed},
		{map[string]string{"ZED_TERM": "true"}, Zed},
		{map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": "com.microsoft.VSCode"}, VSCode},
		{map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": BundleIDs[Cursor]}, Cursor},
		{map[string]string{"TERM_PROGRAM": "WarpTerminal"}, Warp},
		{map[string]string{"TERM_PROGRAM": "Hyper"}, ""},
	} {
		if got := TerminalOf(c.env); got != c.want {
			t.Errorf("%v: %q, want %q", c.env, got, c.want)
		}
	}
}

// The further terminals' presence inputs (REQ-D-18, REQ-D-20): Ghostty by
// AppleScript (1.4+), WezTerm and kitty by their CLIs when Launch Services
// says they are frontmost, tmux through the frontmost terminal's current
// tab and the clients on it; editors and Warp have none.
func TestPresenceInputsBeyondT8(t *testing.T) {
	x := newTools(t, `list-clients:) printf '/dev/ttys040 %%9 /dev/ttys049\n/dev/ttys041 %%3 /dev/ttys050\n' ;;`)
	ls := shim.New(t, filepath.Dir(x.osa.Path), "lsappinfo")
	ls.Answer("front", "ASN:0x0-1a01a:\n", 0)
	x.f.Tools.Lsappinfo = ls.Path
	p := Presence{OSA: x.f.OSA, Tools: x.f.Tools}
	front := func(bundle string) { ls.Answer("info", `"CFBundleIdentifier"="`+bundle+`"`+"\n", 0) }

	name, gh, id, ok := p.Locate(map[string]string{"TERM_PROGRAM": "ghostty"}, "/dev/ttys012")
	x.osa.Answer("", "front\tT-1\t/dev/ttys012", 0)
	front("com.googlecode.iterm2")
	if pane, err := gh.Current(); err != nil || pane.Front || len(x.osa.Argvs()) != 0 {
		t.Errorf("ghostty behind iTerm2 read as front, or was asked: %+v %v %q", pane, err, x.osa.Argvs())
	}
	// Launch Services decides who is in front: Ghostty 1.4.0's own
	// `frontmost` reads false even when it is (D-V101-3)
	front("com.mitchellh.ghostty")
	if pane, err := gh.Current(); !ok || name != Ghostty || id != "" || err != nil || pane.TTY != "/dev/ttys012" ||
		!slices.Equal(x.osa.Argvs()[0], osa.Argv(GhosttyCurrent)) || slices.Contains(GhosttyCurrent, `if not frontmost then return "back"`) {
		t.Errorf("ghostty %s %v %+v %v", name, ok, pane, err)
	}
	p.Tools.Ghostty = "1.3.1"
	if _, _, _, ok := p.Locate(map[string]string{"TERM_PROGRAM": "ghostty"}, ""); ok {
		t.Error("Ghostty 1.3 has no presence input")
	}

	_, wz, id, ok := p.Locate(map[string]string{"WEZTERM_PANE": "4"}, "")
	x.wez.Answer("cli", `[{"idle_time":{"secs":9,"nanos":0},"focused_pane_id":2},{"idle_time":{"secs":0,"nanos":5},"focused_pane_id":4}]`, 0)
	front("com.github.wez.wezterm")
	if pane, err := wz.Current(); !ok || id != "4" || err != nil || pane != presenceFront("4") {
		t.Errorf("wezterm %v %+v %v", ok, pane, err)
	}
	if got := ls.Argvs(); !slices.Equal(got[len(got)-1], []string{"info", "-only", "bundleid", "ASN:0x0-0x1a01a:"}) {
		t.Errorf("lsappinfo %q", got)
	}
	front("com.googlecode.iterm2")
	if pane, err := wz.Current(); err != nil || pane.Front {
		t.Errorf("wezterm behind: %+v %v", pane, err)
	}

	_, kt, id, ok := p.Locate(map[string]string{"KITTY_WINDOW_ID": "7", "KITTY_LISTEN_ON": "unix:/tmp/kitty-88"}, "")
	x.kit.Answer("@", `[{"tabs":[{"windows":[{"id":6,"is_focused":false},{"id":7,"is_focused":true}]}]}]`, 0)
	front("net.kovidgoyal.kitty")
	if pane, err := kt.Current(); !ok || id != "7" || err != nil || pane != presenceFront("7") ||
		!slices.Equal(x.kit.Argvs()[0], []string{"@", "--to", "unix:/tmp/kitty-88", "ls"}) {
		t.Errorf("kitty %v %+v %v", ok, pane, err)
	}
	if _, _, _, ok := p.Locate(map[string]string{"KITTY_WINDOW_ID": "7"}, ""); ok {
		t.Error("kitty without a socket has a presence input")
	}

	name, tx, id, ok := p.Locate(tmuxTarget().Env, "/dev/ttys050")
	front("com.googlecode.iterm2")
	x.osa.Answer("", "front\t"+uuid+"\t/dev/ttys041", 0)
	// matched by the pane's tty when the session's is known (an inherited
	// TMUX_PANE never matches), by the pane id otherwise
	if pane, err := tx.Current(); !ok || name != "tmux /private/tmp/tmux-501/default" || id != "" || err != nil ||
		pane != (presence.Pane{Front: true, ID: "%3", TTY: "/dev/ttys050"}) {
		t.Errorf("tmux %s %v %q %+v %v", name, ok, id, pane, err)
	}
	if _, _, id, _ := p.Locate(tmuxTarget().Env, ""); id != "%3" {
		t.Errorf("tmux without a tty: pane id %q", id)
	}
	x.osa.Answer("", "front\t"+uuid+"\t/dev/ttys099", 0) // iTerm2 in front, not on a client
	if pane, err := tx.Current(); err != nil || !pane.Front || pane.ID != "" {
		t.Errorf("tmux other tab %+v %v", pane, err)
	}
	front("com.github.wez.wezterm") // a terminal that cannot say its tab's tty
	if pane, err := tx.Current(); err != nil || pane.Front {
		t.Errorf("tmux in WezTerm %+v %v", pane, err)
	}
	ls.Answer("front", "garbage", 0)
	if _, err := tx.Current(); err == nil {
		t.Error("an unreadable frontmost application read as an answer")
	}

	for _, env := range []map[string]string{{"TERM_PROGRAM": "zed"}, {"TERM_PROGRAM": "vscode"}, {"TERM_PROGRAM": "WarpTerminal"}} {
		if _, _, _, ok := p.Locate(env, ""); ok {
			t.Errorf("%v has a presence input", env)
		}
	}
}

func presenceFront(id string) presence.Pane { return presence.Pane{Front: true, ID: id} }

// doctor's capability rows for the further terminals (REQ-CL-8, REQ-D-15):
// what a click reaches on each installed one, the kitty.conf lines, the
// Ghostty version gate, a missing editor CLI.
func TestTerminalCapabilityRows(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	plutil := shim.New(t, "", "plutil")
	plutil.Answer("", "1.2.3\n", 0)
	bundle := func(n string) string { p := filepath.Join(root, n+".app"); os.MkdirAll(p, 0o755); return p }
	bin := func(n string) string {
		p := filepath.Join(root, "bin", n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
		return p
	}
	a := Apps{Plutil: plutil.Path,
		Bundles: map[string]string{Ghostty: bundle("Ghostty"), Kitty: bundle("kitty"), Zed: bundle("Zed"), VSCode: bundle("Code"),
			WezTerm: filepath.Join(root, "absent.app")},
		Bins: map[string][]string{Tmux: {filepath.Join(root, "nope"), bin("tmux")}, "kitten": {bin("kitten")}, Zed: {bin("zed")}}}
	rows := map[string]doctor.Finding{}
	for _, f := range Checks(a, Record{V: 1}, "iterm2") {
		rows[f.Check] = f
	}
	for check, want := range map[string]string{
		"focus adapters": "ok Ghostty 1.2.3 (app: pane focus needs 1.4), kitty (pane, with a remote-control socket), tmux (pane",
		"focus ghostty":  "warn Ghostty 1.2.3 cannot find a terminal by tty",
		"focus kitty":    "info kitten at " + filepath.Join(root, "bin", "kitten"),
		"focus tmux":     "info tmux at " + filepath.Join(root, "bin", "tmux"),
		"focus zed":      "info Zed: a click opens the session's directory with " + filepath.Join(root, "bin", "zed"),
		"focus vscode":   "warn VS Code's command-line tool is not installed",
	} {
		if got := fmt.Sprintf("%s %s", rows[check].Status, rows[check].Evidence); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q, want prefix %q", check, got, want)
		}
	}
	if ev := rows["focus kitty"].Evidence; !strings.Contains(ev, "allow_remote_control") || !strings.Contains(ev, "listen_on unix:") {
		t.Errorf("kitty.conf guidance missing: %q", ev)
	}
	if _, ok := rows["focus wezterm"]; ok {
		t.Error("a row for a terminal that is not installed")
	}
	plutil.Answer("", "1.4.0\n", 0)
	for _, f := range Checks(a, Record{V: 1}, "iterm2") {
		if f.Check == "focus ghostty" && (f.Status != doctor.Note || !strings.Contains(f.Evidence, "by tty")) {
			t.Errorf("Ghostty 1.4: %+v", f)
		}
	}
	if tl := a.Tools(); tl.Tmux != filepath.Join(root, "bin", "tmux") || tl.Editors[VSCode] != "" || tl.Ghostty != "1.4.0" {
		t.Errorf("tools %+v", tl)
	}
	// an unreadable version: a click tries the script, and doctor says so
	plutil.Answer("", "", 1)
	for _, f := range Checks(a, Record{V: 1}, "iterm2") {
		if f.Check == "focus ghostty" && (f.Status != doctor.Note || !strings.Contains(f.Evidence, "unreadable")) ||
			f.Check == "focus adapters" && !strings.Contains(f.Evidence, "Ghostty (pane from 1.4)") {
			t.Errorf("Ghostty version unknown: %+v", f)
		}
	}
	// no Ghostty: its version is never read
	a.Bundles[Ghostty] = filepath.Join(root, "absent-ghostty.app")
	n := len(plutil.Argvs())
	if a.Tools(); len(plutil.Argvs()) != n {
		t.Error("plutil ran for a Ghostty that is not installed")
	}
}

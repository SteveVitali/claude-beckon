package focus

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/osa"
)

// Level is how close a focus got (REQ-D-1): the exact pane, its tab, its
// window (an editor's, REQ-D-16), the terminal application, or nothing.
type Level string

const (
	Pane   Level = "pane"
	Tab    Level = "tab"
	Window Level = "window"
	App    Level = "app"
	None   Level = "none"
)

// The terminals and editors the adapters drive, the terminals as
// focus.attach_terminal names them.
const (
	ITerm2   = "iterm2"
	Terminal = "terminal"
	Ghostty  = "ghostty"
	WezTerm  = "wezterm"
	Kitty    = "kitty"
	Tmux     = "tmux"
	Zed      = "zed"
	VSCode   = "vscode"
	Cursor   = "cursor"
	Warp     = "warp"
)

// BundleIDs are the applications focus can activate, by name.
var BundleIDs = map[string]string{
	ITerm2: "com.googlecode.iterm2", Terminal: "com.apple.Terminal", Ghostty: "com.mitchellh.ghostty",
	WezTerm: "com.github.wez.wezterm", Kitty: "net.kovidgoyal.kitty", Zed: "dev.zed.Zed",
	VSCode: "com.microsoft.VSCode", Cursor: "com.todesktop.230313mzl4w4u92", Warp: "dev.warp.Warp-Stable",
}

// OpenPath is macOS's open, which activates an application without
// AppleScript (and so without an Automation prompt).
const OpenPath = "/usr/bin/open"

// Target is what focus brings the operator to: a session's kind and terminal
// identity as the hook captured it (REQ-A-6).
type Target struct {
	Label string
	Kind  agent.SessionKind
	PID   int
	// Env is the allowlisted terminal environment; TTY the controlling
	// terminal. A background session's are never read (REQ-D-8).
	Env       map[string]string
	TTY       string
	Agent     string
	ConfigDir string
	Start     time.Time
	SessionID string
	Job       string
	// Cwd is the session's working directory, which an editor's CLI opens.
	Cwd string
}

// Script is one application's last AppleScript result, for doctor
// (REQ-D-12): Code 0 when the call worked.
type Script struct {
	At   time.Time `json:"at"`
	Code int       `json:"code"`
	Msg  string    `json:"msg,omitempty"`
}

// Result is what one focus did.
type Result struct {
	// Adapter names the path taken: iterm2, terminal, attach, app or none.
	Adapter string `json:"adapter"`
	Level   Level  `json:"level"`
	// Steps are the attempts in order, each with its outcome, for the log.
	Steps []string `json:"steps"`
	// Scripts are the AppleScript results of this run, by terminal.
	Scripts map[string]Script `json:"-"`
}

// Summary is one line for the operator.
func (r Result) Summary() string {
	return fmt.Sprintf("%s (%s): %s", r.Level, r.Adapter, strings.Join(r.Steps, "; "))
}

func (r *Result) step(format string, args ...any) {
	r.Steps = append(r.Steps, fmt.Sprintf(format, args...))
}

// Focuser runs the adapters. Every program it runs is named by absolute
// path and receives session data only as separate argv elements
// (REQ-AR-12, REQ-C-7).
type Focuser struct {
	OSA osa.Runner
	// Open is open's path ("" is OpenPath); IT2 is iTerm2's it2 CLI, ""
	// when it is absent or iTerm2 is older than 3.7 (REQ-B-3).
	Open string
	IT2  string
	// Procs lists the processes (nil: none can be listed).
	Procs func() ([]Proc, error)
	// Attach is the agent's argv that attaches to a background session.
	Attach func(Target) ([]string, error)
	// AttachTerminal is focus.attach_terminal; Installed says whether a
	// terminal application is installed; Hosts are the live interactive
	// sessions, which `auto` counts (REQ-D-17).
	AttachTerminal string
	Installed      func(term string) bool
	Hosts          []Target
	// Tools are the other adapters' programs.
	Tools Tools
	// Now stamps Script results; nil is time.Now.
	Now func() time.Time
	// Linux focuses the way Linux can (REQ-PL-2): tmux, WezTerm and kitty
	// select the pane with their own CLIs, and nothing activates or raises
	// a window (X11/Wayland window raising is a non-goal).
	Linux bool

	procs  []Proc
	listed bool
}

// Focus brings the operator to t, or with t nil (the session exited or was
// dropped) to the main terminal (REQ-CL-4). It never fails: each adapter
// degrades to activating its application, then to nothing (REQ-D-1).
func (f *Focuser) Focus(t *Target) Result {
	r := Result{Adapter: "none", Level: None, Scripts: map[string]Script{}}
	switch {
	case t == nil && f.Linux:
		r.step("no live session: nothing to focus (no window raising on Linux)")
	case t == nil:
		term := f.MainTerminal()
		r.step("no live session: activating the main terminal (%s)", term)
		f.activate(&r, term)
	case t.Kind == agent.Headless:
		r.step("a headless session has no terminal")
	case t.Kind == agent.Background && f.Linux:
		r.step("a background session has no terminal to focus on Linux; `claude attach` reaches it")
	case t.Kind == agent.Background:
		f.attach(&r, *t)
	default:
		f.interactive(&r, *t)
	}
	return r
}

// TerminalOf names the terminal or editor a captured environment belongs to,
// "" when none is recognised. A tmux pane is tmux's whichever terminal shows
// it. A terminal that sets TERM_PROGRAM decides next: one started from
// another terminal's shell inherits that one's variables but sets its own.
// kitty sets no TERM_PROGRAM, so its window id outranks an inherited iTerm2
// or Terminal.app one.
func TerminalOf(env map[string]string) string {
	tp := env["TERM_PROGRAM"]
	if env["TMUX"] != "" || env["TMUX_PANE"] != "" {
		return Tmux
	}
	if t, ok := termPrograms[tp]; ok {
		if t == VSCode && env["__CFBundleIdentifier"] == BundleIDs[Cursor] {
			return Cursor // Cursor's terminal says vscode
		}
		return t
	}
	switch {
	case env["KITTY_WINDOW_ID"] != "":
		return Kitty
	case tp == "iTerm.app" || tp == "" && env["ITERM_SESSION_ID"] != "":
		return ITerm2
	case tp == "Apple_Terminal":
		return Terminal
	case env["WEZTERM_PANE"] != "":
		return WezTerm
	case env["ZED_TERM"] != "":
		return Zed
	}
	return ""
}

// termPrograms are the TERM_PROGRAM values that terminals other than
// iTerm2 and Terminal.app set for their shells.
var termPrograms = map[string]string{"ghostty": Ghostty, "WezTerm": WezTerm, "zed": Zed, "vscode": VSCode,
	"WarpTerminal": Warp}

// interactive focuses a session's own terminal: by its identity, else by
// the application hosting its process, else nothing.
func (f *Focuser) interactive(r *Result, t Target) { f.route(r, t, TerminalOf(t.Env)) }

// route runs term's adapter ("" finds the application above the session).
func (f *Focuser) route(r *Result, t Target, term string) {
	if f.Linux && term != Tmux && term != WezTerm && term != Kitty {
		r.step("no focus adapter for %s on Linux: tmux, WezTerm and kitty only", orUnknown(term))
		return
	}
	app := ""
	if term == "" {
		term, app = f.host(t.PID)
	}
	switch term {
	case ITerm2:
		f.iterm2(r, sessionUUID(t.Env["ITERM_SESSION_ID"]), t.TTY)
	case Terminal:
		f.terminal(r, t.TTY)
	case Ghostty:
		f.ghostty(r, t.TTY)
	case Tmux:
		f.tmux(r, t)
	case WezTerm:
		f.wezterm(r, t.Env["WEZTERM_PANE"])
	case Kitty:
		f.kitty(r, t.Env["KITTY_WINDOW_ID"], t.Env["KITTY_LISTEN_ON"])
	case Zed, VSCode, Cursor:
		f.editor(r, term, t)
	case Warp:
		f.activate(r, Warp)
	case "":
		if app == "" {
			r.step("no terminal application found above pid %d", t.PID)
			return
		}
		f.activateApp(r, app)
	}
}

// sessionUUID is the unique id part of ITERM_SESSION_ID ("w0t1p0:<uuid>"),
// "" unless it has a UUID's shape (it reaches it2's argv).
func sessionUUID(v string) string {
	if i := strings.LastIndexByte(v, ':'); i >= 0 {
		v = v[i+1:]
	}
	if !uuidShape.MatchString(v) {
		return ""
	}
	return v
}

var uuidShape = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)

// MainTerminal is the terminal new attach tabs open in (REQ-D-17):
// focus.attach_terminal, where `auto` is the terminal hosting the most live
// interactive sessions, else iTerm2 when installed, else Terminal.app.
func (f *Focuser) MainTerminal() string {
	if f.AttachTerminal != "" && f.AttachTerminal != "auto" {
		return f.AttachTerminal
	}
	count := map[string]int{}
	for _, h := range f.Hosts {
		if h.Kind == agent.Interactive {
			count[TerminalOf(h.Env)]++
		}
	}
	switch {
	case count[ITerm2] > 0 && count[ITerm2] >= count[Terminal]:
		return ITerm2
	case count[Terminal] > 0:
		return Terminal
	case f.Installed == nil || f.Installed(ITerm2):
		return ITerm2
	}
	return Terminal
}

// activate brings a terminal application forward by bundle id (the second
// rung of the ladder).
func (f *Focuser) activate(r *Result, term string) {
	if f.Linux {
		r.step("no window raising on Linux (%s)", term)
		return
	}
	id, ok := BundleIDs[term]
	if !ok {
		r.step("no application for %q", term)
		return
	}
	f.open(r, "-b", id)
}

// activateApp brings the application bundle at path forward.
func (f *Focuser) activateApp(r *Result, path string) {
	if f.Linux {
		r.step("no window raising on Linux (%s)", path)
		return
	}
	f.open(r, "-a", path)
}

func (f *Focuser) open(r *Result, flag, app string) {
	p := f.Open
	if p == "" {
		p = OpenPath
	}
	// focus.applescript_timeout is AppleScript's; activating is the last
	// rung and gets the 5 s cap
	if _, err := osa.Exec(p, osa.MaxTimeout, flag, app); err != nil {
		r.step("activate %s: %v", app, err)
		return
	}
	r.Adapter, r.Level = "app", App
	r.step("activated %s", app)
}

// script runs an AppleScript program against term's application and records
// its result for doctor.
func (f *Focuser) script(r *Result, term string, src []string, args ...string) (string, error) {
	out, err := f.OSA.Run(src, args...)
	s := Script{At: f.now().UTC(), Code: osa.Code(err)}
	if err != nil {
		s.Msg = err.Error()
		if s.Code == 0 {
			s.Code = -1 // a failure without an AppleScript number
		}
	}
	r.Scripts[term] = s
	return out, err
}

func (f *Focuser) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

package focus

import "github.com/SteveVitali/claude-beckon/internal/osa"

// The AppleScript programs. Each is static source: everything session-derived
// (an id, a tty, the attach command line) arrives through `on run argv`
// (REQ-AR-12). Each reads every window's ids or ttys in one Apple event per
// window rather than one per session, which keeps a click well inside 1.5 s
// (note 04 F1: 1.24 s when iterating 14 sessions one by one).

// ITermFocus selects the iTerm2 session whose unique id is argv 1, else
// whose tty is argv 2, with its tab and window, and activates iTerm2
// (REQ-D-2). It prints "pane", or "missing" when no session matches.
var ITermFocus = []string{
	"on run argv",
	"set {theID, theTTY} to argv",
	`tell application id "com.googlecode.iterm2"`,
	"repeat with pass from 1 to 2",
	"set want to theID",
	"if pass is 2 then set want to theTTY",
	`if want is not "" then`,
	"set wids to id of windows",
	"repeat with wi from 1 to count of wids",
	// by id: `repeat with w in windows` yields `item k of windows`,
	// which selecting a window reorders
	"set w to window id (item wi of wids)",
	"if pass is 1 then",
	"set keys to id of sessions of tabs of w",
	"else",
	"set keys to tty of sessions of tabs of w",
	"end if",
	"repeat with ti from 1 to count of keys",
	"set tk to item ti of keys",
	"if class of tk is not list then set tk to {tk}",
	"repeat with si from 1 to count of tk",
	"if item si of tk is want then",
	"set t to tab ti of w",
	"select w", // first: selecting a session of a window behind does not raise it
	"tell t to select",
	"tell session si of t to select",
	"activate",
	`return "pane"`,
	"end if",
	"end repeat",
	"end repeat",
	"end repeat",
	"end if",
	"end repeat",
	"end tell",
	`return "missing"`,
	"end run",
}

// ITermNewTab opens a tab in iTerm2's current window (a new window when it
// has none), types argv 1 into its shell, activates iTerm2 and prints the
// new session's tty (REQ-D-9). A non-empty argv 2 names the window by id
// instead of the current one.
var ITermNewTab = []string{
	"on run argv",
	"set {theLine, theWindow} to argv",
	`tell application id "com.googlecode.iterm2"`,
	`if theWindow is not "" then`,
	"set w to window id (theWindow as integer)",
	"tell w to create tab with default profile",
	"else if (count of windows) is 0 then",
	"set w to (create window with default profile)",
	"else",
	"set w to current window",
	"if w is missing value then set w to item 1 of windows",
	"tell w to create tab with default profile",
	"end if",
	"set s to current session of w",
	"tell s to write text theLine",
	"activate",
	"return tty of s",
	"end tell",
	"end run",
}

// TerminalFocus selects the Terminal.app tab whose tty is argv 1, raises its
// window and activates Terminal (REQ-D-11). It prints "tab", or "missing".
var TerminalFocus = []string{
	"on run argv",
	"set theTTY to item 1 of argv",
	`tell application id "com.apple.Terminal"`,
	"set wids to id of windows",
	"repeat with wi from 1 to count of wids",
	"set w to window id (item wi of wids)",
	"set ttys to tty of tabs of w",
	"if class of ttys is not list then set ttys to {ttys}",
	"repeat with ti from 1 to count of ttys",
	"if item ti of ttys is theTTY then",
	"set selected of tab ti of w to true",
	"set index of w to 1",
	"activate",
	`return "tab"`,
	"end if",
	"end repeat",
	"end repeat",
	"end tell",
	`return "missing"`,
	"end run",
}

// TerminalNewWindow runs argv 1 in a new Terminal.app window (Terminal's
// scripting opens tabs only through System Events keystrokes, which need an
// Accessibility grant), activates Terminal and prints the tab's tty.
var TerminalNewWindow = []string{
	"on run argv",
	"set theLine to item 1 of argv",
	`tell application id "com.apple.Terminal"`,
	"set t to do script theLine",
	"activate",
	"return tty of t",
	"end tell",
	"end run",
}

// iterm2 focuses the iTerm2 session with this unique id (else on this tty):
// `it2 session focus <uuid>` where iTerm2 ≥ 3.7 ships it2 (REQ-B-3), else
// AppleScript; on failure it degrades to activating iTerm2.
func (f *Focuser) iterm2(r *Result, uuid, tty string) {
	if uuid != "" && f.IT2 != "" {
		_, err := osa.Exec(f.IT2, f.OSA.Limit(), "session", "focus", uuid)
		if err == nil {
			r.step("it2 focused session %s", uuid)
			f.activate(r, ITerm2) // it2 selects the session; open brings iTerm2 forward
			r.Adapter, r.Level = ITerm2, Pane
			return
		}
		r.step("it2 session focus: %v", err)
	}
	if uuid == "" && tty == "" {
		r.step("no iTerm2 session id or tty")
		f.activate(r, ITerm2)
		return
	}
	out, err := f.script(r, ITerm2, ITermFocus, uuid, tty)
	switch {
	case err != nil:
		r.step("iTerm2 AppleScript: %v", err)
	case out == "pane":
		r.step("iTerm2 selected session %s", orTTY(uuid, tty))
		f.raise(r, ITerm2, Pane)
		return
	default:
		r.step("iTerm2 has no session %s", orTTY(uuid, tty))
	}
	f.activate(r, ITerm2)
}

// terminal focuses the Terminal.app tab on tty; on failure it degrades to
// activating Terminal.
func (f *Focuser) terminal(r *Result, tty string) {
	if tty == "" {
		r.step("no tty for the Terminal tab")
		f.activate(r, Terminal)
		return
	}
	out, err := f.script(r, Terminal, TerminalFocus, tty)
	switch {
	case err != nil:
		r.step("Terminal AppleScript: %v", err)
	case out == "tab":
		r.step("Terminal selected the tab on %s", tty)
		f.raise(r, Terminal, Tab)
		return
	default:
		r.step("Terminal has no tab on %s", tty)
	}
	f.activate(r, Terminal)
}

// raise activates term through LaunchServices after its AppleScript selected
// the session's window and ran `activate`: that activate brings the
// application forward but can leave the operator on another Space, away from
// the window (a full-screen one above all), where open switches to the
// window's Space. The script already reached level, so a failing open does
// not lower it.
func (f *Focuser) raise(r *Result, term string, level Level) {
	f.activate(r, term)
	r.Adapter, r.Level = term, level
}

func orTTY(uuid, tty string) string {
	if uuid != "" {
		return uuid
	}
	return "on " + tty
}

// GhosttyFocus focuses the Ghostty terminal whose tty is argv 1, bringing
// its window to the front, and activates Ghostty (REQ-D-3; the AppleScript
// dictionary of Ghostty 1.4, whose terminals have a tty). It prints "pane",
// or "missing".
var GhosttyFocus = []string{
	"on run argv",
	"set theTTY to item 1 of argv",
	`tell application id "com.mitchellh.ghostty"`,
	"set ttys to tty of terminals",
	"if class of ttys is not list then set ttys to {ttys}",
	"repeat with i from 1 to count of ttys",
	"if item i of ttys is theTTY then",
	"focus terminal i",
	"activate",
	`return "pane"`,
	"end if",
	"end repeat",
	"end tell",
	`return "missing"`,
	"end run",
}

// ghostty focuses the Ghostty terminal on tty (REQ-D-3). A Ghostty older
// than GhosttySince has no terminal tty to match, so it is only activated;
// a failing script (a changed preview dictionary, or
// `macos-applescript = false`) degrades to activating Ghostty.
func (f *Focuser) ghostty(r *Result, tty string) {
	switch v := f.Tools.Ghostty; {
	case v != "" && !ghosttyScriptable(v):
		r.step("Ghostty %s cannot find a terminal by tty (1.4 or later)", v)
	case tty == "":
		r.step("no tty for the Ghostty terminal")
	default:
		out, err := f.script(r, Ghostty, GhosttyFocus, tty)
		switch {
		case err != nil:
			r.step("Ghostty AppleScript: %v", err)
		case out == "pane":
			r.step("Ghostty focused the terminal on %s", tty)
			f.raise(r, Ghostty, Pane)
			return
		default:
			r.step("Ghostty has no terminal on %s", tty)
		}
	}
	f.activate(r, Ghostty)
}

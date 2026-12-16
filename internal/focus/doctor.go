package focus

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/osa"
)

// IT2Since is the first iTerm2 whose it2 CLI has `session focus` (REQ-B-3).
var IT2Since = []int{3, 7}

// Apps locates the terminal applications on this Mac.
type Apps struct {
	// ITerm and Terminal are the application bundles; a missing one is not
	// installed.
	ITerm, Terminal string
	// Plutil reads iTerm2's version; Search are further places it2 may be
	// installed besides iTerm2's own utilities folder.
	Plutil string
	Search []string
	// Bundles are the other terminals' and editors' application bundles,
	// and Bins each further program's candidate paths (the first
	// executable one wins), by name.
	Bundles map[string]string
	Bins    map[string][]string
	// Lsappinfo names the frontmost application.
	Lsappinfo string
}

// CursorApps are where Cursor is installed: Homebrew's `cursor` cask now
// installs it as Grok Build.app, with the same bundle id (live, D-V101-8).
var CursorApps = []string{"/Applications/Cursor.app", "/Applications/Grok Build.app"}

// DefaultApps are the usual places.
func DefaultApps(home string) Apps {
	brew := func(name string) []string {
		return []string{"/opt/homebrew/bin/" + name, "/usr/local/bin/" + name}
	}
	vscode := "/Applications/Visual Studio Code.app"
	cursor := CursorApps[0]
	for _, p := range CursorApps {
		if _, err := os.Stat(p); err == nil {
			cursor = p
			break
		}
	}
	return Apps{ITerm: "/Applications/iTerm.app", Terminal: "/System/Applications/Utilities/Terminal.app",
		Plutil: doctor.PlutilPath, Search: []string{"/opt/homebrew/bin/it2", "/usr/local/bin/it2",
			filepath.Join(home, ".iterm2", "it2")},
		Bundles: map[string]string{Ghostty: "/Applications/Ghostty.app", WezTerm: "/Applications/WezTerm.app",
			Kitty: "/Applications/kitty.app", Zed: "/Applications/Zed.app", VSCode: vscode,
			Cursor: cursor, Warp: "/Applications/Warp.app"},
		Bins: map[string][]string{
			Tmux:     append(brew("tmux"), "/opt/local/bin/tmux", "/usr/bin/tmux"),
			WezTerm:  append([]string{"/Applications/WezTerm.app/Contents/MacOS/wezterm"}, brew("wezterm")...),
			"kitten": append([]string{"/Applications/kitty.app/Contents/MacOS/kitten"}, brew("kitten")...),
			Zed: append([]string{"/Applications/Zed.app/Contents/MacOS/cli", filepath.Join(home, ".local", "bin", "zed")},
				brew("zed")...),
			VSCode: append([]string{vscode + "/Contents/Resources/app/bin/code"}, brew("code")...),
			Cursor: append([]string{cursor + "/Contents/Resources/app/bin/cursor"}, brew("cursor")...),
		},
		Lsappinfo: LsappinfoPath}
}

// Installed reports whether term's application is there.
func (a Apps) Installed(term string) bool {
	p := map[string]string{ITerm2: a.ITerm, Terminal: a.Terminal}[term]
	if p == "" {
		p = a.Bundles[term]
	}
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// Bin is the first executable candidate for the program name, "" for none.
func (a Apps) Bin(name string) string {
	for _, p := range a.Bins[name] {
		if executable(p) {
			return p
		}
	}
	return ""
}

func executable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}

// Tools are the programs the adapters beyond iTerm2 and Terminal.app run.
func (a Apps) Tools() Tools {
	return Tools{Tmux: a.Bin(Tmux), WezTerm: a.Bin(WezTerm), Kitten: a.Bin("kitten"),
		Editors: map[string]string{Zed: a.Bin(Zed), VSCode: a.Bin(VSCode), Cursor: a.Bin(Cursor)},
		Ghostty: a.ghosttyVersion(), Lsappinfo: a.Lsappinfo}
}

func (a Apps) ghosttyVersion() string {
	if !a.Installed(Ghostty) {
		return ""
	}
	return a.version(a.Bundles[Ghostty])
}

// ITermVersion is iTerm2's version, "" when it cannot be read.
func (a Apps) ITermVersion() string {
	if !a.Installed(ITerm2) {
		return ""
	}
	return a.version(a.ITerm)
}

// version is an application bundle's version, "" when it cannot be read.
func (a Apps) version(bundle string) string {
	if bundle == "" || a.Plutil == "" {
		return ""
	}
	v, err := osa.Exec(a.Plutil, osa.MaxTimeout, "-extract", "CFBundleShortVersionString", "raw", "-o", "-",
		filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	return v
}

// IT2 is the it2 CLI focus may use: present, executable, and iTerm2 ≥ 3.7
// (REQ-B-3). "" otherwise.
func (a Apps) IT2() string {
	var cands []string
	if a.ITerm != "" {
		cands = append(cands, filepath.Join(a.ITerm, "Contents", "Resources", "utilities", "it2"))
	}
	cands = append(cands, a.Search...)
	for _, p := range cands {
		if executable(p) {
			if doctor.VersionAtLeast(a.ITermVersion(), IT2Since) {
				return p
			}
			return ""
		}
	}
	return ""
}

// Checks are doctor's focus rows (REQ-CL-8, REQ-D-12): the adapters this
// Mac has, it2, each application's last AppleScript result, and the last
// focus.
func Checks(a Apps, rec Record, attachTerminal string) []doctor.Finding {
	var out []doctor.Finding
	ad := doctor.Finding{Check: "focus adapters", Status: doctor.OK}
	var have []string
	v := a.ITermVersion()
	if a.Installed(ITerm2) {
		have = append(have, "iTerm2 "+orUnknown(v)+" (pane)")
	}
	if a.Installed(Terminal) {
		have = append(have, "Terminal.app (tab)")
	}
	tools := a.Tools()
	switch v := tools.Ghostty; {
	case !a.Installed(Ghostty):
	case ghosttyScriptable(v):
		have = append(have, "Ghostty "+v+" (pane)")
	case v == "":
		have = append(have, "Ghostty (pane from 1.4)")
	default:
		have = append(have, "Ghostty "+orUnknown(v)+" (app: pane focus needs 1.4)")
	}
	if a.Installed(WezTerm) {
		have = append(have, "WezTerm (pane)")
	}
	if a.Installed(Kitty) {
		have = append(have, "kitty (pane, with a remote-control socket)")
	}
	if tools.Tmux != "" {
		have = append(have, "tmux (pane, through the terminal showing it)")
	}
	for _, e := range []string{Zed, VSCode, Cursor} {
		if a.Installed(e) {
			have = append(have, appNames[e]+" (window)")
		}
	}
	if a.Installed(Warp) {
		have = append(have, "Warp (app)")
	}
	if len(have) == 0 {
		ad.Status, ad.Evidence = doctor.Warn, "no supported terminal is installed: a click can only activate an application"
	} else {
		ad.Evidence = strings.Join(have, ", ") + "; background sessions attach in " + attachTerminal +
			"; other terminals: the application is activated"
	}
	out = append(out, ad)
	out = append(out, terminalChecks(a, tools)...)
	it := doctor.Finding{Check: "focus it2", Status: doctor.Note}
	switch p := a.IT2(); {
	case p != "":
		it.Evidence = "it2 at " + p + ": focus uses `it2 session focus`"
	case a.Installed(ITerm2):
		it.Evidence = "no it2 (iTerm2 ships it from 3.7; this is " + orUnknown(v) + "): focus uses AppleScript"
	default:
		it.Evidence = "iTerm2 is not installed"
	}
	out = append(out, it)
	terms := make([]string, 0, len(rec.Scripts))
	for t := range rec.Scripts {
		terms = append(terms, t)
	}
	slices.Sort(terms)
	for _, t := range terms {
		out = append(out, scriptFinding(t, rec.Scripts[t]))
	}
	if len(terms) == 0 {
		out = append(out, doctor.Finding{Check: "focus automation", Status: doctor.OK,
			Evidence: "no AppleScript call recorded yet (the first click asks macOS for Automation permission)"})
	}
	if l := rec.Last; l != nil {
		out = append(out, doctor.Finding{Check: "focus last", Status: doctor.Note, Evidence: fmt.Sprintf(
			"%s %s → %s (%s) in %d ms: %s", l.At.UTC().Format(time.RFC3339), l.Selector, l.Level, l.Adapter,
			l.Millis, strings.Join(l.Steps, "; "))})
	}
	return out
}

var appNames = map[string]string{ITerm2: "iTerm2", Terminal: "Terminal", Ghostty: "Ghostty", WezTerm: "WezTerm",
	Kitty: "kitty", Zed: "Zed", VSCode: "VS Code", Cursor: "Cursor", Warp: "Warp"}

// terminalChecks are the capability rows of the further terminals this Mac
// has (REQ-CL-8 "the terminal capability matrix"): what a click reaches,
// and what is missing for more.
func terminalChecks(a Apps, tools Tools) []doctor.Finding {
	var out []doctor.Finding
	add := func(check string, st doctor.Status, ev string) {
		out = append(out, doctor.Finding{Check: "focus " + check, Status: st, Evidence: ev})
	}
	if a.Installed(Ghostty) {
		if v := tools.Ghostty; v == "" {
			add(Ghostty, doctor.Note, "Ghostty's version is unreadable: a click tries its AppleScript, which finds "+
				"the session's terminal by tty from Ghostty 1.4")
		} else if ghosttyScriptable(v) {
			add(Ghostty, doctor.Note, "Ghostty "+v+": a click focuses the session's terminal by tty through "+
				"Ghostty's AppleScript (`macos-applescript = false` turns it off)")
		} else {
			add(Ghostty, doctor.Warn, "Ghostty "+orUnknown(v)+" cannot find a terminal by tty: a click activates "+
				"Ghostty; Ghostty 1.4 or later focuses the session's terminal")
		}
	}
	if a.Installed(WezTerm) {
		if tools.WezTerm != "" {
			add(WezTerm, doctor.Note, "wezterm at "+tools.WezTerm+": a click runs `wezterm cli activate-pane`")
		} else {
			add(WezTerm, doctor.Warn, "no wezterm program found: a click activates WezTerm")
		}
	}
	if a.Installed(Kitty) {
		st, ev := doctor.Note, "kitten at "+tools.Kitten+": a click focuses the session's window"
		if tools.Kitten == "" {
			st, ev = doctor.Warn, "no kitten program found: a click activates kitty"
		}
		add(Kitty, st, ev+" when kitty listens on a remote-control socket: add `allow_remote_control socket-only` "+
			"and `listen_on unix:/tmp/kitty` to kitty.conf and restart kitty; without them a click activates kitty")
	}
	if tools.Tmux != "" {
		add(Tmux, doctor.Note, "tmux at "+tools.Tmux+": a click switches the most recent client to the pane, "+
			"then focuses the terminal showing it (iTerm2, Terminal.app or Ghostty by tty; other terminals are "+
			"activated); with no client attached, a new tab attaches")
	}
	for _, e := range []string{Zed, VSCode, Cursor} {
		switch {
		case !a.Installed(e):
		case tools.Editors[e] != "":
			add(e, doctor.Note, appNames[e]+": a click opens the session's directory with "+tools.Editors[e]+
				", which raises the window that has it open (window level, not the terminal panel)")
		default:
			add(e, doctor.Warn, appNames[e]+"'s command-line tool is not installed: a click activates "+appNames[e])
		}
	}
	return out
}

// scriptFinding reports one application's last AppleScript result.
func scriptFinding(term string, s Script) doctor.Finding {
	name := orUnknown(appNames[term])
	f := doctor.Finding{Check: "focus automation " + term, Status: doctor.OK}
	at := s.At.UTC().Format(time.RFC3339)
	fix := " Allow it in System Settings › Privacy & Security › Automation (terminal-notifier → " + name +
		" for banner clicks; your terminal → " + name + " for `claude-beckon focus`)."
	switch s.Code {
	case 0:
		f.Evidence = "the last AppleScript call to " + name + " worked (" + at + ")"
	case osa.ErrNotAuthorized:
		f.Status = doctor.Warn
		f.Evidence = "macOS refused Automation for " + name + " (-1743) at " + at +
			": a click activates " + name + " instead of the session." + fix
	case osa.ErrTimeout:
		f.Status = doctor.Warn
		f.Evidence = name + " did not answer AppleScript in time (-1712) at " + at +
			": macOS may be waiting for an answer to its Automation prompt." + fix
	default:
		f.Status = doctor.Warn
		f.Evidence = "the last AppleScript call to " + name + " failed at " + at + ": " + s.Msg
	}
	return f
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

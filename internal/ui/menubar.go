package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// The SwiftBar/xbar menubar plugin (REQ-UI-6). The plugin file is a small
// shell script that pipes `claude-beckon status --json` into the hidden
// `claude-beckon menubar render`, which prints the plugin text: the counts
// for the bar, then one item per session whose click runs
// `claude-beckon focus --banner <key>`. Rendering here, not in the script,
// keeps the legend, the order and the text cleaning the same as status's
// and testable on every OS (ADR-023).

// PluginName is the plugin's file name: SwiftBar and xbar read the refresh
// interval (5 s, claude-readout's cache) from its middle part.
const PluginName = "claude-beckon.5s.sh"

// PluginMarker is the line that marks a plugin file as beckon's: uninstall
// removes only a file that carries it.
const PluginMarker = "# claude-beckon menubar plugin"

// Plugin is the plugin script for the executable exe and, when not "", the
// state dir it must read (one set by CLAUDE_BECKON_STATE_DIR or
// XDG_STATE_HOME, which the app's launchd environment does not carry); both
// arrive shell-quoted. It runs status and the renderer; when status fails
// the renderer says so.
func Plugin(exe, stateDir string) string {
	s := "#!/bin/sh\n" + PluginMarker + "\n" +
		"# Written by `claude-beckon menubar install`; `claude-beckon menubar uninstall` removes it.\n" +
		"# <xbar.title>claude-beckon</xbar.title>\n" +
		"# <xbar.desc>Every Claude Code session's state; click one to go to its terminal.</xbar.desc>\n" +
		"# <swiftbar.hideRunInTerminal>true</swiftbar.hideRunInTerminal>\n" +
		"# <swiftbar.hideLastUpdated>true</swiftbar.hideLastUpdated>\n"
	if stateDir != "" {
		s += "CLAUDE_BECKON_STATE_DIR=" + stateDir + "\nexport CLAUDE_BECKON_STATE_DIR\n"
	}
	return s + "beckon=" + exe + "\n" +
		"\"$beckon\" status --json 2>/dev/null | \"$beckon\" menubar render\n"
}

// MenubarOpts say how the plugin text is written.
type MenubarOpts struct {
	// Exe is the binary items run, PluginSafe; "" writes no clicks.
	Exe string
	// SwiftBar adds symbolize=false, which SwiftBar needs to show ":x:"
	// literally and xbar rejects as an unknown parameter (the line fails).
	SwiftBar bool
	// Computed says the daemon is down and status computed the state.
	Computed bool
}

func (o MenubarOpts) plain() string {
	if o.SwiftBar {
		return " | emojize=false symbolize=false"
	}
	return " | emojize=false"
}

// Menubar is the plugin text for `status --json`'s sessions: the bar's
// counts (blocked … background, legend order; ○ when none of them), then
// one item per visible session in the legend order whose click runs
// `<exe> focus --banner <key>` (invariant 3: the quoted binary path and the
// banner key only), then where the state came from. Session text never
// holds "|", which both apps read as the start of the parameters.
func Menubar(ss []state.Session, o MenubarOpts, now time.Time) string {
	n := map[state.Name]int{}
	for _, s := range ss {
		if Visible(s, false) {
			n[s.State]++
		}
	}
	var bar []string
	for _, st := range lineStates {
		if n[st] > 0 {
			bar = append(bar, fmt.Sprintf("%d%s", n[st], Glyph(st, false)))
		}
	}
	if len(bar) == 0 {
		bar = []string{Glyph(state.Idle, false)}
	}
	var b strings.Builder
	b.WriteString(strings.Join(bar, " ") + o.plain() + "\n---\n")
	rows := Rows(ss, false, false, now)
	if len(rows) == 0 {
		b.WriteString("No live sessions\n")
	}
	for _, r := range rows {
		text := strings.Join(nonEmpty(r.Glyph, r.Title, r.Profile, "·", r.Phrase, "·", r.Age), " ")
		b.WriteString(strings.ReplaceAll(strings.TrimSuffix(text, " ·"), "|", "¦") + o.plain())
		if k := r.Session.Banner; spool.ValidBanner(k) && o.Exe != "" {
			fmt.Fprintf(&b, ` shell="%s" param1=focus param2=--banner param3=%s terminal=false refresh=true`, o.Exe, k)
		}
		b.WriteString("\n")
	}
	b.WriteString("---\n")
	if o.Computed {
		b.WriteString("Daemon not running: states computed from the spool\n")
	}
	if o.Exe != "" {
		fmt.Fprintf(&b, "Open watch | shell=\"%s\" param1=watch terminal=true\n", o.Exe)
	}
	b.WriteString("Refresh | refresh=true\n")
	return b.String()
}

// MenubarFailed is the plugin text when status could not be read.
func MenubarFailed(o MenubarOpts) string {
	s := Glyph(state.Error, false) + o.plain() + "\n---\nclaude-beckon status failed\n"
	if o.Exe != "" {
		s += fmt.Sprintf("Run doctor | shell=\"%s\" param1=doctor terminal=true\n", o.Exe)
	}
	return s
}

// PluginSafe reports whether exe can go into the plugin's click parameters,
// which SwiftBar and xbar split at spaces outside double quotes: no double
// quote, backslash, pipe or control character.
func PluginSafe(exe string) bool {
	return exe != "" && !strings.ContainsAny(exe, "\"\\|") && clean(exe, false) == exe
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

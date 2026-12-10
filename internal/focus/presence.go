package focus

import (
	"fmt"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/presence"
)

// The presence inputs of the terminals T8 drives (REQ-D-18): one read-only
// Apple event round trip each, which never starts the application. They
// print "off" (not running), "back" (not frontmost) or "front", a tab, the
// current pane's id and tty (note 11 F1: ~0.1 s when not frontmost).

// ITermCurrent reads iTerm2's current session.
var ITermCurrent = []string{
	"on run argv",
	`if application id "com.googlecode.iterm2" is not running then return "off"`,
	`tell application id "com.googlecode.iterm2"`,
	`if not frontmost then return "back"`,
	"try",
	"set s to current session of current window",
	`return "front" & (character id 9) & (id of s) & (character id 9) & (tty of s)`,
	"end try",
	"end tell",
	`return "front"`,
	"end run",
}

// TerminalCurrent reads Terminal.app's selected tab (its tty: Terminal has
// no pane id).
var TerminalCurrent = []string{
	"on run argv",
	`if application id "com.apple.Terminal" is not running then return "off"`,
	`tell application id "com.apple.Terminal"`,
	`if not frontmost then return "back"`,
	"try",
	`return "front" & (character id 9) & (character id 9) & (tty of selected tab of front window)`,
	"end try",
	"end tell",
	`return "front"`,
	"end run",
}

// Presence locates the iTerm2 and Terminal.app presence inputs for
// presence.Checker. A session in another terminal has none (T10 adds them),
// and so is never taken as present.
type Presence struct{ OSA osa.Runner }

// Locate is presence.Locate.
func (p Presence) Locate(env map[string]string, _ string) (string, presence.Terminal, string, bool) {
	switch TerminalOf(env) {
	case ITerm2:
		return ITerm2, current{p.OSA, ITermCurrent}, sessionUUID(env["ITERM_SESSION_ID"]), true
	case Terminal:
		return Terminal, current{p.OSA, TerminalCurrent}, "", true
	}
	return "", nil, "", false
}

type current struct {
	osa osa.Runner
	src []string
}

func (c current) Current() (presence.Pane, error) {
	out, err := c.osa.Run(c.src)
	if err != nil {
		return presence.Pane{}, err
	}
	f := strings.Split(out, "\t")
	switch {
	case f[0] == "off" || f[0] == "back":
		return presence.Pane{}, nil
	case f[0] == "front" && len(f) == 3:
		return presence.Pane{Front: true, ID: f[1], TTY: f[2]}, nil
	case f[0] == "front":
		return presence.Pane{Front: true}, nil
	}
	return presence.Pane{}, fmt.Errorf("unexpected answer %q", out)
}

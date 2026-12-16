package focus

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/presence"
)

// The presence inputs of the AppleScript terminals (REQ-D-18): one read-only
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

// GhosttyCurrent reads Ghostty's focused terminal (1.4 or later). It does
// not ask Ghostty whether it is frontmost: Ghostty 1.4.0's `frontmost` reads
// false even in front (live, D-V101-3), so Launch Services answers that
// (frontGated).
var GhosttyCurrent = []string{
	"on run argv",
	`if application id "com.mitchellh.ghostty" is not running then return "off"`,
	`tell application id "com.mitchellh.ghostty"`,
	"try",
	"set t to focused terminal of selected tab of front window",
	`return "front" & (character id 9) & (id of t) & (character id 9) & (tty of t)`,
	"end try",
	"end tell",
	`return "front"`,
	"end run",
}

// Presence locates each terminal's presence input for presence.Checker
// (REQ-D-18). A session whose terminal has none (an editor's, Warp's, or one
// whose program is missing) is never taken as present (REQ-D-20).
type Presence struct {
	OSA   osa.Runner
	Tools Tools
}

// Locate is presence.Locate.
func (p Presence) Locate(env map[string]string, tty string) (string, presence.Terminal, string, bool) {
	switch TerminalOf(env) {
	case ITerm2:
		return ITerm2, current{p.OSA, ITermCurrent}, sessionUUID(env["ITERM_SESSION_ID"]), true
	case Terminal:
		return Terminal, current{p.OSA, TerminalCurrent}, "", true
	case Ghostty:
		if v := p.Tools.Ghostty; v == "" || ghosttyScriptable(v) {
			return Ghostty, frontGated{p, BundleIDs[Ghostty], current{p.OSA, GhosttyCurrent}}, "", true
		}
	case WezTerm:
		if pane := env["WEZTERM_PANE"]; p.Tools.WezTerm != "" && digits.MatchString(pane) {
			return WezTerm, weztermCurrent{p}, pane, true
		}
	case Kitty:
		id, to := env["KITTY_WINDOW_ID"], env["KITTY_LISTEN_ON"]
		if p.Tools.Kitten != "" && digits.MatchString(id) && kittySocket(to) {
			return Kitty + " " + to, kittyCurrent{p, to}, id, true
		}
	case Tmux:
		if sock, pane, ok := tmuxIdent(env); ok && p.Tools.Tmux != "" {
			if tty != "" {
				pane = "" // match the pane's tty: inherited tmux variables never match
			}
			return Tmux + " " + sock, tmuxCurrent{p, sock}, pane, true
		}
	}
	return "", nil, "", false
}

// front is the bundle id of the frontmost application, through Launch
// Services (no Automation prompt): `lsappinfo front` names it by an ASN
// that `lsappinfo info` reads only in its 0x-prefixed form.
func (p Presence) front() (string, error) {
	if p.Tools.Lsappinfo == "" {
		return "", errors.New("no lsappinfo")
	}
	asn, err := osa.Exec(p.Tools.Lsappinfo, p.OSA.Limit(), "front")
	if err != nil {
		return "", err
	}
	m := asnShape.FindStringSubmatch(asn)
	if m == nil {
		return "", fmt.Errorf("lsappinfo front: unexpected %q", asn)
	}
	out, err := osa.Exec(p.Tools.Lsappinfo, p.OSA.Limit(), "info", "-only", "bundleid", "ASN:0x"+m[1]+"-0x"+m[2]+":")
	if err != nil {
		return "", err
	}
	m = bundleShape.FindStringSubmatch(out)
	if m == nil {
		return "", fmt.Errorf("lsappinfo info: unexpected %q", out)
	}
	return m[1], nil
}

var (
	asnShape    = regexp.MustCompile(`^ASN:0x([0-9a-fA-F]+)-(?:0x)?([0-9a-fA-F]+):?$`)
	bundleShape = regexp.MustCompile(`"CFBundleIdentifier"="([^"]+)"`)
)

// weztermCurrent: WezTerm frontmost, and the pane focused in its most
// recently active client (`wezterm cli list-clients`).
type weztermCurrent struct{ p Presence }

func (c weztermCurrent) Current() (presence.Pane, error) {
	if front, err := c.p.front(); err != nil || front != BundleIDs[WezTerm] {
		return presence.Pane{}, err
	}
	out, err := osa.Exec(c.p.Tools.WezTerm, c.p.OSA.Limit(), "cli", "--no-auto-start", "list-clients", "--format", "json")
	if err != nil {
		return presence.Pane{}, err
	}
	var clients []struct {
		Idle struct {
			Secs  int64 `json:"secs"`
			Nanos int64 `json:"nanos"`
		} `json:"idle_time"`
		Pane *int `json:"focused_pane_id"`
	}
	if err := json.Unmarshal([]byte(out), &clients); err != nil {
		return presence.Pane{}, fmt.Errorf("wezterm list-clients: %w", err)
	}
	pane := presence.Pane{Front: true}
	best := int64(-1)
	for _, cl := range clients {
		if idle := cl.Idle.Secs*1e9 + cl.Idle.Nanos; cl.Pane != nil && (best < 0 || idle < best) {
			best, pane.ID = idle, strconv.Itoa(*cl.Pane)
		}
	}
	return pane, nil
}

// kittyCurrent: kitty frontmost, and its focused window (`kitten @ ls`).
type kittyCurrent struct {
	p  Presence
	to string
}

func (c kittyCurrent) Current() (presence.Pane, error) {
	if front, err := c.p.front(); err != nil || front != BundleIDs[Kitty] {
		return presence.Pane{}, err
	}
	out, err := osa.Exec(c.p.Tools.Kitten, c.p.OSA.Limit(), "@", "--to", c.to, "ls")
	if err != nil {
		return presence.Pane{}, err
	}
	var oses []struct {
		Tabs []struct {
			Windows []struct {
				ID      int  `json:"id"`
				Focused bool `json:"is_focused"`
			} `json:"windows"`
		} `json:"tabs"`
	}
	if err := json.Unmarshal([]byte(out), &oses); err != nil {
		return presence.Pane{}, fmt.Errorf("kitten @ ls: %w", err)
	}
	for _, o := range oses {
		for _, t := range o.Tabs {
			for _, w := range t.Windows {
				if w.Focused {
					return presence.Pane{Front: true, ID: strconv.Itoa(w.ID)}, nil
				}
			}
		}
	}
	return presence.Pane{Front: true}, nil
}

// frontGated reads a terminal's current pane only when Launch Services says
// that terminal is the frontmost application (REQ-D-18).
type frontGated struct {
	p      Presence
	bundle string
	inner  presence.Terminal
}

func (g frontGated) Current() (presence.Pane, error) {
	front, err := g.p.front()
	if err != nil || front != g.bundle {
		return presence.Pane{}, err
	}
	return g.inner.Current()
}

// tmuxCurrent: the frontmost application is a terminal whose current tab
// shows a client of this tmux server; the pane is that client's current
// pane (its id and tty). Only terminals that report their current tab's tty
// (iTerm2, Terminal.app, Ghostty) can show it.
type tmuxCurrent struct {
	p    Presence
	sock string
}

func (c tmuxCurrent) Current() (presence.Pane, error) {
	front, err := c.p.front()
	if err != nil {
		return presence.Pane{}, err
	}
	src := map[string][]string{BundleIDs[ITerm2]: ITermCurrent, BundleIDs[Terminal]: TerminalCurrent,
		BundleIDs[Ghostty]: GhosttyCurrent}[front]
	if src == nil {
		return presence.Pane{}, nil
	}
	outer, err := current{c.p.OSA, src}.Current()
	if err != nil || !outer.Front || outer.TTY == "" {
		return presence.Pane{Front: outer.Front}, err
	}
	out, err := osa.Exec(c.p.Tools.Tmux, c.p.OSA.Limit(), "-S", c.sock, "list-clients", "-F", "#{client_tty} #{pane_id} #{pane_tty}")
	if err != nil {
		return presence.Pane{}, err
	}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[0] == outer.TTY {
			return presence.Pane{Front: true, ID: f[1], TTY: f[2]}, nil
		}
	}
	return presence.Pane{Front: true}, nil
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

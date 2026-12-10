package focus

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/osa"
)

// tmuxIdent is a tmux pane's identity from its environment: TMUX is
// "<socket>,<server pid>,<session>", TMUX_PANE "%<n>". ok only when both have
// that shape: they reach tmux's argv, and the shell line of an attach tab.
func tmuxIdent(env map[string]string) (sock, pane string, ok bool) {
	sock, _, _ = strings.Cut(env["TMUX"], ",")
	pane = env["TMUX_PANE"]
	return sock, pane, filepath.IsAbs(sock) && tmuxPane.MatchString(pane)
}

var (
	tmuxPane    = regexp.MustCompile(`^%[0-9]+$`)
	tmuxSession = regexp.MustCompile(`^\$[0-9]+$`)
)

// tmuxSelect, appended to a tmux command, makes the pane its window's active
// pane and the window its session's current one. Where switch-client takes a
// pane target (the manual's special case, note 16 F1) it repeats what
// switch-client did; where it does not, it is what selects the pane
// (REQ-D-13's select-pane fallback; ADR-022).
func tmuxSelect(pane string) []string {
	return []string{";", "select-window", "-t", pane, ";", "select-pane", "-t", pane}
}

// tmux focuses a pane inside tmux (REQ-D-13): the pane server's most
// recently active client switches to the pane, then the outer terminal
// showing that client is focused by the client's tty. With no client
// attached, a new tab in the main terminal attaches to the pane's session.
func (f *Focuser) tmux(r *Result, t Target) {
	sock, pane, ok := tmuxIdent(t.Env)
	switch {
	case !ok:
		r.step("no tmux socket and pane id")
	case f.Tools.Tmux == "":
		r.step("no tmux program")
	default:
		f.tmuxPane(r, t, sock, pane)
		return
	}
	f.tmuxFallback(r, t)
}

// tmuxFallback is the last rung: the application above the session, else
// the main terminal (a tmux pane's processes descend from the daemonised
// server, so usually the latter).
func (f *Focuser) tmuxFallback(r *Result, t Target) {
	f.ancestor(r, t.PID)
	if r.Level == None {
		f.activate(r, f.MainTerminal())
	}
}

// clientFormat is what list-clients reports of each client.
const clientFormat = "#{client_activity} #{client_control_mode} #{client_tty}"

func (f *Focuser) tmuxPane(r *Result, t Target, sock, pane string) {
	tm, lim := f.Tools.Tmux, f.OSA.Limit()
	out, err := osa.Exec(tm, lim, "-S", sock, "display-message", "-p", "-t", pane, "#{pane_tty}", ";",
		"list-clients", "-F", clientFormat)
	if err != nil {
		r.step("tmux: %v", err)
		f.tmuxFallback(r, t)
		return
	}
	paneTTY, clients, _ := strings.Cut(out, "\n")
	if t.TTY != "" && paneTTY != t.TTY {
		// a program started from a tmux shell (an editor, another
		// terminal) inherits TMUX: this session is not in that pane
		r.step("tmux pane %s is on %s, not on the session's %s: the tmux variables were inherited", pane, paneTTY, t.TTY)
		env := maps.Clone(t.Env)
		delete(env, "TMUX")
		delete(env, "TMUX_PANE")
		f.route(r, t, TerminalOf(env))
		return
	}
	tty, control := recentClient(clients)
	switch {
	case tty == "" && f.Linux:
		r.step("no tmux client is attached to pane %s; `tmux attach` shows it", pane)
		return
	case tty == "":
		f.tmuxAttach(r, sock, pane)
		return
	}
	_, err = osa.Exec(tm, lim, append([]string{"-S", sock, "switch-client", "-c", tty, "-t", pane}, tmuxSelect(pane)...)...)
	if err != nil {
		r.step("tmux switch-client: %v", err)
	} else {
		r.step("tmux client on %s switched to pane %s", tty, pane)
	}
	if f.Linux { // the client shows the pane; its terminal window is not raised
		if err == nil {
			r.Adapter, r.Level = Tmux, Pane
		}
		return
	}
	if control {
		// iTerm2's tmux integration (tmux -CC) shows each tmux window as
		// its own tab; the control client's tty is its gateway tab
		f.activate(r, ITerm2)
		return
	}
	if c, ok := procOn(f.processes(), tty); !ok || !f.hosted(r, c.PID, tty) {
		r.step("no terminal found showing the tmux client on %s", tty)
		f.activate(r, f.MainTerminal())
	}
	if err == nil && (r.Level == Pane || r.Level == Tab) {
		// the client shows the pane, and its tab is in front
		r.Adapter, r.Level = Tmux, Pane
	}
}

// recentClient is the tty of the most recently active client in
// list-clients output (clientFormat), and whether it is a control-mode
// client; "" for none.
func recentClient(out string) (tty string, control bool) {
	best := int64(-1)
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || !strings.HasPrefix(f[2], "/dev/") {
			continue
		}
		if n, err := strconv.ParseInt(f[0], 10, 64); err == nil && n > best {
			best, tty, control = n, f[2], f[1] == "1"
		}
	}
	return tty, control
}

// tmuxAttach opens a tab in the main terminal attached to the pane's
// session, the pane selected first so the new client shows it.
func (f *Focuser) tmuxAttach(r *Result, sock, pane string) {
	tm := f.Tools.Tmux
	sid, err := osa.Exec(tm, f.OSA.Limit(), append([]string{"-S", sock, "display-message", "-p", "-t", pane,
		"#{session_id}"}, tmuxSelect(pane)...)...)
	if err == nil && !tmuxSession.MatchString(sid) {
		err = fmt.Errorf("unexpected session id %q", sid)
	}
	var line string
	if err == nil {
		line, err = osa.CommandLine([]string{tm, "-S", sock, "attach-session", "-t", sid})
	}
	if err != nil {
		r.step("tmux attach: %v", err)
		f.activate(r, f.MainTerminal())
		return
	}
	r.step("no tmux client attached: attaching to session %s", sid)
	f.newTab(r, f.MainTerminal(), line)
	if r.Level == Tab {
		r.Adapter, r.Level = Tmux, Pane
	}
}

// procOn is a process whose controlling terminal is tty.
func procOn(ps []Proc, tty string) (Proc, bool) {
	for _, p := range ps {
		if p.TTY == tty {
			return p, true
		}
	}
	return Proc{}, false
}

// ancestor activates the application above pid, the last rung for a session
// whose terminal cannot be reached.
func (f *Focuser) ancestor(r *Result, pid int) {
	if _, app := f.host(pid); app != "" {
		f.activateApp(r, app)
		return
	}
	r.step("no terminal application found above pid %d", pid)
}

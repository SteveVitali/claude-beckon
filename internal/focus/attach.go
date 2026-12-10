package focus

import "github.com/SteveVitali/claude-beckon/internal/osa"

// attach brings the operator to a background session (REQ-D-4, REQ-D-9). Its
// hook environment is not its terminal (REQ-D-8): the session has none until
// something attaches. When an attach client already runs on a terminal, focus
// that tab; otherwise open a new tab in the main terminal running the agent's
// attach command (REQ-D-17).
func (f *Focuser) attach(r *Result, t Target) {
	if c, ok := attachClient(f.processes(), t.Job); ok {
		r.step("attach client pid %d on %s", c.PID, c.TTY)
		switch term, app := f.host(c.PID); term {
		case ITerm2:
			f.iterm2(r, "", c.TTY)
		case Terminal:
			f.terminal(r, c.TTY)
		default:
			if app == "" {
				r.step("no terminal application found above pid %d", c.PID)
				f.activate(r, f.MainTerminal())
			} else {
				f.activateApp(r, app)
			}
		}
		if r.Level != None {
			r.Adapter = "attach"
		}
		return
	}
	term := f.MainTerminal()
	if f.Attach == nil {
		r.step("no attach command for this agent")
		f.activate(r, term)
		return
	}
	argv, err := f.Attach(t)
	if err == nil {
		var line string
		if line, err = osa.CommandLine(argv); err == nil {
			f.newTab(r, term, line)
			return
		}
	}
	r.step("attach command: %v", err)
	f.activate(r, term)
}

// newTab opens the attach tab in term; a terminal T8 cannot open tabs in
// (T10's) is only activated.
func (f *Focuser) newTab(r *Result, term, line string) {
	var src []string
	switch term {
	case ITerm2:
		src = ITermNewTab
	case Terminal:
		src = TerminalNewWindow
	default:
		r.step("opening an attach tab in %s is not supported in this build", term)
		f.activate(r, term)
		return
	}
	args := []string{line}
	if term == ITerm2 {
		args = append(args, "") // the current window
	}
	tty, err := f.script(r, term, src, args...)
	if err != nil {
		r.step("open an attach tab in %s: %v", term, err)
		f.activate(r, term)
		return
	}
	r.Adapter, r.Level = "attach", Tab
	r.step("opened an attach tab in %s on %s", term, tty)
}

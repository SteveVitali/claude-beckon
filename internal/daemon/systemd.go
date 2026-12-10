package daemon

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// The daemon's systemd user service on Linux (REQ-PL-2, Appendix D).
const Unit = "claude-beckon.service"

// IsUnit reports whether name is a systemd unit that runs this daemon: init's
// Unit, or another service manager's unit for the same formula, whose name
// ends in "."+Unit (Homebrew's `brew services` unit on Linux; ADR-027).
func IsUnit(name string) bool {
	return name == Unit || (strings.HasSuffix(name, "."+Unit) && !strings.ContainsAny(name, "/ "))
}

// foreign is the running daemon when another service manager's unit runs it
// (IsUnit, not Unit): its lock names the unit, read from the daemon's
// cgroup. Zero when no daemon runs, or init's unit or no unit runs it.
func (s Service) foreign() Holder {
	st := Inspect(s.StateDir, time.Now())
	if st.Running && st.Service != Unit && IsUnit(st.Service) {
		return Holder{PID: st.PID, Service: st.Service}
	}
	return Holder{}
}

// lastUnit is the unit the last daemon ran under, from its final snapshot,
// when that was another service manager's and its unit file is still
// installed: what to restart when no daemon runs and init's unit is not
// installed. A unit removed since (`brew services stop` removes Homebrew's)
// is not one.
func (s Service) lastUnit() string {
	snap, err := store.Read(store.Path(s.StateDir))
	if err != nil || snap.Daemon.Service == Unit || !IsUnit(snap.Daemon.Service) {
		return ""
	}
	u := snap.Daemon.Service
	for _, dir := range []string{filepath.Dir(s.UnitPath()), filepath.Join(s.Home, ".config", "systemd", "user")} {
		if exists(filepath.Join(dir, u)) {
			return u
		}
	}
	return ""
}

// Systemctl runs systemctl with args and returns its combined output.
type Systemctl func(args ...string) ([]byte, error)

// ErrNoSystemctl is the error of an operation that needs systemctl without it.
var ErrNoSystemctl = errors.New("no access to systemctl")

// UnitPath is the unit file init writes: $XDG_CONFIG_HOME/systemd/user, else
// ~/.config/systemd/user (systemd's user unit search path).
func (s Service) UnitPath() string {
	base := filepath.Join(s.Home, ".config")
	if v := s.Env["XDG_CONFIG_HOME"]; filepath.IsAbs(v) {
		base = v
	}
	return filepath.Join(base, "systemd", "user", Unit)
}

// unitQuote quotes a value for a unit file: double quotes, C escapes, `%%`
// for systemd's specifiers and, in a command line, `$$` for its variables.
func unitQuote(v string, command bool) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "%", "%%")
	v = r.Replace(v)
	if command {
		v = strings.ReplaceAll(v, "$", "$$")
	}
	return `"` + v + `"`
}

// UnitFile is the unit init writes: `claude-beckon daemon run`, restarted
// when it fails, started with the user's session.
func (s Service) UnitFile() []byte {
	var b bytes.Buffer
	b.WriteString("# Written by `claude-beckon init`; `claude-beckon uninstall` removes it.\n")
	b.WriteString("[Unit]\nDescription=claude-beckon daemon: notifications for Claude Code sessions\n\n")
	b.WriteString("[Service]\nType=simple\n")
	b.WriteString("ExecStart=" + unitQuote(s.Exe, true) + " daemon run\n")
	// exit 2 is a refused start (another daemon holds the lock) or a usage
	// error: restarting would only repeat it every RestartSec
	b.WriteString("Restart=on-failure\nRestartSec=5\nRestartPreventExitStatus=2\n")
	env := map[string]string{"PATH": strings.Join([]string{filepath.Join(s.Home, ".local", "bin"),
		"/home/linuxbrew/.linuxbrew/bin", "/usr/local/bin", "/usr/bin", "/bin"}, ":")}
	for k, v := range s.Env {
		env[k] = v
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		b.WriteString("Environment=" + unitQuote(k+"="+env[k], false) + "\n")
	}
	b.WriteString("\n[Install]\nWantedBy=default.target\n")
	return b.Bytes()
}

// systemctl runs `systemctl --user args…`.
func (s Service) systemctl(args ...string) ([]byte, error) {
	if s.Systemctl == nil {
		return nil, ErrNoSystemctl
	}
	return s.Systemctl(append([]string{"--user"}, args...)...)
}

// unitState is the unit's ActiveState and UnitFileState, "" when unknown.
func (s Service) unitState() (active, enabled string, pid int) {
	out, _ := s.systemctl("show", "--property=ActiveState,UnitFileState,MainPID", Unit)
	for _, line := range strings.Split(string(out), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch k {
		case "ActiveState":
			active = v
		case "UnitFileState":
			enabled = v
		case "MainPID":
			pid, _ = strconv.Atoi(v)
		}
	}
	return active, enabled, pid
}

func running(active string) bool {
	return active == "active" || active == "activating" || active == "reloading"
}

// installUnit is REQ-CL-7 step 4 on Linux: write the unit, then enable and
// (re)start it.
func (s Service) installUnit(o doctor.Options) doctor.Result {
	res := doctor.Result{Step: s.Name()}
	act := func(out doctor.Outcome, text string, details ...string) doctor.Result {
		res.Actions = append(res.Actions, doctor.Action{Outcome: out, Text: text, Details: details})
		return res
	}
	path := s.show(s.UnitPath())
	runs := "runs " + doctor.ShellQuote(s.Exe) + " daemon run with your session"
	if h := s.foreign(); h.PID != 0 && !exists(s.UnitPath()) {
		// REQ-F-9 on Linux: init declines its own unit while another service
		// manager's runs the daemon, as it declines its LaunchAgent on macOS
		return act(doctor.Skipped, h.Service+" runs the daemon (pid "+strconv.Itoa(h.PID)+"), so "+Unit+" is not installed",
			"stop "+h.Service+" first (`brew services stop claude-beckon` for Homebrew's) to have init manage it instead")
	}
	if u := s.lastUnit(); u != "" && !exists(s.UnitPath()) {
		// nor while that unit, which ran the last daemon, is still installed:
		// init (or doctor --fix) would add a second service beside it
		return act(doctor.Skipped, u+" ran the last daemon and is still installed, so "+Unit+" is not installed",
			"start it again (`brew services start claude-beckon` for Homebrew's, else `systemctl --user start "+u+
				"`), or remove it (`brew services stop claude-beckon`) to have init manage the daemon instead")
	}
	want := s.UnitFile()
	have, _ := os.ReadFile(s.UnitPath())
	changed := o.Force || !bytes.Equal(want, have)
	active, enabled, _ := s.unitState()
	if !changed && running(active) && enabled == "enabled" {
		return act(doctor.Unchanged, path+": installed, enabled and active; nothing to change")
	}
	if o.DryRun {
		verb := "would write it, enable it and start it"
		if !changed {
			verb = "would enable it and start it"
		}
		return act(doctor.Changed, path+": "+verb, runs)
	}
	if changed {
		if err := writeFile(s.UnitPath(), want, 0o644); err != nil {
			return act(doctor.Failed, path+": "+err.Error())
		}
		if out, err := s.systemctl("daemon-reload"); err != nil {
			return act(doctor.Failed, path+": systemctl --user daemon-reload: "+msg(out, err))
		}
	}
	if out, err := s.systemctl("enable", Unit); err != nil {
		return act(doctor.Failed, path+": systemctl --user enable: "+msg(out, err))
	}
	verb := "start"
	if changed && running(active) {
		verb = "restart" // the running daemon is the old unit's
	}
	if out, err := s.systemctl(verb, Unit); err != nil {
		return act(doctor.Failed, path+": systemctl --user "+verb+": "+msg(out, err))
	}
	return act(doctor.Changed, path+": installed, enabled and started", runs)
}

// uninstallUnit stops and disables the unit and removes its file (REQ-CL-9).
func (s Service) uninstallUnit(o doctor.Options) doctor.Result {
	res := doctor.Result{Step: s.Name()}
	act := func(out doctor.Outcome, text string) doctor.Result {
		res.Actions = append(res.Actions, doctor.Action{Outcome: out, Text: text})
		return res
	}
	path := s.show(s.UnitPath())
	active, enabled, _ := s.unitState()
	there := exists(s.UnitPath())
	switch {
	case !there && !running(active) && enabled != "enabled":
		return act(doctor.Unchanged, path+": not installed; nothing to remove")
	case o.DryRun:
		return act(doctor.Changed, path+": would stop it, disable it and remove it")
	}
	if running(active) || enabled == "enabled" {
		if out, err := s.systemctl("disable", "--now", Unit); err != nil {
			return act(doctor.Failed, path+": systemctl --user disable --now: "+msg(out, err))
		}
	}
	if err := os.Remove(s.UnitPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return act(doctor.Failed, path+": "+err.Error())
	}
	if out, err := s.systemctl("daemon-reload"); err != nil {
		return act(doctor.Failed, path+": systemctl --user daemon-reload: "+msg(out, err))
	}
	return act(doctor.Changed, path+": stopped, disabled and removed")
}

// checkUnit is doctor's service row on Linux.
func (s Service) checkUnit() doctor.Finding {
	f := doctor.Finding{Check: "daemon service", Status: doctor.OK}
	active, enabled, _ := s.unitState()
	have, err := os.ReadFile(s.UnitPath())
	path := s.show(s.UnitPath())
	h := s.foreign()
	switch {
	case err != nil && running(active):
		f.Evidence = Unit + " is " + active + " (not init's unit file)"
	case err != nil && h.PID != 0:
		// another service manager's unit runs the daemon (Homebrew's on
		// Linux): init's unit is not wanted beside it (REQ-F-9, ADR-027)
		f.Evidence = h.Service + " runs the daemon (pid " + strconv.Itoa(h.PID) + "); " + Unit + " is not installed, as it should not be beside it"
	case err != nil && s.lastUnit() != "":
		u := s.lastUnit()
		f.Status, f.Evidence = doctor.Warn, "no daemon runs; the last one ran under "+u+", which is still installed: start it again (`brew services start claude-beckon` for Homebrew's, else `systemctl --user start "+u+
			"`), not `claude-beckon init`, which would add a second service"
	case err != nil:
		f.Status, f.Evidence = doctor.Warn, Unit+" is not installed; run `claude-beckon init` (or, if you use `brew services`, "+
			"`brew services start claude-beckon`: not both)"
	case !running(active) && h.PID != 0:
		f.Status, f.Evidence = doctor.Warn, "two services run the daemon: "+h.Service+" (pid "+strconv.Itoa(h.PID)+") and "+path+
			", which the lock refuses; keep one: `systemctl --user disable --now "+Unit+"`, or stop "+h.Service
	case !bytes.Equal(have, s.UnitFile()):
		f.Status, f.Evidence = doctor.Warn, path+" differs from what init writes (it runs another executable?): run `claude-beckon init`"
	case !running(active):
		f.Status, f.Evidence = doctor.Warn, Unit+" is installed but "+orUnknown(active)+": run `claude-beckon daemon start`"
	case enabled != "enabled":
		f.Status, f.Evidence = doctor.Warn, Unit+" is active but "+orUnknown(enabled)+", so it will not start with your session: run `claude-beckon init`"
	default:
		f.Evidence = Unit + " is active and enabled (" + path + ")"
	}
	return f
}

func orUnknown(s string) string {
	if s == "" {
		return "in an unknown state"
	}
	return s
}

// unitControl starts, restarts or stops the unit.
func (s Service) unitControl(verb string) (string, error) {
	if !exists(s.UnitPath()) && verb != "stop" {
		return "", fmt.Errorf("the daemon service is not installed: run `claude-beckon init`")
	}
	if out, err := s.systemctl(verb, Unit); err != nil {
		return "", fmt.Errorf("systemctl --user %s %s: %s", verb, Unit, msg(out, err))
	}
	return map[string]string{"start": "started ", "restart": "restarted ", "stop": "stopped "}[verb] + Unit, nil
}

// firstLine is a failed command's first output line, else its error.
func firstLine(out []byte, err error) string {
	if line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); line != "" {
		return line
	}
	return err.Error()
}

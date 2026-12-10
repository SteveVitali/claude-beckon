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

	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

// The daemon's systemd user service on Linux (REQ-PL-2, Appendix D).
const Unit = "claude-beckon.service"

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
	switch {
	case err != nil && running(active):
		f.Evidence = Unit + " is " + active + " (not init's unit file)"
	case err != nil:
		f.Status, f.Evidence = doctor.Warn, Unit+" is not installed; run `claude-beckon init`"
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

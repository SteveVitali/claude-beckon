package daemon

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// The daemon service (REQ-F-9, Appendix D). init installs a LaunchAgent
// labelled Label; `brew services` runs Homebrew's own, BrewLabel. Both are
// detected everywhere, the lock refuses a second daemon whichever started it,
// and init declines its agent while Homebrew's is loaded (ADR-015).
const (
	Label     = "com.claude-beckon.daemon"
	BrewLabel = "homebrew.mxcl.claude-beckon"
	// LogName receives the daemon's own failures (its stderr) under launchd.
	LogName = "daemon.log"
)

// PassEnv are the variables init copies into the agent's environment, when
// set, so the daemon launchd starts reads the same config and state as the
// hooks Claude Code runs.
var PassEnv = []string{"CLAUDE_BECKON_CONFIG", "CLAUDE_BECKON_STATE_DIR", "CLAUDE_BECKON_CONFIG_DIRS",
	"CLAUDE_BECKON_NOTIFIER", "XDG_CONFIG_HOME", "XDG_STATE_HOME"}

// Launchctl runs launchctl with args and returns its combined output.
type Launchctl func(args ...string) ([]byte, error)

// Service installs, controls and inspects the daemon's launchd service.
type Service struct {
	GOOS     string
	Home     string
	UID      int
	Exe      string
	StateDir string
	// Env is written into the agent's EnvironmentVariables.
	Env map[string]string
	// Launchctl (macOS) and Systemctl (Linux) are nil where the service
	// manager must not be touched; every operation that needs one then fails
	// rather than guess.
	Launchctl Launchctl
	Systemctl Systemctl
}

var _ doctor.Step = Service{}

// ErrNoLaunchctl is the error of an operation that needs launchctl without it.
var ErrNoLaunchctl = errors.New("no access to launchctl")

// PlistPath is the agent's plist for label.
func (s Service) PlistPath(label string) string {
	return filepath.Join(s.Home, "Library", "LaunchAgents", label+".plist")
}

func (s Service) target(label string) string { return "gui/" + strconv.Itoa(s.UID) + "/" + label }

// Plist is the LaunchAgent init writes: it runs `claude-beckon daemon run`
// at login and restarts it if it fails.
func (s Service) Plist() []byte {
	var b bytes.Buffer
	esc := func(v string) string {
		var e bytes.Buffer
		_ = xml.EscapeText(&e, []byte(v))
		return e.String()
	}
	str := func(v string) string { return "<string>" + esc(v) + "</string>" }
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	` + str(Label) + `
	<key>ProgramArguments</key>
	<array>
		` + str(s.Exe) + `
		<string>daemon</string>
		<string>run</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>StandardOutPath</key>
	` + str(filepath.Join(s.StateDir, LogName)) + `
	<key>StandardErrorPath</key>
	` + str(filepath.Join(s.StateDir, LogName)) + `
	<key>EnvironmentVariables</key>
	<dict>
`)
	env := map[string]string{"PATH": strings.Join([]string{filepath.Join(s.Home, ".local", "bin"),
		"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"}, ":")}
	for k, v := range s.Env {
		env[k] = v
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		b.WriteString("\t\t<key>" + esc(k) + "</key>\n\t\t" + str(env[k]) + "\n")
	}
	b.WriteString("\t</dict>\n</dict>\n</plist>\n")
	return b.Bytes()
}

// LabelStatus is one service label's state.
type LabelStatus struct {
	Label     string `json:"label"`
	Plist     string `json:"plist"`
	Installed bool   `json:"installed"`
	Loaded    bool   `json:"loaded"`
	PID       int    `json:"pid,omitempty"`
}

var pidLine = regexp.MustCompile(`(?m)^\s*pid = (\d+)`)

// Labels reports both service labels (REQ-F-9): whether each one's plist is
// installed and whether launchd has it loaded.
func (s Service) Labels() []LabelStatus {
	if s.GOOS == "linux" {
		active, _, pid := s.unitState()
		return []LabelStatus{{Label: Unit, Plist: s.UnitPath(), Installed: exists(s.UnitPath()), Loaded: running(active), PID: pid}}
	}
	var out []LabelStatus
	for _, l := range []string{Label, BrewLabel} {
		st := LabelStatus{Label: l, Plist: s.PlistPath(l), Installed: exists(s.PlistPath(l))}
		st.Loaded, st.PID = s.loaded(l)
		out = append(out, st)
	}
	return out
}

func (s Service) loaded(label string) (bool, int) {
	if s.GOOS != "darwin" || s.Launchctl == nil {
		return false, 0
	}
	out, err := s.Launchctl("print", s.target(label))
	if err != nil {
		return false, 0
	}
	pid := 0
	if m := pidLine.FindSubmatch(out); m != nil {
		pid, _ = strconv.Atoi(string(m[1]))
	}
	return true, pid
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// Name is the init step's heading.
func (Service) Name() string { return "daemon service" }

// Install is REQ-CL-7 step 4: write the LaunchAgent and start it. It declines
// while Homebrew's service is loaded (REQ-F-9).
func (s Service) Install(o doctor.Options) doctor.Result {
	res := doctor.Result{Step: s.Name()}
	act := func(out doctor.Outcome, text string, details ...string) doctor.Result {
		res.Actions = append(res.Actions, doctor.Action{Outcome: out, Text: text, Details: details})
		return res
	}
	if r, ok := s.unsupported(); ok {
		return act(doctor.Skipped, r)
	}
	if s.GOOS == "linux" {
		return s.installUnit(o)
	}
	path := s.show(s.PlistPath(Label))
	if brew, _ := s.loaded(BrewLabel); brew {
		return act(doctor.Skipped, "Homebrew's service "+BrewLabel+" runs the daemon, so "+Label+" is not installed",
			"`brew services stop claude-beckon` first to have init manage it instead")
	}
	want := s.Plist()
	have, _ := os.ReadFile(s.PlistPath(Label))
	changed := o.Force || !bytes.Equal(want, have)
	up, _ := s.loaded(Label)
	if !changed && up {
		return act(doctor.Unchanged, path+": installed and loaded; nothing to change")
	}
	if o.DryRun {
		verb := "would write it and load it"
		if !changed {
			verb = "would load it"
		}
		return act(doctor.Changed, path+": "+verb, "runs "+doctor.ShellQuote(s.Exe)+" daemon run at login")
	}
	if changed {
		if err := writeFile(s.PlistPath(Label), want, 0o644); err != nil {
			return act(doctor.Failed, path+": "+err.Error())
		}
	}
	if up {
		if out, err := s.Launchctl("bootout", s.target(Label)); err != nil {
			return act(doctor.Failed, path+": launchctl bootout: "+msg(out, err))
		}
	}
	if out, err := s.Launchctl("bootstrap", "gui/"+strconv.Itoa(s.UID), s.PlistPath(Label)); err != nil {
		return act(doctor.Failed, path+": launchctl bootstrap: "+msg(out, err))
	}
	return act(doctor.Changed, path+": installed and loaded", "runs "+doctor.ShellQuote(s.Exe)+" daemon run at login")
}

// Uninstall stops the agent and removes its plist (REQ-CL-9). Homebrew's
// service is Homebrew's to remove.
func (s Service) Uninstall(o doctor.Options) doctor.Result {
	res := doctor.Result{Step: s.Name()}
	act := func(out doctor.Outcome, text string) doctor.Result {
		res.Actions = append(res.Actions, doctor.Action{Outcome: out, Text: text})
		return res
	}
	if r, ok := s.unsupported(); ok {
		return act(doctor.Skipped, r)
	}
	if s.GOOS == "linux" {
		return s.uninstallUnit(o)
	}
	path := s.show(s.PlistPath(Label))
	up, _ := s.loaded(Label)
	there := exists(s.PlistPath(Label))
	if brew, _ := s.loaded(BrewLabel); brew {
		res.Notes = append(res.Notes, "Homebrew's service "+BrewLabel+" is still loaded; `brew services stop claude-beckon` stops it.")
	}
	switch {
	case !up && !there:
		return act(doctor.Unchanged, path+": not installed; nothing to remove")
	case o.DryRun:
		return act(doctor.Changed, path+": would stop it and remove it")
	}
	if up {
		if out, err := s.Launchctl("bootout", s.target(Label)); err != nil {
			return act(doctor.Failed, path+": launchctl bootout: "+msg(out, err))
		}
	}
	if err := os.Remove(s.PlistPath(Label)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return act(doctor.Failed, path+": "+err.Error())
	}
	return act(doctor.Changed, path+": stopped and removed")
}

// Check reports the service labels and the running daemon, for doctor (T7).
func (s Service) Check() []doctor.Finding {
	var out []doctor.Finding
	if r, ok := s.unsupported(); ok {
		out = append(out, doctor.Finding{Check: "daemon service", Status: doctor.Warn, Evidence: r})
	} else if s.GOOS == "linux" {
		out = append(out, s.checkUnit())
	} else {
		var up []string
		for _, l := range s.Labels() {
			if l.Loaded {
				up = append(up, l.Label)
			}
		}
		f := doctor.Finding{Check: "daemon service", Status: doctor.OK}
		switch len(up) {
		case 0:
			f.Status, f.Evidence = doctor.Warn, "neither "+Label+" nor "+BrewLabel+" is loaded; run `claude-beckon init`"
		case 1:
			f.Evidence = up[0] + " is loaded"
		default:
			f.Status, f.Evidence = doctor.Fail, "both "+Label+" and "+BrewLabel+" are loaded; only one daemon runs, the other is refused "+
				"and retried by launchd every 10 s: keep one (`brew services stop claude-beckon` keeps "+Label+")"
		}
		out = append(out, f)
	}
	now := time.Now()
	st := Inspect(s.StateDir, now)
	f := doctor.Finding{Check: "daemon", Status: doctor.OK, Evidence: st.Summary(now)}
	if !st.Running || !st.Fresh {
		f.Status = doctor.Fail
	}
	return append(out, f)
}

func (s Service) unsupported() (string, bool) {
	switch {
	case s.GOOS == "linux" && s.Systemctl == nil:
		return ErrNoSystemctl.Error(), true
	case s.GOOS == "linux":
		// systemctl without a user manager (WSL, a container, SSH without
		// lingering): nothing to install into
		if out, err := s.systemctl("show-environment"); err != nil {
			return fmt.Sprintf("no systemd user manager (systemctl --user: %s); run `claude-beckon daemon run` "+
				"from your session's startup instead", firstLine(out, err)), true
		}
		return "", false
	case s.GOOS != "darwin":
		return "no daemon service on " + s.GOOS, true
	case s.Launchctl == nil:
		return ErrNoLaunchctl.Error(), true
	}
	return "", false
}

// Start starts the installed service (`daemon start`).
func (s Service) Start() (string, error) {
	if r, ok := s.unsupported(); ok {
		return "", errors.New(r)
	}
	if s.GOOS == "linux" {
		return s.unitControl("start")
	}
	if up, pid := s.loaded(BrewLabel); up {
		return fmt.Sprintf("the daemon is Homebrew's service %s (pid %d); `brew services` controls it", BrewLabel, pid), nil
	}
	if !exists(s.PlistPath(Label)) {
		return "", fmt.Errorf("the daemon service is not installed: run `claude-beckon init`")
	}
	if up, _ := s.loaded(Label); up {
		if out, err := s.Launchctl("kickstart", s.target(Label)); err != nil {
			return "", fmt.Errorf("launchctl kickstart: %s", msg(out, err))
		}
		return "started " + Label, nil
	}
	if out, err := s.Launchctl("bootstrap", "gui/"+strconv.Itoa(s.UID), s.PlistPath(Label)); err != nil {
		return "", fmt.Errorf("launchctl bootstrap: %s", msg(out, err))
	}
	return "loaded and started " + Label, nil
}

// Restart restarts the service's daemon (`launchctl kickstart -k`): doctor
// --fix's remedy for a daemon that holds the lock but stopped touching its
// heartbeat (REQ-CL-8).
func (s Service) Restart() (string, error) {
	if r, ok := s.unsupported(); ok {
		return "", errors.New(r)
	}
	if s.GOOS == "linux" {
		if active, _, _ := s.unitState(); !running(active) {
			if h := s.foreign(); h.PID != 0 {
				return "", fmt.Errorf("%w: the daemon is %s's (pid %d): run `brew services restart claude-beckon` for Homebrew's, else `systemctl --user restart %s`",
					ErrForeignUnit, h.Service, h.PID, h.Service)
			}
			return "", errors.New("the daemon was not started by the service " + Unit + ": stop it, then run `claude-beckon daemon start`")
		}
		return s.unitControl("restart")
	}
	if up, pid := s.loaded(BrewLabel); up {
		return "", fmt.Errorf("the daemon is Homebrew's service %s (pid %d): run `brew services restart claude-beckon`", BrewLabel, pid)
	}
	if up, _ := s.loaded(Label); !up {
		return "", errors.New("the daemon was not started by the service " + Label + ": stop it, then run `claude-beckon daemon start`")
	}
	if out, err := s.Launchctl("kickstart", "-k", s.target(Label)); err != nil {
		return "", fmt.Errorf("launchctl kickstart -k: %s", msg(out, err))
	}
	return "restarted " + Label, nil
}

// ErrBrewManaged is Stop's refusal while Homebrew's service runs the daemon.
var ErrBrewManaged = errors.New("the daemon is Homebrew's service " + BrewLabel + ": run `brew services stop claude-beckon`")

// ErrForeignUnit is Stop's refusal on Linux while another service manager's
// unit runs the daemon (IsUnit): signalling it would fight that manager.
var ErrForeignUnit = errors.New("another service manager runs the daemon")

// Stop stops the service (`daemon stop`). stopped is false when no service of
// ours is loaded: a daemon run by hand is the caller's to signal.
func (s Service) Stop() (stopped bool, err error) {
	if _, ok := s.unsupported(); ok {
		return false, nil
	}
	if s.GOOS == "linux" {
		if active, _, _ := s.unitState(); !running(active) {
			if h := s.foreign(); h.PID != 0 {
				return false, fmt.Errorf("%w: the daemon is %s's (pid %d): run `brew services stop claude-beckon` for Homebrew's (or it starts again at your next login), else `systemctl --user stop %s`",
					ErrForeignUnit, h.Service, h.PID, h.Service)
			}
			return false, nil
		}
		_, err := s.unitControl("stop")
		return err == nil, err
	}
	if up, _ := s.loaded(BrewLabel); up {
		return false, ErrBrewManaged
	}
	if up, _ := s.loaded(Label); !up {
		return false, nil
	}
	if out, err := s.Launchctl("bootout", s.target(Label)); err != nil {
		return false, fmt.Errorf("launchctl bootout: %s", msg(out, err))
	}
	return true, nil
}

func (s Service) show(p string) string { return doctor.Display(p, s.Home) }

func msg(out []byte, err error) string {
	if m := strings.TrimSpace(string(out)); m != "" {
		return m
	}
	return err.Error()
}

func writeFile(path string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Status is what `daemon status` reports about the daemon itself.
type Status struct {
	Running bool   `json:"running"`
	PID     int    `json:"pid,omitempty"`
	Service string `json:"service,omitempty"`
	// Heartbeat is the heartbeat file's time; Fresh that it is at most
	// store.StaleAfter old.
	Heartbeat   *time.Time `json:"heartbeat,omitempty"`
	Fresh       bool       `json:"fresh"`
	ConfigError string     `json:"config_error,omitempty"`
	// Pending counts the commands waiting in the spool.
	Pending int `json:"pending_commands"`
}

// Inspect reads the daemon's state from its state dir without writing.
func Inspect(stateDir string, now time.Time) Status {
	var st Status
	if h, ok := Held(filepath.Join(stateDir, LockName)); ok {
		st.Running, st.PID, st.Service = true, h.PID, h.Service
	}
	if fi, err := os.Stat(filepath.Join(stateDir, store.HeartbeatName)); err == nil {
		t := fi.ModTime()
		st.Heartbeat = &t
		st.Fresh = now.Sub(t) <= store.StaleAfter
	}
	if snap, err := store.Read(store.Path(stateDir)); err == nil {
		st.ConfigError = snap.Daemon.ConfigError
	}
	if cs, err := listCommands(stateDir); err == nil {
		st.Pending = cs
	}
	return st
}

// Summary is the status as one line.
func (st Status) Summary(now time.Time) string {
	if !st.Running {
		return "not running"
	}
	s := "running (" + Holder{st.PID, st.Service}.String()
	if st.Heartbeat != nil {
		s += ", heartbeat " + now.Sub(*st.Heartbeat).Round(time.Second).String() + " ago"
		if !st.Fresh {
			s += ", stale"
		}
	}
	return s + ")"
}

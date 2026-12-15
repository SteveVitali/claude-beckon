package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

const doctorLong = "doctor checks every part of beckon and prints each check as ok, warn or FAIL with\n" +
	"its evidence: the versions in use, the configuration, the hooks in every config\n" +
	"dir and what could stop them running, the daemon and its service, the notifier\n" +
	"(terminal-notifier's version, LaunchServices registration, permission, alert style\n" +
	"and previews; on Linux the D-Bus notification server, its actions and notify-send),\n" +
	"SwiftBar/xbar and the menubar plugin, the spool, and — as info,\n" +
	"never a problem — the other notification sources on this machine. It exits 1\n" +
	"when a check FAILs.\n\n" +
	"--fix applies the safe remedies only: it reinstalls missing hook handlers,\n" +
	"registers terminal-notifier with LaunchServices (then posts a test banner) and\n" +
	"restarts the daemon. --json prints the checks for scripts and CI."

func newDoctorCmd(g *globals) *cobra.Command {
	var asJSON, fix bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check every part of the install and report the evidence",
		Long:  doctorLong,
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return g.runDoctor(cmd.OutOrStdout(), asJSON, fix) },
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit machine-readable output")
	cmd.Flags().BoolVar(&fix, "fix", false, "repair what can be repaired safely")
	return cmd
}

// doctorJSON is `doctor --json`; internal/doctor/doctor.schema.json is its
// schema.
type doctorJSON struct {
	Schema int              `json:"schema"`
	Checks []doctor.Finding `json:"checks"`
	Fixed  []fixedJSON      `json:"fixed"`
}

type fixedJSON struct {
	Step    string       `json:"step"`
	Actions []actionJSON `json:"actions"`
}

type actionJSON struct {
	Outcome string `json:"outcome"`
	Text    string `json:"text"`
}

var outcomeNames = map[doctor.Outcome]string{doctor.Info: "info", doctor.Unchanged: "unchanged",
	doctor.Skipped: "skipped", doctor.Changed: "changed", doctor.Refused: "refused", doctor.Failed: "failed"}

func (g *globals) runDoctor(out io.Writer, asJSON, fix bool) error {
	cfg, rep := g.loadConfig()
	exe, err := g.executable()
	if err != nil {
		return err
	}
	res := doctorJSON{Schema: 1, Checks: g.preamble(cfg, rep, exe), Fixed: []fixedJSON{}}
	for _, s := range g.installSteps(cfg, exe, false) {
		fs := s.Check()
		if fix && slices.ContainsFunc(fs, fixable) {
			r := g.fix(s, fs)
			res.Fixed = append(res.Fixed, fixedOf(r))
			fs = s.Check()
		}
		res.Checks = append(res.Checks, fs...)
		if h, ok := s.(doctor.HooksStep); ok {
			for _, a := range h.Agents {
				if d, ok := a.(agent.Doctor); ok {
					for _, c := range d.Doctor() {
						res.Checks = append(res.Checks, doctor.Finding{Check: c.Name, Status: doctor.Status(c.Status), Evidence: c.Evidence})
					}
				}
			}
		}
	}
	if g.mac != nil && g.mac.iterm2 != "" {
		res.Checks = append(res.Checks, doctor.ITerm2{App: g.mac.iterm2, Plutil: doctor.PlutilPath,
			Prefs: filepath.Join(g.home, "Library", "Preferences", "com.googlecode.iterm2.plist")}.Check()...)
	}
	res.Checks = append(res.Checks, g.focusChecks(cfg)...)
	res.Checks = append(res.Checks, g.spoolChecks()...)
	failed := slices.ContainsFunc(res.Checks, func(f doctor.Finding) bool { return f.Status == doctor.Fail })
	if asJSON {
		b, err := json.MarshalIndent(res, "", " ")
		if err == nil {
			_, err = fmt.Fprintf(out, "%s\n", b)
		}
		if err != nil {
			return err
		}
	} else {
		writeDoctor(out, res)
	}
	if failed {
		return errors.New("some checks FAILed; see above")
	}
	return nil
}

func writeDoctor(out io.Writer, res doctorJSON) {
	for _, fx := range res.Fixed {
		fmt.Fprintln(out, "fixed: "+fx.Step)
		for _, a := range fx.Actions {
			fmt.Fprintf(out, "  %s: %s\n", a.Outcome, a.Text)
		}
	}
	if len(res.Fixed) > 0 {
		fmt.Fprintln(out)
	}
	counts := map[doctor.Status]int{}
	for _, f := range res.Checks {
		counts[f.Status]++
		fmt.Fprintf(out, "%-5s %s: %s\n", f.Status, f.Check, f.Evidence)
	}
	fmt.Fprintf(out, "\n%d ok, %d warn, %d FAIL, %d info\n", counts[doctor.OK], counts[doctor.Warn], counts[doctor.Fail], counts[doctor.Note])
}

// fixable names the findings --fix may remedy, and only with the safe
// remedies of REQ-CL-8: missing or stale hook handlers (reinstall), the
// daemon or its service down (restart), terminal-notifier unregistered
// (register, then the test post, REQ-C-5) or never asked for permission (the
// test post asks). A refused permission is the operator's to change in
// System Settings; --fix leaves it.
func fixable(f doctor.Finding) bool {
	bad := f.Status == doctor.Fail || f.Status == doctor.Warn
	switch {
	case strings.HasPrefix(f.Check, "hooks "), f.Check == "daemon", f.Check == "daemon service":
		return bad
	case f.Check == "notifier registration":
		return f.Status == doctor.Fail
	case f.Check == "notifier authorization":
		return f.Status == doctor.Warn
	}
	return false
}

// fix runs a step's install, which is idempotent; for the daemon it then
// starts the service when the daemon is not running, or restarts it when it
// runs without touching its heartbeat (launchd on macOS, the systemd user
// unit on Linux).
func (g *globals) fix(s doctor.Step, fs []doctor.Finding) doctor.Result {
	r := s.Install(doctor.Options{})
	if r.Step == "" {
		r.Step = s.Name()
	}
	svc, ok := s.(daemon.Service)
	if !ok || g.goos != "darwin" && g.goos != "linux" {
		return r
	}
	if g.goos == "linux" && r.Worst() == doctor.Skipped {
		// another service manager's unit runs the daemon, or ran it last and
		// is still installed: its Skipped action says how to start it, and
		// init's unit is not there to start (ADR-027)
		return r
	}
	st := daemon.Inspect(svc.StateDir, g.clock())
	verb, act := "start", svc.Start
	switch {
	case st.Running && st.Fresh:
		return r
	case st.Running:
		verb, act = "restart", svc.Restart
	}
	msg, err := act()
	a := doctor.Action{Outcome: doctor.Changed, Text: msg}
	if err != nil {
		a = doctor.Action{Outcome: doctor.Failed, Text: verb + " the daemon: " + err.Error()}
	}
	r.Actions = append(r.Actions, a)
	return r
}

func fixedOf(r doctor.Result) fixedJSON {
	fx := fixedJSON{Step: r.Step, Actions: []actionJSON{}}
	for _, a := range r.Actions {
		fx.Actions = append(fx.Actions, actionJSON{Outcome: outcomeNames[a.Outcome], Text: a.Text})
	}
	return fx
}

// preamble is the versions in use and the configuration (REQ-CL-8, REQ-CF-1,
// REQ-CF-3).
func (g *globals) preamble(cfg config.Config, rep config.Report, exe string) []doctor.Finding {
	out := []doctor.Finding{{Check: "claude-beckon", Status: doctor.OK, Evidence: version + " at " + exe}}
	cc := doctor.Finding{Check: "claude code versions", Status: doctor.Note, Evidence: "no live session"}
	if v, err := g.loadView(cfg); err != nil {
		cc.Status, cc.Evidence = doctor.Warn, err.Error()
	} else {
		count := map[string]int{}
		for _, s := range v.sessions {
			if s.State != state.Exited {
				count[orUnknown(s.Version)]++
			}
		}
		var vs []string
		for ver, n := range count {
			vs = append(vs, fmt.Sprintf("%s (%s)", ver, plural(n, "session")))
		}
		slices.Sort(vs)
		if len(vs) > 0 {
			cc.Evidence = strings.Join(vs, ", ")
		}
	}
	out = append(out, cc)
	c := doctor.Finding{Check: "config", Status: doctor.OK, Evidence: rep.Path}
	if !rep.Exists {
		c.Evidence = rep.Path + ": no file; every default applies"
	}
	var ps []string
	for _, p := range rep.Problems {
		ps = append(ps, p.String())
		if p.Severity == config.Error {
			c.Status = doctor.Fail
		} else if c.Status == doctor.OK {
			c.Status = doctor.Warn
		}
	}
	if len(ps) > 0 {
		c.Evidence = strings.Join(ps, "; ")
	}
	out = append(out, c)
	if e := daemon.Inspect(paths.StateDir(g.env, g.home), g.clock()).ConfigError; e != "" {
		out = append(out, doctor.Finding{Check: "config reload", Status: doctor.Warn,
			Evidence: "the daemon refused the last change and keeps the previous configuration: " + e})
	}
	return out
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown version"
	}
	return s
}

// spoolMaxAge is how long an event may wait in the spool while the daemon
// runs before doctor calls it a backlog.
const spoolMaxAge = time.Minute

// spoolChecks are the spool's health (REQ-PR-5, REQ-CL-8): the state dir is
// writable, nothing waits long while the daemon runs, and no file was
// unreadable.
func (g *globals) spoolChecks() []doctor.Finding {
	dir := paths.StateDir(g.env, g.home)
	sp := spool.Dir(dir)
	now := g.clock()
	w := doctor.Finding{Check: "state dir", Status: doctor.OK, Evidence: dir + " is writable"}
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		w.Evidence = dir + " is not there yet; the first hook event creates it"
	} else if f, err := os.CreateTemp(dir, ".doctor-*"); err != nil {
		w.Status, w.Evidence = doctor.Fail, "the hook cannot spool events: "+err.Error()
	} else {
		f.Close()
		os.Remove(f.Name())
	}
	es, _ := spool.ListAll(sp)
	b := doctor.Finding{Check: "spool backlog", Status: doctor.OK, Evidence: plural(len(es), "file") + " waiting"}
	if len(es) > 0 {
		age := now.Sub(time.Unix(0, es[0].UnixNano))
		b.Evidence += ", the oldest " + age.Round(time.Second).String() + " old"
		if age > spoolMaxAge && daemon.Inspect(dir, now).Running {
			b.Status = doctor.Warn
		}
	}
	bad, _ := os.ReadDir(filepath.Join(sp, "bad"))
	bf := doctor.Finding{Check: "spool bad files", Status: doctor.OK, Evidence: "none"}
	if len(bad) > 0 {
		bf.Status, bf.Evidence = doctor.Warn, plural(len(bad), "unreadable event file")+" moved to "+filepath.Join(sp, "bad")
	}
	return []doctor.Finding{w, b, bf}
}

// focusChecks are the focus adapters' rows (REQ-CL-8, REQ-D-12), on macOS.
func (g *globals) focusChecks(cfg config.Config) []doctor.Finding {
	if g.goos == "linux" && g.linux != nil {
		return focus.LinuxChecks(g.linux.apps.Tools(), focus.LoadRecord(paths.StateDir(g.env, g.home)))
	}
	if g.mac == nil || g.goos != "darwin" {
		return nil
	}
	v, _ := g.loadView(cfg)
	f, _ := g.focuser(cfg, v.sessions)
	main := f.MainTerminal()
	if cfg.Focus.AttachTerminal == "auto" {
		main = "auto → " + main
	}
	return focus.Checks(g.mac.apps, focus.LoadRecord(paths.StateDir(g.env, g.home)), main)
}

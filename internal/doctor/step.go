package doctor

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The step framework (ADR-008). init runs every registered step's Install in
// order, uninstall every step's Uninstall in reverse order, and doctor every
// step's Check. A ticket that installs an artifact adds one Step with all
// three (invariant 8), so init, uninstall and doctor grow without being
// restructured: T3 registers the hooks step, T6 the service, T7 the notifier
// bootstrap and the Automation pre-flight, T12 the systemd unit.

// Step is one installed artifact.
type Step interface {
	// Name is the step's heading in reports, e.g. "hooks".
	Name() string
	// Install puts the artifact in place. It is idempotent, and with
	// DryRun it writes nothing and reports what it would change.
	Install(Options) Result
	// Uninstall removes exactly what Install put in place.
	Uninstall(Options) Result
	// Check reports the artifact's state, with evidence, for doctor.
	Check() []Finding
}

// Options are the flags init and uninstall pass to every step.
type Options struct {
	// DryRun computes every change and writes nothing.
	DryRun bool
	// Force reinstalls what is already in place.
	Force bool
}

// Outcome is what happened to one target.
type Outcome int

// Outcomes, in increasing severity; a report's worst outcome sets the exit
// code (Refused: 2, Failed: 1, REQ-CL-6).
const (
	// Info describes the machine; nothing was to be done.
	Info Outcome = iota
	// Unchanged: already as it should be.
	Unchanged
	// Skipped: not applicable here (e.g. a configured dir that is absent).
	Skipped
	// Changed: changed, or with DryRun would be.
	Changed
	// Refused: left alone on purpose — the target is not one beckon may
	// edit (unparseable, a dangling symlink, read-only).
	Refused
	// Failed: could not be done.
	Failed
)

// Action is one line of a step's report.
type Action struct {
	Outcome Outcome
	// Text says what happened, starting with the target.
	Text string
	// Details are indented lines under it.
	Details []string
}

// Result is one step's report.
type Result struct {
	Step    string
	Actions []Action
	// Notes are printed after every step's actions: what the operator may
	// do by hand (e.g. the cp line that restores a backup).
	Notes []string
}

// Worst is the most severe outcome in the result.
func (r Result) Worst() Outcome {
	w := Info
	for _, a := range r.Actions {
		w = max(w, a.Outcome)
	}
	return w
}

// Status is a check's verdict (REQ-CL-8).
type Status string

// Check verdicts.
const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "FAIL"
	// Note is information, never a problem: the other notification
	// sources on the machine (S-5), the terminal's own status (REQ-B-2).
	Note Status = "info"
)

// Finding is one doctor check with its evidence.
type Finding struct {
	Check    string `json:"check"`
	Status   Status `json:"status"`
	Evidence string `json:"evidence"`
}

// Mode is which of a step's halves a report ran.
type Mode int

// Modes.
const (
	Install Mode = iota
	Uninstall
)

// Report is what one init or uninstall did.
type Report struct {
	Mode    Mode
	DryRun  bool
	Results []Result
}

// Run runs every step's Install in order, or every step's Uninstall in
// reverse order, so an artifact is removed before what it depends on.
func Run(steps []Step, mode Mode, o Options) Report {
	r := Report{Mode: mode, DryRun: o.DryRun}
	for i := range steps {
		s := steps[i]
		if mode == Uninstall {
			s = steps[len(steps)-1-i]
		}
		var res Result
		if mode == Install {
			res = s.Install(o)
		} else {
			res = s.Uninstall(o)
		}
		if res.Step == "" {
			res.Step = s.Name()
		}
		r.Results = append(r.Results, res)
	}
	return r
}

// Worst is the most severe outcome across every step.
func (r Report) Worst() Outcome {
	w := Info
	for _, res := range r.Results {
		w = max(w, res.Worst())
	}
	return w
}

// Changed counts the actions that changed (or would change) something.
func (r Report) Changed() int {
	n := 0
	for _, res := range r.Results {
		for _, a := range res.Actions {
			if a.Outcome == Changed {
				n++
			}
		}
	}
	return n
}

var marks = map[Outcome]string{Info: " ", Unchanged: "=", Skipped: "-", Changed: "+", Refused: "!", Failed: "x"}

// Write prints the report: each step, its actions marked by outcome
// (+ changed, = unchanged, - skipped, ! refused, x failed), then every note.
func (r Report) Write(w io.Writer) {
	if r.DryRun {
		fmt.Fprintln(w, "Dry run: nothing is written. This is what would change.")
		fmt.Fprintln(w)
	}
	var notes []string
	for _, res := range r.Results {
		fmt.Fprintln(w, res.Step)
		for _, a := range res.Actions {
			fmt.Fprintf(w, "  %s %s\n", marks[a.Outcome], a.Text)
			for _, d := range a.Details {
				fmt.Fprintf(w, "      %s\n", d)
			}
		}
		notes = append(notes, res.Notes...)
	}
	for _, n := range notes {
		fmt.Fprintln(w)
		fmt.Fprintln(w, n)
	}
}

// Display shortens a path under home to ~/…, for reports. home is matched as
// given and with its symlinks resolved (macOS's /var is /private/var).
func Display(path, home string) string {
	if home == "" {
		return path
	}
	homes := []string{filepath.Clean(home)}
	if r, err := filepath.EvalSymlinks(home); err == nil && r != homes[0] {
		homes = append(homes, r)
	}
	for _, h := range homes {
		if path == h {
			return "~"
		}
		if rest, ok := strings.CutPrefix(path, h+string(filepath.Separator)); ok {
			return "~" + string(filepath.Separator) + rest
		}
	}
	return path
}

// ShellQuote quotes one word for a POSIX shell, so a printed command can be
// pasted as is whatever the path holds (a space, a quote).
func ShellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./:=@%+,-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// exists reports whether a path exists (a dangling symlink counts).
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

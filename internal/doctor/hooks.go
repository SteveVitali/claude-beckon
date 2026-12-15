package doctor

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/fileedit"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// HooksStep installs beckon's hook handlers into every config dir of every
// agent that has an install side: REQ-CL-7 steps 1–3. It discovers the dirs,
// resolves each one's hook file to its real path and de-duplicates (claude-as
// profiles link theirs to one file), backs each file up once, and writes or
// removes exactly beckon's handlers (REQ-A-8, REQ-A-9, REQ-F-2).
type HooksStep struct {
	// Agents are the adapters to install for.
	Agents []agent.HookInstaller
	// Exe is the absolute path every handler runs.
	Exe string
	// Home shortens paths in the report.
	Home string
}

var _ Step = HooksStep{}

// Name is the step's heading.
func (HooksStep) Name() string { return "hooks" }

// Install writes beckon's handlers.
func (s HooksStep) Install(o Options) Result { return s.run(true, o) }

// Uninstall removes beckon's handlers and nothing else, and says how to
// restore each kept backup by hand: it never restores one itself, because
// the file may have changed since (REQ-CL-9).
func (s HooksStep) Uninstall(o Options) Result { return s.run(false, o) }

// target is one real hook file and the config dirs that share it.
type target struct {
	file fileedit.Target
	dirs []string
}

func (s HooksStep) run(install bool, o Options) Result {
	res := Result{Step: s.Name()}
	for _, a := range s.Agents {
		targets, actions := s.targets(a, install)
		res.Actions = append(res.Actions, actions...)
		for _, t := range targets {
			act, note := s.edit(a, t, install, o)
			res.Actions = append(res.Actions, act)
			if note != "" {
				res.Notes = append(res.Notes, note)
			}
		}
	}
	return res
}

// targets is step 1: discover the config dirs and resolve their hook files
// to the distinct real files behind them.
func (s HooksStep) targets(a agent.HookInstaller, install bool) ([]*target, []Action) {
	dirs, err := a.ConfigDirs()
	if err != nil {
		return nil, []Action{{Outcome: Failed, Text: "config dirs: " + err.Error()}}
	}
	var acts []Action
	var out []*target
	byReal := map[string]*target{}
	for _, d := range dirs {
		desc := s.describe(d)
		if !d.Exists && !(install && d.Primary) {
			acts = append(acts, Action{Outcome: Skipped, Text: desc + ": no such directory; skipped"})
			continue
		}
		f, err := fileedit.Resolve(a.HookFile(d.Path))
		if err != nil {
			acts = append(acts, Action{Outcome: outcomeOf(err), Text: desc + ": " + err.Error()})
			continue
		}
		via := ""
		if f.Link {
			via = " (symlink)"
		}
		if !d.Exists {
			via = " (directory to be created)"
		}
		acts = append(acts, Action{Outcome: Info, Text: fmt.Sprintf("%s → %s%s", desc, s.show(f.Real), via)})
		if t, ok := byReal[f.Real]; ok {
			t.dirs = append(t.dirs, d.Path)
			continue
		}
		t := &target{file: f, dirs: []string{d.Path}}
		byReal[f.Real] = t
		out = append(out, t)
	}
	return out, acts
}

func (s HooksStep) describe(d agent.ConfigDir) string {
	var tags []string
	if d.Profile != "" {
		tags = append(tags, "profile "+d.Profile)
	}
	if d.Marked {
		tags = append(tags, "claude-as")
	}
	switch d.Origin {
	case agent.OriginEnv:
		tags = append(tags, "from the environment")
	case agent.OriginConfig:
		tags = append(tags, "from beckon's config")
	}
	text := "config dir " + s.show(d.Path)
	if len(tags) > 0 {
		text += " (" + strings.Join(tags, ", ") + ")"
	}
	return text
}

// edit is steps 2 and 3 for one real file: back it up once, then splice.
func (s HooksStep) edit(a agent.HookInstaller, t *target, install bool, o Options) (Action, string) {
	name := s.show(t.file.Real)
	if !t.file.Exists && !install {
		return Action{Outcome: Unchanged, Text: name + ": not there; nothing to remove"}, ""
	}
	var e agent.HookEdit
	res, err := fileedit.Edit(t.file, fileedit.Options{DryRun: o.DryRun, BackupSuffix: paths.BackupSuffix},
		func(src []byte, _ bool) ([]byte, bool, error) {
			var err error
			e, err = a.EditHooks(src, s.Exe, install, o.Force)
			return e.Out, e.Changed(), err
		})
	if err != nil {
		return Action{Outcome: outcomeOf(err), Text: name + ": " + err.Error()}, ""
	}
	act := Action{Outcome: Unchanged}
	switch {
	case !res.Changed && install:
		act.Text = name + ": beckon's handlers are already in place; nothing to change"
	case !res.Changed:
		act.Text = name + ": holds no beckon handler; nothing to remove"
	default:
		act.Outcome = Changed
		act.Text = name + ": " + summary(e, o.DryRun)
		act.Details = eventLines(e)
		switch {
		case res.Created:
			act.Details = append(act.Details, tense(o.DryRun, "would be created", "created")+
				" (there was no settings file, so no backup)")
		case res.BackupWritten:
			act.Details = append(act.Details, tense(o.DryRun, "would back up", "backed up")+
				" the original first, to "+s.show(res.Backup))
		case res.Backup != "":
			act.Details = append(act.Details, "backup kept from the first edit: "+s.show(res.Backup))
		}
	}
	if n := len(t.dirs); n > 1 {
		act.Details = append(act.Details, fmt.Sprintf("one file for %d config dirs", n))
	}
	act.Details = append(act.Details, s.remarks(a, t.file.Real)...)
	if n, ok := a.(agent.HookNoter); ok && install {
		act.Details = append(act.Details, "note: "+n.HookNote())
	}
	note := ""
	if !install && exists(t.file.Real+paths.BackupSuffix) {
		note = fmt.Sprintf("The copy of %s from before beckon first edited it is kept. It is not restored,\n"+
			"because the file may have changed since. To restore it anyway:\n  cp %s %s",
			s.show(t.file.Real), ShellQuote(t.file.Real+paths.BackupSuffix), ShellQuote(t.file.Real))
	}
	return act, note
}

// remarks are what the file says beyond beckon's handlers: hooks switched
// off, or another claude-beckon's handlers, which are reported, never
// touched.
func (s HooksStep) remarks(a agent.HookInstaller, real string) []string {
	src, err := os.ReadFile(real)
	if err != nil {
		return nil
	}
	st, err := a.InspectHooks(src, s.Exe)
	if err != nil {
		return nil
	}
	var out []string
	if st.Disabled {
		out = append(out, "note: this file switches all hooks off (disableAllHooks), so none of them runs")
	}
	for _, p := range st.Others {
		out = append(out, "note: also holds a hook for another claude-beckon, "+s.show(p)+"; it is left alone")
	}
	return out
}

func summary(e agent.HookEdit, dry bool) string {
	var parts []string
	if n := len(e.Added); n > 0 {
		parts = append(parts, fmt.Sprintf("%s beckon's handlers for %d events", tense(dry, "would add", "added"), n))
	}
	if n := len(e.Updated); n > 0 {
		parts = append(parts, fmt.Sprintf("%s beckon's handlers for %d events", tense(dry, "would rewrite", "rewrote"), n))
	}
	if n := len(e.Removed); n > 0 {
		parts = append(parts, fmt.Sprintf("%s beckon's handlers from %d events", tense(dry, "would remove", "removed"), n))
	}
	return strings.Join(parts, "; ")
}

func eventLines(e agent.HookEdit) []string {
	var out []string
	for _, l := range []struct {
		sign   string
		events []string
	}{{"+", e.Added}, {"~", e.Updated}, {"-", e.Removed}} {
		if len(l.events) > 0 {
			out = append(out, l.sign+" "+strings.Join(l.events, ", "))
		}
	}
	return out
}

// tense picks the dry-run or the done phrasing of an action.
func tense(dry bool, would, did string) string {
	if dry {
		return would
	}
	return did
}

func outcomeOf(err error) Outcome {
	if errors.Is(err, fileedit.ErrRefused) {
		return Refused
	}
	return Failed
}

func (s HooksStep) show(p string) string { return Display(p, s.Home) }

// Check reports, per real hook file, whether beckon's handlers are all in
// place, and anything that stops them running (REQ-CL-8's "per config dir:
// hooks present, disableAllHooks"; T7's doctor prints it).
func (s HooksStep) Check() []Finding {
	var out []Finding
	for _, a := range s.Agents {
		targets, acts := s.targets(a, false)
		for _, act := range acts {
			if act.Outcome >= Refused {
				out = append(out, Finding{Check: "hooks", Status: Fail, Evidence: act.Text})
			}
		}
		for _, t := range targets {
			out = append(out, s.check(a, t))
		}
	}
	return out
}

func (s HooksStep) check(a agent.HookInstaller, t *target) Finding {
	f := Finding{Check: "hooks " + s.show(t.file.Real), Status: Fail}
	if !t.file.Exists {
		f.Evidence = "no settings file; run `claude-beckon init`"
		return f
	}
	src, err := os.ReadFile(t.file.Real)
	if err != nil {
		f.Evidence = err.Error()
		return f
	}
	st, err := a.InspectHooks(src, s.Exe)
	switch {
	case err != nil:
		f.Evidence = err.Error()
	case st.Empty():
		f.Evidence = "beckon's handlers are not installed; run `claude-beckon init`"
	case !st.Complete():
		f.Status = Warn
		f.Evidence = fmt.Sprintf("%d of %d events hold beckon's handler as init writes it; run `claude-beckon init`",
			len(st.Installed), len(st.Installed)+len(st.Missing)+len(st.Differs))
	case st.Disabled:
		f.Status = Warn
		f.Evidence = "installed, but disableAllHooks is set, so no hook runs"
	default:
		f.Status = OK
		f.Evidence = fmt.Sprintf("beckon's handlers are installed for all %d events", len(st.Installed))
	}
	return f
}

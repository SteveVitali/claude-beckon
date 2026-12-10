package notify

import (
	"fmt"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

// SettingsPath is where the operator allows terminal-notifier (REQ-C-4).
const SettingsPath = "System Settings > Notifications > terminal-notifier"

// Bootstrap is the notifier's install step (REQ-CL-7 steps 5–6, REQ-C-5) and
// its doctor checks (REQ-C-4, REQ-C-6, REQ-C-12). Install registers
// terminal-notifier's bundle with LaunchServices when it is not registered,
// then posts the test banner (notify --test) so macOS's permission prompt
// appears while the operator is watching. Uninstall removes beckon's banners
// (REQ-CL-9) and leaves the registration, which is terminal-notifier's own.
type Bootstrap struct {
	// GOOS is the platform: the step does nothing off macOS (T12 owns
	// Linux delivery).
	GOOS string
	// Adapter is notifier.macos: "terminal-notifier" or "osascript".
	Adapter string
	// TN is the discovered terminal-notifier; nil when there is none, and
	// Configured is the path the config asked for ("" for discovery).
	TN         *TerminalNotifier
	Configured string
	LS         LaunchServices
	// Test posts the test banner and describes the outcome; nil skips it.
	Test func(dryRun bool) doctor.Action
}

var _ doctor.Step = Bootstrap{}

// Name is the step's heading.
func (Bootstrap) Name() string { return "notifier" }

func (s Bootstrap) skip() (doctor.Action, bool) {
	switch {
	case s.GOOS != "darwin":
		return doctor.Action{Outcome: doctor.Skipped, Text: "banners on " + s.GOOS + " are not in this build"}, true
	case s.Adapter == "osascript":
		return doctor.Action{Outcome: doctor.Info, Text: "notifier.macos is osascript: banners have no click action"}, false
	case s.TN == nil:
		return doctor.Action{Outcome: doctor.Skipped, Text: MissingProblem(s.Configured)}, false
	}
	return doctor.Action{}, false
}

// Install registers the bundle when needed, then posts the test banner.
func (s Bootstrap) Install(o doctor.Options) doctor.Result {
	res := doctor.Result{Step: s.Name()}
	a, stop := s.skip()
	if stop {
		res.Actions = append(res.Actions, a)
		return res
	}
	if a.Text != "" {
		res.Actions = append(res.Actions, a)
	} else {
		act, ok := s.register(o)
		res.Actions = append(res.Actions, act)
		if !ok {
			return res
		}
	}
	if s.Test != nil {
		res.Actions = append(res.Actions, s.Test(o.DryRun))
	}
	return res
}

// register is REQ-C-5's registration: only when LaunchServices does not
// know the bundle (or with --force); ok is false when posting cannot work.
func (s Bootstrap) register(o doctor.Options) (doctor.Action, bool) {
	v, err := s.TN.Version()
	switch {
	case err != nil:
		return doctor.Action{Outcome: doctor.Failed, Text: s.TN.Path + ": " + err.Error()}, false
	case !AtLeast(v, MinTerminalNotifier):
		return doctor.Action{Outcome: doctor.Refused, Text: fmt.Sprintf("%s is version %s; beckon needs 3.0 or later: brew upgrade terminal-notifier", s.TN.Path, v)}, false
	}
	d, _ := s.TN.Diagnose()
	bundle := Bundle(s.TN.Path, d.BundlePath)
	if bundle == "" {
		return doctor.Action{Outcome: doctor.Failed, Text: s.TN.Path + ": cannot find its terminal-notifier.app"}, false
	}
	reg, err := s.LS.Registered(bundle)
	if err != nil {
		return doctor.Action{Outcome: doctor.Failed, Text: bundle + ": " + err.Error()}, false
	}
	if reg && !o.Force {
		return doctor.Action{Outcome: doctor.Unchanged, Text: bundle + " (terminal-notifier " + v + ") is registered with LaunchServices"}, true
	}
	text := "registered " + bundle + " with LaunchServices (lsregister -f)"
	if o.DryRun {
		return doctor.Action{Outcome: doctor.Changed, Text: "would register " + bundle + " with LaunchServices (lsregister -f)"}, true
	}
	if err := s.LS.Register(bundle); err != nil {
		return doctor.Action{Outcome: doctor.Failed, Text: bundle + ": " + err.Error()}, false
	}
	return doctor.Action{Outcome: doctor.Changed, Text: text}, true
}

// Uninstall removes beckon's banners (REQ-CL-9).
func (s Bootstrap) Uninstall(o doctor.Options) doctor.Result {
	res := doctor.Result{Step: s.Name()}
	// notifier.macos = osascript still clears what terminal-notifier posted
	// before the switch.
	if a, stop := s.skip(); stop || s.TN == nil {
		res.Actions = append(res.Actions, a)
		return res
	}
	ls, err := s.TN.List()
	if err != nil {
		res.Actions = append(res.Actions, doctor.Action{Outcome: doctor.Failed, Text: "list beckon's banners: " + err.Error()})
		return res
	}
	if len(ls) == 0 {
		res.Actions = append(res.Actions, doctor.Action{Outcome: doctor.Unchanged, Text: "no banner of beckon's is showing"})
	}
	for _, l := range ls {
		a := doctor.Action{Outcome: doctor.Changed, Text: "would remove banner " + l.Key}
		if !o.DryRun {
			a.Text = "removed banner " + l.Key
			if err := s.TN.Remove(l.Key); err != nil {
				a = doctor.Action{Outcome: doctor.Failed, Text: "remove banner " + l.Key + ": " + err.Error()}
			}
		}
		res.Actions = append(res.Actions, a)
	}
	res.Notes = append(res.Notes, "terminal-notifier stays registered with LaunchServices: that registration is terminal-notifier's own.")
	return res
}

// Check is doctor's notifier section: the adapter, terminal-notifier's
// version, its LaunchServices registration, and what -diagnose reports.
func (s Bootstrap) Check() []doctor.Finding {
	f := func(check string, st doctor.Status, ev string) doctor.Finding {
		return doctor.Finding{Check: "notifier" + check, Status: st, Evidence: ev}
	}
	switch {
	case s.GOOS != "darwin":
		return []doctor.Finding{f("", doctor.Warn, "banners on "+s.GOOS+" are not in this build; nothing is posted")}
	case s.Adapter == "osascript":
		return []doctor.Finding{f("", doctor.Warn, "notifier.macos is osascript: banners have no click action and cannot be cleared")}
	case s.TN == nil:
		return []doctor.Finding{f("", doctor.Warn, MissingProblem(s.Configured))}
	}
	v, err := s.TN.Version()
	if err != nil {
		return []doctor.Finding{f("", doctor.Fail, s.TN.Path+": "+err.Error())}
	}
	if !AtLeast(v, MinTerminalNotifier) {
		return []doctor.Finding{f("", doctor.Fail, fmt.Sprintf("%s is version %s; beckon needs 3.0 or later (2.x clicks fail on current macOS): brew upgrade terminal-notifier", s.TN.Path, v))}
	}
	out := []doctor.Finding{f("", doctor.OK, "terminal-notifier "+v+" at "+s.TN.Path+"; osascript is the fallback, without click actions")}
	d, derr := s.TN.Diagnose()
	if bundle := Bundle(s.TN.Path, d.BundlePath); bundle == "" {
		out = append(out, f(" registration", doctor.Fail, "cannot find terminal-notifier.app behind "+s.TN.Path))
	} else if reg, err := s.LS.Registered(bundle); err != nil {
		out = append(out, f(" registration", doctor.Warn, "cannot read the LaunchServices database: "+err.Error()))
	} else if !reg {
		out = append(out, f(" registration", doctor.Fail, bundle+" is not registered with LaunchServices, so it cannot post: run `claude-beckon doctor --fix`"))
	} else {
		out = append(out, f(" registration", doctor.OK, bundle+" is registered with LaunchServices"))
	}
	if derr != nil {
		return append(out, f(" authorization", doctor.Fail, derr.Error()))
	}
	switch a := d.Authorization(); {
	case d.Authorized():
		out = append(out, f(" authorization", doctor.OK, a))
	case a == "not requested yet":
		out = append(out, f(" authorization", doctor.Warn, "not requested yet: run `claude-beckon notify --test` and allow it when macOS asks"))
	default:
		out = append(out, f(" authorization", doctor.Fail, a+": allow terminal-notifier in "+SettingsPath+"; until then banners come from osascript, without click actions"))
	}
	style := d.Fields["alert style"]
	st := doctor.OK
	if style == "none" || style == "" {
		st = doctor.Warn
	}
	out = append(out, f(" alert style", st, orNone(style)+" ("+SettingsPath+")"))
	prev := d.Fields["previews"]
	st = doctor.OK
	if prev == "never" {
		st = doctor.Warn
		prev += ": macOS may hide what each banner says; change Show previews in " + SettingsPath
	}
	out = append(out, f(" previews", st, orNone(prev)))
	for _, p := range d.Problems {
		if !strings.Contains(p, "Permission has never been requested") && !strings.Contains(p, "turned off") && !strings.Contains(p, "Alert style is None") {
			out = append(out, f(" diagnose", doctor.Warn, p))
		}
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "(not reported)"
	}
	return s
}

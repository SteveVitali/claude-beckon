package focus

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/osa"
)

// IT2Since is the first iTerm2 whose it2 CLI has `session focus` (REQ-B-3).
var IT2Since = []int{3, 7}

// Apps locates the terminal applications on this Mac.
type Apps struct {
	// ITerm and Terminal are the application bundles; a missing one is not
	// installed.
	ITerm, Terminal string
	// Plutil reads iTerm2's version; Search are further places it2 may be
	// installed besides iTerm2's own utilities folder.
	Plutil string
	Search []string
}

// DefaultApps are the usual places.
func DefaultApps(home string) Apps {
	return Apps{ITerm: "/Applications/iTerm.app", Terminal: "/System/Applications/Utilities/Terminal.app",
		Plutil: doctor.PlutilPath, Search: []string{"/opt/homebrew/bin/it2", "/usr/local/bin/it2",
			filepath.Join(home, ".iterm2", "it2")}}
}

// Installed reports whether term's application is there.
func (a Apps) Installed(term string) bool {
	p := map[string]string{ITerm2: a.ITerm, Terminal: a.Terminal}[term]
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// ITermVersion is iTerm2's version, "" when it cannot be read.
func (a Apps) ITermVersion() string {
	if !a.Installed(ITerm2) || a.Plutil == "" {
		return ""
	}
	v, err := osa.Exec(a.Plutil, osa.MaxTimeout, "-extract", "CFBundleShortVersionString", "raw", "-o", "-",
		filepath.Join(a.ITerm, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	return v
}

// IT2 is the it2 CLI focus may use: present, executable, and iTerm2 ≥ 3.7
// (REQ-B-3). "" otherwise.
func (a Apps) IT2() string {
	var cands []string
	if a.ITerm != "" {
		cands = append(cands, filepath.Join(a.ITerm, "Contents", "Resources", "utilities", "it2"))
	}
	cands = append(cands, a.Search...)
	for _, p := range cands {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			if doctor.VersionAtLeast(a.ITermVersion(), IT2Since) {
				return p
			}
			return ""
		}
	}
	return ""
}

// Checks are doctor's focus rows (REQ-CL-8, REQ-D-12): the adapters this
// Mac has, it2, each application's last AppleScript result, and the last
// focus.
func Checks(a Apps, rec Record, attachTerminal string) []doctor.Finding {
	var out []doctor.Finding
	ad := doctor.Finding{Check: "focus adapters", Status: doctor.OK}
	var have []string
	v := a.ITermVersion()
	if a.Installed(ITerm2) {
		have = append(have, "iTerm2 "+orUnknown(v)+" (pane)")
	}
	if a.Installed(Terminal) {
		have = append(have, "Terminal.app (tab)")
	}
	if len(have) == 0 {
		ad.Status, ad.Evidence = doctor.Warn, "neither iTerm2 nor Terminal.app is installed: a click can only activate an application"
	} else {
		ad.Evidence = strings.Join(have, ", ") + "; background sessions attach in " + attachTerminal +
			"; other terminals: the application is activated"
	}
	out = append(out, ad)
	it := doctor.Finding{Check: "focus it2", Status: doctor.Note}
	switch p := a.IT2(); {
	case p != "":
		it.Evidence = "it2 at " + p + ": focus uses `it2 session focus`"
	case a.Installed(ITerm2):
		it.Evidence = "no it2 (iTerm2 ships it from 3.7; this is " + orUnknown(v) + "): focus uses AppleScript"
	default:
		it.Evidence = "iTerm2 is not installed"
	}
	out = append(out, it)
	terms := make([]string, 0, len(rec.Scripts))
	for t := range rec.Scripts {
		terms = append(terms, t)
	}
	slices.Sort(terms)
	for _, t := range terms {
		out = append(out, scriptFinding(t, rec.Scripts[t]))
	}
	if len(terms) == 0 {
		out = append(out, doctor.Finding{Check: "focus automation", Status: doctor.OK,
			Evidence: "no AppleScript call recorded yet (the first click asks macOS for Automation permission)"})
	}
	if l := rec.Last; l != nil {
		out = append(out, doctor.Finding{Check: "focus last", Status: doctor.Note, Evidence: fmt.Sprintf(
			"%s %s → %s (%s) in %d ms: %s", l.At.UTC().Format(time.RFC3339), l.Selector, l.Level, l.Adapter,
			l.Millis, strings.Join(l.Steps, "; "))})
	}
	return out
}

var appNames = map[string]string{ITerm2: "iTerm2", Terminal: "Terminal"}

// scriptFinding reports one application's last AppleScript result.
func scriptFinding(term string, s Script) doctor.Finding {
	name := orUnknown(appNames[term])
	f := doctor.Finding{Check: "focus automation " + term, Status: doctor.OK}
	at := s.At.UTC().Format(time.RFC3339)
	fix := " Allow it in System Settings › Privacy & Security › Automation (terminal-notifier → " + name +
		" for banner clicks; your terminal → " + name + " for `claude-beckon focus`)."
	switch s.Code {
	case 0:
		f.Evidence = "the last AppleScript call to " + name + " worked (" + at + ")"
	case osa.ErrNotAuthorized:
		f.Status = doctor.Warn
		f.Evidence = "macOS refused Automation for " + name + " (-1743) at " + at +
			": a click activates " + name + " instead of the session." + fix
	case osa.ErrTimeout:
		f.Status = doctor.Warn
		f.Evidence = name + " did not answer AppleScript in time (-1712) at " + at +
			": macOS may be waiting for an answer to its Automation prompt." + fix
	default:
		f.Status = doctor.Warn
		f.Evidence = "the last AppleScript call to " + name + " failed at " + at + ": " + s.Msg
	}
	return f
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

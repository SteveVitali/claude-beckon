package focus

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

// LinuxApps are where the Linux adapters' programs are looked for (REQ-PL-2):
// the distribution's, /usr/local, Homebrew on Linux, and kitty's own
// installer (~/.local/kitty.app).
func LinuxApps(home string) Apps {
	dirs := []string{"/usr/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin", filepath.Join(home, ".local", "bin")}
	in := func(name string, first ...string) []string {
		for _, d := range dirs {
			first = append(first, filepath.Join(d, name))
		}
		return first
	}
	return Apps{Bins: map[string][]string{Tmux: in("tmux"), WezTerm: in("wezterm"),
		"kitten": in("kitten", filepath.Join(home, ".local", "kitty.app", "bin", "kitten"))}}
}

// LinuxChecks are doctor's focus rows on Linux: which adapters this machine
// has, and the last focus.
func LinuxChecks(tools Tools, rec Record) []doctor.Finding {
	var have, missing []string
	for _, p := range []struct{ name, path, what string }{{"tmux", tools.Tmux, "pane, in the client showing it"},
		{"WezTerm", tools.WezTerm, "pane"}, {"kitty", tools.Kitten, "window, with a remote-control socket"}} {
		if p.path == "" {
			missing = append(missing, p.name)
			continue
		}
		have = append(have, p.name+" ("+p.what+", "+p.path+")")
	}
	f := doctor.Finding{Check: "focus adapters", Status: doctor.OK}
	switch {
	case len(have) == 0:
		f.Status, f.Evidence = doctor.Warn, "none of tmux, WezTerm or kitty is installed: a click cannot reach a session"
	default:
		f.Evidence = strings.Join(have, ", ")
		if len(missing) > 0 {
			f.Evidence += "; not installed: " + strings.Join(missing, ", ")
		}
	}
	f.Evidence += "; other terminals: nothing (no window raising on Linux)"
	out := []doctor.Finding{f}
	if l := rec.Last; l != nil {
		out = append(out, doctor.Finding{Check: "focus last", Status: doctor.Note, Evidence: fmt.Sprintf(
			"%s %s → %s (%s) in %d ms: %s", l.At.UTC().Format(time.RFC3339), l.Selector, l.Level, l.Adapter,
			l.Millis, strings.Join(l.Steps, "; "))})
	}
	return out
}

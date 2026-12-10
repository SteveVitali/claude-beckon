package focus

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/osa"
)

// Tools are the programs the adapters beyond iTerm2 and Terminal.app run,
// each by absolute path ("" when absent).
type Tools struct {
	Tmux, WezTerm, Kitten string
	// Editors are the editors' command-line tools by name (Zed, VSCode,
	// Cursor).
	Editors map[string]string
	// Ghostty is Ghostty's version, "" when unknown (REQ-D-3's gate).
	Ghostty string
	// Lsappinfo names the frontmost application, for the terminals that
	// cannot say whether they are frontmost themselves.
	Lsappinfo string
}

// LsappinfoPath is macOS's Launch Services reader.
const LsappinfoPath = "/usr/bin/lsappinfo"

// GhosttySince is the first Ghostty whose AppleScript terminals have a tty:
// the dictionary arrived in 1.3 (note 04 F2), `tty` in 1.4.0 (its release
// notes, GH-11592; ADR-022).
var GhosttySince = []int{1, 4}

func ghosttyScriptable(v string) bool { return doctor.VersionAtLeast(v, GhosttySince) }

// digits are the pane and window ids WezTerm and kitty export.
var digits = regexp.MustCompile(`^[0-9]+$`)

// wezterm activates the WezTerm pane (REQ-D-14), then brings WezTerm
// forward: activate-pane selects the pane but need not raise its window.
// --no-auto-start: a click must never start a mux server.
func (f *Focuser) wezterm(r *Result, pane string) {
	switch {
	case !digits.MatchString(pane):
		r.step("no WezTerm pane id")
	case f.Tools.WezTerm == "":
		r.step("no wezterm program")
	default:
		_, err := osa.Exec(f.Tools.WezTerm, f.OSA.Limit(), "cli", "--no-auto-start", "activate-pane", "--pane-id", pane)
		if err != nil {
			r.step("wezterm activate-pane: %v", err)
			break
		}
		r.step("wezterm activated pane %s", pane)
		f.paneThenApp(r, WezTerm)
		return
	}
	f.activate(r, WezTerm)
}

// kitty focuses the kitty window through its remote-control socket
// (REQ-D-15), then brings kitty forward. Without a socket kitty is only
// activated; doctor explains the kitty.conf lines that give it one.
func (f *Focuser) kitty(r *Result, id, to string) {
	switch {
	case !digits.MatchString(id):
		r.step("no kitty window id")
	case !kittySocket(to):
		r.step("kitty has no remote-control socket (KITTY_LISTEN_ON; see claude-beckon doctor)")
	case f.Tools.Kitten == "":
		r.step("no kitten program")
	default:
		_, err := osa.Exec(f.Tools.Kitten, f.OSA.Limit(), "@", "--to", to, "focus-window", "--match", "id:"+id)
		if err != nil {
			r.step("kitten @ focus-window: %v", err)
			break
		}
		r.step("kitty focused window %s", id)
		f.paneThenApp(r, Kitty)
		return
	}
	f.activate(r, Kitty)
}

// kittySocket is a KITTY_LISTEN_ON that is a Unix socket (unix:<path> or
// unix:@<abstract>). A tcp: address is refused: focus makes no network
// connection (REQ-F-4).
func kittySocket(to string) bool {
	return strings.HasPrefix(to, "unix:") && len(to) > len("unix:") &&
		!strings.ContainsFunc(to, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// paneThenApp activates term after its CLI selected the pane; the focus
// reached the pane only if the application came forward.
func (f *Focuser) paneThenApp(r *Result, term string) {
	if f.Linux { // the pane is selected; its window stays where it is
		r.Adapter, r.Level = term, Pane
		return
	}
	f.activate(r, term)
	if r.Level == App {
		r.Adapter, r.Level = term, Pane
	}
}

// editor opens the session's project with the editor's CLI (REQ-D-16),
// which raises the editor window that has it open: window level, since no
// editor's CLI selects a terminal panel (note 18). The project is the git
// work tree holding the session's working directory, else that directory: a
// subdirectory is not a project the editor has open, and Zed opens it as a
// new one (ADR-022). Without the CLI or a directory, the editor is
// activated: the application above the session first, which tells a Preview
// or Insiders build from the release.
func (f *Focuser) editor(r *Result, term string, t Target) {
	home, _ := os.UserHomeDir()
	cli, dir := f.Tools.Editors[term], ProjectDir(t.Cwd, home)
	switch b := t.Env["__CFBundleIdentifier"]; {
	case cli == "":
		r.step("no %s command-line tool", term)
	case b != "" && b != BundleIDs[term]:
		// a Preview or Insiders build, or a VS Code fork: the release
		// CLI would open the project in (or launch) another application
		r.step("the session runs in %s, not %s's release build", b, term)
	case dir == "":
		r.step("no working directory to open in %s", term)
	default:
		if _, err := osa.Exec(cli, f.OSA.Limit(), dir); err != nil {
			r.step("%s %s: %v", filepath.Base(cli), dir, err)
			break
		}
		r.Adapter, r.Level = term, Window
		r.step("%s opened %s", term, dir)
		return
	}
	if _, app := f.host(t.PID); app != "" {
		f.activateApp(r, app)
		return
	}
	f.activate(r, term)
}

// ProjectDir is the git work tree holding dir (the nearest directory with a
// .git entry, below home: a dotfiles repository in home is not every
// project's), else dir itself; "" when dir is not an absolute path to a
// directory.
func ProjectDir(dir, home string) string {
	if fi, err := os.Stat(dir); !filepath.IsAbs(dir) || err != nil || !fi.IsDir() {
		return ""
	}
	dir = filepath.Clean(dir)
	for d := dir; ; d = filepath.Dir(d) {
		if d == home && d != dir {
			return dir
		}
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if d == filepath.Dir(d) {
			return dir
		}
	}
}

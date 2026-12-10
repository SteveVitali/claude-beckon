package claudecode

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// WithClaudeAs sets the claude-as executable background attach runs for a
// claude-as profile; "" means claude-as is not installed. Without the option
// it is found on PATH or in the usual places.
func WithClaudeAs(path string) Option {
	return func(a *Adapter) { a.claudeAs, a.claudeAsSet = path, true }
}

// jobID is a background session's job id as `claude attach` takes it
// ("5d705e9a"); anything else is refused, never passed on.
var jobID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// profileName is a claude-as profile name.
var profileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// AttachCommand is the argv that opens background session ref.Job in a
// terminal (REQ-D-4, REQ-D-9; note 13 F2): `claude-as <profile> attach <job>`
// when the config dir is a claude-as profile (~/.claude-<name>) and claude-as
// is installed, so the profile's own setup applies; otherwise `claude attach
// <job>` with the config dir in CLAUDE_CONFIG_DIR (through /usr/bin/env, which
// every shell runs alike). The default dir (~/.claude) is reached with
// CLAUDE_CONFIG_DIR unset, as the session itself ran: Claude Code keys some
// per-dir state on whether the variable is set at all. Every program is named
// by absolute path (REQ-C-7).
func (a *Adapter) AttachCommand(ref agent.SessionRef) ([]string, error) {
	if !jobID.MatchString(ref.Job) {
		return nil, fmt.Errorf("%q is not a background job id", ref.Job)
	}
	if !filepath.IsAbs(ref.ConfigDir) {
		return nil, fmt.Errorf("config dir %q is not an absolute path", ref.ConfigDir)
	}
	if name, ok := a.claudeAsProfile(ref.ConfigDir); ok {
		if p := a.claudeAsBinary(); p != "" {
			return []string{p, name, "attach", ref.Job}, nil
		}
	}
	claude, err := a.claudeBinary()
	if err == nil {
		claude, err = filepath.Abs(claude)
	}
	if err != nil {
		return nil, err
	}
	if home := a.homeDir(); home != "" && filepath.Clean(ref.ConfigDir) == filepath.Join(home, ".claude") {
		return []string{"/usr/bin/env", "-u", "CLAUDE_CONFIG_DIR", claude, "attach", ref.Job}, nil
	}
	return []string{"/usr/bin/env", "CLAUDE_CONFIG_DIR=" + ref.ConfigDir, claude, "attach", ref.Job}, nil
}

// claudeAsProfile is the claude-as profile whose config dir is dir:
// ~/.claude-<name>.
func (a *Adapter) claudeAsProfile(dir string) (string, bool) {
	home := a.homeDir()
	if home == "" || filepath.Dir(filepath.Clean(dir)) != filepath.Clean(home) {
		return "", false
	}
	name, ok := strings.CutPrefix(filepath.Base(dir), ".claude-")
	return name, ok && profileName.MatchString(name)
}

// claudeAsBinary is the configured claude-as, else the one on PATH, else the
// first in Homebrew's and the user's bin dirs; "" when there is none. A click
// runs with a minimal PATH, so the usual places are searched too.
func (a *Adapter) claudeAsBinary() string {
	if a.claudeAsSet {
		return a.claudeAs
	}
	if p, err := exec.LookPath("claude-as"); err == nil && filepath.IsAbs(p) {
		return p
	}
	cands := []string{"/opt/homebrew/bin/claude-as", "/usr/local/bin/claude-as"}
	if home := a.homeDir(); home != "" {
		cands = append(cands, filepath.Join(home, ".local", "bin", "claude-as"), filepath.Join(home, "bin", "claude-as"))
	}
	for _, p := range cands {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

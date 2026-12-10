package claudecode

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/fileedit"
)

var _ agent.Doctor = (*Adapter)(nil)

// WithManagedSettings sets the managed (enterprise) settings file doctor
// reads; without it doctor reads none, so only the process that runs on the
// real machine names the real file (cmd's osGlobals) and a test never reads
// it.
func WithManagedSettings(path string) Option { return func(a *Adapter) { a.managed = path } }

// ManagedSettingsPath is Claude Code's managed settings file on goos.
func ManagedSettingsPath(goos string) string {
	switch goos {
	case "darwin":
		return "/Library/Application Support/ClaudeCode/managed-settings.json"
	case "linux":
		return "/etc/claude-code/managed-settings.json"
	}
	return "" // not a platform this build supports: no check
}

// Doctor reports the managed settings that stop user hooks running
// (allowManagedHooksOnly, disableAllHooks), each existing config dir's
// registry, Claude Code's own notification channel and iTerm2's Claude Code
// integration hook (REQ-CL-8, REQ-B-2, S-5).
func (a *Adapter) Doctor() []agent.Check {
	var out []agent.Check
	if a.managed != "" {
		out = append(out, a.managedCheck())
	}
	dirs, err := a.ConfigDirs()
	if err != nil {
		return append(out, agent.Check{Name: "config dirs", Status: "FAIL", Evidence: err.Error()})
	}
	channels := map[string][]string{}
	var integration []string
	for _, d := range dirs {
		if !d.Exists {
			continue
		}
		out = append(out, registryCheck(d.Path))
		settings := map[string]any{}
		file := a.HookFile(d.Path)
		if f, err := fileedit.Resolve(file); err == nil {
			file = f.Real
		}
		src, _ := os.ReadFile(file)
		_ = json.Unmarshal(src, &settings)
		if strings.Contains(string(src), "handle-agent-hook") && !slices.Contains(integration, file) {
			integration = append(integration, file)
		}
		ch, _ := settings["preferredNotifChannel"].(string)
		if ch == "" {
			ch = a.globalChannel(d)
		}
		channels[ch] = append(channels[ch], d.Path)
	}
	names := make([]string, 0, len(channels))
	for ch := range channels {
		names = append(names, ch)
	}
	slices.Sort(names)
	for _, ch := range names {
		out = append(out, agent.Check{Name: "claude code notifications", Status: "info",
			Evidence: fmt.Sprintf("preferredNotifChannel %s in %s: Claude Code's own notifications stay on beside beckon's "+
				"(auto posts them only in iTerm2, Ghostty and kitty)", ch, countDirs(channels[ch]))})
	}
	for _, f := range integration {
		out = append(out, agent.Check{Name: "iterm2 integration hook", Status: "info",
			Evidence: "iTerm2's Claude Code integration (it2 handle-agent-hook) is installed in " + f +
				": iTerm2 shows the session status in its tabs and may notify too"})
	}
	return out
}

func countDirs(dirs []string) string {
	if len(dirs) == 1 {
		return dirs[0]
	}
	return fmt.Sprintf("%d config dirs", len(dirs))
}

// globalChannel is preferredNotifChannel in the dir's global config
// (~/.claude.json for ~/.claude, else <dir>/.claude.json); "auto" when unset.
func (a *Adapter) globalChannel(d agent.ConfigDir) string {
	file := filepath.Join(d.Path, ".claude.json")
	if d.Origin == agent.OriginDefault {
		file = filepath.Join(a.homeDir(), ".claude.json")
	}
	var g struct {
		Channel string `json:"preferredNotifChannel"`
	}
	if src, err := os.ReadFile(file); err == nil && json.Unmarshal(src, &g) == nil && g.Channel != "" {
		return g.Channel
	}
	return "auto"
}

func (a *Adapter) managedCheck() agent.Check {
	c := agent.Check{Name: "managed settings", Status: "ok"}
	path := a.managed
	src, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		c.Evidence = "no managed settings (" + path + ")"
		return c
	case err != nil:
		c.Status, c.Evidence = "warn", path+": "+err.Error()
		return c
	}
	var m struct {
		ManagedOnly bool `json:"allowManagedHooksOnly"`
		Disabled    bool `json:"disableAllHooks"`
	}
	if err := json.Unmarshal(src, &m); err != nil {
		c.Status, c.Evidence = "warn", path+": "+err.Error()
		return c
	}
	switch {
	case m.ManagedOnly:
		c.Status, c.Evidence = "FAIL", path+" sets allowManagedHooksOnly, so only managed hooks run and beckon's never do"
	case m.Disabled:
		c.Status, c.Evidence = "FAIL", path+" sets disableAllHooks, so no hook runs"
	default:
		c.Evidence = path + " leaves user hooks on"
	}
	return c
}

func registryCheck(dir string) agent.Check {
	c := agent.Check{Name: "registry " + RegistryDir(dir), Status: "ok"}
	es, err := os.ReadDir(RegistryDir(dir))
	switch {
	case errors.Is(err, os.ErrNotExist):
		c.Status, c.Evidence = "info", "no session has run from this config dir yet"
	case err != nil:
		c.Status, c.Evidence = "FAIL", err.Error()
	default:
		n := 0
		for _, e := range es {
			if strings.HasSuffix(e.Name(), ".json") {
				n++
			}
		}
		c.Evidence = fmt.Sprintf("readable, %d session record", n)
		if n != 1 {
			c.Evidence += "s"
		}
	}
	return c
}

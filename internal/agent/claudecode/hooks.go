package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/hookfile"
	"github.com/SteveVitali/claude-beckon/internal/fileedit"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// SettingsFile is the file in a config dir that holds Claude Code's hooks.
const SettingsFile = "settings.json"

// HookTimeout is each handler's outer guard in seconds; the hook's own
// deadline is 50 ms (REQ-CL-1, REQ-A-23).
const HookTimeout = 5

// ToolMatcher is the PreToolUse / PostToolUse / PostToolUseFailure matcher
// (REQ-CL-1): the tools the state engine tells states apart by.
const ToolMatcher = "AskUserQuestion|ExitPlanMode|Bash|Agent"

// HookArg is the argument that marks a handler as beckon's hook (Appendix D:
// <abs path>/claude-beckon + args ["hook"]).
const HookArg = "hook"

// binaryName is beckon's executable name, for recognising a handler that
// looks like beckon's but runs another copy of it.
const binaryName = "claude-beckon"

// HookEvent is one event init registers, with its matcher ("" for none).
type HookEvent = hookfile.Event

// HookEvents are the events init registers, in the order it writes them
// (REQ-CL-1).
var HookEvents = []HookEvent{
	{Name: "SessionStart"},
	{Name: "UserPromptSubmit"},
	{Name: "PreToolUse", Matcher: ToolMatcher},
	{Name: "PostToolUse", Matcher: ToolMatcher},
	{Name: "PostToolUseFailure", Matcher: ToolMatcher},
	{Name: "PermissionRequest"},
	{Name: "Notification"},
	{Name: "SubagentStart"},
	{Name: "SubagentStop"},
	{Name: "Stop"},
	{Name: "StopFailure"},
	{Name: "SessionEnd"},
}

// The settings keys this file reads.
const (
	keyDisabled = "disableAllHooks"
)

// HookFile is <dir>/settings.json.
func (*Adapter) HookFile(dir string) string { return filepath.Join(dir, SettingsFile) }

// HandlerJSON is the handler init writes for executable exe: exec form,
// synchronous (`async` omitted), with the outer timeout (§4.1, REQ-A-23).
func HandlerJSON(exe string) string {
	return fmt.Sprintf(`{"type": "command", "command": %s, "args": [%q], "timeout": %d}`,
		quote(exe), HookArg, HookTimeout)
}

func quote(s string) string { return hookfile.Quote(s) }

// handler is the part of a handler that identifies it.
type handler struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func decodeHandler(raw string) (handler, bool) {
	var h handler
	if !strings.HasPrefix(strings.TrimSpace(raw), "{") || json.Unmarshal([]byte(raw), &h) != nil {
		return handler{}, false
	}
	return h, true
}

// isOurs reports a handler beckon owns: exactly this executable with exactly
// the hook argument (REQ-A-9). Nothing else is ever edited or removed.
func isOurs(raw, exe string) bool {
	h, ok := decodeHandler(raw)
	return ok && h.Command == exe && slices.Equal(h.Args, []string{HookArg})
}

// otherBeckon returns the executable of a handler that runs some other copy
// of claude-beckon's hook — reported, never touched.
func otherBeckon(raw, exe string) (string, bool) {
	h, ok := decodeHandler(raw)
	if !ok || h.Command == exe || !slices.Equal(h.Args, []string{HookArg}) {
		return "", false
	}
	return h.Command, filepath.Base(h.Command) == binaryName
}

// spec is Claude Code's settings file for the shared editor (ADR-034).
var spec = hookfile.Spec{
	Program:     "Claude Code",
	Events:      HookEvents,
	Handler:     HandlerJSON,
	Owns:        isOurs,
	Other:       otherBeckon,
	DisabledKey: keyDisabled,
}

// EditHooks adds (install) or removes beckon's handlers for exe, touching
// nothing else (REQ-A-9, REQ-CL-1, REQ-CL-9).
func (*Adapter) EditHooks(src []byte, exe string, install, force bool) (agent.HookEdit, error) {
	return spec.Edit(src, exe, install, force)
}

// InspectHooks reports which of beckon's handlers for exe a settings file
// holds, for doctor and for init's report.
func (*Adapter) InspectHooks(src []byte, exe string) (agent.HookState, error) {
	return spec.Inspect(src, exe)
}

func inspect(src []byte, exe string) (agent.HookState, error) { return spec.Inspect(src, exe) }

func foreign(src []byte, exe string) (map[string][]string, error) { return spec.Foreign(src, exe) }

func verifyEdit(before, after, exe string, install bool) error {
	return spec.Verify(before, after, exe, install)
}

// InstallHooks writes beckon's handlers into dir's settings file, resolving
// a symlinked file to its real path and backing the original up once
// (REQ-AG-1, REQ-A-8). init uses the step framework instead, which shares a
// file across the dirs that link to it and supports --dry-run.
func (a *Adapter) InstallHooks(dir string) error { return a.applyHooks(dir, true) }

// UninstallHooks removes exactly beckon's handlers from dir's settings file.
func (a *Adapter) UninstallHooks(dir string) error { return a.applyHooks(dir, false) }

// HooksPresent reports whether every beckon handler is in place in dir.
func (a *Adapter) HooksPresent(dir string) (bool, error) {
	exe, err := a.executable()
	if err != nil {
		return false, err
	}
	t, err := fileedit.Resolve(a.HookFile(dir))
	if err != nil || !t.Exists {
		return false, err
	}
	src, err := os.ReadFile(t.Real)
	if err != nil {
		return false, err
	}
	st, err := inspect(src, exe)
	return err == nil && st.Complete(), err
}

func (a *Adapter) applyHooks(dir string, install bool) error {
	exe, err := a.executable()
	if err != nil {
		return err
	}
	t, err := fileedit.Resolve(a.HookFile(dir))
	if err != nil {
		return err
	}
	if !t.Exists && !install {
		return nil
	}
	_, err = fileedit.Edit(t, fileedit.Options{BackupSuffix: paths.BackupSuffix},
		func(src []byte, _ bool) ([]byte, bool, error) {
			e, err := a.EditHooks(src, exe, install, false)
			return e.Out, e.Changed(), err
		})
	return err
}

// executable is the path written into each handler: the one injected, else
// this process's own (symlinks not resolved, so a Homebrew install keeps
// naming its stable bin/ link).
func (a *Adapter) executable() (string, error) {
	if a.exe != "" {
		return a.exe, nil
	}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return "", fmt.Errorf("cannot locate the claude-beckon executable: %v", err)
	}
	return exe, nil
}

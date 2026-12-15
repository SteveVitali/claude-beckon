// Package devin is the Devin CLI adapter (spec §3.6 REQ-AG-4, ADR-034). It is
// the only package that reads Devin's hook payload field names; everything
// it returns is in the agent package's vocabulary (REQ-AG-2).
//
// Devin has no session registry: a session lives from its first hook event
// until SessionEnd or its process exits (REQ-AR-13). Its Stop does not report
// the work still running: background shells come from the daemon's process
// poll, and background subagents are inferred from run_subagent's result
// (REQ-AG-5). Devin also runs Claude Code's hooks; the Claude Code adapter
// refuses those runs (REQ-AG-6).
package devin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/hookfile"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// ID is the adapter id.
const ID = "devin"

// ProcessName is the session process's name: the hook's nearest ancestor
// with it (`devin … acp`) is the session (REQ-AG-4).
const ProcessName = "devin"

// ConfigFile is the user config file that holds Devin's hooks.
const ConfigFile = "config.json"

// HookTimeout is each handler's outer guard in seconds (§4.1).
const HookTimeout = 5

// MaxText bounds every free-text field the spool keeps (REQ-CL-3).
const MaxText = 1024

// The tools the adapter reads.
const (
	toolQuestion = "ask_user_question"
	toolPlan     = "exit_plan_mode"
	toolSubagent = "run_subagent"
)

// Adapter implements agent.Agent, agent.HookCapturer, agent.HookInstaller,
// agent.ProcessNamer and agent.WorkReporter for Devin.
type Adapter struct {
	home, exe string
}

var (
	_ agent.Agent          = (*Adapter)(nil)
	_ agent.HookCapturer   = (*Adapter)(nil)
	_ agent.HookInstaller  = (*Adapter)(nil)
	_ agent.ProcessNamer   = (*Adapter)(nil)
	_ agent.WorkReporter   = (*Adapter)(nil)
	_ agent.CriticalEvents = (*Adapter)(nil)
)

// Option configures an Adapter.
type Option func(*Adapter)

// WithHome sets the home directory ~/.config/devin is under.
func WithHome(home string) Option { return func(a *Adapter) { a.home = home } }

// WithExecutable sets the absolute path the handlers run.
func WithExecutable(exe string) Option { return func(a *Adapter) { a.exe = exe } }

// New returns the Devin adapter.
func New(opts ...Option) *Adapter {
	a := &Adapter{}
	for _, o := range opts {
		o(a)
	}
	return a
}

func (*Adapter) ID() string          { return ID }
func (*Adapter) ProcessName() string { return ProcessName }

// dir is Devin's user config dir, ~/.config/devin (Devin's documented place).
func (a *Adapter) dir() string {
	home := a.home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".config", "devin")
}

// DiscoverConfigDirs is the config dir when it exists.
func (a *Adapter) DiscoverConfigDirs() ([]string, error) {
	if fi, err := os.Stat(a.dir()); err != nil || !fi.IsDir() {
		return nil, nil
	}
	return []string{a.dir()}, nil
}

// ConfigDirs is the config dir; init installs into it only when it exists
// (REQ-AG-7).
func (a *Adapter) ConfigDirs() ([]agent.ConfigDir, error) {
	fi, err := os.Stat(a.dir())
	return []agent.ConfigDir{{Path: a.dir(), Origin: agent.OriginDefault, Exists: err == nil && fi.IsDir()}}, nil
}

// PollSessions reads nothing: Devin keeps no session registry beckon reads.
func (*Adapter) PollSessions(string) ([]agent.Observation, error) { return nil, nil }

// AttachCommand: Devin sessions always have a terminal of their own.
func (*Adapter) AttachCommand(agent.SessionRef) ([]string, error) {
	return nil, agent.ErrNotImplemented
}

// --- hooks (REQ-AG-4, §4.1 v1.2 note) ---

// HookEvents are the events init registers, in the order it writes them.
var HookEvents = []hookfile.Event{
	{Name: "SessionStart"}, {Name: "UserPromptSubmit"}, {Name: "PreToolUse"}, {Name: "PostToolUse"},
	{Name: "PermissionRequest"}, {Name: "Stop"}, {Name: "SessionEnd"},
}

var spec = hookfile.Spec{
	Program: "Devin",
	Events:  HookEvents,
	Handler: func(exe string) string { return hookfile.ShellHandler(exe, ID, HookTimeout) },
	Owns:    hookfile.OwnsShell(ID),
	Other:   hookfile.OtherShell(ID),
}

func (*Adapter) HookFile(dir string) string { return filepath.Join(dir, ConfigFile) }

func (*Adapter) EditHooks(src []byte, exe string, install, force bool) (agent.HookEdit, error) {
	return spec.Edit(src, exe, install, force)
}

func (*Adapter) InspectHooks(src []byte, exe string) (agent.HookState, error) {
	return spec.Inspect(src, exe)
}

func (a *Adapter) InstallHooks(dir string) error   { return a.apply(dir, true) }
func (a *Adapter) UninstallHooks(dir string) error { return a.apply(dir, false) }

func (a *Adapter) HooksPresent(dir string) (bool, error) {
	exe, err := a.executable()
	if err != nil {
		return false, err
	}
	return spec.Present(a.HookFile(dir), exe)
}

func (a *Adapter) apply(dir string, install bool) error {
	exe, err := a.executable()
	if err != nil {
		return err
	}
	return spec.Apply(a.HookFile(dir), exe, install)
}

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

// --- the hook side ---

// keep are the payload fields the state engine reads; nested the fields kept
// of an object value. The prompt and the compaction summary are dropped, and
// every tool's output but run_subagent's, which names a background
// subagent (REQ-AR-4).
var (
	keep = []string{"hook_event_name", "session_id", "prompt_id", "source", "tool_name", "tool_use_id",
		"tool_input", "last_assistant_message", "reason"}
	nested = map[string][]string{"tool_input": {"command", "is_background", "profile", "questions"},
		"tool_response": {"output"}}
)

// CaptureHook reads one hook invocation: the config dir, and the payload cut
// to what the state engine reads.
func (a *Adapter) CaptureHook(raw []byte, _ paths.Env) (agent.Capture, error) {
	k := keep
	var t struct {
		Tool string `json:"tool_name"`
	}
	if json.Unmarshal(raw, &t) == nil && t.Tool == toolSubagent {
		k = append(append([]string{}, keep...), "tool_response")
	}
	p, err := agent.Trim(raw, k, nested, MaxText)
	return agent.Capture{ConfigDir: a.dir(), Payload: p}, err
}

// payload is the part of a hook payload the adapter reads.
type payload struct {
	Event     string `json:"hook_event_name"`
	SessionID string `json:"session_id"`
	PromptID  string `json:"prompt_id"`
	Source    string `json:"source"`
	ToolName  string `json:"tool_name"`
	ToolUseID string `json:"tool_use_id"`
	ToolInput struct {
		Command    string `json:"command"`
		Background bool   `json:"is_background"`
		Profile    string `json:"profile"`
		Questions  []struct {
			Question string `json:"question"`
		} `json:"questions"`
	} `json:"tool_input"`
	ToolResponse struct {
		Output string `json:"output"`
	} `json:"tool_response"`
	LastText string `json:"last_assistant_message"`
	Reason   string `json:"reason"`
}

var eventKinds = map[string]agent.EventKind{
	"SessionStart": agent.SessionStart, "UserPromptSubmit": agent.UserPromptSubmit,
	"PreToolUse": agent.PreToolUse, "PostToolUse": agent.PostToolUse, "PermissionRequest": agent.PermissionRequest,
	"Stop": agent.Stop, "SessionEnd": agent.SessionEnd,
}

// agentIDPattern finds the id run_subagent's result names for a background
// subagent ("Background subagent started with agent_id=9450c42b.").
var agentIDPattern = regexp.MustCompile(`agent_id=([A-Za-z0-9_-]+)`)

// ParseHookEvent turns one spooled payload into an event (REQ-AG-4). A
// question or a plan waiting on the operator blocks from its PreToolUse to
// its PostToolUse; a background run_subagent's result starts an inferred
// subagent (REQ-AG-5).
func (*Adapter) ParseHookEvent(stdin io.Reader, _ paths.Env) (agent.Event, error) {
	var p payload
	if err := json.NewDecoder(stdin).Decode(&p); err != nil {
		return agent.Event{}, fmt.Errorf("hook payload: %w", err)
	}
	kind, ok := eventKinds[p.Event]
	if !ok {
		return agent.Event{}, fmt.Errorf("%w: %q", agent.ErrUnsupportedEvent, p.Event)
	}
	ev := agent.Event{Kind: kind, Agent: ID, SessionKind: agent.Interactive, Turn: p.PromptID,
		Session: agent.SessionRef{SessionID: p.SessionID}, LastMessage: p.LastText}
	tool := &agent.ToolUse{Name: p.ToolName, ID: p.ToolUseID, Detail: p.ToolInput.Command}
	switch kind {
	case agent.SessionStart:
		ev.StartSource = agent.StartSource(p.Source)
	case agent.UserPromptSubmit:
		ev.Origin = agent.OriginUser
		if p.Source != "" && p.Source != "user" {
			ev.Origin = agent.OriginSystem
		}
	case agent.PreToolUse:
		ev.Tool = tool
		switch p.ToolName {
		case toolQuestion:
			ev.Kind, ev.Block = agent.PermissionRequest, agent.BlockQuestion
			if len(p.ToolInput.Questions) > 0 {
				tool.Detail = p.ToolInput.Questions[0].Question
			}
		case toolPlan:
			ev.Kind, ev.Block = agent.PermissionRequest, agent.BlockPlan
		}
	case agent.PostToolUse:
		ev.Tool = tool
		if m := agentIDPattern.FindStringSubmatch(p.ToolResponse.Output); p.ToolName == toolSubagent && p.ToolInput.Background && m != nil {
			t := strings.TrimPrefix(p.ToolInput.Profile, "subagent_")
			if t == "" {
				t = "background"
			}
			ev.Kind, ev.Tool, ev.Subagent = agent.SubagentStart, nil, &agent.Subagent{ID: m[1], Type: t, Inferred: true}
		}
	case agent.PermissionRequest:
		ev.Tool, ev.Block = tool, agent.BlockPermission
	case agent.SessionEnd:
		ev.EndReason = p.Reason
	}
	return ev, nil
}

// Critical: degraded mode posts for a permission request, a question and the
// end of a turn (REQ-AR-10).
func (*Adapter) Critical(raw json.RawMessage) bool {
	var p payload
	if json.NewDecoder(bytes.NewReader(raw)).Decode(&p) != nil {
		return false
	}
	return p.Event == "PermissionRequest" || p.Event == "Stop" || p.Event == "PreToolUse" && p.ToolName == toolQuestion
}

// Work is the background shells under the session process (`devin … acp`):
// `<shell> -c` children, beckon's own hook excluded (REQ-AG-5).
func (*Adapter) Work(children []agent.Proc) []agent.Task {
	return agent.ShellTasks(children, "claude-beckon")
}

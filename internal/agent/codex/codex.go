// Package codex is the OpenAI Codex CLI adapter (spec §3.6 REQ-AG-3,
// ADR-034). It is the only package that reads Codex's hook payload field
// names; everything it returns is in the agent package's vocabulary
// (REQ-AG-2).
//
// Codex has no session registry: a session lives from its first hook event
// until SessionEnd or its process exits (REQ-AR-13). Its Stop does not report
// the work still running, so subagents come from SubagentStart/SubagentStop
// and background shells from the daemon's process poll (REQ-AG-5).
package codex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/hookfile"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// ID is the adapter id.
const ID = "codex"

// ProcessName is the session process's name: the hook's nearest ancestor
// with it is the session (REQ-AG-3).
const ProcessName = "codex"

// HooksFile is the file in the config dir that holds Codex's user hooks.
const HooksFile = "hooks.json"

// HookTimeout is each handler's outer guard in seconds (§4.1).
const HookTimeout = 5

// envHome is Codex's own config-dir override.
const envHome = "CODEX_HOME"

// MaxText bounds every free-text field the spool keeps (REQ-CL-3).
const MaxText = 1024

// Adapter implements agent.Agent, agent.HookCapturer, agent.HookInstaller,
// agent.ProcessNamer, agent.WorkReporter and agent.Doctor for Codex.
type Adapter struct {
	home, exe string
	env       paths.Env
	// seen reports whether a Codex hook event has reached beckon, for
	// doctor's trust check; nil is unknown.
	seen func() bool
}

var (
	_ agent.Agent          = (*Adapter)(nil)
	_ agent.HookCapturer   = (*Adapter)(nil)
	_ agent.HookInstaller  = (*Adapter)(nil)
	_ agent.ProcessNamer   = (*Adapter)(nil)
	_ agent.WorkReporter   = (*Adapter)(nil)
	_ agent.Doctor         = (*Adapter)(nil)
	_ agent.CriticalEvents = (*Adapter)(nil)
	_ agent.HookNoter      = (*Adapter)(nil)
)

// Option configures an Adapter.
type Option func(*Adapter)

// WithHome sets the home directory ~/.codex is under.
func WithHome(home string) Option { return func(a *Adapter) { a.home = home } }

// WithEnv sets the environment CODEX_HOME is read from.
func WithEnv(env paths.Env) Option { return func(a *Adapter) { a.env = env } }

// WithExecutable sets the absolute path the handlers run.
func WithExecutable(exe string) Option { return func(a *Adapter) { a.exe = exe } }

// WithSeen tells doctor whether a Codex hook event has reached beckon.
func WithSeen(seen func() bool) Option { return func(a *Adapter) { a.seen = seen } }

// New returns the Codex adapter.
func New(opts ...Option) *Adapter {
	a := &Adapter{}
	for _, o := range opts {
		o(a)
	}
	return a
}

func (*Adapter) ID() string          { return ID }
func (*Adapter) ProcessName() string { return ProcessName }

// dir is the config dir: CODEX_HOME, else ~/.codex.
func (a *Adapter) dir() (string, string) {
	if v, ok := paths.Lookup(a.env, envHome); ok && filepath.IsAbs(v) {
		return filepath.Clean(v), agent.OriginEnv
	}
	home := a.home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".codex"), agent.OriginDefault
}

// DiscoverConfigDirs is the config dir when it exists.
func (a *Adapter) DiscoverConfigDirs() ([]string, error) {
	d, _ := a.dir()
	if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
		return nil, nil
	}
	return []string{d}, nil
}

// ConfigDirs is the config dir with why it was found; init installs into it
// only when it exists (REQ-AG-7).
func (a *Adapter) ConfigDirs() ([]agent.ConfigDir, error) {
	d, origin := a.dir()
	fi, err := os.Stat(d)
	return []agent.ConfigDir{{Path: d, Origin: origin, Exists: err == nil && fi.IsDir()}}, nil
}

// PollSessions reads nothing: Codex keeps no session registry.
func (*Adapter) PollSessions(string) ([]agent.Observation, error) { return nil, nil }

// AttachCommand: Codex sessions always have a terminal of their own.
func (*Adapter) AttachCommand(agent.SessionRef) ([]string, error) {
	return nil, agent.ErrNotImplemented
}

// --- hooks (REQ-AG-3, §4.1 v1.2 note) ---

// HookEvents are the events init registers, in the order it writes them.
var HookEvents = []hookfile.Event{
	{Name: "SessionStart"}, {Name: "UserPromptSubmit"}, {Name: "PreToolUse"}, {Name: "PostToolUse"},
	{Name: "PermissionRequest"}, {Name: "SubagentStart"}, {Name: "SubagentStop"}, {Name: "Stop"},
	{Name: "Interrupt"}, {Name: "SessionEnd"},
}

var spec = hookfile.Spec{
	Program: "Codex",
	Events:  HookEvents,
	Handler: func(exe string) string { return hookfile.ShellHandler(exe, ID, HookTimeout) },
	Owns:    hookfile.OwnsShell(ID),
	Other:   hookfile.OtherShell(ID),
}

func (*Adapter) HookFile(dir string) string { return filepath.Join(dir, HooksFile) }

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
// of an object value. The prompt, tool output, model and transcript paths
// are dropped (REQ-AR-4).
var (
	keep = []string{"hook_event_name", "session_id", "turn_id", "cwd", "source", "tool_name", "tool_use_id",
		"tool_input", "agent_id", "agent_type", "last_assistant_message", "reason"}
	nested = map[string][]string{"tool_input": {"command"}}
)

// CaptureHook reads one hook invocation: the config dir, and the payload cut
// to what the state engine reads.
func (a *Adapter) CaptureHook(raw []byte, env paths.Env) (agent.Capture, error) {
	c := agent.Capture{ConfigDir: (&Adapter{home: a.home, env: env}).configDir()}
	p, err := agent.Trim(raw, keep, nested, MaxText)
	c.Payload = p
	return c, err
}

func (a *Adapter) configDir() string { d, _ := a.dir(); return d }

// payload is the part of a hook payload the adapter reads.
type payload struct {
	Event     string `json:"hook_event_name"`
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id"`
	Cwd       string `json:"cwd"`
	Source    string `json:"source"`
	ToolName  string `json:"tool_name"`
	ToolUseID string `json:"tool_use_id"`
	ToolInput struct {
		Command string `json:"command"`
	} `json:"tool_input"`
	AgentID   string `json:"agent_id"`
	AgentType string `json:"agent_type"`
	LastText  string `json:"last_assistant_message"`
	Reason    string `json:"reason"`
}

var eventKinds = map[string]agent.EventKind{
	"SessionStart": agent.SessionStart, "UserPromptSubmit": agent.UserPromptSubmit,
	"PreToolUse": agent.PreToolUse, "PostToolUse": agent.PostToolUse, "PermissionRequest": agent.PermissionRequest,
	"SubagentStart": agent.SubagentStart, "SubagentStop": agent.SubagentStop, "Stop": agent.Stop,
	"Interrupt": agent.Interrupt, "SessionEnd": agent.SessionEnd,
}

// ParseHookEvent turns one spooled payload into an event (REQ-AG-3). A
// subagent's own events carry its agent_id and belong to its thread; its
// UserPromptSubmit is not the operator's, and is not used.
func (*Adapter) ParseHookEvent(stdin io.Reader, _ paths.Env) (agent.Event, error) {
	var p payload
	if err := json.NewDecoder(stdin).Decode(&p); err != nil {
		return agent.Event{}, fmt.Errorf("hook payload: %w", err)
	}
	kind, ok := eventKinds[p.Event]
	if !ok {
		return agent.Event{}, fmt.Errorf("%w: %q", agent.ErrUnsupportedEvent, p.Event)
	}
	sub := p.AgentID != "" && kind != agent.SubagentStart && kind != agent.SubagentStop
	if sub && (kind == agent.UserPromptSubmit || kind == agent.Stop) {
		return agent.Event{}, fmt.Errorf("%w: a subagent's %s", agent.ErrUnsupportedEvent, p.Event)
	}
	ev := agent.Event{Kind: kind, Agent: ID, SessionKind: agent.Interactive, Cwd: p.Cwd, Turn: p.TurnID,
		Session: agent.SessionRef{SessionID: p.SessionID}, LastMessage: p.LastText}
	if sub {
		ev.Thread = p.AgentID
	}
	switch kind {
	case agent.SessionStart:
		ev.StartSource = agent.StartSource(p.Source)
	case agent.UserPromptSubmit:
		ev.Origin = agent.OriginUser
	case agent.PreToolUse, agent.PostToolUse, agent.PermissionRequest:
		ev.Tool = &agent.ToolUse{Name: p.ToolName, ID: p.ToolUseID, Detail: p.ToolInput.Command}
		if kind == agent.PermissionRequest {
			ev.Block = agent.BlockPermission
		}
	case agent.SubagentStart, agent.SubagentStop:
		t := p.AgentType
		if t == "" {
			t = "default"
		}
		ev.Subagent = &agent.Subagent{ID: p.AgentID, Type: t}
		ev.Turn = ""
	case agent.SessionEnd:
		ev.EndReason = p.Reason
	}
	return ev, nil
}

// Critical: degraded mode posts for a permission request and for the
// operator's turn ending (REQ-AR-10).
func (*Adapter) Critical(raw json.RawMessage) bool {
	var p payload
	if json.NewDecoder(bytes.NewReader(raw)).Decode(&p) != nil || p.AgentID != "" {
		return false
	}
	return p.Event == "PermissionRequest" || p.Event == "Stop"
}

// Work is the background shells under the session process: `<shell> -c`
// children, beckon's own hook excluded (REQ-AG-5).
func (*Adapter) Work(children []agent.Proc) []agent.Task {
	return agent.ShellTasks(children, "claude-beckon")
}

// HookNote is the step init and doctor print under hooks.json (REQ-AG-3).
func (*Adapter) HookNote() string {
	return "Codex runs a new or changed hook only after you trust it: open /hooks in Codex and trust claude-beckon's"
}

// Doctor reports Codex's hook trust: Codex runs a new or changed user hook
// only after the operator trusts it in /hooks (REQ-AG-3).
func (a *Adapter) Doctor() []agent.Check {
	c := agent.Check{Name: "codex hook trust", Status: "info",
		Evidence: "Codex runs a new or changed hook only after you trust it: open /hooks in Codex and trust claude-beckon's"}
	if a.seen != nil {
		if a.seen() {
			c.Status, c.Evidence = "ok", "Codex hook events have reached beckon"
		} else {
			c.Status = "warn"
			c.Evidence = "no Codex hook event has reached beckon yet; if Codex says hooks need review, open /hooks in Codex and trust claude-beckon's"
		}
	}
	return []agent.Check{c}
}

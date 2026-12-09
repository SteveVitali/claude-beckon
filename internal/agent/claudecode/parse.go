package claudecode

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// hookPayload is the part of a Claude Code hook payload the state engine
// reads. Every field is optional and unknown fields are ignored (REQ-ST-6).
type hookPayload struct {
	Event     string          `json:"hook_event_name"`
	SessionID string          `json:"session_id"`
	Cwd       string          `json:"cwd"`
	PromptID  string          `json:"prompt_id"`
	Prompt    string          `json:"prompt"`
	Source    string          `json:"source"`
	AgentID   string          `json:"agent_id"`
	AgentType string          `json:"agent_type"`
	ToolName  string          `json:"tool_name"`
	ToolUseID string          `json:"tool_use_id"`
	ToolInput json.RawMessage `json:"tool_input"`
	Notice    string          `json:"notification_type"`
	Tasks     json.RawMessage `json:"background_tasks"`
	Crons     json.RawMessage `json:"session_crons"`
	Error     json.RawMessage `json:"error"`
	ErrorType string          `json:"error_type"`
	Reason    string          `json:"reason"`
	LastText  string          `json:"last_assistant_message"`
}

// toolInput is the part of tool_input that names what a tool does.
type toolInput struct {
	Command     string `json:"command"`
	Description string `json:"description"`
	FilePath    string `json:"file_path"`
	Path        string `json:"path"`
	URL         string `json:"url"`
	Pattern     string `json:"pattern"`
	Questions   []struct {
		Question string `json:"question"`
	} `json:"questions"`
}

// backgroundTask is one entry of Stop's background_tasks.
type backgroundTask struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	Command     string `json:"command"`
	Description string `json:"description"`
}

// eventKinds maps the hook events beckon installs (REQ-CL-1) to the engine's
// inputs; any other event is agent.ErrUnsupportedEvent.
var eventKinds = map[string]agent.EventKind{
	"SessionStart":       agent.SessionStart,
	"UserPromptSubmit":   agent.UserPromptSubmit,
	"PreToolUse":         agent.PreToolUse,
	"PostToolUse":        agent.PostToolUse,
	"PostToolUseFailure": agent.PostToolUseFailure,
	"PermissionRequest":  agent.PermissionRequest,
	"Notification":       agent.Notification,
	"SubagentStart":      agent.SubagentStart,
	"SubagentStop":       agent.SubagentStop,
	"Stop":               agent.Stop,
	"StopFailure":        agent.StopFailure,
	"SessionEnd":         agent.SessionEnd,
}

// systemPromptPrefixes mark a prompt Claude Code starts on its own, such as
// a background task's completion (REQ-A-20, note 09 F1).
var systemPromptPrefixes = []string{"<task-notification>"}

// Notification types (§2.4 Notification rows).
var notices = map[string]agent.NoticeKind{
	"elicitation_dialog":     agent.NoticeElicitation,
	"elicitation_url_dialog": agent.NoticeElicitation,
	"elicitation_complete":   agent.NoticeElicitationDone,
	"elicitation_response":   agent.NoticeElicitationDone,
	"auth_storage_failure":   agent.NoticeAuthFailure,
}

// Background task statuses that mean the task is no longer in flight.
var finishedTask = map[string]bool{"completed": true, "failed": true, "killed": true, "stopped": true, "cancelled": true}

// ParseHookEvent turns one hook payload into a normalized Event (§2.4). env is
// the session's kind markers (CaptureHook's Capture.Markers, or the hook's
// environment); identity the hook resolved (pid, start time, config dir) is
// the caller's to fill in. A hook event the engine does not use is
// agent.ErrUnsupportedEvent.
func (a *Adapter) ParseHookEvent(stdin io.Reader, env paths.Env) (agent.Event, error) {
	var p hookPayload
	if err := json.NewDecoder(stdin).Decode(&p); err != nil {
		return agent.Event{}, fmt.Errorf("hook payload: %w", err)
	}
	kind, ok := eventKinds[p.Event]
	if !ok {
		return agent.Event{}, fmt.Errorf("%w: %q", agent.ErrUnsupportedEvent, p.Event)
	}
	ev := agent.Event{
		Kind:        kind,
		Agent:       ID,
		Session:     agent.SessionRef{SessionID: p.SessionID},
		SessionKind: classify(env),
		Cwd:         p.Cwd,
		Turn:        p.PromptID,
		Thread:      p.AgentID,
		LastMessage: p.LastText,
	}
	if v, ok := paths.Lookup(env, envJobDir); ok {
		ev.Job = filepath.Base(v)
	}
	if v, ok := paths.Lookup(env, envProfile); ok {
		ev.Profile = v
	}
	switch kind {
	case agent.SessionStart:
		ev.StartSource = agent.StartSource(p.Source)
	case agent.UserPromptSubmit:
		ev.Origin = agent.OriginUser
		for _, prefix := range systemPromptPrefixes {
			if strings.HasPrefix(strings.TrimSpace(p.Prompt), prefix) {
				ev.Origin = agent.OriginSystem
			}
		}
	case agent.PreToolUse, agent.PostToolUse, agent.PostToolUseFailure, agent.PermissionRequest:
		ev.Tool = &agent.ToolUse{Name: p.ToolName, ID: p.ToolUseID, Detail: toolDetail(p.ToolName, p.ToolInput)}
		if kind == agent.PermissionRequest {
			ev.Block = blockFor(p.ToolName)
		}
	case agent.Notification:
		ev.Notice = agent.NoticeInfo
		if n, ok := notices[p.Notice]; ok {
			ev.Notice = n
		}
		switch ev.Notice {
		case agent.NoticeElicitation:
			ev.Block = agent.BlockElicitation
		case agent.NoticeAuthFailure:
			ev.Block = agent.BlockAuth
		}
	case agent.SubagentStart, agent.SubagentStop:
		ev.Subagent = &agent.Subagent{ID: p.AgentID, Type: p.AgentType}
	case agent.Stop:
		ev.Tasks = tasks(p.Tasks)
		ev.Scheduled = nonEmptyArray(p.Crons)
	case agent.StopFailure:
		ev.Error = failure(p.Error, p.ErrorType)
	case agent.SessionEnd:
		ev.EndReason = p.Reason
	}
	return ev, nil
}

// classify applies REQ-ST-1 to the kind markers.
func classify(env paths.Env) agent.SessionKind {
	if _, ok := paths.Lookup(env, envJobDir); ok {
		return agent.Background
	}
	entry, _ := paths.Lookup(env, envEntry)
	attended, _ := paths.Lookup(env, envAttended)
	if entry == "sdk-cli" || attended == "0" {
		return agent.Headless
	}
	return agent.Interactive
}

// blockFor derives a PermissionRequest's block kind from the tool (note 08 F2).
func blockFor(tool string) agent.BlockKind {
	switch tool {
	case "AskUserQuestion":
		return agent.BlockQuestion
	case "ExitPlanMode":
		return agent.BlockPlan
	}
	return agent.BlockPermission
}

// toolDetail is a tool call's gist: the shell command, the first question, or
// the field that names the tool's target.
func toolDetail(tool string, raw json.RawMessage) string {
	var in toolInput
	if len(raw) == 0 || json.Unmarshal(raw, &in) != nil {
		return ""
	}
	if tool == "AskUserQuestion" && len(in.Questions) > 0 {
		return in.Questions[0].Question
	}
	for _, s := range []string{in.Command, in.Description, in.FilePath, in.Path, in.URL, in.Pattern} {
		if s != "" {
			return s
		}
	}
	return ""
}

// tasks reads background_tasks, keeping the ones still in flight.
func tasks(raw json.RawMessage) []agent.Task {
	var ts []backgroundTask
	if len(raw) == 0 || json.Unmarshal(raw, &ts) != nil {
		return nil
	}
	var out []agent.Task
	for _, t := range ts {
		if finishedTask[t.Status] {
			continue
		}
		detail := t.Command
		if detail == "" {
			detail = t.Description
		}
		out = append(out, agent.Task{ID: t.ID, Type: t.Type, Detail: detail})
	}
	return out
}

func nonEmptyArray(raw json.RawMessage) bool {
	var a []json.RawMessage
	return len(raw) > 0 && json.Unmarshal(raw, &a) == nil && len(a) > 0
}

// failure is StopFailure's error type: the error field as a string, or its
// type when it is an object, else error_type.
func failure(raw json.RawMessage, typ string) string {
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return s
	}
	var o struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &o) == nil && o.Type != "" {
		return o.Type
	}
	if typ != "" {
		return typ
	}
	return "unknown"
}

var toolMatcher = regexp.MustCompile(`^(?:` + ToolMatcher + `)$`)

// Delivered reports whether the handlers init installs (REQ-CL-1) receive
// this hook payload: its event is one beckon registers and, for the tool
// events, its tool matches ToolMatcher. Traces recorded with the catch-all
// capture hook are replayed through it.
func Delivered(raw []byte) bool {
	var p struct {
		Event string `json:"hook_event_name"`
		Tool  string `json:"tool_name"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return false
	}
	for _, ev := range HookEvents {
		if ev.Name == p.Event {
			return ev.Matcher == "" || toolMatcher.MatchString(p.Tool)
		}
	}
	return false
}

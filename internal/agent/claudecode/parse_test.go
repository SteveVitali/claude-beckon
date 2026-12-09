package claudecode

import (
	"errors"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

func parse(t *testing.T, payload map[string]any, env map[string]string) agent.Event {
	t.Helper()
	ev, err := New().ParseHookEvent(strings.NewReader(string(mustJSON(payload))), envOf(env))
	if err != nil {
		t.Fatalf("%v: %v", payload, err)
	}
	return ev
}

func TestParseHookEventRows(t *testing.T) {
	ev := parse(t, map[string]any{"hook_event_name": "SessionStart", "source": "clear", "session_id": "s2", "cwd": "/w"}, nil)
	if ev.Kind != agent.SessionStart || ev.StartSource != agent.StartClear || ev.Session.SessionID != "s2" || ev.Cwd != "/w" || ev.Agent != ID {
		t.Errorf("SessionStart: %+v", ev)
	}
	for prompt, origin := range map[string]agent.PromptOrigin{
		"fix the bug": agent.OriginUser,
		"<task-notification>\n<task-id>b1</task-id>\n<status>completed</status>": agent.OriginSystem,
		"  <task-notification><status>failed</status>":                           agent.OriginSystem,
		"explain <task-notification> tags":                                       agent.OriginUser,
	} {
		ev := parse(t, map[string]any{"hook_event_name": "UserPromptSubmit", "prompt": prompt, "prompt_id": "p1"}, nil)
		if ev.Origin != origin || ev.Turn != "p1" {
			t.Errorf("%q: origin %s turn %q", prompt, ev.Origin, ev.Turn)
		}
	}
	ev = parse(t, map[string]any{"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_use_id": "u1", "agent_id": "a1",
		"tool_input": map[string]any{"command": "make test", "description": "run tests"}}, nil)
	if ev.Tool == nil || ev.Tool.Name != "Bash" || ev.Tool.ID != "u1" || ev.Tool.Detail != "make test" || ev.Thread != "a1" {
		t.Errorf("PreToolUse: %+v %+v", ev, ev.Tool)
	}
	for tool, want := range map[string]agent.BlockKind{"AskUserQuestion": agent.BlockQuestion, "ExitPlanMode": agent.BlockPlan, "Bash": agent.BlockPermission, "Edit": agent.BlockPermission} {
		ev := parse(t, map[string]any{"hook_event_name": "PermissionRequest", "tool_name": tool,
			"tool_input": map[string]any{"questions": []any{map[string]any{"question": "tea or coffee?"}}}}, nil)
		if ev.Block != want {
			t.Errorf("PermissionRequest(%s): %s, want %s", tool, ev.Block, want)
		}
		if tool == "AskUserQuestion" && ev.Tool.Detail != "tea or coffee?" {
			t.Errorf("question detail %q", ev.Tool.Detail)
		}
	}
	for typ, want := range map[string][2]string{
		"elicitation_dialog":     {string(agent.NoticeElicitation), string(agent.BlockElicitation)},
		"elicitation_url_dialog": {string(agent.NoticeElicitation), string(agent.BlockElicitation)},
		"elicitation_complete":   {string(agent.NoticeElicitationDone), ""},
		"elicitation_response":   {string(agent.NoticeElicitationDone), ""},
		"auth_storage_failure":   {string(agent.NoticeAuthFailure), string(agent.BlockAuth)},
		"permission_prompt":      {string(agent.NoticeInfo), ""},
		"idle_prompt":            {string(agent.NoticeInfo), ""},
		"something_new":          {string(agent.NoticeInfo), ""},
	} {
		ev := parse(t, map[string]any{"hook_event_name": "Notification", "notification_type": typ}, nil)
		if string(ev.Notice) != want[0] || string(ev.Block) != want[1] {
			t.Errorf("Notification(%s): %s/%s", typ, ev.Notice, ev.Block)
		}
	}
	ev = parse(t, map[string]any{"hook_event_name": "SubagentStop", "agent_id": "a9", "agent_type": "", "last_assistant_message": "(no suggestion)"}, nil)
	if ev.Subagent == nil || ev.Subagent.ID != "a9" || ev.Subagent.Type != "" {
		t.Errorf("SubagentStop: %+v", ev.Subagent)
	}
	ev = parse(t, map[string]any{"hook_event_name": "Stop", "last_assistant_message": "done.",
		"background_tasks": []any{
			map[string]any{"id": "b1", "type": "shell", "status": "running", "command": "sleep 9", "description": "wait"},
			map[string]any{"id": "b2", "type": "subagent", "description": "explore"},
			map[string]any{"id": "b3", "type": "shell", "status": "completed", "command": "true"},
		},
		"session_crons": []any{map[string]any{"cron": "*/5 * * * *"}}}, nil)
	if len(ev.Tasks) != 2 || ev.Tasks[0].Detail != "sleep 9" || ev.Tasks[1].Detail != "explore" || !ev.Scheduled || ev.LastMessage != "done." {
		t.Errorf("Stop: %+v", ev)
	}
	ev = parse(t, map[string]any{"hook_event_name": "Stop", "background_tasks": []any{}, "session_crons": []any{}}, nil)
	if len(ev.Tasks) != 0 || ev.Scheduled {
		t.Errorf("quiet Stop: %+v", ev)
	}
	for _, p := range []map[string]any{
		{"hook_event_name": "StopFailure", "error": "rate_limit"},
		{"hook_event_name": "StopFailure", "error": map[string]any{"type": "rate_limit"}},
		{"hook_event_name": "StopFailure", "error_type": "rate_limit"},
	} {
		if ev := parse(t, p, nil); ev.Error != "rate_limit" {
			t.Errorf("%v: error %q", p, ev.Error)
		}
	}
	if ev := parse(t, map[string]any{"hook_event_name": "StopFailure"}, nil); ev.Error != "unknown" {
		t.Errorf("bare StopFailure: %q", ev.Error)
	}
	if ev := parse(t, map[string]any{"hook_event_name": "SessionEnd", "reason": "clear"}, nil); ev.EndReason != "clear" {
		t.Errorf("SessionEnd: %q", ev.EndReason)
	}
}

// REQ-ST-1.
func TestParseClassifiesKind(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		kind agent.SessionKind
		job  string
	}{
		{map[string]string{envEntry: "cli", envAttended: "1"}, agent.Interactive, ""},
		{map[string]string{envEntry: "sdk-cli"}, agent.Headless, ""},
		{map[string]string{envEntry: "cli", envAttended: "0"}, agent.Headless, ""},
		{map[string]string{envJobDir: "/h/.claude/jobs/5d705e9a", envAttended: "0"}, agent.Background, "5d705e9a"},
		{nil, agent.Interactive, ""},
	} {
		ev := parse(t, map[string]any{"hook_event_name": "Stop"}, c.env)
		if ev.SessionKind != c.kind || ev.Job != c.job {
			t.Errorf("%v: %s job %q", c.env, ev.SessionKind, ev.Job)
		}
	}
	if ev := parse(t, map[string]any{"hook_event_name": "Stop"}, map[string]string{envProfile: "work"}); ev.Profile != "work" {
		t.Errorf("profile %q", ev.Profile)
	}
}

func TestParseRejects(t *testing.T) {
	a := New()
	if _, err := a.ParseHookEvent(strings.NewReader(`{"hook_event_name":"PostToolBatch"}`), nil); !errors.Is(err, agent.ErrUnsupportedEvent) {
		t.Errorf("unsupported: %v", err)
	}
	if _, err := a.ParseHookEvent(strings.NewReader(`{"hook_event_name":`), nil); err == nil || errors.Is(err, agent.ErrUnsupportedEvent) {
		t.Errorf("malformed: %v", err)
	}
	// Tolerant: unknown fields and odd shapes never fail the event.
	ev, err := a.ParseHookEvent(strings.NewReader(`{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":"str","new":{"x":1}}`), nil)
	if err != nil || ev.Tool.Detail != "" {
		t.Errorf("odd tool_input: %+v %v", ev, err)
	}
}

func TestDelivered(t *testing.T) {
	for p, want := range map[string]bool{
		`{"hook_event_name":"Stop"}`:                                 true,
		`{"hook_event_name":"PreToolUse","tool_name":"Bash"}`:        true,
		`{"hook_event_name":"PostToolUse","tool_name":"Agent"}`:      true,
		`{"hook_event_name":"PreToolUse","tool_name":"Read"}`:        false,
		`{"hook_event_name":"PreToolUse","tool_name":"BashOutput"}`:  false,
		`{"hook_event_name":"PermissionRequest","tool_name":"Read"}`: true,
		`{"hook_event_name":"PostToolBatch"}`:                        false,
		`{"hook_event_name":"ConfigChange"}`:                         false,
		`not json`:                                                   false,
	} {
		if got := Delivered([]byte(p)); got != want {
			t.Errorf("Delivered(%s) = %v", p, got)
		}
	}
}

// Every committed trace payload parses (or is an event beckon does not install).
func TestParseEveryTracePayload(t *testing.T) {
	n := 0
	for _, raw := range corpus(t) {
		_, err := New().ParseHookEvent(strings.NewReader(string(raw)), nil)
		if Delivered(raw) && err != nil {
			t.Errorf("%s: %v", raw[:min(len(raw), 120)], err)
		}
		n++
	}
	if n < 90 {
		t.Fatalf("only %d trace payloads", n)
	}
}

// ParseHookEvent reads what TrimPayload keeps: trimming never loses a field
// the engine needs.
func TestParseAfterTrim(t *testing.T) {
	for _, raw := range corpus(t) {
		trimmed, err := TrimPayload(raw)
		if err != nil {
			continue
		}
		a, err1 := New().ParseHookEvent(strings.NewReader(string(raw)), nil)
		b, err2 := New().ParseHookEvent(strings.NewReader(string(trimmed)), nil)
		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("%v vs %v", err1, err2)
		}
		a.LastMessage, b.LastMessage = "", ""
		if mustJSON(a) == nil || string(mustJSON(a)) != string(mustJSON(b)) {
			t.Errorf("trim changed the event:\n%s\n%s", mustJSON(a), mustJSON(b))
		}
	}
}

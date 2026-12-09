package claudecode

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func decode(t testing.TB, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("not a JSON object: %v: %.200s", err, b)
	}
	return m
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestTrimPayloadText(t *testing.T) {
	long := strings.Repeat("é", 1000) // 2000 bytes; 1024 falls on a rune boundary only by luck
	in := mustJSON(map[string]any{
		"hook_event_name":        "Stop",
		"last_assistant_message": "x" + long,
		"prompt":                 "<task-notification>" + long,
		"session_id":             "s",
	})
	out, err := TrimPayload(in)
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, out)
	for _, k := range []string{"last_assistant_message", "prompt"} {
		s := m[k].(string)
		if len(s) > MaxText || len(s) < MaxText-3 || !utf8.ValidString(s) {
			t.Errorf("%s: %d bytes, valid UTF-8 %v; want ≤ %d at a rune boundary", k, len(s), utf8.ValidString(s), MaxText)
		}
	}
	if !strings.HasPrefix(m["prompt"].(string), "<task-notification>") {
		t.Error("the <task-notification> prefix (REQ-A-20) was not kept verbatim")
	}
	if m["session_id"] != "s" || m["hook_event_name"] != "Stop" {
		t.Errorf("untrimmed fields changed: %v", m)
	}
}

func TestTrimPayloadTools(t *testing.T) {
	cases := []struct {
		tool            string
		input           map[string]any
		wantIn, dropped []string
	}{
		{"Bash", map[string]any{"command": "make test", "description": "d", "run_in_background": true, "timeout": 5},
			[]string{"command", "description", "run_in_background"}, []string{"timeout"}},
		{"Agent", map[string]any{"description": "d", "subagent_type": "x", "prompt": "secret plan"},
			[]string{"description", "subagent_type"}, []string{"prompt"}},
		{"AskUserQuestion", map[string]any{"questions": []any{map[string]any{"question": "q?"}}, "answers": map[string]any{}},
			[]string{"questions"}, []string{"answers"}},
		{"ExitPlanMode", map[string]any{"plan": "a long plan"}, nil, []string{"plan"}},
		{"Write", map[string]any{"file_path": "/a", "content": "file body"}, []string{"file_path"}, []string{"content"}},
	}
	for _, c := range cases {
		in := mustJSON(map[string]any{
			"tool_name": c.tool, "tool_input": c.input,
			"tool_response": map[string]any{"stdout": "TOKEN=abc", "backgroundTaskId": "b1", "usage": map[string]any{"n": 1}},
		})
		out, err := TrimPayload(in)
		if err != nil {
			t.Fatal(err)
		}
		m := decode(t, out)
		ti := m["tool_input"].(map[string]any)
		for _, k := range c.wantIn {
			if _, ok := ti[k]; !ok {
				t.Errorf("%s: tool_input lost %s", c.tool, k)
			}
		}
		for _, k := range c.dropped {
			if _, ok := ti[k]; ok {
				t.Errorf("%s: tool_input kept %s", c.tool, k)
			}
		}
		if tr := m["tool_response"].(map[string]any); len(tr) != 1 || tr["backgroundTaskId"] != "b1" {
			t.Errorf("%s: tool_response = %v; want only backgroundTaskId (no output, no nested values)", c.tool, tr)
		}
	}
	out, _ := TrimPayload(mustJSON(map[string]any{"tool_name": "Bash", "tool_response": "raw output", "tool_input": "x"}))
	if m := decode(t, out); m["tool_response"] != nil || m["tool_input"] != nil {
		t.Errorf("non-object tool fields kept: %v", m)
	}
	out, _ = TrimPayload(mustJSON(map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": strings.Repeat("y", 3000)}}))
	if c := decode(t, out)["tool_input"].(map[string]any)["command"].(string); len(c) != MaxText {
		t.Errorf("command kept %d bytes, want %d", len(c), MaxText)
	}
}

func TestTrimPayloadUnchangedIsIdentical(t *testing.T) {
	in := []byte(`{"hook_event_name":"Stop","background_tasks":[],"last_assistant_message":"OK"}`)
	out, err := TrimPayload(in)
	if err != nil || string(out) != string(in) {
		t.Errorf("TrimPayload changed a payload with nothing to trim: %s, %v", out, err)
	}
}

func TestTrimPayloadNotObject(t *testing.T) {
	for _, in := range []string{"", "{", "[]", "null", `"x"`, "42", `{"a":1} trailing`, "\xff"} {
		if out, err := TrimPayload([]byte(in)); !errors.Is(err, ErrNotObject) || out != nil {
			t.Errorf("TrimPayload(%q) = %s, %v; want nil, ErrNotObject", in, out, err)
		}
	}
}

func TestCaptureHookIdentity(t *testing.T) {
	home := "/Users/u"
	a := New(WithHome(home))
	cases := []struct {
		env          map[string]string
		pid          int
		dir, profile string
		background   bool
		markers      int
	}{
		{map[string]string{}, 0, "/Users/u/.claude", "default", false, 0},
		{map[string]string{"CLAUDE_PID": "123", "CLAUDE_CONFIG_DIR": "/Users/u/.claude-episteme/"}, 123, "/Users/u/.claude-episteme", "episteme", false, 0},
		{map[string]string{"CLAUDE_PID": "x", "CLAUDE_CONFIG_DIR": "/opt/cc", "CLAUDE_AS_PROFILE": "work"}, 0, "/opt/cc", "work", false, 0},
		{map[string]string{"CLAUDE_PID": "-4", "CLAUDE_CODE_ENTRYPOINT": "sdk-cli", "CLAUDE_CODE_SESSION_ATTENDED": "0"}, 0, "/Users/u/.claude", "default", false, 2},
		{map[string]string{"CLAUDE_JOB_DIR": "/Users/u/.claude/jobs/1", "CLAUDE_CODE_ENTRYPOINT": "cli"}, 0, "/Users/u/.claude", "default", true, 2},
	}
	for i, c := range cases {
		var asked []string
		env := func(k string) (string, bool) { asked = append(asked, k); v, ok := c.env[k]; return v, ok }
		got, err := a.CaptureHook([]byte(`{}`), env)
		if err != nil {
			t.Fatal(err)
		}
		if got.PID != c.pid || got.ConfigDir != c.dir || got.Profile != c.profile || got.Background != c.background || len(got.Markers) != c.markers {
			t.Errorf("case %d: %+v", i, got)
		}
		for k, v := range got.Markers {
			if !slices.Contains(KindMarkers, k) || c.env[k] != v {
				t.Errorf("case %d: marker %s=%s", i, k, v)
			}
		}
		// REQ-AR-4: the capture reads only its own allowlist, never the
		// messaging token or anything else in the environment.
		for _, k := range asked {
			if !slices.Contains(IdentityEnv, k) {
				t.Errorf("case %d: read env %s outside IdentityEnv", i, k)
			}
		}
	}
	if _, err := a.CaptureHook([]byte("nope"), nil); !errors.Is(err, ErrNotObject) {
		t.Errorf("malformed payload err = %v", err)
	}
}

func TestProfileOf(t *testing.T) {
	for dir, want := range map[string]string{
		"/h/.claude": "default", "/h/.claude-episteme": "episteme", "/h/.claude-": "claude-", "/opt/cc": "cc",
	} {
		if got := profileOf(dir); got != want {
			t.Errorf("profileOf(%s) = %q, want %q", dir, got, want)
		}
	}
}

// corpus is every payload in the committed traces (REQ-A-18).
func corpus(t testing.TB) [][]byte {
	files, _ := filepath.Glob("../../../testdata/traces/*/events.jsonl")
	var out [][]byte
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var line struct{ Payload json.RawMessage }
			if json.Unmarshal(sc.Bytes(), &line) == nil {
				out = append(out, line.Payload)
			}
		}
		fh.Close()
	}
	if len(out) == 0 {
		t.Fatal("no trace payloads found")
	}
	return out
}

func FuzzTrimPayload(f *testing.F) {
	for _, p := range corpus(f) {
		f.Add(p)
	}
	f.Add([]byte(`{"tool_name":"Bash","tool_input":{"command":"\u00e9"},"tool_response":[1]}`))
	f.Fuzz(func(t *testing.T, in []byte) {
		out, err := TrimPayload(in)
		if err != nil {
			return
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(out, &m) != nil {
			t.Fatalf("output is not a JSON object: %q", out)
		}
		for _, k := range textFields {
			var s string
			if json.Unmarshal(m[k], &s) == nil && len(s) > MaxText {
				t.Fatalf("%s is %d bytes", k, len(s))
			}
		}
	})
}

// A short raw string of invalid UTF-8 decodes to U+FFFD per byte, three bytes
// each: 400 raw bytes decode to 1200, past REQ-CL-3's 1 KB (found by
// FuzzTrimPayload on T4's corpus; seed testdata/fuzz/FuzzTrimPayload/9d382f1c21cd9d40).
func TestTrimPayloadInvalidUTF8(t *testing.T) {
	in := []byte(`{"prompt":"` + strings.Repeat("\x9d", 400) + `"}`)
	out, err := TrimPayload(in)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(out, &m); err != nil || len(m["prompt"]) > MaxText {
		t.Errorf("prompt %d bytes (%v)", len(m["prompt"]), err)
	}
}

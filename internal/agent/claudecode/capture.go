package claudecode

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// The environment Claude Code gives its hooks that the capture reads. Nothing
// else is read; in particular CLAUDE_CODE_MESSAGING_TOKEN never is (REQ-AR-4).
const (
	envPID       = "CLAUDE_PID"
	envConfigDir = "CLAUDE_CONFIG_DIR"
	envProfile   = "CLAUDE_AS_PROFILE" // claude-as (REQ-ST-2)
	envJobDir    = "CLAUDE_JOB_DIR"    // set for background sessions (REQ-ST-1, REQ-D-8)
	envEntry     = "CLAUDE_CODE_ENTRYPOINT"
	envAttended  = "CLAUDE_CODE_SESSION_ATTENDED"
)

// EnvDevinProject is set in the environment Devin runs hooks with. Devin also
// runs Claude Code's hooks (it reads ~/.claude/settings.json), so a Claude Code
// hook run that has it is Devin's, and is refused (REQ-AG-6, ADR-034).
const (
	EnvDevinProject = "DEVIN_PROJECT_DIR"
)

// KindMarkers are the REQ-ST-1 session-kind markers, recorded raw.
var KindMarkers = []string{envJobDir, envEntry, envAttended}

// IdentityEnv is every environment key CaptureHook reads.
var IdentityEnv = append([]string{EnvDevinProject, envPID, envConfigDir, envProfile}, KindMarkers...)

// MaxText bounds every free-text field the spool keeps (REQ-CL-3: the last
// assistant message is truncated to 1 KB).
const MaxText = 1024

// ErrNotObject is the capture error for a payload that is not a JSON object.
var ErrNotObject = errors.New("hook payload is not a JSON object")

// CaptureHook trims one hook payload and reads the session's identity from the
// environment (spec §4.2).
func (a *Adapter) CaptureHook(raw []byte, env paths.Env) (agent.Capture, error) {
	if _, ok := paths.Lookup(env, EnvDevinProject); ok {
		return agent.Capture{}, agent.ErrForeign // Devin running Claude Code's hooks (REQ-AG-6)
	}
	c := agent.Capture{Markers: map[string]string{}}
	if v, ok := paths.Lookup(env, envPID); ok {
		if pid, err := strconv.Atoi(v); err == nil && pid > 0 {
			c.PID = pid
		}
	}
	c.ConfigDir = filepath.Join(a.homeDir(), ".claude")
	if v, ok := paths.Lookup(env, envConfigDir); ok {
		c.ConfigDir = filepath.Clean(v)
	}
	c.Profile = profileOf(c.ConfigDir)
	if v, ok := paths.Lookup(env, envProfile); ok {
		c.Profile = v
	}
	for _, k := range KindMarkers {
		if v, ok := paths.Lookup(env, k); ok {
			c.Markers[k] = v
		}
	}
	_, c.Background = c.Markers[envJobDir]
	p, err := TrimPayload(raw)
	c.Payload = p
	return c, err
}

// Critical is agent.CriticalEvents: PermissionRequest and Stop are the
// events degraded mode may post for (REQ-AR-10); whether a Stop qualifies is
// decided after the fold.
func (a *Adapter) Critical(payload json.RawMessage) bool {
	var p struct {
		Event string `json:"hook_event_name"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return false
	}
	return p.Event == "PermissionRequest" || p.Event == "Stop"
}

// profileOf derives the profile from a config dir (REQ-ST-2): .claude is
// "default", .claude-<name> is <name>, anything else its own base name.
func profileOf(dir string) string {
	base := filepath.Base(dir)
	if base == ".claude" {
		return "default"
	}
	if name, ok := strings.CutPrefix(base, ".claude-"); ok && name != "" {
		return name
	}
	return strings.TrimPrefix(base, ".")
}

// Top-level free text the state engine reads only a prefix of: the snippet
// (REQ-PO-13) and the <task-notification> test (REQ-A-20).
var textFields = []string{"last_assistant_message", "prompt"}

// toolInputFields are the tool_input fields the state engine reads, by tool:
// the Bash command and whether it runs in the background (§2.4 PreToolUse
// detail, REQ-A-19), the subagent type, the question text for the banner body
// (REQ-PO-13). Any other tool keeps only the fields that name its target.
var toolInputFields = map[string][]string{
	"Bash":            {"command", "description", "run_in_background"},
	"Agent":           {"description", "subagent_type", "run_in_background"},
	"Task":            {"description", "subagent_type", "run_in_background"},
	"AskUserQuestion": {"questions"},
	"ExitPlanMode":    {},
}

var otherToolInputFields = []string{"command", "description", "file_path", "path", "url", "pattern"}

// toolResponseFields are the scalar tool_response fields that link a tool use
// to the background task or subagent it started. Output (stdout, content)
// is never kept: it is large and may hold secrets (REQ-AR-4).
var toolResponseFields = []string{"backgroundTaskId", "interrupted", "agentId", "status"}

// TrimPayload reduces a hook payload to what the state engine reads
// (REQ-CL-3): free text is cut to MaxText bytes and tool_input/tool_response
// to the fields above. Every other field is kept as is, so the engine stays
// tolerant of payload changes (REQ-ST-6). A payload that needs no trimming is
// returned unchanged.
func TrimPayload(raw []byte) (json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, ErrNotObject
	}
	changed := false
	for _, k := range textFields {
		if v, ok := m[k]; ok {
			if t, cut := truncText(v); cut {
				m[k], changed = t, true
			}
		}
	}
	var tool string
	_ = json.Unmarshal(m["tool_name"], &tool)
	keep, known := toolInputFields[tool]
	if !known {
		keep = otherToolInputFields
	}
	for k, fields := range map[string][]string{"tool_input": keep, "tool_response": toolResponseFields} {
		if v, ok := m[k]; ok {
			if t, cut := keepFields(v, fields, k == "tool_response"); cut {
				changed = true
				if t == nil {
					delete(m, k)
				} else {
					m[k] = t
				}
			}
		}
	}
	if !changed {
		return raw, nil
	}
	return encodeObject(m), nil
}

// truncText cuts a JSON string longer than MaxText bytes at a rune boundary.
func truncText(v json.RawMessage) (json.RawMessage, bool) {
	// Short valid UTF-8 cannot decode longer than it is (escapes only
	// shrink); invalid bytes decode to U+FFFD, three bytes each, so they
	// always take the slow path.
	var s string
	if len(v) <= MaxText && utf8.Valid(v) || json.Unmarshal(v, &s) != nil || len(s) <= MaxText {
		return v, false
	}
	s = s[:MaxText]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return encodeString(s), true
}

// keepFields keeps only the named fields of a JSON object, each string cut to
// MaxText. With scalarsOnly, nested values are dropped too. A value that is
// not an object is dropped (nil). It reports whether anything changed.
func keepFields(v json.RawMessage, fields []string, scalarsOnly bool) (json.RawMessage, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(v, &obj) != nil || obj == nil {
		return nil, true
	}
	changed := false
	for k, fv := range obj {
		switch {
		case !slices.Contains(fields, k), scalarsOnly && len(fv) > 0 && (fv[0] == '{' || fv[0] == '['):
			delete(obj, k)
			changed = true
		default:
			if t, cut := truncText(fv); cut {
				obj[k], changed = t, true
			}
		}
	}
	if !changed {
		return v, false
	}
	return encodeObject(obj), true
}

// encodeObject writes an object whose values are already valid JSON, in key
// order, without re-validating the values.
func encodeObject(m map[string]json.RawMessage) json.RawMessage {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(encodeString(k))
		b.WriteByte(':')
		b.Write(m[k])
	}
	b.WriteByte('}')
	return b.Bytes()
}

func encodeString(s string) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

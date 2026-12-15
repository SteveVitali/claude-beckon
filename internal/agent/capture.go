package agent

import (
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// Capture is what an adapter extracts from one hook invocation for the spool
// (spec §4.2). Its payload stays in the agent's own format; the daemon hands
// it back to the same adapter to interpret (ADR-005).
type Capture struct {
	// Payload is the hook payload trimmed to what the state engine reads, or
	// nil when stdin was not a JSON object.
	Payload json.RawMessage
	// PID is the agent process as the agent reports it to its hooks; 0 means
	// the hook's parent process.
	PID int
	// ConfigDir and Profile name the profile the session runs under (REQ-ST-2).
	ConfigDir string
	Profile   string
	// Markers are the raw session-kind markers, classified later (REQ-ST-1).
	Markers map[string]string
	// Background marks a background session, whose terminal identity the
	// hook discards (REQ-D-8).
	Background bool
}

// HookCapturer is the hook-side half of an adapter. It is separate from
// Agent, whose method set is the spec's (REQ-AG-1, ADR-004): the hook spools
// a Capture, and ParseHookEvent interprets it in the daemon.
type HookCapturer interface {
	// CaptureHook reads one hook invocation. It never fails outright: on a
	// malformed payload it returns the identity fields with a nil Payload and
	// an error saying why.
	CaptureHook(raw []byte, env paths.Env) (Capture, error)
}

// ErrForeign is CaptureHook's answer for a run that belongs to another agent
// (REQ-AG-6: Devin running Claude Code's hooks): the hook spools nothing.
var ErrForeign = errors.New("hook run belongs to another agent")

// ProcessNamer is implemented by a HookCapturer whose agent runs hooks through
// a shell and does not name its own process to them (Codex, Devin): the hook
// takes its nearest ancestor with this name as the session process (REQ-AG-3,
// REQ-AG-4).
type ProcessNamer interface {
	ProcessName() string
}

// CriticalEvents is implemented by a HookCapturer whose agent has events
// degraded mode posts for while the daemon is down (REQ-AR-10): a
// permission request and the end of a turn.
type CriticalEvents interface {
	Critical(payload json.RawMessage) bool
}

// ErrNotObject is the capture error for a payload that is not a JSON object.
var ErrNotObject = errors.New("hook payload is not a JSON object")

// Trim keeps the keys of a JSON object payload that keep names, and of each
// object-valued key in nested only the fields listed, cutting every string
// value longer than maxText bytes at a rune boundary. It is for adapters
// whose state engine needs a few fields of a large payload: the spool never
// holds a prompt, a tool's output or a transcript path (REQ-CL-3, REQ-AR-4).
func Trim(raw []byte, keep []string, nested map[string][]string, maxText int) (json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, ErrNotObject
	}
	out := map[string]any{}
	for _, k := range keep {
		v, ok := m[k]
		if !ok {
			continue
		}
		if fields, ok := nested[k]; ok {
			var sub map[string]json.RawMessage
			if json.Unmarshal(v, &sub) != nil {
				continue
			}
			o := map[string]any{}
			for _, f := range fields {
				if x, ok := sub[f]; ok {
					o[f] = cut(x, maxText)
				}
			}
			out[k] = o
			continue
		}
		out[k] = cut(v, maxText)
	}
	b, err := json.Marshal(out)
	return b, err
}

// cut is v with a string longer than max bytes cut at a rune boundary;
// any other value as it is.
func cut(v json.RawMessage, max int) json.RawMessage {
	var s string
	if json.Unmarshal(v, &s) != nil || len(s) <= max {
		return v
	}
	i := max
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	b, _ := json.Marshal(s[:i])
	return b
}

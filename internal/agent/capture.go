package agent

import (
	"encoding/json"
	"errors"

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

package agent

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// EventKind names an input of the state engine's transition table (spec §2.4).
// An adapter maps each of its agent's lifecycle events onto one of these.
type EventKind string

const (
	SessionStart       EventKind = "SessionStart"
	UserPromptSubmit   EventKind = "UserPromptSubmit"
	PreToolUse         EventKind = "PreToolUse"
	PostToolUse        EventKind = "PostToolUse"
	PostToolUseFailure EventKind = "PostToolUseFailure"
	PermissionRequest  EventKind = "PermissionRequest"
	Notification       EventKind = "Notification"
	SubagentStart      EventKind = "SubagentStart"
	SubagentStop       EventKind = "SubagentStop"
	Stop               EventKind = "Stop"
	StopFailure        EventKind = "StopFailure"
	SessionEnd         EventKind = "SessionEnd"
	// Interrupt: the user interrupted the turn (Codex); it closes with no
	// banner (REQ-AG-3).
	Interrupt EventKind = "Interrupt"
)

// SessionKind is the class of a live session, fixed at its first event
// (REQ-ST-1).
type SessionKind string

const (
	Interactive SessionKind = "interactive"
	Background  SessionKind = "background"
	Headless    SessionKind = "headless"
)

// StartSource is why a session (re)started (§2.4 SessionStart rows).
type StartSource string

const (
	StartStartup StartSource = "startup"
	StartResume  StartSource = "resume"
	StartCompact StartSource = "compact"
	StartClear   StartSource = "clear"
)

// PromptOrigin separates a prompt the operator typed from one the agent
// injected itself, such as a background-task notification (REQ-A-20).
type PromptOrigin string

const (
	OriginUser   PromptOrigin = "user"
	OriginSystem PromptOrigin = "system"
)

// BlockKind is what a blocked session is waiting for (§2.3).
type BlockKind string

const (
	BlockPermission  BlockKind = "permission"
	BlockQuestion    BlockKind = "question"
	BlockPlan        BlockKind = "plan"
	BlockElicitation BlockKind = "elicitation"
	BlockAuth        BlockKind = "auth"
	BlockDialog      BlockKind = "dialog"
)

// NoticeKind classifies a Notification event (§2.4 Notification rows).
type NoticeKind string

const (
	// NoticeElicitation opens an elicitation block.
	NoticeElicitation NoticeKind = "elicitation"
	// NoticeElicitationDone ends one.
	NoticeElicitationDone NoticeKind = "elicitation-done"
	// NoticeAuthFailure is a credential-storage failure (blocked: auth).
	NoticeAuthFailure NoticeKind = "auth-failure"
	// NoticeInfo causes no transition; it is logged and consistency-checked.
	NoticeInfo NoticeKind = "info"
)

// SessionRef identifies one live session: the agent's config dir, its process
// (pid + start time, REQ-A-16) and the agent's current session id, which may
// rotate within one live session. Job is a background session's job id,
// which AttachCommand needs (T8, ADR-018).
type SessionRef struct {
	ConfigDir string    `json:"config_dir"`
	PID       int       `json:"pid"`
	Start     time.Time `json:"start"`
	SessionID string    `json:"session,omitempty"`
	Job       string    `json:"job,omitempty"`
}

// ToolUse is one tool call.
type ToolUse struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`
	// Detail is the human-readable gist, e.g. a shell command.
	Detail string `json:"detail,omitempty"`
}

// Subagent is one subagent thread.
type Subagent struct {
	ID   string `json:"id"`
	Type string `json:"type,omitempty"`
	// Inferred marks a subagent the agent reports starting but not ending
	// (Devin's background subagents): a continuation Stop retires it
	// (REQ-AG-5).
	Inferred bool `json:"inferred,omitempty"`
}

// Task is one unit of work still in flight when a turn ends (a shell, a
// subagent or a monitor).
type Task struct {
	ID     string `json:"id,omitempty"`
	Type   string `json:"type,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Since is when a task read from the process table started (REQ-AG-5).
	Since time.Time `json:"since,omitempty"`
}

// Event is one normalized hook event, in the state engine's vocabulary.
// Fields that do not apply to Kind are zero.
type Event struct {
	Kind    EventKind  `json:"kind"`
	Agent   string     `json:"agent"`
	Time    time.Time  `json:"time"`
	Session SessionRef `json:"session_ref"`
	// SessionKind is the adapter's classification (REQ-ST-1).
	SessionKind SessionKind `json:"session_kind,omitempty"`
	// Profile is the agent profile the session runs under (REQ-ST-2).
	Profile string `json:"profile,omitempty"`
	// Job is a background session's job id, empty for any other kind.
	Job string `json:"job,omitempty"`
	Cwd string `json:"cwd,omitempty"`
	// Turn is the turn key (REQ-A-13).
	Turn string `json:"turn,omitempty"`
	// Thread is empty for the main thread, else the subagent id (REQ-A-11).
	Thread      string       `json:"thread,omitempty"`
	StartSource StartSource  `json:"start_source,omitempty"`
	Origin      PromptOrigin `json:"origin,omitempty"`
	Tool        *ToolUse     `json:"tool,omitempty"`
	// Block is set on PermissionRequest and blocking notifications.
	Block    BlockKind  `json:"block,omitempty"`
	Notice   NoticeKind `json:"notice,omitempty"`
	Subagent *Subagent  `json:"subagent,omitempty"`
	// Tasks is the work still in flight at Stop (REQ-A-19).
	Tasks []Task `json:"tasks,omitempty"`
	// Scheduled is true when only recurring schedules remain, which counts as
	// quiescent for notifications (REQ-A-19).
	Scheduled bool `json:"scheduled,omitempty"`
	// Error is the failure at StopFailure.
	Error string `json:"error,omitempty"`
	// EndReason is why the session ended, at SessionEnd.
	EndReason string `json:"end_reason,omitempty"`
	// LastMessage is the agent's last reply, for the banner snippet.
	LastMessage string `json:"last_message,omitempty"`
}

// ObservationSource is where an Observation came from (§2.5).
type ObservationSource string

const (
	// FromRegistry is the agent's per-process session record, polled often.
	FromRegistry ObservationSource = "registry"
	// FromAgents is the agent's slow session listing, which also covers
	// background sessions whose process has exited.
	FromAgents ObservationSource = "agents"
)

// SessionStatus is a polled session's coarse status (§2.4 registry rows).
type SessionStatus string

const (
	StatusBusy    SessionStatus = "busy"
	StatusIdle    SessionStatus = "idle"
	StatusWaiting SessionStatus = "waiting"
	StatusShell   SessionStatus = "shell"
	StatusUnknown SessionStatus = "unknown"
)

// Observation is one polled reading of a session.
type Observation struct {
	Agent       string            `json:"agent"`
	Source      ObservationSource `json:"source"`
	Session     SessionRef        `json:"session_ref"`
	SessionKind SessionKind       `json:"session_kind,omitempty"`
	Status      SessionStatus     `json:"status"`
	// Block is what a waiting session waits for (REQ-ST-11 maps unknown
	// reasons to BlockDialog).
	Block BlockKind `json:"block,omitempty"`
	// UpdatedAt is when the agent says the status last changed — the entry
	// time of a polled state (REQ-ST-8), never a file mtime.
	UpdatedAt time.Time `json:"updated_at"`
	Cwd       string    `json:"cwd,omitempty"`
	// Name is the agent's display name for the session. It is shown, never
	// read as state (REQ-A-26).
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	// Profile is the agent profile of the config dir (REQ-ST-2).
	Profile string `json:"profile,omitempty"`
	// Job is a background session's job id.
	Job string `json:"job,omitempty"`
	// Needs is the agent's own summary of what a background session waits
	// for (REQ-D-10): banner text only, never timing.
	Needs string `json:"needs,omitempty"`
	// Unknown reports that the record held a status or waiting reason this
	// adapter does not know; it was mapped conservatively (REQ-ST-6).
	Unknown bool `json:"unknown,omitempty"`
}

// ErrUnsupportedEvent is ParseHookEvent's error for a hook event the state
// engine has no row for. The caller drops it; it is not a malformed record.
var ErrUnsupportedEvent = errors.New("hook event not used by the state engine")

// PollError reports a session source that could not be read in full
// (REQ-ST-6): Unavailable when nothing could be read (the engine runs on hooks
// alone), else the number of records skipped. Observations returned alongside
// it are still valid.
type PollError struct {
	Source      ObservationSource
	Dir         string
	Unavailable bool
	Skipped     int
	Err         error
}

func (e *PollError) Error() string {
	if e.Unavailable {
		return fmt.Sprintf("%s in %s unavailable: %v", e.Source, e.Dir, e.Err)
	}
	return fmt.Sprintf("%s in %s: %d record(s) skipped: %v", e.Source, e.Dir, e.Skipped, e.Err)
}

func (e *PollError) Unwrap() error { return e.Err }

// SessionLister is the slow, supported session listing of an agent
// (REQ-A-5), separate from Agent whose method set is the spec's (ADR-004,
// ADR-010). It also lists background sessions whose process has exited
// (REQ-ST-5); those observations have PID 0.
type SessionLister interface {
	ListSessions(ctx context.Context, dir string) ([]Observation, error)
}

// Proc is one process as the daemon's process poll lists it (REQ-AG-5).
type Proc struct {
	PID, PPID int
	// Args is the command line, its words joined by spaces.
	Args string
	// Start is when the process started; zero when it could not be read.
	Start time.Time
}

// WorkReporter is implemented by an adapter whose Stop does not report the
// work still running (Codex, Devin): the daemon lists the session process's
// children and the adapter says which of them are background work
// (REQ-AG-5, ADR-034).
type WorkReporter interface {
	Work(children []Proc) []Task
}

// ShellTasks is the work of a session process whose background commands run
// as `<shell> -c <command>` children: those children, except any whose
// command line mentions exclude (beckon's own hook). The task's ID is the
// pid, its Detail the command.
func ShellTasks(children []Proc, exclude string) []Task {
	var out []Task
	for _, p := range children {
		f := strings.Fields(p.Args)
		if len(f) < 3 || !shells[filepath.Base(f[0])] || !shellC(f[1]) || exclude != "" && strings.Contains(p.Args, exclude) {
			continue
		}
		cmd := strings.TrimSpace(p.Args[strings.Index(p.Args, f[1])+len(f[1]):])
		out = append(out, Task{ID: strconv.Itoa(p.PID), Type: "shell", Detail: cmd, Since: p.Start})
	}
	return out
}

var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "fish": true, "ksh": true,
	"-sh": true, "-bash": true, "-zsh": true}

// shellC reports a shell option word that runs a command string: -c, -lc,
// -ic, -ec and the like.
func shellC(w string) bool {
	return len(w) >= 2 && w[0] == '-' && w[len(w)-1] == 'c' && strings.Trim(w[1:], "lice") == ""
}

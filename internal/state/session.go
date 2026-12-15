// Package state is the session state engine (spec §2). The Engine is pure:
// it folds normalized agent events (Apply), polled observations (Observe,
// Reconcile), liveness (CheckLiveness), seen inputs (Seen) and the passage of
// time (Tick) into per-session states, and reports every transition as a
// Change for the policy (T6) to act on. All time comes in with the inputs;
// the only thing it calls out to is the injected liveness check.
//
// Fold (fold.go) feeds it the spool and Sources (sources.go) the agents'
// polled session sources. The vocabulary below and the state.json schema
// (internal/store) are owned by T4 (ADR-010); changing either needs an ADR.
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// Name is a session state (§2.3).
type Name string

const (
	// Working: a turn is open — generating, running a tool (a foreground
	// shell included), or with paired subagents running.
	Working Name = "working"
	// Blocked: needs the operator; Session.Block says for what.
	Blocked Name = "blocked"
	// Background: the turn is over, shells/subagents/monitors are still in
	// flight, and the agent wakes when they finish. In progress, never
	// waiting or idle (REQ-A-22, REQ-PR-4).
	Background Name = "background"
	// Done: the episode is quiescent and not yet seen.
	Done Name = "done"
	// Idle: quiescent and seen, or seeded idle.
	Idle Name = "idle"
	// Error: the turn ended with an API error, or the process exited
	// unexpectedly.
	Error Name = "error"
	// Exited: the process is gone (clean); kept for ExitedTTL, then dropped.
	Exited Name = "exited"
)

// States lists the vocabulary in the §8 legend order (blocked first).
var States = []Name{Blocked, Error, Done, Working, Background, Idle, Exited}

// Cause says why a Change happened; the policy keys its triggers on it.
type Cause string

const (
	CauseNew       Cause = "new"                // the session was first seen (seeded or by a hook)
	CausePrompt    Cause = "prompt"             // a user-originated prompt opened an episode (and marks it seen)
	CauseTurn      Cause = "turn"               // a turn started inside the open episode (system-originated, or implied)
	CauseBlocked   Cause = "blocked"            // the session started waiting on the operator
	CauseUnblocked Cause = "unblocked"          // the block cleared
	CauseStop      Cause = "stop"               // the turn ended: to background, or done awaiting confirmation
	CauseQuiescent Cause = "quiescent"          // done confirmed (REQ-ST-10): the "finished" trigger
	CauseNoStop    Cause = "ended-without-stop" // a turn closed by the registry, no finished banner (REQ-A-15)
	CauseFailure   Cause = "failure"            // StopFailure
	CauseSeen      Cause = "seen"               // REQ-ST-7
	CauseClear     Cause = "clear"              // /clear: same live session, new session id
	CauseEnd       Cause = "end"                // the session ended cleanly
	CauseCrash     Cause = "crash"              // the process died without ending (REQ-PO-6)
	CauseParked    Cause = "parked"             // a background session's process exited; agent view still lists it
	CauseRegistry  Cause = "registry"           // a registry reading moved the state (REQ-ST-4 registry rows)
	CauseDrop      Cause = "drop"               // an exited session aged out
)

// Change is one transition. From == To for a change that moves no state but
// still matters to the policy: a confirmation, a seen, a /clear.
type Change struct {
	Key   string          `json:"key"`
	At    time.Time       `json:"at"`
	From  Name            `json:"from,omitempty"`
	To    Name            `json:"to"`
	Block agent.BlockKind `json:"block,omitempty"`
	Cause Cause           `json:"cause"`
	// Episode is the episode's duration at CauseQuiescent (REQ-A-21);
	// AfterBackground says it passed through background ("all background
	// work done", REQ-PO-2).
	Episode         time.Duration `json:"episode,omitempty"`
	AfterBackground bool          `json:"after_background,omitempty"`
}

// Session is one live session, as state.json carries it (§3.2).
type Session struct {
	// Key is the live-session key (REQ-A-16); Banner its banner key.
	Key       string            `json:"key"`
	Banner    string            `json:"banner"`
	Agent     string            `json:"agent"`
	ConfigDir string            `json:"config_dir"`
	Profile   string            `json:"profile,omitempty"`
	PID       int               `json:"pid"`
	Start     *time.Time        `json:"start,omitempty"`
	SessionID string            `json:"session,omitempty"`
	Kind      agent.SessionKind `json:"kind"`
	Job       string            `json:"job,omitempty"`
	Cwd       string            `json:"cwd,omitempty"`
	// Name is the agent's display name: shown, never a state source (REQ-A-26).
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`

	State Name `json:"state"`
	// Since is when the state was entered: the event time, or a registry
	// reading's status time (REQ-ST-8).
	Since time.Time `json:"since"`
	// Detail is what a working session is doing ("Bash: make test").
	Detail      string     `json:"detail,omitempty"`
	DetailSince *time.Time `json:"detail_since,omitempty"`
	// Error is the error type (error) or the end reason (exited).
	Error   string   `json:"error,omitempty"`
	Block   *Block   `json:"block,omitempty"`
	Turn    *Turn    `json:"turn,omitempty"`
	Episode *Episode `json:"episode,omitempty"`
	// LastEpisode is the duration of the episode that last went quiescent
	// (REQ-A-21), for the done row's "finished · duration" (§2.3); the
	// next episode clears it.
	LastEpisode time.Duration `json:"last_episode,omitempty"`
	// Subagents are the running, SubagentStart-paired subagents (REQ-A-17).
	Subagents []Subagent `json:"subagents,omitempty"`
	// Tasks are the work in flight at the last Stop; Scheduled that only
	// recurring schedules remained (REQ-A-19).
	Tasks     []agent.Task `json:"tasks,omitempty"`
	Scheduled bool         `json:"scheduled,omitempty"`
	Seen      bool         `json:"seen"`
	// Provisional marks a done awaiting quiescence confirmation since StopAt
	// (REQ-ST-10).
	Provisional bool       `json:"provisional,omitempty"`
	StopAt      *time.Time `json:"stop_at,omitempty"`
	// Hooked says hook events arrived for the session; without them it runs
	// on the registry alone (REQ-A-12).
	Hooked bool `json:"hooked"`
	// Ended is when the process was found gone or the session ended; Parked
	// that a background session's process exited while agent view still
	// lists it (REQ-ST-5).
	Ended  *time.Time `json:"ended,omitempty"`
	Parked bool       `json:"parked,omitempty"`
	// Parent is the attributed parent of a headless session (REQ-A-27).
	Parent   string    `json:"parent,omitempty"`
	Terminal *Terminal `json:"terminal,omitempty"`
	// LastMessage is the agent's last reply, at most 1 KB (§3.2); Needs is
	// agent view's summary for a background session (REQ-D-10).
	LastMessage string `json:"last_message,omitempty"`
	Needs       string `json:"needs,omitempty"`
	// LastEvent is the newest hook event's time; LastReading the newest
	// registry reading's status time. Precedence compares them (REQ-ST-5).
	LastEvent   *time.Time `json:"last_event,omitempty"`
	LastReading *time.Time `json:"last_reading,omitempty"`
	// Threads holds each thread's open tool uses: "" is the main thread,
	// else a subagent id (REQ-A-11, REQ-ST-9).
	Threads map[string]*Thread `json:"threads,omitempty"`
	// IdlePoll is the poll that first read idle while a turn was open
	// (REQ-A-15); BusyAfterStop that the registry read busy after a Stop.
	IdlePoll      *time.Time `json:"idle_poll,omitempty"`
	BusyAfterStop bool       `json:"busy_after_stop,omitempty"`
	// Probe says the session's background work comes from the daemon's
	// process poll, its agent's Stop not reporting it; WorkAt is the last
	// poll's time (REQ-AG-5).
	Probe  bool       `json:"probe,omitempty"`
	WorkAt *time.Time `json:"work_at,omitempty"`
}

// AgentTag is "[<agent id>] " for a session of an agent other than Claude
// Code, which has no registry name to show (REQ-AG-7); "" otherwise.
func (s Session) AgentTag() string {
	if s.Agent == "" || s.Agent == agent.ClaudeCode {
		return ""
	}
	return "[" + s.Agent + "] "
}

// Block is what a blocked session waits for (REQ-A-14, REQ-ST-9).
type Block struct {
	Kind  agent.BlockKind `json:"kind"`
	Since time.Time       `json:"since"`
	// Thread and ToolID bind the block to the tool use it waits on; ToolID
	// is empty when no open tool use matched.
	Thread string `json:"thread,omitempty"`
	ToolID string `json:"tool_id,omitempty"`
	Tool   string `json:"tool,omitempty"`
	// Detail is the command or question, for the banner body.
	Detail string `json:"detail,omitempty"`
	// Registry marks a block derived from a registry reading.
	Registry bool `json:"registry,omitempty"`
}

// Turn is one open turn (REQ-A-13).
type Turn struct {
	ID     string             `json:"id,omitempty"`
	Start  time.Time          `json:"start"`
	Origin agent.PromptOrigin `json:"origin,omitempty"`
}

// Episode runs from a user prompt to quiescence (REQ-ST-3).
type Episode struct {
	Start      time.Time `json:"start"`
	Turns      int       `json:"turns"`
	Background bool      `json:"background,omitempty"`
}

// Subagent is one running subagent and its current tool.
type Subagent struct {
	ID    string    `json:"id"`
	Type  string    `json:"type"`
	Tool  string    `json:"tool,omitempty"`
	Since time.Time `json:"since"`
	// Inferred: its end is not reported; a continuation Stop retires it
	// (REQ-AG-5).
	Inferred bool `json:"inferred,omitempty"`
}

// Thread is one thread's open tool uses, oldest first.
type Thread struct {
	Open []OpenTool `json:"open,omitempty"`
}

// OpenTool is a tool use between its PreToolUse and PostToolUse.
type OpenTool struct {
	ID     string    `json:"id,omitempty"`
	Name   string    `json:"name"`
	Detail string    `json:"detail,omitempty"`
	Since  time.Time `json:"since"`
}

// Terminal is a session's terminal identity as the hook captured it
// (REQ-A-6): the allowlisted terminal environment, the tty and the processes
// above the agent. Background sessions have none (REQ-D-8).
type Terminal struct {
	Env      map[string]string `json:"env,omitempty"`
	TTY      string            `json:"tty,omitempty"`
	Ancestry []spool.Proc      `json:"ancestry,omitempty"`
}

// Health counts the engine's degradations, for doctor (REQ-ST-6, REQ-AR-6).
type Health struct {
	RegistryUnavailable int `json:"registry_unavailable"`
	RegistrySkipped     int `json:"registry_skipped"`
	RegistryUnknown     int `json:"registry_unknown"`
	AgentsFailed        int `json:"agents_failed"`
	SpoolBad            int `json:"spool_bad"`
	SpoolIgnored        int `json:"spool_ignored"`
	EventsApplied       int `json:"events_applied"`
	// RegistryStartMismatch counts the distinct (config dir, pid, start)
	// readings whose start the live pid contradicted, once each per daemon
	// run (REQ-AR-13, ADR-019); always written, additive to schema 1.
	RegistryStartMismatch int `json:"registry_start_mismatch"`
	// WorkFailed counts process polls whose process listing failed
	// (REQ-AG-5); additive to schema 1.
	WorkFailed int `json:"work_failed,omitempty"`
}

// Key is the canonical live-session key, <config dir>:<pid>:<start epoch
// seconds> (REQ-A-16); an unknown start is 0.
func Key(configDir string, pid int, start time.Time) string {
	var sec int64
	if !start.IsZero() {
		sec = start.Unix()
	}
	return fmt.Sprintf("%s:%d:%d", configDir, pid, sec)
}

// TestBannerKey is the key of `notify --test`'s banner for the live session
// with key (or, with no session, for "tty:<tty>"): its own group, so a test
// never replaces the session's real banner, and in the banner-key charset,
// so the click command can carry it (REQ-AR-12, ADR-017).
func TestBannerKey(key string) string { return BannerKey("test:" + key) }

// BannerKey is "beckon." + the first 12 hex digits of SHA-256(key) (S-4).
func BannerKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "beckon." + hex.EncodeToString(sum[:])[:12]
}

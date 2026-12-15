package state

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// Defaults (§2.3, §10).
const (
	DefaultRegistryPoll = 2 * time.Second
	DefaultExitedTTL    = 10 * time.Minute
	// DetailChars bounds the shell command a working detail shows (§2.4).
	DetailChars = 140
	// confirmSlack is REQ-ST-10's "Stop time − 1 s" and "registry_poll + 1 s".
	confirmSlack = time.Second
	// DefaultInferredQuiet is REQ-AG-5's valve: inferred subagents that are
	// all the work left are dropped after this long without a hook event.
	DefaultInferredQuiet = 10 * time.Minute
	// stopMargin is REQ-AG-5's 300 ms: a process that started this close to
	// the Stop, or after it, is not the turn's background work (it is likely
	// another program's hook for the same Stop).
	stopMargin = 300 * time.Millisecond
	// startupGrace: a child that started this soon after the session process
	// is a helper the agent starts with itself (an MCP server run through a
	// shell), not a turn's background work (REQ-AG-5).
	startupGrace = 5 * time.Second
	// probeWait is how many registry polls a provisional done of a probed
	// session waits for a process poll before it confirms anyway (REQ-AG-5).
	probeWait = 3
)

// Options configure an Engine.
type Options struct {
	// RegistryPoll is sources.registry_poll: the idle-reading interval of
	// REQ-A-15 and the confirmation timeout of REQ-ST-10.
	RegistryPoll time.Duration
	// ExitedTTL is how long an exited session stays listed.
	ExitedTTL time.Duration
	// Alive reports whether pid is still the process that started at start
	// (REQ-AR-13; proc.Alive). nil treats every process as alive.
	Alive func(pid int, start time.Time) bool
	// Probed reports an agent whose background work the process poll reads
	// (REQ-AG-5; agent.WorkReporter). nil probes none.
	Probed func(agentID string) bool
	// InferredQuiet is the inferred-subagent valve (DefaultInferredQuiet).
	InferredQuiet time.Duration
}

// Engine is the state engine. It is not safe for concurrent use: the daemon
// is its single writer (REQ-AR-2).
type Engine struct {
	opt      Options
	sessions map[string]*Session
	// parked holds the background sessions agent view still lists without a
	// process, by config dir then session id (REQ-ST-5).
	parked map[string]map[string]bool
	// mismatched holds the (dir, pid, start) keys already counted in
	// Health.RegistryStartMismatch this run; it is never persisted.
	mismatched map[string]bool
	// Health is the degradation count, written to state.json.
	Health Health
}

// New returns an empty engine.
func New(opt Options) *Engine {
	if opt.RegistryPoll <= 0 {
		opt.RegistryPoll = DefaultRegistryPoll
	}
	if opt.ExitedTTL <= 0 {
		opt.ExitedTTL = DefaultExitedTTL
	}
	if opt.InferredQuiet <= 0 {
		opt.InferredQuiet = DefaultInferredQuiet
	}
	return &Engine{opt: opt, sessions: map[string]*Session{}, parked: map[string]map[string]bool{}, mismatched: map[string]bool{}}
}

// Restore returns an engine holding sessions as a snapshot recorded them, so a
// restarted daemon continues from its last durable state instead of from the
// registry alone (REQ-AR-7, ADR-013). The parked set is rebuilt from the
// sessions marked parked; the next complete agents listing refreshes it.
func Restore(opt Options, sessions []Session, health Health) *Engine {
	e := New(opt)
	e.Health = health
	for i := range sessions {
		s := sessions[i]
		if s.Key == "" {
			continue
		}
		e.sessions[s.Key] = &s
		if s.Parked && s.SessionID != "" {
			e.parkedIn(s.ConfigDir)[s.SessionID] = true
		}
	}
	return e
}

// SetRegistryPoll applies a reloaded sources.registry_poll (REQ-CF-3).
func (e *Engine) SetRegistryPoll(d time.Duration) {
	if d > 0 {
		e.opt.RegistryPoll = d
	}
}

// Due is the earliest time Tick has work: a provisional done's confirmation
// timeout (REQ-ST-10) or an exited session's drop. ok is false when nothing
// is pending.
func (e *Engine) Due() (due time.Time, ok bool) {
	note := func(t time.Time) {
		if !ok || t.Before(due) {
			due, ok = t, true
		}
	}
	for _, s := range e.sessions {
		switch {
		case s.State == Done && s.Provisional && s.StopAt != nil && !s.BusyAfterStop:
			note(e.confirmAt(s))
		case s.State == Exited:
			note(s.Since.Add(e.opt.ExitedTTL))
		case s.inferredOnly() && s.LastEvent != nil:
			note(s.LastEvent.Add(e.opt.InferredQuiet))
		}
	}
	return due, ok
}

// Sessions returns every session, ordered by key. The values share their
// nested data with the engine: read them, never write them.
func (e *Engine) Sessions() []Session {
	out := make([]Session, 0, len(e.sessions))
	for _, s := range e.sessions {
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b Session) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

// Session returns one session by key.
func (e *Engine) Session(key string) (Session, bool) {
	s, ok := e.sessions[key]
	if !ok {
		return Session{}, false
	}
	return *s, true
}

func (e *Engine) alive(pid int, start time.Time) bool {
	return e.opt.Alive == nil || e.opt.Alive(pid, start)
}

// contradicts reports whether start is disproved by the live process of pid:
// it runs, but did not start then (REQ-AR-13). A dead pid contradicts
// nothing, so a replayed event of a process gone since still joins its
// session (REQ-AR-7).
func (e *Engine) contradicts(pid int, start time.Time) bool {
	return !start.IsZero() && e.alive(pid, time.Time{}) && !e.alive(pid, start)
}

// mismatch counts a contradicted start once per (dir, pid, start) per run,
// not once per poll of the same record (REQ-ST-6, ADR-019).
func (e *Engine) mismatch(dir string, pid int, start time.Time) {
	if k := Key(dir, pid, start); !e.mismatched[k] {
		e.mismatched[k] = true
		e.Health.RegistryStartMismatch++
	}
}

// lookup finds the session for (dir, pid, start). With start unknown it
// matches the live session of that pid, else an ended one (whose late
// readings are then ignored rather than taken for a new process); a session
// created with an unknown start adopts the start once one is known, unless
// the live process contradicts it (counted, ADR-019).
func (e *Engine) lookup(dir string, pid int, start time.Time) *Session {
	if !start.IsZero() {
		if s := e.sessions[Key(dir, pid, start)]; s != nil {
			return s
		}
	}
	var ended *Session
	for _, s := range e.sorted() {
		if s.ConfigDir != dir || s.PID != pid {
			continue
		}
		if s.Ended != nil {
			if ended == nil || s.Ended.After(*ended.Ended) {
				ended = s
			}
			continue
		}
		if start.IsZero() {
			return s
		}
		if s.Start == nil {
			if e.contradicts(pid, start) {
				e.mismatch(dir, pid, start)
				continue
			}
			delete(e.sessions, s.Key)
			st := start.UTC()
			s.Start, s.Key, s.Banner = &st, Key(dir, pid, start), BannerKey(Key(dir, pid, start))
			e.sessions[s.Key] = s
			return s
		}
	}
	if start.IsZero() {
		return ended
	}
	return nil
}

func (e *Engine) create(agentID, dir string, pid int, start time.Time, kind agent.SessionKind, at time.Time) *Session {
	k := Key(dir, pid, start)
	s := &Session{Key: k, Banner: BannerKey(k), Agent: agentID, ConfigDir: dir, PID: pid, Kind: kind, State: Idle, Since: at, Seen: true,
		Probe: e.opt.Probed != nil && e.opt.Probed(agentID)}
	if s.Kind == "" {
		s.Kind = agent.Interactive
	}
	if !start.IsZero() {
		st := start.UTC()
		s.Start = &st
	}
	e.sessions[k] = s
	return s
}

// changes collects one call's transitions.
type changes []Change

func (c *changes) move(s *Session, to Name, at time.Time, cause Cause) {
	c.emit(s, to, at, cause, false)
}

// emit records a move to state to, or with force a change that moves no
// state but matters to the policy.
func (c *changes) emit(s *Session, to Name, at time.Time, cause Cause, force bool) {
	from := s.State
	var block agent.BlockKind
	if s.Block != nil && to == Blocked {
		block = s.Block.Kind
	}
	if from == to && !force && !(to == Blocked && cause == CauseBlocked) {
		return
	}
	if from != to {
		s.State, s.Since = to, at
		s.IdlePoll = nil
	}
	*c = append(*c, Change{Key: s.Key, At: at, From: from, To: to, Block: block, Cause: cause})
}

// Apply folds one hook event (§2.4). term is the hook's terminal identity
// (nil for none).
func (e *Engine) Apply(ev agent.Event, term *Terminal) []Change {
	var c changes
	at := ev.Time
	if ev.Tool == nil {
		ev.Tool = &agent.ToolUse{} // tool rows read it; an adapter may omit it
	}
	s := e.lookup(ev.Session.ConfigDir, ev.Session.PID, ev.Session.Start)
	if s != nil && s.Ended != nil {
		return nil // a late event for a process already gone
	}
	if s == nil {
		s = e.create(ev.Agent, ev.Session.ConfigDir, ev.Session.PID, ev.Session.Start, ev.SessionKind, at)
		c = append(c, Change{Key: s.Key, At: at, To: s.State, Cause: CauseNew})
	}
	e.Health.EventsApplied++
	s.Hooked = true
	if s.LastEvent == nil || at.After(*s.LastEvent) {
		t := at
		s.LastEvent = &t
	}
	if ev.Session.SessionID != "" && ev.Kind != agent.SessionEnd {
		s.SessionID = ev.Session.SessionID
	}
	if ev.Cwd != "" {
		s.Cwd = ev.Cwd
	}
	if ev.Profile != "" {
		s.Profile = ev.Profile
	}
	if ev.Job != "" {
		s.Job = ev.Job
	}
	if term != nil {
		s.Terminal = term
	}
	// A hook event is newer than any idle reading before it: the idle-poll
	// count restarts (REQ-A-15).
	s.IdlePoll = nil

	switch ev.Kind {
	case agent.SessionStart:
		if ev.StartSource == agent.StartClear {
			e.reset(s)
			s.Error = ""
			c.emit(s, Idle, at, CauseClear, true)
		}
	case agent.UserPromptSubmit:
		e.prompt(s, ev, &c)
	case agent.PreToolUse:
		if !s.subagentAfterStop(ev.Thread) {
			e.ensureTurn(s, ev, &c)
		}
		e.progress(s, ev.Thread, at, &c)
		th := s.thread(ev.Thread)
		th.Open = append(th.Open, OpenTool{ID: ev.Tool.ID, Name: ev.Tool.Name, Detail: ev.Tool.Detail, Since: at})
		if ev.Thread == "" {
			s.Detail, s.DetailSince = workingDetail(ev.Tool), &at
		} else {
			s.subagentTool(ev.Thread, workingDetail(ev.Tool))
		}
	case agent.PostToolUse, agent.PostToolUseFailure:
		e.toolDone(s, ev, &c)
	case agent.PermissionRequest:
		e.ensureTurn(s, ev, &c)
		b := &Block{Kind: ev.Block, Since: at, Thread: ev.Thread, Tool: ev.Tool.Name, Detail: ev.Tool.Detail}
		th := s.thread(ev.Thread)
		for i := len(th.Open) - 1; i >= 0; i-- {
			if th.Open[i].Name == ev.Tool.Name {
				b.ToolID = th.Open[i].ID
				if b.Detail == "" {
					b.Detail = th.Open[i].Detail
				}
				break
			}
		}
		s.Block = b
		c.move(s, Blocked, at, CauseBlocked)
	case agent.Notification:
		switch ev.Notice {
		case agent.NoticeElicitation, agent.NoticeAuthFailure:
			s.Block = &Block{Kind: ev.Block, Since: at, Thread: ev.Thread}
			c.move(s, Blocked, at, CauseBlocked)
		case agent.NoticeElicitationDone:
			if s.Block != nil && s.Block.Kind == agent.BlockElicitation {
				e.unblock(s, at, &c)
			}
		}
	case agent.SubagentStart:
		if ev.Subagent != nil && ev.Subagent.Type != "" && !slices.ContainsFunc(s.Subagents, func(a Subagent) bool { return a.ID == ev.Subagent.ID }) {
			s.Subagents = append(s.Subagents, Subagent{ID: ev.Subagent.ID, Type: ev.Subagent.Type, Since: at, Inferred: ev.Subagent.Inferred})
			// Codex reports the subagent after the Stop of the turn that
			// spawned it: that turn ended with work in flight (ADR-034)
			if s.State == Done && s.Provisional && s.StopAt != nil {
				e.stopped(s, *s.StopAt, &c)
			}
		}
	case agent.SubagentStop:
		if ev.Subagent != nil {
			if i := slices.IndexFunc(s.Subagents, func(a Subagent) bool { return a.ID == ev.Subagent.ID }); i >= 0 {
				s.Subagents = slices.Delete(s.Subagents, i, i+1)
				delete(s.Threads, ev.Subagent.ID)
				if s.State == Background && len(s.Tasks) == 0 && len(s.Subagents) == 0 && s.Turn == nil {
					e.stopped(s, at, &c) // the last background subagent finished
				}
			}
		}
	case agent.Stop:
		if ev.LastMessage != "" {
			s.LastMessage = ev.LastMessage
		}
		// a turn no prompt opened: an inferred subagent's completion woke the
		// agent (REQ-AG-5)
		continuation := s.Turn == nil || s.Turn.Origin == ""
		s.closeTurn()
		s.Tasks, s.Scheduled = ev.Tasks, ev.Scheduled
		if continuation {
			s.retireInferred()
		}
		e.stopped(s, at, &c)
	case agent.Interrupt:
		e.reset(s)
		s.Seen = true // the operator interrupted it: they are there
		c.emit(s, Idle, at, CauseNoStop, true)
	case agent.StopFailure:
		e.reset(s)
		s.Error, s.Seen = ev.Error, false
		c.emit(s, Error, at, CauseFailure, true)
	case agent.SessionEnd:
		if ev.EndReason == "clear" {
			break // the SessionStart(clear) that follows resets the session
		}
		cause := CauseEnd
		if s.Turn != nil {
			cause = CauseNoStop
		}
		e.reset(s)
		s.Error, s.Ended = ev.EndReason, &at
		c.emit(s, Exited, at, cause, true)
	}
	e.attribute(s, term)
	return c
}

// reset closes the turn and the episode with no banner.
func (e *Engine) reset(s *Session) {
	s.closeTurn()
	s.Episode, s.Tasks, s.Scheduled, s.Subagents = nil, nil, false, nil
	s.Provisional, s.StopAt, s.BusyAfterStop = false, nil, false
	s.Threads, s.LastEpisode = nil, 0
}

func (e *Engine) prompt(s *Session, ev agent.Event, c *changes) {
	at := ev.Time
	s.closeTurn()
	s.Tasks, s.Scheduled, s.Provisional, s.StopAt, s.BusyAfterStop = nil, false, false, nil, false
	s.Error = ""
	if ev.Origin == agent.OriginSystem {
		if s.Episode == nil {
			s.Episode = &Episode{Start: at}
		}
		s.Episode.Turns++
		s.Turn = &Turn{ID: ev.Turn, Start: at, Origin: ev.Origin}
		c.emit(s, Working, at, CauseTurn, true)
		return
	}
	s.Episode, s.LastEpisode = &Episode{Start: at, Turns: 1}, 0
	s.Turn = &Turn{ID: ev.Turn, Start: at, Origin: agent.OriginUser}
	s.Seen = true
	c.emit(s, Working, at, CausePrompt, true)
}

// ensureTurn opens a turn for an event that implies one when the prompt that
// opened it was never seen (the daemon started mid-turn).
func (e *Engine) ensureTurn(s *Session, ev agent.Event, c *changes) {
	if s.Turn != nil {
		return
	}
	s.Turn = &Turn{ID: ev.Turn, Start: ev.Time}
	if s.Episode == nil {
		s.Episode = &Episode{Start: ev.Time, Turns: 1}
	}
	s.Provisional, s.StopAt, s.BusyAfterStop = false, nil, false
	c.move(s, Working, ev.Time, CauseTurn)
}

// progress applies REQ-ST-9's last rule: a later event in the blocked thread
// clears the block only when that thread has exactly one open tool use — the
// blocked one. A registry-derived block clears on any later main-thread event.
func (e *Engine) progress(s *Session, thread string, at time.Time, c *changes) {
	b := s.Block
	if b == nil || !at.After(b.Since) {
		return
	}
	if b.Registry {
		if thread == "" {
			e.unblock(s, at, c)
		}
		return
	}
	if b.Thread != thread {
		return
	}
	if s.openUses(thread) == 1 {
		if b.ToolID != "" {
			s.thread(thread).remove(b.ToolID, "")
		}
		e.unblock(s, at, c)
	}
}

// openUses counts a thread's open tool uses, the blocked one included even
// when its tool is one the hooks do not track.
func (s *Session) openUses(thread string) int {
	n := len(s.thread(thread).Open)
	if s.Block != nil && s.Block.Thread == thread && s.Block.ToolID == "" && !s.Block.Registry {
		n++
	}
	return n
}

func (e *Engine) toolDone(s *Session, ev agent.Event, c *changes) {
	at := ev.Time
	th := s.thread(ev.Thread)
	b := s.Block
	matches := b != nil && !b.Registry && b.Thread == ev.Thread && at.After(b.Since) &&
		(b.ToolID != "" && b.ToolID == ev.Tool.ID || b.ToolID == "" && b.Tool == ev.Tool.Name)
	if !matches {
		e.progress(s, ev.Thread, at, c)
	}
	th.remove(ev.Tool.ID, ev.Tool.Name)
	if matches {
		e.unblock(s, at, c)
	}
	if ev.Thread == "" {
		s.Detail, s.DetailSince = "", nil
	} else {
		s.subagentTool(ev.Thread, "")
	}
}

func (e *Engine) unblock(s *Session, at time.Time, c *changes) {
	s.Block = nil
	to := Working
	if s.Turn == nil {
		to = Idle
	}
	c.move(s, to, at, CauseUnblocked)
}

// stopped is the end of a turn: background while work is in flight, else a
// provisional done awaiting confirmation (REQ-A-19, REQ-ST-10).
func (e *Engine) stopped(s *Session, at time.Time, c *changes) {
	if s.Episode == nil {
		s.Episode = &Episode{Start: at, Turns: 1}
	}
	if len(s.Tasks) > 0 || len(s.Subagents) > 0 {
		s.Episode.Background = true
		s.Provisional, s.StopAt = false, nil
		c.emit(s, Background, at, CauseStop, true)
		return
	}
	t := at
	s.Provisional, s.StopAt, s.BusyAfterStop, s.Seen = true, &t, false, false
	c.emit(s, Done, at, CauseStop, true)
}

// subagentAfterStop reports a tool event of a running subagent while no turn
// is open: the subagent works on after the turn that spawned it ended, and
// its tools do not reopen that turn (REQ-AG-5).
func (s *Session) subagentAfterStop(thread string) bool {
	return thread != "" && s.Turn == nil && slices.ContainsFunc(s.Subagents, func(a Subagent) bool { return a.ID == thread })
}

// retireInferred removes the oldest inferred subagent (REQ-AG-5).
func (s *Session) retireInferred() {
	if i := slices.IndexFunc(s.Subagents, func(a Subagent) bool { return a.Inferred }); i >= 0 {
		s.Subagents = slices.Delete(s.Subagents, i, i+1)
	}
}

// inferredOnly reports a background session whose only work left is inferred
// subagents (REQ-AG-5's valve).
func (s *Session) inferredOnly() bool {
	if s.State != Background || len(s.Tasks) > 0 || len(s.Subagents) == 0 {
		return false
	}
	return !slices.ContainsFunc(s.Subagents, func(a Subagent) bool { return !a.Inferred })
}

// confirmAt is when a provisional done may be confirmed: registry_poll + 1 s
// after its Stop (REQ-ST-10), and for a probed session not before a process
// poll after the Stop, or probeWait polls when none comes (REQ-AG-5).
func (e *Engine) confirmAt(s *Session) time.Time {
	at := s.StopAt.Add(e.opt.RegistryPoll + confirmSlack)
	if s.Probe && (s.WorkAt == nil || !s.WorkAt.After(*s.StopAt)) {
		at = s.StopAt.Add(probeWait*e.opt.RegistryPoll + confirmSlack)
	}
	return at
}

// ObserveWork folds one process poll of a probed session (REQ-AG-5): the
// background work running under its process. A provisional done with work
// that started before its Stop goes background; a background session with no
// work, subagent or turn left is done.
func (e *Engine) ObserveWork(key string, tasks []agent.Task, at time.Time) []Change {
	s := e.sessions[key]
	if s == nil || s.Ended != nil || !s.Probe {
		return nil
	}
	var c changes
	t := at
	s.WorkAt = &t
	if s.Start != nil {
		helpers := s.Start.Add(startupGrace)
		tasks = slices.DeleteFunc(slices.Clone(tasks), func(k agent.Task) bool { return !k.Since.IsZero() && k.Since.Before(helpers) })
	}
	switch {
	case s.State == Done && s.Provisional && s.StopAt != nil:
		cut := s.StopAt.Add(-stopMargin)
		var kept []agent.Task
		for _, k := range tasks {
			if !k.Since.IsZero() && k.Since.Before(cut) {
				kept = append(kept, k)
			}
		}
		if len(kept) > 0 {
			s.Tasks = kept
			e.stopped(s, *s.StopAt, &c)
		}
	case s.State == Background:
		s.Tasks = tasks
		if len(tasks) == 0 && len(s.Subagents) == 0 && s.Turn == nil {
			e.stopped(s, at, &c)
		}
	}
	return c
}

// confirm makes a provisional done quiescent: the finished trigger.
func (e *Engine) confirm(s *Session, at time.Time, c *changes) {
	ch := Change{Key: s.Key, At: at, From: Done, To: Done, Cause: CauseQuiescent}
	if s.Episode != nil && s.StopAt != nil {
		ch.Episode, ch.AfterBackground = s.StopAt.Sub(s.Episode.Start), s.Episode.Background
		s.LastEpisode = ch.Episode
	}
	s.Provisional, s.BusyAfterStop, s.Episode = false, false, nil
	*c = append(*c, ch)
}

func (s *Session) closeTurn() {
	s.Turn, s.Block, s.Detail, s.DetailSince, s.IdlePoll = nil, nil, "", nil, nil
	if s.Threads != nil {
		delete(s.Threads, "")
	}
}

func (s *Session) thread(id string) *Thread {
	if s.Threads == nil {
		s.Threads = map[string]*Thread{}
	}
	t := s.Threads[id]
	if t == nil {
		t = &Thread{}
		s.Threads[id] = t
	}
	return t
}

// remove drops the open tool use with this id, or with no id the newest one
// of this name.
func (t *Thread) remove(id, name string) {
	for i := len(t.Open) - 1; i >= 0; i-- {
		if id != "" && t.Open[i].ID == id || id == "" && t.Open[i].Name == name {
			t.Open = slices.Delete(t.Open, i, i+1)
			return
		}
	}
}

func (s *Session) subagentTool(id, detail string) {
	for i := range s.Subagents {
		if s.Subagents[i].ID == id {
			s.Subagents[i].Tool = detail
		}
	}
}

// workingDetail is §2.4's "tool (+ Bash command, truncated to 140 chars)".
func workingDetail(t *agent.ToolUse) string {
	if t == nil {
		return ""
	}
	if t.Name == "Bash" && t.Detail != "" {
		return t.Name + ": " + truncateRunes(t.Detail, DetailChars)
	}
	return t.Name
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// Observe folds one registry reading polled at time at (§2.4 registry rows,
// REQ-ST-5, REQ-ST-8, REQ-ST-10). A reading for a process that is gone never
// creates a session (the registry keeps a killed process's file, note 08 F6).
// A reading whose start the live pid contradicts is counted and dropped,
// unless it names the pid's session by its session id: then its status
// applies and its start is not adopted (ADR-019).
func (e *Engine) Observe(o agent.Observation, at time.Time) []Change {
	if o.Source == agent.FromAgents {
		return e.Reconcile(o.Session.ConfigDir, []agent.Observation{o}, at, false)
	}
	var c changes
	if o.Unknown {
		e.Health.RegistryUnknown++
	}
	var s *Session
	if dir, pid, start := o.Session.ConfigDir, o.Session.PID, o.Session.Start; !start.IsZero() &&
		e.sessions[Key(dir, pid, start)] == nil && e.contradicts(pid, start) {
		e.mismatch(dir, pid, start)
		if s = e.lookup(dir, pid, time.Time{}); s == nil || o.Session.SessionID == "" || s.SessionID != o.Session.SessionID {
			return nil
		}
	} else {
		s = e.lookup(dir, pid, start)
	}
	if s == nil {
		if !e.alive(o.Session.PID, o.Session.Start) {
			return nil
		}
		s = e.seed(o, at, &c)
	}
	if s.Ended != nil {
		return c
	}
	e.refresh(s, o)
	upd := o.UpdatedAt
	if s.State == Done && s.Provisional && s.StopAt != nil && !upd.IsZero() && !upd.Before(s.StopAt.Add(-confirmSlack)) {
		switch o.Status {
		case agent.StatusIdle:
			e.confirm(s, at, &c)
		case agent.StatusShell:
			s.Provisional, s.StopAt = false, nil
			if s.Episode != nil {
				s.Episode.Background = true
			}
			c.move(s, Background, upd, CauseRegistry)
		case agent.StatusBusy:
			s.BusyAfterStop = upd.After(*s.StopAt)
		}
		e.noteReading(s, upd)
		return c
	}
	// Precedence: a reading counts only when it is newer than the newest
	// hook event; a hook event wins a tie (REQ-ST-5).
	if upd.IsZero() || s.LastEvent != nil && !upd.After(*s.LastEvent) {
		if o.Status != agent.StatusIdle {
			s.IdlePoll = nil
		}
		return c
	}
	e.noteReading(s, upd)
	if o.Status != agent.StatusIdle {
		s.IdlePoll = nil
	}
	switch o.Status {
	case agent.StatusIdle:
		if s.State != Working && s.State != Blocked && s.State != Background {
			break
		}
		if s.IdlePoll == nil {
			t := at
			s.IdlePoll = &t
			break
		}
		if at.Sub(*s.IdlePoll) < e.opt.RegistryPoll {
			break
		}
		cause := CauseRegistry
		if s.Turn != nil || s.State != Background {
			cause = CauseNoStop
		}
		e.reset(s)
		c.move(s, Idle, upd, cause)
	case agent.StatusWaiting:
		if s.Block == nil || s.Block.Registry && s.Block.Kind != o.Block {
			s.Block = &Block{Kind: o.Block, Since: upd, Registry: true}
			c.move(s, Blocked, upd, CauseBlocked)
		}
	case agent.StatusShell:
		if s.State != Background {
			s.closeTurn()
			if s.Episode == nil {
				s.Episode = &Episode{Start: upd, Turns: 1}
			}
			s.Episode.Background = true
			s.Provisional, s.StopAt = false, nil
			c.move(s, Background, upd, CauseRegistry)
		}
	case agent.StatusBusy:
		switch {
		case s.State == Blocked && s.Block != nil && upd.After(s.Block.Since):
			if !s.Hooked && s.Turn == nil {
				s.Turn = &Turn{Start: upd} // registry-only: busy is a turn
			}
			e.unblock(s, upd, &c)
		case !s.Hooked && s.State != Working && s.State != Blocked:
			s.Turn = &Turn{Start: upd}
			if s.Episode == nil {
				s.Episode = &Episode{Start: upd, Turns: 1}
			}
			c.move(s, Working, upd, CauseRegistry)
		}
	}
	return c
}

func (e *Engine) noteReading(s *Session, upd time.Time) {
	if !upd.IsZero() && (s.LastReading == nil || upd.After(*s.LastReading)) {
		t := upd
		s.LastReading = &t
	}
}

// seed creates a session from a polled reading (REQ-A-10, REQ-A-12).
func (e *Engine) seed(o agent.Observation, at time.Time, c *changes) *Session {
	since := o.UpdatedAt
	if since.IsZero() {
		since = at
	}
	s := e.create(o.Agent, o.Session.ConfigDir, o.Session.PID, o.Session.Start, o.SessionKind, since)
	s.SessionID = o.Session.SessionID
	switch o.Status {
	case agent.StatusBusy:
		s.State, s.Turn, s.Episode = Working, &Turn{Start: since}, &Episode{Start: since, Turns: 1}
	case agent.StatusWaiting:
		s.State, s.Block = Blocked, &Block{Kind: o.Block, Since: since, Registry: true}
		s.Turn, s.Episode = &Turn{Start: since}, &Episode{Start: since, Turns: 1}
	case agent.StatusShell:
		s.State, s.Episode = Background, &Episode{Start: since, Turns: 1, Background: true}
	}
	if o.Source == agent.FromRegistry {
		e.noteReading(s, o.UpdatedAt)
	}
	ch := Change{Key: s.Key, At: since, To: s.State, Cause: CauseNew}
	if s.Block != nil {
		ch.Block = s.Block.Kind
	}
	*c = append(*c, ch)
	e.attribute(s, nil)
	return s
}

func (e *Engine) refresh(s *Session, o agent.Observation) {
	if o.Name != "" {
		s.Name = o.Name
	}
	if o.Version != "" {
		s.Version = o.Version
	}
	if o.Job != "" {
		s.Job = o.Job
	}
	if o.Profile != "" && s.Profile == "" {
		s.Profile = o.Profile
	}
	if o.Needs != "" {
		s.Needs = o.Needs
	}
	if s.Cwd == "" {
		s.Cwd = o.Cwd
	}
	if !s.Hooked && o.Session.SessionID != "" {
		s.SessionID = o.Session.SessionID
	}
}

// Reconcile folds one `agents --json` listing of config dir dir (REQ-A-5).
// Its readings carry no status time, so they seed sessions the engine does
// not know and refresh names, but move no state of a known session
// (REQ-ST-5). With complete set, the listing is the dir's whole list: a
// parked session it no longer names has exited.
func (e *Engine) Reconcile(dir string, obs []agent.Observation, at time.Time, complete bool) []Change {
	var c changes
	parked := map[string]bool{}
	for _, o := range obs {
		o.Session.ConfigDir = dir
		if o.Unknown {
			e.Health.RegistryUnknown++
		}
		if o.Session.PID <= 0 || !e.alive(o.Session.PID, o.Session.Start) {
			if o.Session.SessionID != "" {
				parked[o.Session.SessionID] = true
			}
			continue
		}
		s := e.lookup(dir, o.Session.PID, o.Session.Start)
		if s == nil {
			o.UpdatedAt = time.Time{}
			s = e.seed(o, at, &c)
		}
		e.refresh(s, o)
	}
	if !complete {
		for id := range parked {
			e.parkedIn(dir)[id] = true
		}
		return c
	}
	e.parked[dir] = parked
	for _, s := range e.sorted() {
		if s.ConfigDir == dir && s.Parked && !parked[s.SessionID] {
			s.Parked = false
			c.emit(s, Exited, at, CauseEnd, true)
		}
	}
	return c
}

func (e *Engine) parkedIn(dir string) map[string]bool {
	if e.parked[dir] == nil {
		e.parked[dir] = map[string]bool{}
	}
	return e.parked[dir]
}

// CheckLiveness checks every live session's process (REQ-AR-13). A process
// gone without a SessionEnd is an unexpected exit (REQ-PO-6), unless it is a
// background session agent view still lists (parked).
func (e *Engine) CheckLiveness(at time.Time) []Change {
	var c changes
	for _, s := range e.sorted() {
		if s.Ended != nil || s.PID <= 0 {
			continue
		}
		var start time.Time
		if s.Start != nil {
			start = *s.Start
		}
		if e.alive(s.PID, start) {
			continue
		}
		t := at
		s.Ended = &t
		if s.Kind == agent.Background && e.parked[s.ConfigDir][s.SessionID] {
			s.Parked = true
			if s.Turn != nil {
				e.reset(s)
				c.move(s, Idle, at, CauseNoStop)
			}
			c.emit(s, s.State, at, CauseParked, true)
			continue
		}
		e.reset(s)
		s.Error, s.Seen = "exited unexpectedly", false
		c.emit(s, Error, at, CauseCrash, true)
	}
	return c
}

// SeenCause names the input that saw a session (REQ-ST-7).
type SeenCause string

const (
	SeenClick    SeenCause = "click"    // its banner was clicked
	SeenFocus    SeenCause = "focus"    // claude-beckon focus targeted it
	SeenPresence SeenCause = "presence" // the presence check saw its pane focused
)

// Seen marks a session seen (REQ-ST-7): done and error become idle (exited
// for a process that is gone), and the Change tells the policy to remove
// its banner. A user prompt marks a session seen inside Apply.
func (e *Engine) Seen(key string, at time.Time, _ SeenCause) []Change {
	s := e.sessions[key]
	if s == nil {
		return nil
	}
	var c changes
	s.Seen = true
	to := s.State
	if s.State == Done || s.State == Error {
		to = Idle
		if s.Ended != nil && !s.Parked {
			to = Exited
		}
		s.Provisional, s.StopAt, s.BusyAfterStop, s.Episode = false, nil, false, nil
	}
	c.emit(s, to, at, CauseSeen, true)
	return c
}

// Tick advances time: a provisional done whose registry never moved is
// confirmed registry_poll + 1 s after its Stop (REQ-ST-10), and exited
// sessions older than ExitedTTL are dropped.
func (e *Engine) Tick(now time.Time) []Change {
	var c changes
	for _, s := range e.sorted() {
		switch {
		case s.State == Done && s.Provisional && s.StopAt != nil && !s.BusyAfterStop && !now.Before(e.confirmAt(s)):
			e.confirm(s, now, &c)
		case s.inferredOnly() && s.LastEvent != nil && !now.Before(s.LastEvent.Add(e.opt.InferredQuiet)):
			s.Subagents = nil // REQ-AG-5's valve: a miscount delays the banner, never loses it
			e.stopped(s, now, &c)
		case s.State == Exited && !now.Before(s.Since.Add(e.opt.ExitedTTL)):
			delete(e.sessions, s.Key)
			c = append(c, Change{Key: s.Key, At: now, From: Exited, Cause: CauseDrop})
		}
	}
	return c
}

func (e *Engine) sorted() []*Session {
	out := make([]*Session, 0, len(e.sessions))
	for _, s := range e.sessions {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b *Session) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

// attribute links a headless session to its parent (REQ-A-27): a live session
// (of any kind: a headless driver can start headless children) whose process
// is among the headless one's ancestors, else the only live
// session with an in-flight background task whose command names the headless
// session's cwd or a path inside it. The parent's state never depends on it.
func (e *Engine) attribute(s *Session, term *Terminal) {
	if s.Kind != agent.Headless || s.Parent != "" {
		return
	}
	if term != nil {
		for _, a := range term.Ancestry {
			for _, p := range e.sorted() {
				if p != s && p.PID == a.PID && p.Ended == nil {
					s.Parent = p.Key
					return
				}
			}
		}
	}
	if s.Cwd == "" {
		return
	}
	var match string
	for _, p := range e.sorted() {
		if p == s || p.Ended != nil {
			continue
		}
		if slices.ContainsFunc(p.Tasks, func(t agent.Task) bool { return mentionsPath(t.Detail, s.Cwd) }) {
			if match != "" {
				return // ambiguous: stay unattributed
			}
			match = p.Key
		}
	}
	s.Parent = match
}

// mentionsPath reports whether cmd names dir or a path inside it, as a whole
// path (so /a/b does not match /a/bc).
func mentionsPath(cmd, dir string) bool {
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		return false
	}
	for i := 0; ; {
		j := strings.Index(cmd[i:], dir)
		if j < 0 {
			return false
		}
		j += i
		end := j + len(dir)
		before := j == 0 || strings.ContainsRune(" \t\n\"'=(:;", rune(cmd[j-1]))
		after := end == len(cmd) || strings.ContainsRune("/ \t\n\"');&|", rune(cmd[end]))
		if before && after {
			return true
		}
		i = j + 1
	}
}

package state

import (
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// harness drives one session of an engine with a virtual clock.
type harness struct {
	t     *testing.T
	e     *Engine
	now   time.Time
	dead  map[int]bool
	pid   int
	start time.Time
	dir   string
	kind  agent.SessionKind
	all   []Change
}

var t0 = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func newHarness(t *testing.T) *harness {
	h := &harness{t: t, now: t0, dead: map[int]bool{}, pid: 100, start: t0.Add(-time.Hour), dir: "/h/.claude", kind: agent.Interactive}
	h.e = New(Options{Alive: func(pid int, _ time.Time) bool { return !h.dead[pid] }})
	return h
}

func (h *harness) wait(d time.Duration) *harness { h.now = h.now.Add(d); return h }

func (h *harness) key() string { return Key(h.dir, h.pid, h.start) }

func (h *harness) s() Session {
	h.t.Helper()
	s, ok := h.e.Session(h.key())
	if !ok {
		h.t.Fatalf("no session %s", h.key())
	}
	return s
}

// ev applies one hook event at the current time.
func (h *harness) ev(k agent.EventKind, mod ...func(*agent.Event)) []Change {
	h.t.Helper()
	e := agent.Event{Kind: k, Agent: "test", Time: h.now, SessionKind: h.kind,
		Session: agent.SessionRef{ConfigDir: h.dir, PID: h.pid, Start: h.start, SessionID: "s1"}}
	for _, m := range mod {
		m(&e)
	}
	cs := h.e.Apply(e, nil)
	h.all = append(h.all, cs...)
	return cs
}

// reg applies one registry reading whose status changed `ago` before now.
func (h *harness) reg(st agent.SessionStatus, ago time.Duration, mod ...func(*agent.Observation)) []Change {
	o := agent.Observation{Agent: "test", Source: agent.FromRegistry, Status: st, UpdatedAt: h.now.Add(-ago),
		Session: agent.SessionRef{ConfigDir: h.dir, PID: h.pid, Start: h.start}, SessionKind: h.kind}
	for _, m := range mod {
		m(&o)
	}
	cs := h.e.Observe(o, h.now)
	h.all = append(h.all, cs...)
	return cs
}

func (h *harness) want(name Name, block agent.BlockKind) {
	h.t.Helper()
	s := h.s()
	got := agent.BlockKind("")
	if s.Block != nil {
		got = s.Block.Kind
	}
	if s.State != name || got != block {
		h.t.Fatalf("state %s:%s, want %s:%s", s.State, got, name, block)
	}
}

func tool(name, id, detail string) func(*agent.Event) {
	return func(e *agent.Event) { e.Tool = &agent.ToolUse{Name: name, ID: id, Detail: detail} }
}

func block(k agent.BlockKind) func(*agent.Event) { return func(e *agent.Event) { e.Block = k } }

func thread(id string) func(*agent.Event) { return func(e *agent.Event) { e.Thread = id } }

func prompt(o agent.PromptOrigin) func(*agent.Event) { return func(e *agent.Event) { e.Origin = o } }

func (h *harness) startTurn() {
	h.ev(agent.SessionStart, func(e *agent.Event) { e.StartSource = agent.StartStartup })
	h.wait(time.Second).ev(agent.UserPromptSubmit, prompt(agent.OriginUser))
}

func causes(cs []Change) []Cause {
	var out []Cause
	for _, c := range cs {
		out = append(out, c.Cause)
	}
	return out
}

func hasCause(cs []Change, c Cause) bool {
	for _, x := range cs {
		if x.Cause == c {
			return true
		}
	}
	return false
}

func TestKeyAndBannerKey(t *testing.T) {
	start := time.Unix(1796832007, 944e6)
	k := Key("/Users/u/.claude-episteme", 19315, start)
	if k != "/Users/u/.claude-episteme:19315:1796832007" {
		t.Errorf("key %q", k)
	}
	b := BannerKey(k)
	if !strings.HasPrefix(b, "beckon.") || len(b) != len("beckon.")+12 || strings.Trim(b[7:], "0123456789abcdef") != "" {
		t.Errorf("banner key %q is not beckon.<12 hex>", b)
	}
	if BannerKey(k) != b || BannerKey(k+"x") == b {
		t.Error("banner key is not a function of the key")
	}
	if Key("/d", 1, time.Time{}) != "/d:1:0" {
		t.Error("unknown start is not 0")
	}
}

func TestSessionStartAndKind(t *testing.T) {
	h := newHarness(t)
	cs := h.ev(agent.SessionStart, func(e *agent.Event) { e.StartSource = agent.StartStartup })
	h.want(Idle, "")
	if len(cs) != 1 || cs[0].Cause != CauseNew {
		t.Errorf("changes %v", causes(cs))
	}
	// REQ-ST-1: the kind never changes for a key.
	h.kind = agent.Headless
	h.ev(agent.UserPromptSubmit, prompt(agent.OriginUser))
	if h.s().Kind != agent.Interactive {
		t.Errorf("kind changed to %s", h.s().Kind)
	}
	// resume / compact keep the state and take the new session id.
	h.ev(agent.SessionStart, func(e *agent.Event) { e.StartSource = agent.StartCompact; e.Session.SessionID = "s2" })
	h.want(Working, "")
	if h.s().SessionID != "s2" {
		t.Errorf("session id %q", h.s().SessionID)
	}
}

func TestSessionStartUsesRegistrySeed(t *testing.T) {
	h := newHarness(t)
	h.reg(agent.StatusBusy, time.Second)
	h.want(Working, "")
	h.ev(agent.SessionStart, func(e *agent.Event) { e.StartSource = agent.StartResume })
	h.want(Working, "")
}

func TestPromptsAndEpisodes(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.want(Working, "")
	ep := h.s().Episode.Start
	h.wait(time.Second).ev(agent.Stop, func(e *agent.Event) { e.Tasks = []agent.Task{{ID: "b1", Type: "shell", Detail: "sleep 9"}} })
	h.want(Background, "")
	// REQ-A-20: a system-originated prompt continues the episode.
	h.wait(time.Minute)
	cs := h.ev(agent.UserPromptSubmit, prompt(agent.OriginSystem))
	h.want(Working, "")
	if s := h.s(); !s.Episode.Start.Equal(ep) || s.Episode.Turns != 2 || cs[0].Cause != CauseTurn {
		t.Errorf("episode %+v, cause %v", s.Episode, causes(cs))
	}
	h.wait(time.Second).ev(agent.Stop)
	h.want(Done, "")
	if h.s().Seen {
		t.Error("done is seen")
	}
	// A user prompt closes the episode with no banner, opens a new one and marks the session seen.
	h.wait(time.Second)
	cs = h.ev(agent.UserPromptSubmit, prompt(agent.OriginUser))
	if s := h.s(); !s.Seen || !s.Episode.Start.Equal(h.now) || hasCause(cs, CauseQuiescent) || cs[0].Cause != CausePrompt {
		t.Errorf("after user prompt: seen %v episode %+v causes %v", s.Seen, s.Episode, causes(cs))
	}
}

func TestSystemPromptOpensEpisodeWhenNone(t *testing.T) {
	h := newHarness(t)
	h.ev(agent.SessionStart)
	h.ev(agent.UserPromptSubmit, prompt(agent.OriginSystem))
	if s := h.s(); s.Episode == nil || s.State != Working || s.Seen != true {
		t.Errorf("%+v", s)
	}
}

func TestToolDetail(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	long := strings.Repeat("é", 300)
	h.ev(agent.PreToolUse, tool("Bash", "t1", long))
	d := h.s().Detail
	if !strings.HasPrefix(d, "Bash: ") || len([]rune(d)) != len("Bash: ")+DetailChars {
		t.Errorf("detail %q (%d runes)", d, len([]rune(d)))
	}
	h.ev(agent.PostToolUse, tool("Bash", "t1", ""))
	if h.s().Detail != "" {
		t.Errorf("detail after the tool: %q", h.s().Detail)
	}
	h.ev(agent.PreToolUse, tool("Agent", "t2", "explore"))
	if h.s().Detail != "Agent" {
		t.Errorf("detail %q", h.s().Detail)
	}
}

// REQ-A-11, REQ-A-17.
func TestSubagents(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.SubagentStart, func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "", Type: ""} })
	h.ev(agent.SubagentStop, func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "hidden", Type: ""} })
	if n := len(h.s().Subagents); n != 0 {
		t.Fatalf("%d subagents from an empty-type start / unpaired stop", n)
	}
	h.ev(agent.SubagentStart, thread("a1"), func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "a1", Type: "general-purpose"} })
	h.ev(agent.PreToolUse, thread("a1"), tool("Bash", "x", "ls"))
	if s := h.s(); s.Detail != "" || len(s.Subagents) != 1 || s.Subagents[0].Tool != "Bash: ls" {
		t.Errorf("subagent tool leaked to the main detail: %q / %+v", s.Detail, s.Subagents)
	}
	// A Stop with a paired subagent still running is not quiescent (REQ-A-19).
	h.ev(agent.Stop)
	h.want(Background, "")
	h.wait(time.Second)
	h.ev(agent.SubagentStop, thread("a1"), func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "a1", Type: "general-purpose"} })
	h.want(Done, "")
}

func TestPermissionKindsAndMatchingClose(t *testing.T) {
	for _, post := range []agent.EventKind{agent.PostToolUse, agent.PostToolUseFailure} {
		for _, k := range []agent.BlockKind{agent.BlockPermission, agent.BlockQuestion, agent.BlockPlan} {
			h := newHarness(t)
			h.startTurn()
			h.ev(agent.PreToolUse, tool("T", "u1", "q?"))
			cs := h.ev(agent.PermissionRequest, tool("T", "", ""), block(k))
			h.want(Blocked, k)
			if s := h.s(); s.Block.ToolID != "u1" || s.Block.Detail != "q?" || cs[0].Block != k {
				t.Errorf("block %+v not bound to the open tool use", s.Block)
			}
			h.ev(agent.Notification, func(e *agent.Event) { e.Notice = agent.NoticeInfo })
			h.want(Blocked, k) // the 6 s permission_prompt notification is not progress
			h.wait(time.Second).ev(post, tool("T", "u1", ""))
			h.want(Working, "")
		}
	}
}

// AC 2 (REQ-ST-9): with parallel open tool uses, unrelated completions and
// later events never clear the block; its own completion does.
func TestParallelToolsNeverClearUnrelatedBlock(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.PreToolUse, tool("Bash", "A", "make a"))
	h.ev(agent.PreToolUse, tool("Bash", "B", "make b"))
	h.ev(agent.PreToolUse, tool("Agent", "C", "explore"))
	h.wait(50 * time.Millisecond)
	h.ev(agent.PermissionRequest, tool("Bash", "", "make b"), block(agent.BlockPermission))
	if b := h.s().Block; b.ToolID != "B" {
		t.Fatalf("bound to %q, want the most recent open Bash (B)", b.ToolID)
	}
	// Each step happens while another tool use is still open beside B.
	for _, step := range []func(){
		func() { h.ev(agent.PreToolUse, tool("Bash", "D", "make d")) },
		func() { h.ev(agent.PostToolUse, tool("Bash", "A", "")) },
		func() { h.ev(agent.PostToolUse, tool("Bash", "D", "")) },
		func() { h.ev(agent.PostToolUseFailure, tool("Agent", "C", "")) },
		func() { h.ev(agent.SubagentStop, func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "zz"} }) },
		func() { h.ev(agent.Notification, func(e *agent.Event) { e.Notice = agent.NoticeInfo }) },
		func() { h.reg(agent.StatusBusy, 10*time.Second) }, // older than the block
	} {
		h.wait(100 * time.Millisecond)
		step()
		h.want(Blocked, agent.BlockPermission)
	}
	h.wait(time.Second).ev(agent.PostToolUse, tool("Bash", "B", ""))
	h.want(Working, "")
}

// REQ-ST-9 bullets 2 and 3.
func TestUnblockByRegistryBusyOrSoleOpenUse(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.PreToolUse, tool("Bash", "A", "x"))
	h.ev(agent.PreToolUse, tool("Bash", "B", "y"))
	h.ev(agent.PermissionRequest, tool("Bash", "", ""), block(agent.BlockPermission))
	h.wait(2 * time.Second)
	h.reg(agent.StatusBusy, time.Second) // newer than the block
	h.want(Working, "")

	// A permission for a tool the hooks do not track (no PreToolUse): the
	// thread's only open use is the blocked one, so a later event clears it.
	h = newHarness(t)
	h.startTurn()
	h.ev(agent.PermissionRequest, tool("Edit", "", "/x"), block(agent.BlockPermission))
	h.want(Blocked, agent.BlockPermission)
	h.wait(time.Second).ev(agent.PreToolUse, tool("Bash", "Z", "ls"))
	h.want(Working, "")
}

func TestNotificationRows(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.Notification, func(e *agent.Event) { e.Notice = agent.NoticeElicitation; e.Block = agent.BlockElicitation })
	h.want(Blocked, agent.BlockElicitation)
	h.wait(time.Second).ev(agent.Notification, func(e *agent.Event) { e.Notice = agent.NoticeElicitationDone })
	h.want(Working, "")
	h.ev(agent.Notification, func(e *agent.Event) { e.Notice = agent.NoticeElicitation; e.Block = agent.BlockElicitation })
	h.wait(time.Second).ev(agent.PreToolUse, tool("Bash", "q", "ls")) // a later thread event
	h.want(Working, "")
	h.ev(agent.Notification, func(e *agent.Event) { e.Notice = agent.NoticeAuthFailure; e.Block = agent.BlockAuth })
	h.want(Blocked, agent.BlockAuth)
	h = newHarness(t)
	h.startTurn()
	if cs := h.ev(agent.Notification, func(e *agent.Event) { e.Notice = agent.NoticeInfo }); len(cs) != 0 {
		t.Errorf("an info notification moved state: %v", causes(cs))
	}
}

func TestStopRows(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.Stop, func(e *agent.Event) { e.Scheduled = true; e.LastMessage = "all good" })
	if s := h.s(); s.State != Done || !s.Provisional || !s.Scheduled || s.LastMessage != "all good" {
		t.Errorf("crons-only stop: %+v", s)
	}
	h.startTurn()
	h.ev(agent.StopFailure, func(e *agent.Event) { e.Error = "rate_limit" })
	if s := h.s(); s.State != Error || s.Error != "rate_limit" || s.Episode != nil || s.Turn != nil {
		t.Errorf("stop failure: %+v", s)
	}
}

func TestSessionEndAndClear(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	cs := h.ev(agent.SessionEnd, func(e *agent.Event) { e.EndReason = "clear" })
	if len(cs) != 0 {
		t.Errorf("SessionEnd(clear) moved state: %v", causes(cs))
	}
	cs = h.ev(agent.SessionStart, func(e *agent.Event) { e.StartSource = agent.StartClear; e.Session.SessionID = "s9" })
	if s := h.s(); s.State != Idle || s.SessionID != "s9" || s.Episode != nil || len(cs) != 1 || cs[0].Cause != CauseClear {
		t.Errorf("clear: %+v %v", s, causes(cs))
	}
	cs = h.ev(agent.SessionEnd, func(e *agent.Event) { e.EndReason = "prompt_input_exit" })
	if s := h.s(); s.State != Exited || s.Error != "prompt_input_exit" || s.Ended == nil || cs[0].Cause != CauseEnd {
		t.Errorf("end: %+v", s)
	}
	if cs := h.ev(agent.UserPromptSubmit); cs != nil {
		t.Error("an event after the end moved the exited session")
	}
	// exited is kept for ExitedTTL, then dropped.
	h.wait(DefaultExitedTTL - time.Second)
	h.e.Tick(h.now)
	h.s()
	h.wait(time.Second)
	if cs := h.e.Tick(h.now); len(cs) != 1 || cs[0].Cause != CauseDrop {
		t.Errorf("drop: %v", causes(cs))
	}
	if _, ok := h.e.Session(h.key()); ok {
		t.Error("exited session still listed after the TTL")
	}
}

// REQ-A-15: two idle polls >= registry_poll apart close a turn hooks left open.
func TestRegistryIdleClosesOpenTurn(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.PreToolUse, tool("Bash", "x", "sleep 99"))
	h.wait(5 * time.Second)
	h.reg(agent.StatusIdle, time.Second)
	h.wait(time.Second).reg(agent.StatusIdle, 2*time.Second) // 1 s later: not yet
	h.want(Working, "")
	cs := h.wait(time.Second).reg(agent.StatusIdle, 3*time.Second)
	h.want(Idle, "")
	if len(cs) != 1 || cs[0].Cause != CauseNoStop || !cs[0].At.Equal(h.now.Add(-3*time.Second)) {
		t.Errorf("close: %+v (entry time must be the status time, REQ-ST-8)", cs)
	}
	// A hook event between the polls restarts the count.
	h.startTurn()
	h.wait(3*time.Second).reg(agent.StatusIdle, time.Second)
	h.wait(time.Second).ev(agent.PreToolUse, tool("Bash", "y", "ls"))
	h.wait(time.Second).reg(agent.StatusIdle, 500*time.Millisecond)
	h.wait(time.Second).reg(agent.StatusIdle, 1500*time.Millisecond)
	h.want(Working, "")
	h.wait(time.Second).reg(agent.StatusIdle, 2500*time.Millisecond)
	h.want(Idle, "")
}

func TestRegistryPrecedence(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	// A reading at the same instant as the newest hook event loses the tie.
	h.reg(agent.StatusShell, 0)
	h.want(Working, "")
	h.reg(agent.StatusWaiting, 2*time.Second, func(o *agent.Observation) { o.Block = agent.BlockDialog })
	h.want(Working, "")
	h.wait(time.Second).reg(agent.StatusWaiting, 0, func(o *agent.Observation) { o.Block = agent.BlockDialog })
	h.want(Blocked, agent.BlockDialog)
	if b := h.s().Block; !b.Registry || !b.Since.Equal(h.now) {
		t.Errorf("registry block %+v", b)
	}
	h.wait(time.Second).reg(agent.StatusWaiting, 0, func(o *agent.Observation) { o.Block = agent.BlockQuestion })
	h.want(Blocked, agent.BlockQuestion)
	h.wait(time.Second).ev(agent.PreToolUse, tool("Bash", "q", "ls")) // any later main-thread event
	h.want(Working, "")
	h.wait(time.Second).reg(agent.StatusShell, 0)
	h.want(Background, "")
}

func TestRegistryWaitingNeverOverridesHookBlock(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.PreToolUse, tool("AskUserQuestion", "q", "tea?"))
	h.ev(agent.PermissionRequest, tool("AskUserQuestion", "", ""), block(agent.BlockQuestion))
	h.wait(time.Second).reg(agent.StatusWaiting, 0, func(o *agent.Observation) { o.Block = agent.BlockPermission })
	h.want(Blocked, agent.BlockQuestion)
}

// REQ-ST-10.
func TestQuiescenceConfirmation(t *testing.T) {
	stop := func() *harness {
		h := newHarness(t)
		h.startTurn()
		h.wait(time.Minute).ev(agent.Stop)
		h.want(Done, "")
		return h
	}
	h := stop()
	if cs := h.wait(time.Second).reg(agent.StatusIdle, 2500*time.Millisecond); hasCause(cs, CauseQuiescent) {
		t.Error("a reading older than Stop − 1 s confirmed")
	}
	cs := h.wait(time.Second).reg(agent.StatusIdle, 2500*time.Millisecond) // 0.5 s before the Stop: within the slack
	if !hasCause(cs, CauseQuiescent) || cs[0].Episode != time.Minute || cs[0].AfterBackground {
		t.Errorf("idle reading did not confirm: %+v", cs)
	}
	if cs := h.wait(10 * time.Second).e.Tick(h.now); len(cs) != 0 {
		t.Error("confirmed twice")
	}

	h = stop()
	if cs := h.wait(DefaultRegistryPoll).e.Tick(h.now); len(cs) != 0 {
		t.Error("confirmed before registry_poll + 1 s")
	}
	if cs := h.wait(time.Second).e.Tick(h.now); !hasCause(cs, CauseQuiescent) {
		t.Error("not confirmed at registry_poll + 1 s with the registry still")
	}

	h = stop()
	cs = h.wait(500*time.Millisecond).reg(agent.StatusShell, 0)
	h.want(Background, "")
	if hasCause(cs, CauseQuiescent) || h.e.Tick(h.now.Add(time.Hour)) != nil && hasCause(h.e.Tick(h.now.Add(time.Hour)), CauseQuiescent) {
		t.Error("a shell reading still finished")
	}

	h = stop()
	h.wait(500*time.Millisecond).reg(agent.StatusBusy, 0)
	if cs := h.wait(10 * time.Second).e.Tick(h.now); hasCause(cs, CauseQuiescent) {
		t.Error("confirmed while the registry reads busy after the Stop")
	}
	if cs := h.wait(time.Second).reg(agent.StatusIdle, 0); !hasCause(cs, CauseQuiescent) {
		t.Error("idle after busy did not confirm")
	}
}

func TestLivenessCrashAndParked(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.dead[h.pid] = true
	cs := h.e.CheckLiveness(h.now)
	if s := h.s(); s.State != Error || s.Error != "exited unexpectedly" || s.Turn != nil || len(cs) != 1 || cs[0].Cause != CauseCrash {
		t.Errorf("crash: %+v %v", s, causes(cs))
	}
	// A dead process's leftover registry file never revives it.
	if cs := h.wait(time.Second).reg(agent.StatusIdle, 0); len(cs) != 0 {
		t.Errorf("stale registry file moved a dead session: %v", causes(cs))
	}
	if cs := h.e.Seen(h.key(), h.now, SeenClick); cs[0].To != Exited {
		t.Errorf("seen crashed session → %s, want exited", cs[0].To)
	}

	// A background session whose process exits while agent view lists it is parked.
	h = newHarness(t)
	h.kind = agent.Background
	h.startTurn()
	h.wait(time.Second).ev(agent.Stop)
	h.e.Reconcile(h.dir, []agent.Observation{{Source: agent.FromAgents, Session: agent.SessionRef{ConfigDir: h.dir, SessionID: "s1"}}}, h.now, true)
	h.dead[h.pid] = true
	cs = h.e.CheckLiveness(h.now)
	if s := h.s(); !s.Parked || s.State != Done || !hasCause(cs, CauseParked) {
		t.Errorf("parked: %+v %v", s, causes(cs))
	}
	cs = h.e.Reconcile(h.dir, nil, h.now, true)
	if s := h.s(); s.State != Exited || len(cs) != 1 {
		t.Errorf("unlisted parked session: %+v", s)
	}
}

// REQ-ST-7.
func TestSeen(t *testing.T) {
	for _, end := range []agent.EventKind{agent.Stop, agent.StopFailure} {
		h := newHarness(t)
		h.startTurn()
		h.ev(end)
		cs := h.e.Seen(h.key(), h.now, SeenFocus)
		if s := h.s(); s.State != Idle || !s.Seen || cs[0].Cause != CauseSeen {
			t.Errorf("seen after %s: %+v", end, s)
		}
	}
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.PermissionRequest, tool("Bash", "", ""), block(agent.BlockPermission))
	cs := h.e.Seen(h.key(), h.now, SeenPresence)
	if h.want(Blocked, agent.BlockPermission); len(cs) != 1 || cs[0].Cause != CauseSeen {
		t.Errorf("seen while blocked must still report (to clear the banner): %v", causes(cs))
	}
	if h.e.Seen("nope", h.now, SeenClick) != nil {
		t.Error("seen of an unknown key")
	}
}

// REQ-A-12, REQ-A-10: a session with no hooks runs on the registry alone.
func TestHooklessFallback(t *testing.T) {
	h := newHarness(t)
	cs := h.reg(agent.StatusIdle, time.Minute, func(o *agent.Observation) { o.Name = "proj-1"; o.Session.SessionID = "r1" })
	if s := h.s(); s.State != Idle || s.Hooked || s.Name != "proj-1" || s.SessionID != "r1" || cs[0].Cause != CauseNew {
		t.Fatalf("seed: %+v", s)
	}
	h.wait(time.Second).reg(agent.StatusBusy, 0)
	h.want(Working, "")
	h.wait(time.Second).reg(agent.StatusWaiting, 0, func(o *agent.Observation) { o.Block = agent.BlockPermission })
	h.want(Blocked, agent.BlockPermission)
	h.wait(time.Second).reg(agent.StatusBusy, 0)
	h.want(Working, "")
	h.wait(time.Second).reg(agent.StatusIdle, 0)
	h.wait(2*time.Second).reg(agent.StatusIdle, 2*time.Second)
	h.want(Idle, "")
	if h.s().Name != "proj-1" {
		t.Error("name lost")
	}
}

func TestReconcileSeedsOnlyLiveProcesses(t *testing.T) {
	h := newHarness(t)
	h.dead[7] = true
	cs := h.e.Reconcile(h.dir, []agent.Observation{
		{Agent: "test", Source: agent.FromAgents, Status: agent.StatusWaiting, Block: agent.BlockQuestion, Session: agent.SessionRef{ConfigDir: h.dir, PID: 5, SessionID: "a"}, Needs: "pick one"},
		{Agent: "test", Source: agent.FromAgents, Status: agent.StatusIdle, Session: agent.SessionRef{ConfigDir: h.dir, PID: 7, SessionID: "b"}},
		{Agent: "test", Source: agent.FromAgents, Session: agent.SessionRef{ConfigDir: h.dir, SessionID: "c"}},
	}, h.now, true)
	if len(cs) != 1 {
		t.Fatalf("seeded %d sessions, want only the live one", len(cs))
	}
	s, _ := h.e.Session(Key(h.dir, 5, time.Time{}))
	if s.State != Blocked || s.Block.Kind != agent.BlockQuestion || s.Needs != "pick one" {
		t.Errorf("%+v", s)
	}
	// The process's start time, once a hook knows it, re-keys the session.
	h.pid, h.start = 5, t0.Add(-time.Minute)
	h.ev(agent.PreToolUse, tool("Bash", "x", "ls"))
	if _, ok := h.e.Session(Key(h.dir, 5, time.Time{})); ok || len(h.e.Sessions()) != 1 {
		t.Errorf("not re-keyed: %v", h.e.Sessions())
	}
}

// REQ-A-27.
func TestHeadlessAttribution(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.ev(agent.Stop, func(e *agent.Event) {
		e.Tasks = []agent.Task{{ID: "t", Type: "shell", Detail: "while pgrep -f drive-build; do sleep 30; done; ls /work/repo-build"}}
	})
	parent := h.key()
	child := func(pid int, cwd string, anc []spool.Proc) string {
		e := agent.Event{Kind: agent.SessionStart, Time: h.now, SessionKind: agent.Headless, Cwd: cwd,
			Session: agent.SessionRef{ConfigDir: h.dir, PID: pid, Start: t0}}
		var term *Terminal
		if anc != nil {
			term = &Terminal{Ancestry: anc}
		}
		h.e.Apply(e, term)
		s, _ := h.e.Session(Key(h.dir, pid, t0))
		return s.Parent
	}
	if p := child(201, "/elsewhere", []spool.Proc{{PID: 300, Name: "zsh"}, {PID: h.pid, Name: "claude"}}); p != parent {
		t.Errorf("ancestry link %q, want %q", p, parent)
	}
	// A headless child of a headless driver (trace P5: child → zsh → parent).
	if p := child(205, "/x", []spool.Proc{{PID: 301, Name: "zsh"}, {PID: 201, Name: "claude"}}); p != Key(h.dir, 201, t0) {
		t.Errorf("headless parent link %q", p)
	}
	if p := child(202, "/work/repo-build", nil); p != parent {
		t.Errorf("task-command link %q", p)
	}
	if p := child(203, "/work/repo", nil); p != "" {
		t.Errorf("/work/repo matched /work/repo-build: %q", p)
	}
	// A second candidate makes the match ambiguous.
	h.pid = 101
	h.startTurn()
	h.ev(agent.Stop, func(e *agent.Event) { e.Tasks = []agent.Task{{Detail: "cd /work/repo-build && make"}} })
	if p := child(204, "/work/repo-build", nil); p != "" {
		t.Errorf("ambiguous match linked to %q", p)
	}
	if s, _ := h.e.Session(parent); s.State != Background {
		t.Errorf("parent state moved: %s", s.State)
	}
}

func TestMentionsPath(t *testing.T) {
	for _, c := range []struct {
		cmd, dir string
		want     bool
	}{
		{"cd /a/b && x", "/a/b", true},
		{"ls /a/b/c", "/a/b", true},
		{"ls '/a/b'", "/a/b", true},
		{"X=/a/b y", "/a/b/", true},
		{"ls /a/bc", "/a/b", false},
		{"ls /x/a/b", "/a/b", false},
		{"ls /a/bc /a/b", "/a/b", true},
		{"anything", "", false},
	} {
		if got := mentionsPath(c.cmd, c.dir); got != c.want {
			t.Errorf("mentionsPath(%q, %q) = %v", c.cmd, c.dir, got)
		}
	}
}

// REQ-A-26: a title (the agent's name for a session) is displayed only.
func TestNamesNeverMoveState(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.reg(agent.StatusIdle, 5*time.Second, func(o *agent.Observation) { o.Name = "✳ waiting for input" })
	h.want(Working, "")
	if h.s().Name != "✳ waiting for input" {
		t.Error("name not kept for display")
	}
}

func TestDefensiveAndStaleFields(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	for _, k := range []agent.EventKind{agent.PreToolUse, agent.PermissionRequest, agent.PostToolUse} {
		h.ev(k) // no Tool: must not panic
	}
	h.ev(agent.SubagentStart, thread("a"), func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "a", Type: "x"} })
	h.ev(agent.StopFailure, func(e *agent.Event) { e.Error = "overloaded" })
	if s := h.s(); len(s.Subagents) != 0 || s.Tasks != nil || s.Episode != nil {
		t.Errorf("stop failure left work behind: %+v", s)
	}
	h.wait(time.Second).ev(agent.UserPromptSubmit, prompt(agent.OriginUser))
	if s := h.s(); s.Error != "" || s.State != Working {
		t.Errorf("error text survived the next prompt: %+v", s)
	}
}

// A registry-only session blocked at idle (a dialog) that reads busy is working.
func TestHooklessUnblockToWorking(t *testing.T) {
	h := newHarness(t)
	h.reg(agent.StatusIdle, time.Minute)
	h.wait(time.Second).reg(agent.StatusWaiting, 0, func(o *agent.Observation) { o.Block = agent.BlockDialog })
	h.want(Blocked, agent.BlockDialog)
	h.wait(time.Second).reg(agent.StatusBusy, 0)
	h.want(Working, "")
}

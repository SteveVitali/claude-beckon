package state

import (
	"errors"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// newProbeHarness is a harness whose agent ("test") is probed: its background
// work comes from the process poll (REQ-AG-5).
func newProbeHarness(t *testing.T) *harness {
	h := newHarness(t)
	h.e = New(Options{Alive: func(pid int, _ time.Time) bool { return !h.dead[pid] },
		Probed: func(id string) bool { return id == "test" }})
	return h
}

// work applies one process poll that lists tasks.
func (h *harness) work(tasks ...agent.Task) []Change {
	cs := h.e.ObserveWork(h.key(), tasks, h.now)
	h.all = append(h.all, cs...)
	return cs
}

func shellTask(pid string, since time.Time) agent.Task {
	return agent.Task{ID: pid, Type: "shell", Detail: "sleep 45", Since: since}
}

// A background shell that started before the Stop holds the turn in
// background; when it is gone the session is done, and done is confirmed only
// after a process poll after that (REQ-AG-5).
func TestProbeShellHoldsBackground(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	shellStart := h.now.Add(2 * time.Second)
	h.wait(4 * time.Second).ev(agent.Stop)
	h.want(Done, "")
	if !h.s().Probe {
		t.Fatal("session of a probed agent is not probed")
	}
	h.wait(time.Second)
	if cs := h.work(shellTask("31563", shellStart)); !hasCause(cs, CauseStop) {
		t.Fatalf("changes %v", causes(cs))
	}
	h.want(Background, "")
	if s := h.s(); len(s.Tasks) != 1 || !s.Episode.Background {
		t.Fatalf("tasks %+v episode %+v", s.Tasks, s.Episode)
	}
	h.wait(40 * time.Second).work(shellTask("31563", shellStart))
	h.want(Background, "")
	h.wait(2 * time.Second).work()
	h.want(Done, "")
	if cs := h.wait(4 * time.Second).tick(); hasCause(cs, CauseQuiescent) {
		t.Fatal("confirmed without a process poll after the Stop")
	}
	h.work()
	cs := h.tick()
	if !hasCause(cs, CauseQuiescent) {
		t.Fatalf("not confirmed after a poll: %v", causes(cs))
	}
	for _, c := range cs {
		if c.Cause == CauseQuiescent && !c.AfterBackground {
			t.Error("finished change does not say all background work done")
		}
	}
}

// A process that started within 300 ms of the Stop, or after it, is another
// program's hook, not the turn's background work.
func TestProbeIgnoresProcessesAtTheStop(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.wait(5 * time.Second).ev(agent.Stop)
	stop := h.now
	h.wait(time.Second)
	h.work(shellTask("1", stop.Add(-100*time.Millisecond)), shellTask("2", stop.Add(time.Millisecond)), agent.Task{ID: "3"})
	h.want(Done, "")
	if cs := h.wait(DefaultRegistryPoll).tick(); !hasCause(cs, CauseQuiescent) {
		t.Fatalf("not confirmed: %v", causes(cs))
	}
}

// With no process poll at all, a probed done still confirms, probeWait polls
// after its Stop: a failing ps delays the banner, never loses it.
func TestProbeConfirmsWithoutAPoll(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.wait(5 * time.Second).ev(agent.Stop)
	if cs := h.wait(DefaultRegistryPoll + 2*time.Second).tick(); hasCause(cs, CauseQuiescent) {
		t.Fatal("confirmed before probeWait")
	}
	if cs := h.wait(probeWait * DefaultRegistryPoll).tick(); !hasCause(cs, CauseQuiescent) {
		t.Fatalf("never confirmed: %v", causes(cs))
	}
}

// A session of an agent that is not probed ignores process polls and keeps
// REQ-ST-10's timing.
func TestUnprobedSessionIgnoresWork(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.wait(5 * time.Second).ev(agent.Stop)
	if cs := h.work(shellTask("1", t0)); len(cs) != 0 || h.s().Probe {
		t.Fatalf("an unprobed session took a process poll: %v", causes(cs))
	}
	if cs := h.wait(DefaultRegistryPoll + confirmSlack).tick(); !hasCause(cs, CauseQuiescent) {
		t.Fatalf("not confirmed on REQ-ST-10's timing: %v", causes(cs))
	}
}

func inferred(id string) func(*agent.Event) {
	return func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: id, Type: "background", Inferred: true} }
}

// Devin: a background subagent holds the turn in background; its completion
// wakes the agent for a turn no prompt opened, whose Stop retires it; the
// subagent's own tool events show the session working meanwhile.
func TestInferredSubagentRetiredByContinuationStop(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.wait(2*time.Second).ev(agent.SubagentStart, inferred("9450c42b"))
	h.wait(time.Second).ev(agent.Stop)
	h.want(Background, "")
	h.wait(5*time.Second).ev(agent.PreToolUse, tool("exec", "call_1", "sleep 40"))
	h.want(Working, "")
	h.wait(12 * time.Second).ev(agent.Stop)
	h.want(Done, "")
	if s := h.s(); len(s.Subagents) != 0 || !s.Episode.Background {
		t.Fatalf("subagents %+v episode %+v", s.Subagents, s.Episode)
	}
}

// Two inferred subagents need two continuation Stops; a Stop that ends a
// prompted turn retires none.
func TestInferredSubagentsCountDown(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.ev(agent.SubagentStart, inferred("a"))
	h.ev(agent.SubagentStart, inferred("b"))
	h.wait(time.Second).ev(agent.Stop)
	h.want(Background, "")
	h.wait(time.Second).ev(agent.UserPromptSubmit, prompt(agent.OriginUser))
	h.wait(time.Second).ev(agent.Stop)
	h.want(Background, "")
	h.wait(time.Second).ev(agent.Stop)
	h.want(Background, "")
	h.wait(time.Second).ev(agent.Stop)
	h.want(Done, "")
}

// The valve: inferred subagents that are all the work left are dropped after
// InferredQuiet without a hook event, and the session is done.
func TestInferredSubagentValve(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.ev(agent.SubagentStart, inferred("a"))
	h.ev(agent.SubagentStart, inferred("b"))
	h.wait(time.Second).ev(agent.Stop)
	h.wait(time.Second).ev(agent.Stop) // one completion reported, one batched
	h.want(Background, "")
	if due, ok := h.e.Due(); !ok || !due.Equal(h.now.Add(DefaultInferredQuiet)) {
		t.Fatalf("due %v %v", due, ok)
	}
	if cs := h.wait(DefaultInferredQuiet - time.Second).tick(); len(cs) != 0 {
		t.Fatalf("valve opened early: %v", causes(cs))
	}
	h.wait(time.Second).tick()
	h.want(Done, "")
}

// An exact (not inferred) subagent is never retired by a continuation Stop,
// and the valve leaves it alone.
func TestExactSubagentNotRetired(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.ev(agent.SubagentStart, func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "x", Type: "default"} })
	h.wait(time.Second).ev(agent.Stop)
	h.wait(time.Second).ev(agent.Stop)
	h.want(Background, "")
	h.wait(time.Hour).tick()
	h.want(Background, "")
	h.ev(agent.SubagentStop, func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "x"} })
	h.want(Done, "")
}

// Codex's Interrupt (the operator stopped the turn, or denied an approval)
// closes the turn with no banner, the block included.
func TestInterruptClosesTheTurn(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.wait(time.Second).ev(agent.PermissionRequest, tool("Bash", "", "touch x"), block(agent.BlockPermission))
	h.want(Blocked, agent.BlockPermission)
	cs := h.wait(5 * time.Second).ev(agent.Interrupt)
	h.want(Idle, "")
	if !hasCause(cs, CauseNoStop) || !h.s().Seen || h.s().Turn != nil {
		t.Fatalf("changes %v session %+v", causes(cs), h.s())
	}
	if cs := h.wait(time.Minute).tick(); len(cs) != 0 {
		t.Fatalf("an interrupted turn produced %v", causes(cs))
	}
}

func (h *harness) tick() []Change {
	cs := h.e.Tick(h.now)
	h.all = append(h.all, cs...)
	return cs
}

// workAgent is a probed agent: its sessions' work is the shell children.
type workAgent struct{ agent.Agent }

func (workAgent) ID() string                                       { return "test" }
func (workAgent) PollSessions(string) ([]agent.Observation, error) { return nil, nil }
func (workAgent) Work(kids []agent.Proc) []agent.Task              { return agent.ShellTasks(kids, "claude-beckon") }

// The registry tick polls the processes once, only while a probed session
// needs it, and hands each session its own children (REQ-AG-5).
func TestSourcesProbeWork(t *testing.T) {
	h := newProbeHarness(t)
	calls := 0
	procs := []agent.Proc{
		{PID: 500, PPID: h.pid, Args: "/bin/zsh -c sleep 45; echo second-bg"},
		{PID: 501, PPID: h.pid, Args: "/Applications/ChatGPT.app/Contents/Resources/cua_node/bin/node_repl"},
		{PID: 502, PPID: h.pid, Args: "sh -c '/opt/homebrew/bin/claude-beckon' hook --agent codex"},
		{PID: 503, PPID: 1, Args: "bash -c sleep 99"},
	}
	src := &Sources{Engine: h.e, Dirs: []Dir{{Agent: workAgent{}, Path: "/u/.codex"}},
		Procs: func() ([]agent.Proc, error) { calls++; return procs, nil },
		Start: func(int) time.Time { return t0 }}
	h.startTurn()
	src.PollRegistry(h.now)
	if calls != 0 {
		t.Fatal("polled processes while no session needed it")
	}
	h.wait(5 * time.Second).ev(agent.Stop)
	h.wait(time.Second)
	src.PollRegistry(h.now)
	h.want(Background, "")
	if s := h.s(); calls != 1 || len(s.Tasks) != 1 || s.Tasks[0].ID != "500" || s.Tasks[0].Detail != "sleep 45; echo second-bg" {
		t.Fatalf("calls %d tasks %+v", calls, s.Tasks)
	}
	procs = procs[1:]
	h.wait(2 * time.Second)
	src.PollRegistry(h.now)
	h.want(Done, "")
	src.Procs = func() ([]agent.Proc, error) { return nil, errFake }
	h.wait(2 * time.Second)
	src.PollRegistry(h.now)
	if h.e.Health.WorkFailed != 1 {
		t.Errorf("failed listing not counted: %+v", h.e.Health)
	}
}

func TestShellTasks(t *testing.T) {
	kids := []agent.Proc{
		{PID: 1, Args: "bash -c sleep 30; echo bg-finished ."},
		{PID: 2, Args: "/bin/zsh -lc make test"},
		{PID: 3, Args: "/usr/bin/python3 server.py"},
		{PID: 4, Args: "bash script.sh"},
		{PID: 5, Args: "sh -c /opt/homebrew/bin/claude-beckon hook --agent devin"},
		{PID: 6, Args: "bash -c"},
	}
	got := agent.ShellTasks(kids, "claude-beckon")
	if len(got) != 2 || got[0].Detail != "sleep 30; echo bg-finished ." || got[1].Detail != "make test" || got[1].ID != "2" {
		t.Errorf("tasks %+v", got)
	}
}

var errFake = errors.New("ps failed")

// REQ-AG-7: a session of an agent other than Claude Code is tagged with its id.
func TestAgentTag(t *testing.T) {
	for agentID, want := range map[string]string{"": "", agent.ClaudeCode: "", "codex": "[codex] ", "devin": "[devin] "} {
		if got := (Session{Agent: agentID}).AgentTag(); got != want {
			t.Errorf("%q → %q, want %q", agentID, got, want)
		}
	}
}

// Codex reports a subagent after the Stop of the turn that spawned it: that
// turn ended with work in flight, so the provisional done goes background
// rather than confirming while the subagent runs.
func TestSubagentReportedAfterTheStop(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.wait(5 * time.Second).ev(agent.Stop)
	h.want(Done, "")
	h.wait(200*time.Millisecond).ev(agent.SubagentStart, func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "x", Type: "default"} })
	h.want(Background, "")
	if cs := h.wait(time.Minute).tick(); hasCause(cs, CauseQuiescent) {
		t.Fatal("confirmed done while the subagent runs")
	}
}

// A running subagent's tool events after its parent's turn ended keep the
// session in background: they do not reopen the turn.
func TestSubagentToolsDoNotReopenTheTurn(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.ev(agent.SubagentStart, func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "x", Type: "default"} })
	h.wait(time.Second).ev(agent.Stop)
	h.wait(time.Second).ev(agent.PreToolUse, tool("Bash", "t1", "sleep 40"), thread("x"))
	h.want(Background, "")
	if s := h.s(); s.Turn != nil || len(s.Subagents) != 1 || s.Subagents[0].Tool == "" {
		t.Fatalf("turn %+v subagents %+v", s.Turn, s.Subagents)
	}
	h.wait(40*time.Second).ev(agent.PostToolUse, tool("Bash", "t1", ""), thread("x"))
	h.ev(agent.SubagentStop, func(e *agent.Event) { e.Subagent = &agent.Subagent{ID: "x"} })
	h.want(Done, "")
}

// A shell the agent started with itself (an MCP server run through sh -c)
// is not background work, however long it runs.
func TestProbeIgnoresStartupHelpers(t *testing.T) {
	h := newProbeHarness(t)
	h.startTurn()
	h.wait(5 * time.Second).ev(agent.Stop)
	h.wait(time.Second).work(shellTask("77", h.start.Add(2*time.Second)))
	h.want(Done, "")
	if cs := h.wait(DefaultRegistryPoll).tick(); !hasCause(cs, CauseQuiescent) {
		t.Fatalf("not confirmed: %v", causes(cs))
	}
}

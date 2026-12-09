package state

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

func testRegistry(t *testing.T, a *claudecode.Adapter) *agent.Registry {
	r, err := agent.NewRegistry(a)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// payload is a hook payload from testdata/payloads.json: the payloads are
// Claude Code's format, which only the adapter and fixtures spell out
// (REQ-AG-2).
func payload(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "payloads.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil || m[name] == nil {
		t.Fatalf("payload %s: %v", name, err)
	}
	return string(m[name])
}

func spoolEvent(t *testing.T, dir string, ts time.Time, pid int, payload string) {
	t.Helper()
	start := t0.Add(-time.Hour)
	r := &spool.Record{V: spool.Version, TS: ts, Agent: claudecode.ID, Payload: []byte(payload),
		Enrich: spool.Enrich{PID: pid, PIDFrom: "env", Start: &start, ConfigDir: "/h/.claude", Profile: "default", Cwd: "/w",
			Terminal: map[string]string{"TERM_PROGRAM": "iTerm.app"}, TTY: "/dev/ttys001"}}
	if _, err := spool.Write(dir, r, 1); err != nil {
		t.Fatal(err)
	}
}

// REQ-AR-6: name order, bad files to bad/ (counted, never retried), ignored
// events dropped, everything folded deleted.
func TestFold(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spool")
	a := claudecode.New(claudecode.WithHome(t.TempDir()))
	e := New(Options{})
	// Written out of order: the prompt's file name sorts first.
	spoolEvent(t, dir, t0.Add(2*time.Second), 9, payload(t, "stop"))
	spoolEvent(t, dir, t0.Add(time.Second), 9, payload(t, "prompt"))
	spoolEvent(t, dir, t0.Add(3*time.Second), 9, payload(t, "unsupported"))
	spoolEvent(t, dir, t0.Add(4*time.Second), 9, payload(t, "stop-bad-tasks"))
	if err := os.WriteFile(filepath.Join(dir, "5-1.json"), []byte("{torn"), 0o600); err != nil {
		t.Fatal(err)
	}
	foreign := &spool.Record{V: spool.Version, TS: t0, Agent: "other-agent", Payload: []byte(`{}`)}
	if _, err := spool.Write(dir, foreign, 2); err != nil {
		t.Fatal(err)
	}
	st, cs, err := Fold(dir, testRegistry(t, a), e)
	if err != nil {
		t.Fatal(err)
	}
	if st.Applied != 3 || st.Ignored != 1 || st.Bad != 2 {
		t.Errorf("stats %+v", st)
	}
	if e.Health.SpoolBad != 2 || e.Health.SpoolIgnored != 1 || e.Health.EventsApplied != 3 {
		t.Errorf("health %+v", e.Health)
	}
	if got := sequence(cs); got != "new:idle working done" {
		t.Errorf("sequence %q", got)
	}
	left, _ := spool.List(dir)
	bad, _ := os.ReadDir(filepath.Join(dir, "bad"))
	if len(left) != 0 || len(bad) != 2 {
		t.Errorf("%d left in the spool, %d in bad/", len(left), len(bad))
	}
	// Nothing is retried: a second pass finds nothing.
	if st, _, _ := Fold(dir, testRegistry(t, a), e); st != (FoldStats{}) {
		t.Errorf("second pass %+v", st)
	}
	s := e.Sessions()[0]
	if s.Terminal == nil || s.Terminal.Env["TERM_PROGRAM"] != "iTerm.app" || s.Terminal.TTY != "/dev/ttys001" || s.Cwd != "/w" || s.Profile != "default" {
		t.Errorf("identity from the enrichment: %+v", s)
	}
}

func TestToEventKindFromMarkers(t *testing.T) {
	a := claudecode.New()
	reg := testRegistry(t, a)
	for _, c := range []struct {
		markers map[string]string
		bg      bool
		want    agent.SessionKind
	}{
		{nil, false, agent.Interactive},
		{map[string]string{"CLAUDE_CODE_ENTRYPOINT": "sdk-cli"}, false, agent.Headless},
		{map[string]string{"CLAUDE_CODE_SESSION_ATTENDED": "0"}, false, agent.Headless},
		{map[string]string{"CLAUDE_JOB_DIR": "/h/.claude/jobs/5d705e9a", "CLAUDE_CODE_SESSION_ATTENDED": "0"}, true, agent.Background},
	} {
		r := &spool.Record{V: 1, TS: t0, Agent: claudecode.ID, Payload: []byte(payload(t, "session-start")),
			Enrich: spool.Enrich{PID: 1, Markers: c.markers, Background: c.bg}}
		ev, err := ToEvent(r, reg)
		if err != nil || ev.SessionKind != c.want {
			t.Errorf("%v: %s %v", c.markers, ev.SessionKind, err)
		}
		if c.bg && ev.Job != "5d705e9a" {
			t.Errorf("job %q", ev.Job)
		}
	}
	if _, err := ToEvent(&spool.Record{V: 1, Agent: claudecode.ID, Error: "not json"}, reg); err == nil {
		t.Error("a record without a payload converted")
	}
}

func writeRegistry(t *testing.T, cfg string, pid int, body string) {
	t.Helper()
	d := claudecode.RegistryDir(cfg)
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, itoa(pid)+".json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// AC 3 (REQ-ST-6): a registry dir that is missing, holds unknown fields or
// values, or a torn record degrades to hooks only and counts it.
func TestRegistryDegradesToHooksOnly(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), ".claude")
	a := claudecode.New()
	e := New(Options{})
	src := &Sources{Engine: e, Dirs: []Dir{{Agent: a, Path: cfg}}}
	h := &harness{t: t, e: e, now: t0, pid: os.Getpid(), start: t0.Add(-time.Hour), dir: cfg, kind: agent.Interactive}
	h.startTurn()
	h.ev(agent.PreToolUse, tool("Bash", "x", "make"))

	src.PollRegistry(h.now) // no sessions/ dir at all
	if e.Health.RegistryUnavailable != 1 {
		t.Errorf("missing registry not counted: %+v", e.Health)
	}
	h.want(Working, "")

	writeRegistry(t, cfg, h.pid, `{"pid":`+itoa(h.pid)+`,"status":"pondering","newField":{"x":[1,2]},"kind":"interactive"}`)
	writeRegistry(t, cfg, 99999, `{"pid": 99999, "status": "busy"`)
	for i := 0; i < 3; i++ {
		h.wait(2 * time.Second)
		src.PollRegistry(h.now)
	}
	if e.Health.RegistryUnknown != 3 || e.Health.RegistrySkipped != 3 {
		t.Errorf("unknown status / torn record not counted per poll: %+v", e.Health)
	}
	h.want(Working, "")
	if len(e.Sessions()) != 1 {
		t.Errorf("sessions %d", len(e.Sessions()))
	}
}

// A session whose process is gone is an unexpected exit once a registry poll
// checks liveness (REQ-AR-13, REQ-PO-6).
func TestPollChecksLiveness(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), ".claude")
	dead := false
	e := New(Options{Alive: func(int, time.Time) bool { return !dead }})
	src := &Sources{Engine: e, Dirs: []Dir{{Agent: claudecode.New(), Path: cfg}}}
	h := &harness{t: t, e: e, now: t0, pid: 4321, start: t0.Add(-time.Hour), dir: cfg}
	h.startTurn()
	dead = true
	cs := src.PollRegistry(h.now)
	if !hasCause(cs, CauseCrash) {
		t.Errorf("no crash: %v", causes(cs))
	}
}

type fakeLister struct {
	agent.Agent
	calls []string
	obs   []agent.Observation
	err   error
}

func (f *fakeLister) ListSessions(_ context.Context, dir string) ([]agent.Observation, error) {
	f.calls = append(f.calls, dir)
	return f.obs, f.err
}

// REQ-A-5 / §3.4: one config dir per reconcile, round robin; REQ-A-10: Seed
// reads every dir's registry and listing.
func TestReconcileRoundRobinAndSeed(t *testing.T) {
	f := &fakeLister{Agent: claudecode.New(), obs: []agent.Observation{{Agent: "claude-code", Source: agent.FromAgents, Status: agent.StatusBusy, Session: agent.SessionRef{PID: os.Getpid()}}}}
	e := New(Options{})
	src := &Sources{Engine: e, Dirs: []Dir{{f, "/a"}, {f, "/b"}}}
	src.Reconcile(context.Background(), t0)
	src.Reconcile(context.Background(), t0)
	src.Reconcile(context.Background(), t0)
	if len(f.calls) != 3 || f.calls[0] != "/a" || f.calls[1] != "/b" || f.calls[2] != "/a" {
		t.Errorf("calls %v", f.calls)
	}
	f.calls = nil
	e = New(Options{})
	src = &Sources{Engine: e, Dirs: []Dir{{f, "/a"}, {f, "/b"}}}
	cs := src.Seed(context.Background(), t0)
	if len(f.calls) != 2 || len(e.Sessions()) != 2 || !hasCause(cs, CauseNew) || e.Health.RegistryUnavailable != 2 {
		t.Errorf("seed: calls %v, %d sessions, health %+v", f.calls, len(e.Sessions()), e.Health)
	}
	for _, s := range e.Sessions() {
		if s.State != Working {
			t.Errorf("seeded %s, want working", s.State)
		}
	}
	f.err = &agent.PollError{Source: agent.FromAgents, Unavailable: true}
	src.Reconcile(context.Background(), t0)
	if e.Health.AgentsFailed != 1 {
		t.Errorf("agents failure not counted: %+v", e.Health)
	}
}

// FoldEntry applies an event and leaves its file for the caller: the daemon
// deletes it only after the snapshot holding it is written (ADR-013).
func TestFoldEntryLeavesTheFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spool")
	reg := testRegistry(t, claudecode.New(claudecode.WithHome(t.TempDir())))
	e := New(Options{})
	spoolEvent(t, dir, t0, 9, payload(t, "prompt"))
	spoolEvent(t, dir, t0.Add(time.Second), 9, payload(t, "unsupported"))
	es, _ := spool.List(dir)
	cs, d, err := FoldEntry(es[0], reg, e)
	if err != nil || d != Applied || sequence(cs) != "new:idle working" {
		t.Fatalf("applied: %v %v %q", d, err, sequence(cs))
	}
	if _, err := os.Stat(es[0].Path); err != nil {
		t.Error("FoldEntry deleted the file")
	}
	if _, d, err := FoldEntry(es[1], reg, e); d != Ignored || err == nil {
		t.Errorf("unsupported: %v %v", d, err)
	}
	os.Remove(es[0].Path)
	if _, d, err := FoldEntry(es[0], reg, e); d != Bad || !os.IsNotExist(err) || e.Health.SpoolBad != 0 {
		t.Errorf("vanished: %v %v, bad count %d", d, err, e.Health.SpoolBad)
	}
	if err := Applied.Finish(es[1]); err != nil {
		t.Error(err)
	}
}

// Restore continues from a snapshot: the sessions as recorded, the health
// counts, and the parked set; Due names the next timed work.
func TestRestoreAndDue(t *testing.T) {
	stop := t0
	ss := []Session{
		{Key: "a", State: Done, Provisional: true, StopAt: &stop, Since: t0},
		{Key: "b", State: Exited, Since: t0.Add(-9 * time.Minute)},
		{Key: "c", ConfigDir: "/h", SessionID: "s1", Parked: true, State: Idle, Kind: agent.Background},
		{Key: ""},
	}
	e := Restore(Options{}, ss, Health{EventsApplied: 7})
	if len(e.Sessions()) != 3 || e.Health.EventsApplied != 7 || !e.parked["/h"]["s1"] {
		t.Fatalf("restored %d sessions, health %+v, parked %v", len(e.Sessions()), e.Health, e.parked)
	}
	due, ok := e.Due()
	if want := t0.Add(DefaultRegistryPoll + time.Second); !ok || !due.Equal(want) {
		t.Errorf("due %v %v, want %v", due, ok, want)
	}
	e.SetRegistryPoll(10 * time.Second)
	e.SetRegistryPoll(0)
	if due, _ := e.Due(); !due.Equal(t0.Add(11 * time.Second)) {
		t.Errorf("due %v: registry_poll 10 s + 1 s after the Stop", due)
	}
	if cs := e.Tick(t0.Add(11 * time.Second)); len(cs) != 1 || cs[0].Cause != CauseQuiescent {
		t.Errorf("tick %+v", cs)
	}
	if due, _ := e.Due(); !due.Equal(t0.Add(time.Minute)) {
		t.Errorf("due %v: the exited session's drop", due)
	}
	if _, ok := New(Options{}).Due(); ok {
		t.Error("an empty engine has work")
	}
}

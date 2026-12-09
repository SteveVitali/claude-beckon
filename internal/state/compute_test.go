package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// The done row's "finished · duration" (§2.3): the quiescent episode's
// duration stays on the session until the next episode opens.
func TestLastEpisode(t *testing.T) {
	h := newHarness(t)
	h.startTurn()
	h.wait(time.Minute).ev(agent.Stop)
	if h.s().LastEpisode != 0 {
		t.Error("set before quiescence")
	}
	h.wait(DefaultRegistryPoll + time.Second).e.Tick(h.now)
	if got := h.s().LastEpisode; got != time.Minute {
		t.Errorf("last episode %v, want 1m", got)
	}
	h.wait(time.Second).ev(agent.UserPromptSubmit, prompt(agent.OriginUser))
	if h.s().LastEpisode != 0 {
		t.Error("kept into the next episode")
	}
	h.wait(time.Second).ev(agent.Stop)
	h.wait(DefaultRegistryPoll + time.Second).e.Tick(h.now)
	h.wait(time.Second).ev(agent.StopFailure)
	if h.s().LastEpisode != 0 {
		t.Error("kept after the episode reset")
	}
}

func spoolFor(t *testing.T, dir, cfg string, ts time.Time, pid int, payload string) {
	t.Helper()
	start := t0.Add(-time.Hour)
	r := &spool.Record{V: spool.Version, TS: ts, Agent: claudecode.ID, Payload: []byte(payload),
		Enrich: spool.Enrich{PID: pid, PIDFrom: "env", Start: &start, ConfigDir: cfg, Cwd: "/w"}}
	if _, err := spool.Write(dir, r, pid); err != nil {
		t.Fatal(err)
	}
}

// spoolTree is every name under the spool, to show Peek changed nothing.
func spoolTree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil {
			out = append(out, p+"|"+fi.ModTime().String())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// REQ-UI-3 / REQ-AR-2: Peek folds like Fold — same order, same counts — and
// leaves the spool exactly as it was, so a reader can run it any number of
// times.
func TestPeekLeavesTheSpool(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spool")
	reg := testRegistry(t, claudecode.New(claudecode.WithHome(t.TempDir())))
	spoolFor(t, dir, "/h/.claude", t0.Add(2*time.Second), 9, payload(t, "stop"))
	spoolFor(t, dir, "/h/.claude", t0.Add(time.Second), 9, payload(t, "prompt"))
	spoolFor(t, dir, "/h/.claude", t0.Add(3*time.Second), 9, payload(t, "unsupported"))
	if err := os.WriteFile(filepath.Join(dir, "5-1.json"), []byte("{torn"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := spoolTree(t, dir)
	for i := 0; i < 2; i++ {
		e := New(Options{})
		st, cs, err := Peek(dir, reg, e)
		if err != nil {
			t.Fatal(err)
		}
		if st != (FoldStats{Applied: 2, Ignored: 1, Bad: 1}) || sequence(cs) != "new:idle working done" {
			t.Errorf("pass %d: %+v %q", i, st, sequence(cs))
		}
		if e.Health.SpoolBad != 1 || e.Health.SpoolIgnored != 1 {
			t.Errorf("health %+v", e.Health)
		}
	}
	if after := spoolTree(t, dir); len(after) != len(before) || after[0] != before[0] {
		t.Errorf("Peek changed the spool:\n%v\n%v", before, after)
	} else {
		for i := range before {
			if before[i] != after[i] {
				t.Errorf("Peek changed %s", before[i])
			}
		}
	}
	if _, _, err := Peek(filepath.Join(t.TempDir(), "none"), reg, New(Options{})); err != nil {
		t.Errorf("a missing spool: %v", err)
	}
}

// REQ-UI-3: Compute folds the spool, then the registry as two polls, then
// liveness and the clock — without the daemon.
func TestComputeWithoutTheDaemon(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, ".claude")
	dir := filepath.Join(home, "spool")
	a := claudecode.New(claudecode.WithHome(home))
	now := t0.Add(10 * time.Minute)
	ms := func(d time.Duration) string { return itoa(int(now.Add(-d).UnixMilli())) }
	// The record's shape is Claude Code's, so it lives in testdata (REQ-AG-2).
	tmpl, err := os.ReadFile(filepath.Join("testdata", "registry-reading.json"))
	if err != nil {
		t.Fatal(err)
	}
	reading := func(pid int, status string, ago time.Duration) {
		writeRegistry(t, cfg, pid, strings.NewReplacer("PID", itoa(pid), "STATUS", status, "MS", ms(ago),
			"NAME", "n"+itoa(pid)).Replace(string(tmpl)))
	}
	// 11: a turn that finished; its Stop confirms by the clock.
	spoolFor(t, dir, cfg, t0, 11, payload(t, "prompt"))
	spoolFor(t, dir, cfg, t0.Add(time.Minute), 11, payload(t, "stop"))
	// 12: an interrupted turn, idle in the registry for a minute: closed.
	spoolFor(t, dir, cfg, t0, 12, payload(t, "prompt"))
	reading(12, "idle", time.Minute)
	// 13: idle for half a second only: the turn stays open (REQ-A-15).
	spoolFor(t, dir, cfg, t0, 13, payload(t, "prompt"))
	reading(13, "idle", 500*time.Millisecond)
	// 14: no hooks at all, busy in the registry: seeded working.
	reading(14, "busy", time.Hour)
	// 15: a shell running: background.
	reading(15, "shell", time.Minute)
	// 16: gone: listed nowhere. 17: gone mid-turn: an unexpected exit.
	reading(16, "busy", time.Minute)
	spoolFor(t, dir, cfg, t0, 17, payload(t, "prompt"))
	dead := map[int]bool{16: true, 17: true}
	before := spoolTree(t, dir)

	ss, h, err := Compute(dir, testRegistry(t, a), []Dir{{Agent: a, Path: cfg}},
		Options{Alive: func(pid int, _ time.Time) bool { return !dead[pid] }}, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int]Session{}
	for _, s := range ss {
		got[s.PID] = s
	}
	want := map[int]Name{11: Done, 12: Idle, 13: Working, 14: Working, 15: Background, 17: Error}
	if len(got) != len(want) {
		t.Errorf("%d sessions, want %d: %v", len(got), len(want), got)
	}
	for pid, st := range want {
		if got[pid].State != st {
			t.Errorf("pid %d: %s, want %s", pid, got[pid].State, st)
		}
	}
	if got[11].LastEpisode != time.Minute || got[11].Provisional {
		t.Errorf("done not confirmed by the clock: %+v", got[11])
	}
	if got[14].Name != "n14" || h.EventsApplied != 5 {
		t.Errorf("registry refresh or event count: %q %+v", got[14].Name, h)
	}
	if after := spoolTree(t, dir); len(after) != len(before) {
		t.Error("Compute changed the spool")
	}

	// A registry that cannot be read degrades to the spool, and is counted.
	_, h, err = Compute(dir, testRegistry(t, a), []Dir{{Agent: a, Path: filepath.Join(home, "missing")}}, Options{}, now)
	if err != nil || h.RegistryUnavailable != 1 {
		t.Errorf("missing registry: %v %+v", err, h)
	}
}

package state_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/policy"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// The GATE-G1 live case (evidence 9(b), ADR-019), replayed in UTC-5: a
// bg-spare (pid 6659) started 20:36:10Z and was claimed 5.6 h later. It is
// seeded from `agents --json` (start unknown), then its registry record is
// read every poll with liveness, re-listed every 30 s, dropped after
// ExitedTTL once exited, and any Error is clicked (Seen) as the live banner
// was. Before the fix: crash → seen → exited → drop → `:0` → re-crash.
func TestLiveCase6659Replay(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("UTC-5", -5*3600)
	defer func() { time.Local = old }()
	real := time.Date(2026, 12, 9, 20, 36, 10, 0, time.UTC)
	dir := t.TempDir()
	// The live record (kind bg, status shell, startedAt 02:12:12Z), sanitised.
	rec, err := os.ReadFile(filepath.Join("testdata", "registry-bg-spare-6659.json"))
	if err == nil {
		err = os.MkdirAll(filepath.Join(dir, "sessions"), 0o700)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "sessions", "6659.json"), rec, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	listing := []agent.Observation{{Agent: claudecode.ID, Source: agent.FromAgents, Status: agent.StatusBusy, SessionKind: agent.Background,
		Session: agent.SessionRef{PID: 6659, SessionID: "e3a92343-0000-4000-8000-000000000000"}}}
	e := state.New(state.Options{Alive: func(pid int, start time.Time) bool {
		return pid == 6659 && (start.IsZero() || start.Unix() == real.Unix())
	}})
	src := &state.Sources{Engine: e, Dirs: []state.Dir{{Agent: claudecode.New(), Path: dir}}}
	now := time.Date(2026, 12, 10, 6, 22, 15, 0, time.UTC)
	// The policy core with a fake notifier, as banners_test.go's harness.
	fake := &notify.Fake{Now: func() time.Time { return now }}
	p := policy.New(policy.Options{Notify: config.Defaults().Notify, Notifier: fake, Branch: func(string) string { return "" },
		Seen: func(k string, at time.Time) []state.Change { return e.Seen(k, at, state.SeenClick) }}, nil)
	var crashes int
	step := func(cs []state.Change) {
		for _, c := range cs {
			if c.Cause == state.CauseCrash {
				crashes++
			}
		}
		p.Handle(cs, e.Session, now)
	}
	step(e.Reconcile(dir, listing, now, true)) // what Sources.Reconcile folds
	for i, end := 1, now.Add(3*state.DefaultExitedTTL+5*time.Minute); now.Before(end); i++ {
		now = now.Add(state.DefaultRegistryPoll)
		step(src.PollRegistry(now))
		step(e.Tick(now))
		if i%15 == 0 {
			step(e.Reconcile(dir, listing, now, true))
		}
		for _, s := range e.Sessions() {
			if s.State == state.Error {
				step(e.Seen(s.Key, now, state.SeenClick))
			}
		}
		p.Tick(e.Session, now)
	}
	if ss := e.Sessions(); crashes != 0 || len(ss) != 1 || ss[0].Key != state.Key(dir, 6659, real) {
		t.Errorf("%d crashes; sessions %v, want one keyed by the real start", crashes, ss)
	}
	for _, b := range fake.Posts() {
		if strings.Contains(b.Subtitle, "Exited unexpectedly") {
			t.Errorf("banner posted for a live process: %s %s", b.Kind, b.Subtitle)
		}
	}
}

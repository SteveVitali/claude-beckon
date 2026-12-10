package state

import (
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// The start-adoption guard (REQ-AR-13, REQ-A-16, ADR-019): a start the live
// process contradicts is never adopted, never re-keys a session and never
// turns into a crash; it is counted once per (dir, pid, start).
const guardDir = "/h/.claude"

// skews is every non-zero offset within ±14 h by half hours, plus +5:45 and
// +12:45: every UTC offset a local-time misreading could add.
func skews() []time.Duration {
	out := []time.Duration{5*time.Hour + 45*time.Minute, 12*time.Hour + 45*time.Minute}
	for h := -28; h <= 28; h++ {
		if h != 0 {
			out = append(out, time.Duration(h)*30*time.Minute)
		}
	}
	return out
}

func registryAt(start time.Time, id string, st agent.SessionStatus, at time.Time) agent.Observation {
	return agent.Observation{Agent: "test", Source: agent.FromRegistry, Status: st, UpdatedAt: at, SessionKind: agent.Background,
		Session: agent.SessionRef{ConfigDir: guardDir, PID: 100, Start: start, SessionID: id}}
}

// guarded builds the two preconditions, both named by `agents --json`: a
// session it seeded with its start unknown, and one a hook created first.
func guarded(pre string, real time.Time) (*Engine, string) {
	e := New(Options{Alive: func(pid int, s time.Time) bool { return pid == 100 && (s.IsZero() || s.Unix() == real.Unix()) }})
	key := Key(guardDir, 100, time.Time{})
	if pre == "hook" {
		e.Apply(agent.Event{Kind: agent.SessionStart, Agent: "test", Time: t0, SessionKind: agent.Background,
			Session: agent.SessionRef{ConfigDir: guardDir, PID: 100, Start: real, SessionID: "s1"}}, nil)
		key = Key(guardDir, 100, real)
	}
	e.Reconcile(guardDir, []agent.Observation{{Agent: "test", Source: agent.FromAgents, Status: agent.StatusIdle, SessionKind: agent.Background,
		Name: "live", Job: "job-new", Version: "2.1.340", Session: agent.SessionRef{PID: 100, SessionID: "s1"}}}, t0, true)
	return e, key
}

// AC3: a reading skewed by any UTC offset, injected directly (not through
// procStart), for a pid alive with its real start.
func TestSkewedStartNeverCrashesALivePid(t *testing.T) {
	real := t0.Add(-6 * time.Hour)
	for _, pre := range []string{"agents seed", "hook"} {
		t.Run(pre, func(t *testing.T) {
			e, key := guarded(pre, real)
			now := t0
			var all []Change
			for range 2 { // the same skewed records, polled again
				for _, d := range skews() {
					now = now.Add(time.Second)
					all = append(all, e.Observe(registryAt(real.Add(d), "s1", agent.StatusShell, now), now)...)
					all = append(all, e.CheckLiveness(now)...)
				}
			}
			// The reading names the session by its id: its status applies, its
			// start does not; each distinct start counts once.
			ss := e.Sessions()
			if hasCause(all, CauseCrash) || len(ss) != 1 || ss[0].Key != key || ss[0].State != Background ||
				e.Health.RegistryStartMismatch != len(skews()) {
				t.Fatalf("changes %v, sessions %v, registry_start_mismatch %d", causes(all), ss, e.Health.RegistryStartMismatch)
			}
			if pre == "agents seed" { // the hook path: an event of a process gone since, its pid reused
				gone := real.Add(5*time.Hour + 15*time.Minute)
				e.Apply(agent.Event{Kind: agent.Notification, Agent: "test", Time: now,
					Session: agent.SessionRef{ConfigDir: guardDir, PID: 100, Start: gone, SessionID: "s2"}}, nil)
				_, own := e.Session(Key(guardDir, 100, gone)) // its own session (REQ-A-16), not the live one's
				if s, ok := e.Session(key); !ok || s.Start != nil || s.SessionID != "s1" || !own || e.Health.RegistryStartMismatch != len(skews())+1 {
					t.Errorf("an event re-keyed the live session to a contradicted start: %+v", s)
				}
			}
			now = now.Add(time.Second) // the real start is still adopted
			e.Observe(registryAt(real, "s1", agent.StatusShell, now), now)
			if _, ok := e.Session(Key(guardDir, 100, real)); !ok {
				t.Errorf("real start not adopted: %v", e.Sessions())
			}
		})
	}
}

// AC3: the registry keeps a killed process's record (note 08 F6). When a new
// live process holds the same pid, that stale record (the dead process's
// correct start, another session id) never moves the live session nor
// overwrites its fields.
func TestStaleRecordOfAReusedPid(t *testing.T) {
	live, dead := t0.Add(-time.Hour), t0.Add(-3*time.Hour)
	for _, pre := range []string{"agents seed", "hook"} {
		t.Run(pre, func(t *testing.T) {
			e, key := guarded(pre, live)
			before, _ := e.Session(key)
			stale := registryAt(dead, "old", agent.StatusWaiting, t0.Add(time.Minute))
			stale.Block, stale.Name, stale.Job, stale.Version, stale.Needs = agent.BlockPermission, "stale", "job-old", "0.0.1", "stale needs"
			cs := e.Observe(stale, t0.Add(time.Minute))
			cs = append(cs, e.CheckLiveness(t0.Add(time.Minute))...)
			after, ok := e.Session(key)
			if !ok || len(e.Sessions()) != 1 || len(cs) != 0 || after.State != before.State || after.Job != "job-new" ||
				after.Name != "live" || after.SessionID != "s1" || after.Version != "2.1.340" || after.Needs != "" {
				t.Errorf("stale record moved or overwrote the live session: %+v, changes %v", after, causes(cs))
			}
		})
	}
}

// AC3: a restored `:0` session whose process died while the daemon was down
// joins its replayed hook events (their start is sysctl's, REQ-AR-7): one
// session, a clean exit, no crash.
func TestDeadPidReplayJoinsRestoredSession(t *testing.T) {
	real := t0.Add(-time.Hour)
	k0 := Key(guardDir, 100, time.Time{})
	e := Restore(Options{Alive: func(int, time.Time) bool { return false }}, []Session{{Key: k0, Banner: BannerKey(k0),
		Agent: "test", ConfigDir: guardDir, PID: 100, Kind: agent.Interactive, State: Working, Since: t0.Add(-time.Minute),
		Seen: true, SessionID: "s1", Turn: &Turn{Start: t0.Add(-time.Minute)}}}, Health{})
	ref := agent.SessionRef{ConfigDir: guardDir, PID: 100, Start: real, SessionID: "s1"}
	cs := e.Apply(agent.Event{Kind: agent.Stop, Agent: "test", Time: t0.Add(-30 * time.Second), Session: ref}, nil)
	cs = append(cs, e.Apply(agent.Event{Kind: agent.SessionEnd, Agent: "test", Time: t0.Add(-20 * time.Second), Session: ref}, nil)...)
	cs = append(cs, e.CheckLiveness(t0)...)
	ss := e.Sessions()
	if len(ss) != 1 || ss[0].Key != Key(guardDir, 100, real) || ss[0].State != Exited || hasCause(cs, CauseCrash) ||
		hasCause(cs, CauseNew) || e.Health.RegistryStartMismatch != 0 {
		t.Errorf("replay: sessions %v, changes %v, mismatches %d", ss, causes(cs), e.Health.RegistryStartMismatch)
	}
}

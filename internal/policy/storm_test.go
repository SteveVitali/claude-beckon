package policy

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// bgStop is the Stop that left s in background after an episode of ep.
func (w *world) bgStop(name string, ep time.Duration, mut ...func(*state.Session)) state.Session {
	s := w.session(name, state.Background, append([]func(*state.Session){func(s *state.Session) {
		s.Episode = &state.Episode{Start: w.now.Add(-ep), Background: true}
		s.Tasks = []agent.Task{{ID: "t1", Type: "shell"}}
	}}, mut...)...)
	w.handle(state.Change{Key: s.Key, At: w.now, From: state.Working, To: state.Background, Cause: state.CauseStop})
	return s
}

// REQ-PO-3: background_stop. "always" posts at every Stop with work in flight
// once the episode has lasted min_turn (replacing); "after_grace" posts once
// if still background after background_grace; "never" posts nothing.
func TestBackgroundStopModes(t *testing.T) {
	w := newWorld(t)
	w.bgStop("short", 29*time.Second)
	w.want()
	s := w.bgStop("a", 12*time.Minute, func(s *state.Session) {
		s.Tasks = append(s.Tasks, agent.Task{ID: "t2", Type: "shell"})
		s.Subagents = []state.Subagent{{ID: "x"}}
	})
	w.want("done: Turn ended · 2 shells, 1 subagent still running · 12m")
	if b := w.fake.Posts()[0]; b.Key != s.Banner || b.Sound != "default" {
		t.Errorf("banner %+v", b)
	}
	// A later Stop still in background replaces it; resuming work clears it.
	w.at(time.Minute)
	w.handle(state.Change{Key: s.Key, At: w.now, From: state.Background, To: state.Background, Cause: state.CauseStop})
	w.want("done: Turn ended · 2 shells, 1 subagent still running · 12m",
		"done: Turn ended · 2 shells, 1 subagent still running · 13m")
	s.State = state.Working
	w.sessions[s.Key] = s
	w.handle(state.Change{Key: s.Key, At: w.now, From: state.Background, To: state.Working, Cause: state.CauseTurn})
	if c := w.fake.Calls(); c[len(c)-1].Op != "remove" {
		t.Errorf("not cleared at resume: %+v", c[len(c)-1])
	}

	g := newWorld(t, func(n *config.Notify) { n.BackgroundStop = "after_grace" })
	a := g.bgStop("a", time.Hour)
	g.at(9 * time.Minute)
	g.handle(state.Change{Key: a.Key, At: g.now, From: state.Background, To: state.Background, Cause: state.CauseStop})
	if due, ok := g.p.Due(); !ok || !due.Equal(g.now.Add(time.Minute)) {
		t.Errorf("due %v %v: the grace runs from entering background", due, ok)
	}
	g.at(time.Minute)
	g.tick()
	g.at(time.Hour)
	g.tick()
	g.want("done: Turn ended · 1 shell still running · 1h 10m")
	// Left background inside the grace: nothing.
	b := g.bgStop("b", time.Hour)
	b.State = state.Done
	g.sessions[b.Key] = b
	g.handle(state.Change{Key: b.Key, At: g.now, From: state.Background, To: state.Done, Cause: state.CauseStop})
	g.at(time.Hour)
	g.tick()
	g.want("done: Turn ended · 1 shell still running · 1h 10m")

	n := newWorld(t, func(n *config.Notify) { n.BackgroundStop = "never" })
	n.bgStop("a", time.Hour)
	n.at(time.Hour)
	n.tick()
	n.want()
}

// REQ-PO-4: while blocked, re-post (replacing) at each escalate age from the
// first post; a suppressed first post counts; the ladder stops after its
// last step and resets on a new block.
func TestEscalationLadder(t *testing.T) {
	w := newWorld(t)
	w.sup = true // the first post is suppressed: it still starts the ladder (REQ-PO-7)
	s := w.session("a", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(s))
	w.at(2 * time.Second)
	w.tick()
	w.sup = false
	w.want()
	w.at(10*time.Minute - time.Second)
	w.tick()
	w.want()
	w.at(time.Second)
	w.tick()
	w.want("blocked: Still waiting on you · 10m")
	if b := w.fake.Posts()[0]; b.Key != s.Banner || b.Sound != "Glass" {
		t.Errorf("escalation %+v: want the session's key and the blocked sound", b)
	}
	if due, _ := w.p.Due(); !due.Equal(w.now.Add(20 * time.Minute)) {
		t.Errorf("next step due %v", due)
	}
	w.at(20 * time.Minute)
	w.tick()
	w.at(90 * time.Minute)
	w.tick()
	w.at(24 * time.Hour)
	w.tick()
	w.want("blocked: Still waiting on you · 10m", "blocked: Still waiting on you · 30m", "blocked: Still waiting on you · 2h 00m")
	if _, ok := w.p.Due(); ok {
		t.Error("the ladder did not stop after its last step")
	}

	// A new block resets the ladder; leaving blocked ends it.
	r := newWorld(t)
	b := r.session("b", state.Blocked, blocked(agent.BlockPermission, r.now, "Bash", ""))
	r.handle(block(b))
	r.at(2 * time.Second)
	r.tick()
	r.at(5 * time.Minute)
	b = r.session("b", state.Blocked, blocked(agent.BlockQuestion, r.now, "", ""))
	r.handle(block(b))
	r.at(2 * time.Second)
	r.tick()
	r.at(9 * time.Minute)
	r.tick()
	r.want("blocked: Needs your permission · Bash", "blocked: Asked you a question")
	r.at(time.Minute)
	r.tick()
	r.want("blocked: Needs your permission · Bash", "blocked: Asked you a question", "blocked: Still waiting on you · 10m")
	b.State, b.Block = state.Working, nil
	r.sessions[b.Key] = b
	r.handle(state.Change{Key: b.Key, At: r.now, From: state.Blocked, To: state.Working, Cause: state.CauseUnblocked})
	r.at(time.Hour)
	r.tick()
	if n := len(r.posts()); n != 3 {
		t.Errorf("%d posts after the block cleared", n)
	}
}

// REQ-PO-8: more than storm_threshold banners within storm_window post one
// digest instead; the window's showing banners join it, held-back blocked
// sessions keep escalating, and the digest goes with its last session.
func TestStormGuard(t *testing.T) {
	w := newWorld(t)
	stop := w.now
	var ss []state.Session
	for i := range 4 {
		s := w.session(fmt.Sprintf("d%d", i), state.Done, func(s *state.Session) { s.StopAt = &stop })
		w.handle(quiescent(s, time.Hour, false))
		ss = append(ss, s)
		w.at(time.Second)
	}
	if n := len(w.fake.Posts()); n != 4 {
		t.Fatalf("%d posts, want 4 below the threshold", n)
	}
	b := w.session("b", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(b))
	w.at(2 * time.Second)
	w.tick()
	showing, _ := w.fake.List()
	if len(showing) != 1 || showing[0].Key != notify.DigestKey || showing[0].Subtitle != "1 waiting · 4 finished" {
		t.Fatalf("showing %+v, want the digest alone", showing)
	}
	d := w.fake.Posts()[4]
	if d.Title != "5 sessions need you" || d.Sound != "Glass" || !strings.Contains(d.Body, "d0") || d.Kind != notify.KindBlocked {
		t.Errorf("digest %+v", d)
	}
	// Inside the storm, the next banner joins the digest too.
	e := w.session("e", state.Error, func(s *state.Session) { s.Error = "rate_limit" })
	w.handle(state.Change{Key: e.Key, At: w.now, From: state.Working, To: state.Error, Cause: state.CauseFailure})
	if p := w.fake.Posts(); p[len(p)-1].Key != notify.DigestKey || p[len(p)-1].Subtitle != "1 waiting · 1 failed · 4 finished" {
		t.Errorf("last post %+v", p[len(p)-1])
	}
	// The held-back block escalates on its own clock, once the storm has passed.
	w.at(10 * time.Minute)
	w.tick()
	if p := w.fake.Posts(); p[len(p)-1].Subtitle != "Still waiting on you · 10m" || p[len(p)-1].Key != b.Banner {
		t.Errorf("escalation %+v", p[len(p)-1])
	}
	// Seen one by one, the digest goes with the last session it holds.
	for _, s := range append(ss, e) {
		s.State = state.Idle
		w.sessions[s.Key] = s
		before := len(w.fake.Calls())
		w.handle(state.Change{Key: s.Key, At: w.now, From: state.Done, To: state.Idle, Cause: state.CauseSeen})
		removed := len(w.fake.Calls()) > before
		if last := s.Key == e.Key; removed != last {
			t.Errorf("%s seen: digest removed %v", s.Name, removed)
		}
	}
	if showing, _ := w.fake.List(); len(showing) != 1 || showing[0].Key != b.Banner {
		t.Errorf("showing %+v, want only the escalated block", showing)
	}
}

// Operator decision 2026-12-10T08:34:53Z ("One digest banner"): blocks found
// waiting at the daemon's start go out as one digest after the grace, and
// never escalate; a single one posts on its own.
func TestStartupBlocksDigest(t *testing.T) {
	w := newWorld(t)
	var ss []state.Session
	for i := range 3 {
		ss = append(ss, w.session(fmt.Sprintf("old%d", i), state.Blocked,
			blocked(agent.BlockPermission, w.now.Add(-time.Duration(i+1)*time.Hour), "Bash", "")))
	}
	fresh := w.session("fresh", state.Blocked, blocked(agent.BlockQuestion, w.now.Add(-time.Second), "", ""))
	w.p.Reconcile(nil, append(ss, fresh), w.now)
	w.tick()
	w.want()
	w.at(time.Second)
	w.tick()
	w.want()
	w.at(time.Second)
	w.tick()
	w.want("blocked: 4 waiting")
	// Blocks begun after the start escalate; start-up ones do not.
	w.at(time.Minute) // past the storm window
	late := w.session("late", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(late))
	w.at(2 * time.Second)
	w.tick()
	w.at(10 * time.Minute)
	w.tick()
	w.want("blocked: 4 waiting", "blocked: Needs your permission · Bash", "blocked: Still waiting on you · 10m")
	if p := w.fake.Posts(); p[2].Key != late.Banner {
		t.Errorf("escalated %s, want the late block", p[2].Key)
	}

	one := newWorld(t)
	s := one.session("old", state.Blocked, blocked(agent.BlockPermission, one.now.Add(-time.Hour), "Bash", ""))
	one.p.Reconcile(nil, []state.Session{s}, one.now)
	one.tick()
	one.want("blocked: Needs your permission · Bash")
	one.at(time.Hour)
	one.tick()
	one.want("blocked: Needs your permission · Bash")
}

// REQ-PO-10: a muted session still moves but posts nothing; when the mute
// expires, its next banner posts. (The daemon's Muted reads mutes.json
// through store.Mute.Active: daemon TestMuteAndSnooze.)
func TestMuteExpiry(t *testing.T) {
	w := newWorld(t)
	until := w.now.Add(time.Hour)
	w.p.opt.Muted = func(s state.Session, now time.Time) bool { return now.Before(until) }
	stop := w.now
	s := w.session("a", state.Done, func(s *state.Session) { s.StopAt = &stop })
	w.handle(quiescent(s, time.Hour, false))
	w.want()
	w.at(time.Hour)
	w.handle(quiescent(s, time.Hour, false))
	w.want("done: Finished · 1h 00m")
}

// REQ-PO-12: each kind's sound, configurable, empty for silent.
func TestSounds(t *testing.T) {
	w := newWorld(t, func(n *config.Notify) { n.Sounds = config.Sounds{Blocked: "Ping", Done: "", Error: "Basso"} })
	stop := w.now
	d := w.session("d", state.Done, func(s *state.Session) { s.StopAt = &stop })
	w.handle(quiescent(d, time.Hour, false))
	e := w.session("e", state.Error)
	w.handle(state.Change{Key: e.Key, At: w.now, To: state.Error, Cause: state.CauseCrash})
	b := w.session("b", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(b))
	w.at(2 * time.Second)
	w.tick()
	var got []string
	for _, p := range w.fake.Posts() {
		got = append(got, string(p.Kind)+"="+p.Sound)
	}
	if strings.Join(got, " ") != "done= error=Basso blocked=Ping" {
		t.Errorf("sounds %q", got)
	}
}

// notify.background_sessions = false silences background sessions only
// (REQ-PO-9: they post like interactive ones by default).
func TestBackgroundSessionsSwitch(t *testing.T) {
	stop := time.Now()
	for _, on := range []bool{true, false} {
		w := newWorld(t, func(n *config.Notify) { n.BackgroundSessions = on })
		s := w.session("bg", state.Done, func(s *state.Session) { s.Kind = agent.Background; s.StopAt = &stop })
		w.handle(quiescent(s, time.Hour, false))
		if got := len(w.posts()); got != map[bool]int{true: 1, false: 0}[on] {
			t.Errorf("background_sessions=%v: %d posts", on, got)
		}
	}
}

// D-T7-4: a second health problem the same day replaces the first in the
// shared group, so its banner names both; a new day starts afresh.
func TestHealthBannersNameTheDaysProblems(t *testing.T) {
	w := newWorld(t)
	w.p.Health("notifier", notify.Banner{Title: "claude-beckon", Subtitle: "Notifications need you", Body: "allow it"}, w.now)
	w.p.Health("hooks /a", notify.Banner{Title: "claude-beckon", Subtitle: "Hooks missing", Body: "run init"}, w.now)
	p := w.fake.Posts()
	if len(p) != 2 || p[1].Key != notify.HealthKey || p[1].Subtitle != "2 problems need you" ||
		p[1].Body != "Hooks missing: run init · Notifications need you: allow it" {
		t.Fatalf("posts %+v", p)
	}
	w.at(24 * time.Hour)
	w.p.Health("hooks /a", notify.Banner{Subtitle: "Hooks missing", Body: "run init"}, w.now)
	if p := w.fake.Posts(); p[2].Subtitle != "Hooks missing" {
		t.Errorf("next day %+v", p[2])
	}
}

// Every decision is logged in UTC, whatever zone the clock reads in (OPEN
// FINDINGS 2026-12-10: events.log mixed local and UTC).
func TestDecisionsLoggedInUTC(t *testing.T) {
	var got []Decision
	p := New(Options{Notify: config.Defaults().Notify, Notifier: &notify.Fake{}, Log: func(d Decision) { got = append(got, d) }}, nil)
	now := time.Date(2026, 12, 10, 3, 0, 0, 0, time.FixedZone("EST", -5*3600))
	p.Health("x", notify.Banner{Subtitle: "s"}, now)
	if len(got) != 1 || got[0].At.Location() != time.UTC || !got[0].At.Equal(now) {
		t.Errorf("decisions %+v", got)
	}
}

// One session's banners replace each other on screen: however fast they
// come, they are never a storm.
func TestStormCountsSessions(t *testing.T) {
	w := newWorld(t)
	stop := w.now
	s := w.session("a", state.Done, func(s *state.Session) { s.StopAt = &stop })
	for i := range 8 {
		w.handle(quiescent(s, time.Duration(i+1)*time.Minute, false))
		w.at(time.Second)
	}
	for _, b := range w.fake.Posts() {
		if b.Key == notify.DigestKey {
			t.Fatalf("a digest for one session: %q", w.posts())
		}
	}
}

// REQ-PO-4, REQ-AR-8: the policy keeps wall-clock times. A time.Now()
// carries a monotonic reading, which stops in a sleep, so a ladder or storm
// window kept on it would measure a 10m step from before a sleep as not yet
// due at wake.
func TestPolicyRunsOnTheWallClock(t *testing.T) {
	w := newWorld(t)
	w.now = time.Now() // monotonic reading, as the daemon's clock gives
	w.p.Reconcile(nil, nil, w.now)
	mono := func(t time.Time) bool { return strings.Contains(t.String(), " m=") }
	if mono(w.p.start) {
		t.Errorf("start %v keeps a monotonic reading", w.p.start)
	}
	stop := w.now
	d := w.session("d", state.Done, func(s *state.Session) { s.StopAt = &stop })
	w.handle(quiescent(d, time.Hour, false))
	if len(w.p.window) != 1 || mono(w.p.window[0].at) {
		t.Errorf("Handle: storm window %+v keeps a monotonic reading", w.p.window)
	}
	s := w.session("a", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(s))
	w.at(2 * time.Second)
	w.tick()
	w.want("done: Finished · 1h 00m", "blocked: Needs your permission · Bash")
	if l := w.p.esc[s.Key]; l == nil || mono(l.first) {
		t.Errorf("ladder %+v keeps a monotonic reading", l)
	}
	for _, x := range w.p.window {
		if mono(x.at) {
			t.Errorf("storm window entry %+v keeps a monotonic reading", x)
		}
	}
	// the daemon's path: Step alone
	v := newWorld(t)
	v.now = time.Now()
	b := v.session("b", state.Blocked, blocked(agent.BlockPermission, v.now, "Bash", ""))
	v.p.Step([]state.Change{block(b)}, v.get, v.now)
	v.at(2 * time.Second)
	v.p.Step(nil, v.get, v.now)
	v.want("blocked: Needs your permission · Bash")
	if l := v.p.esc[b.Key]; l == nil || mono(l.first) {
		t.Errorf("Step: ladder %+v keeps a monotonic reading", l)
	}
	for _, x := range v.p.window {
		if mono(x.at) {
			t.Errorf("Step: storm window entry %+v keeps a monotonic reading", x)
		}
	}
}

// REQ-AR-8, REQ-PO-8: at wake the banners Handle would post (done
// confirmations, crashes) and the ones Tick would post (expired graces)
// meet the storm guard together: one digest, no banner posted first and
// taken down after.
func TestStepFlushesOnce(t *testing.T) {
	w := newWorld(t)
	var cs []state.Change
	for i := range 3 {
		stop := w.now
		s := w.session(fmt.Sprintf("d%d", i), state.Done, func(s *state.Session) { s.StopAt = &stop })
		cs = append(cs, quiescent(s, time.Hour, false))
	}
	for i := range 2 {
		b := w.session(fmt.Sprintf("b%d", i), state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
		w.handle(block(b))
	}
	w.at(time.Hour) // the sleep
	w.p.Step(cs, w.get, w.now)
	w.want("blocked: 2 waiting · 3 finished") // the digest, at its most urgent kind
	for _, c := range w.fake.Calls() {
		if c.Op == "remove" {
			t.Errorf("a banner was posted and taken down: %+v", c)
		}
	}
}

// REQ-PO-4: an escalation re-post is triggered by the block, so a reading
// that unblocks the session dated before the re-post (a registry status
// time, a seen poll's start) still clears it.
func TestEscalationClearedByEarlierUnblock(t *testing.T) {
	w := newWorld(t)
	s := w.session("a", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(s))
	w.at(2 * time.Second)
	w.tick()
	w.at(10 * time.Minute)
	w.tick()
	w.want("blocked: Needs your permission · Bash", "blocked: Still waiting on you · 10m")
	s.State, s.Block = state.Working, nil
	w.sessions[s.Key] = s
	w.handle(state.Change{Key: s.Key, At: w.now.Add(-time.Second), From: state.Blocked, To: state.Working, Cause: state.CauseUnblocked})
	if c := w.fake.Calls(); c[len(c)-1].Op != "remove" {
		t.Errorf("the escalation banner stayed up: %+v", c[len(c)-1])
	}
	if _, ok := w.p.Banner(s.Key); ok {
		t.Error("the record stayed")
	}
}

// REQ-PO-8, REQ-AR-7: a digest the notifier still shows with no session
// held by it (its records were lost with the daemon) is taken down.
func TestReconcileRemovesOrphanDigest(t *testing.T) {
	w := newWorld(t)
	w.fake.Post(notify.Banner{Key: notify.DigestKey, Subtitle: "5 sessions need you"})
	listed, _ := w.fake.List()
	w.p.Reconcile(listed, nil, w.now)
	if c := w.fake.Calls(); c[len(c)-1].Op != "remove" || c[len(c)-1].Banner.Key != notify.DigestKey {
		t.Errorf("calls %+v: the orphaned digest stayed", c)
	}
}

// REQ-PO-3: an after_grace timer survives a daemon restart: Reconcile
// re-arms it from when the session entered background.
func TestAfterGraceSurvivesRestart(t *testing.T) {
	w := newWorld(t, func(n *config.Notify) { n.BackgroundStop = "after_grace" })
	s := w.session("a", state.Background, func(s *state.Session) {
		s.Since = w.now.Add(-5 * time.Minute)
		s.Episode = &state.Episode{Start: w.now.Add(-time.Hour), Background: true}
		s.Tasks = []agent.Task{{ID: "t1", Type: "shell"}}
	})
	w.p.Reconcile(nil, []state.Session{s}, w.now)
	if due, ok := w.p.Due(); !ok || !due.Equal(s.Since.Add(10*time.Minute)) {
		t.Fatalf("due %v %v, want background entry + background_grace", due, ok)
	}
	w.at(5 * time.Minute)
	w.tick()
	w.want("done: Turn ended · 1 shell still running · 1h 05m")
}

// REQ-AR-8, REQ-D-7: a wake does not re-post a block the operator has
// already seen (its banner cleared by the presence poll or a click).
func TestWakeLeavesSeenBlocks(t *testing.T) {
	w := newWorld(t)
	w.p.Reconcile(nil, nil, w.now)
	s := w.session("a", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(s))
	w.at(2 * time.Second)
	w.tick()
	w.handle(state.Change{Key: s.Key, At: w.now, From: state.Blocked, To: state.Blocked, Cause: state.CauseSeen})
	if _, ok := w.p.Banner(s.Key); ok {
		t.Fatal("seen did not clear the block's banner")
	}
	w.at(time.Hour) // a sleep
	listed, _ := w.fake.List()
	w.p.Reconcile(listed, []state.Session{w.sessions[s.Key]}, w.now)
	w.at(5 * time.Second)
	w.tick()
	// the ladder still runs (seen is not an answer; REQ-PO-7 counts even a
	// suppressed post), once for the steps missed in the sleep, but the
	// block's first banner is not posted again
	w.want("blocked: Needs your permission · Bash", "blocked: Still waiting on you · 1h 00m")
}

// REQ-AG-7: a Codex or Devin session's banner title carries its agent id,
// before any profile; Claude Code's carries none.
func TestTitleAgentTag(t *testing.T) {
	p := New(Options{Notify: config.Defaults().Notify, Notifier: &notify.Fake{}, Branch: func(string) string { return "" }}, nil)
	for agentID, want := range map[string]string{"claude-code": "proj", "codex": "[codex] proj", "devin": "[devin] proj"} {
		if got := p.title(state.Session{Agent: agentID, Cwd: "/w/proj"}); got != want {
			t.Errorf("%s: %q, want %q", agentID, got, want)
		}
	}
}

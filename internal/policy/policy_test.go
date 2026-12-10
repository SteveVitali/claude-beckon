package policy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// world is a fake clock, a fake notifier and hand-built sessions.
type world struct {
	t        *testing.T
	now      time.Time
	fake     *notify.Fake
	sessions map[string]state.Session
	p        *Policy
	sup      bool
	seen     []string
}

func newWorld(t *testing.T, mut ...func(*config.Notify)) *world {
	w := &world{t: t, now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), sessions: map[string]state.Session{}}
	w.fake = &notify.Fake{Now: func() time.Time { return w.now }}
	cfg := config.Defaults().Notify
	for _, m := range mut {
		m(&cfg)
	}
	w.p = New(Options{Notify: cfg, Notifier: w.fake, Suppress: w, Branch: func(string) string { return "" },
		Seen: func(key string, at time.Time) []state.Change {
			w.seen = append(w.seen, key)
			s := w.sessions[key]
			from := s.State
			s.State, s.Seen = state.Idle, true
			w.sessions[key] = s
			return []state.Change{{Key: key, At: at, From: from, To: state.Idle, Cause: state.CauseSeen}}
		}}, nil)
	return w
}

func (w *world) Suppress(state.Session, time.Time) bool { return w.sup }

func (w *world) get(k string) (state.Session, bool) { s, ok := w.sessions[k]; return s, ok }

// session adds an interactive session named name in state st.
func (w *world) session(name string, st state.Name, mut ...func(*state.Session)) state.Session {
	key := "/c:" + name + ":1"
	s := state.Session{Key: key, Banner: state.BannerKey(key), Kind: agent.Interactive, Name: name, State: st, Since: w.now}
	for _, m := range mut {
		m(&s)
	}
	w.sessions[key] = s
	return s
}

func (w *world) handle(cs ...state.Change) { w.p.Handle(cs, w.get, w.now) }
func (w *world) tick()                     { w.p.Tick(w.get, w.now) }
func (w *world) at(d time.Duration)        { w.now = w.now.Add(d) }

func (w *world) posts() []string {
	var out []string
	for _, b := range w.fake.Posts() {
		out = append(out, string(b.Kind)+": "+b.Subtitle)
	}
	return out
}

func (w *world) want(posts ...string) {
	w.t.Helper()
	if got := w.posts(); strings.Join(got, "|") != strings.Join(posts, "|") {
		w.t.Fatalf("posts %q, want %q", got, posts)
	}
}

func blocked(kind agent.BlockKind, since time.Time, tool, detail string) func(*state.Session) {
	return func(s *state.Session) {
		s.Block = &state.Block{Kind: kind, Since: since, Tool: tool, Detail: detail}
		s.Since = since
	}
}

func block(s state.Session) state.Change {
	return state.Change{Key: s.Key, At: s.Block.Since, From: state.Working, To: state.Blocked, Block: s.Block.Kind, Cause: state.CauseBlocked}
}

// REQ-PO-1: a block posts only once blocked_grace has run with the session
// still blocked on it; one that clears inside the grace never posts.
func TestNeedsInputGraceAndCancel(t *testing.T) {
	w := newWorld(t)
	s := w.session("a", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", "make test"))
	w.handle(block(s))
	if due, ok := w.p.Due(); !ok || !due.Equal(w.now.Add(2*time.Second)) {
		t.Fatalf("due %v %v, want the block + 2 s", due, ok)
	}
	w.at(1999 * time.Millisecond)
	w.tick()
	w.want()
	w.at(time.Millisecond)
	w.tick()
	w.want("blocked: Needs your permission · Bash")
	if b := w.fake.Posts()[0]; b.Key != s.Banner || b.Body != "make test" || b.Title != "a" {
		t.Errorf("banner %+v", b)
	}

	// Cleared inside the grace: no banner, and nothing pending.
	w2 := newWorld(t)
	s2 := w2.session("b", state.Blocked, blocked(agent.BlockQuestion, w2.now, "AskUserQuestion", "Tea?"))
	w2.handle(block(s2))
	w2.at(time.Second)
	s2.State, s2.Block = state.Working, nil
	w2.sessions[s2.Key] = s2
	w2.handle(state.Change{Key: s2.Key, At: w2.now, From: state.Blocked, To: state.Working, Cause: state.CauseUnblocked})
	w2.at(5 * time.Second)
	w2.tick()
	w2.want()
	if _, ok := w2.p.Due(); ok {
		t.Error("a cleared block left its grace timer")
	}
}

// REQ-PO-1 / REQ-ST-8: a registry-derived block's grace runs from the
// reading's status time, not from when the daemon saw it.
func TestRegistryBlockGraceFromStatusTime(t *testing.T) {
	w := newWorld(t)
	since := w.now.Add(-5 * time.Second)
	s := w.session("r", state.Blocked, blocked(agent.BlockDialog, since, "", ""))
	w.handle(state.Change{Key: s.Key, At: since, To: state.Blocked, Block: agent.BlockDialog, Cause: state.CauseNew})
	w.tick()
	w.want("blocked: Needs your input")
}

// A block that posted and then a newer block on the same session: the new
// one waits for its own grace, and replaces the banner.
func TestNewBlockRearms(t *testing.T) {
	w := newWorld(t)
	s := w.session("a", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", "ls"))
	w.handle(block(s))
	w.at(2 * time.Second)
	w.tick()
	w.at(10 * time.Second)
	s = w.session("a", state.Blocked, blocked(agent.BlockQuestion, w.now, "AskUserQuestion", "Q?"))
	w.handle(block(s))
	w.tick()
	w.want("blocked: Needs your permission · Bash")
	w.at(2 * time.Second)
	w.tick()
	w.want("blocked: Needs your permission · Bash", "blocked: Asked you a question")
	if n := len(w.fake.Calls()); n != 2 {
		t.Errorf("%d calls: a replacement is a post, not a remove and a post", n)
	}
}

func quiescent(s state.Session, ep time.Duration, bg bool) state.Change {
	return state.Change{Key: s.Key, At: s.Since, From: state.Done, To: state.Done, Cause: state.CauseQuiescent, Episode: ep, AfterBackground: bg}
}

// REQ-PO-2: finished at confirmed quiescence when the episode lasted
// min_turn, saying so when it waited for background work.
func TestFinishedMinTurn(t *testing.T) {
	w := newWorld(t)
	stop := w.now
	s := w.session("a", state.Done, func(s *state.Session) { s.StopAt = &stop; s.LastMessage = "All done.\nTests pass." })
	w.handle(quiescent(s, 29*time.Second, false))
	w.want()
	w.handle(quiescent(s, 30*time.Second, false))
	w.want("done: Finished · 30s")
	if b := w.fake.Posts()[0]; b.Body != "All done. Tests pass." {
		t.Errorf("body %q", b.Body)
	}
	w2 := newWorld(t)
	s2 := w2.session("b", state.Done, func(s *state.Session) { s.StopAt = &stop })
	w2.handle(quiescent(s2, 5*time.Hour+2*time.Minute, true))
	w2.want("done: Finished · 5h 02m · all background work done")

	w3 := newWorld(t, func(n *config.Notify) { n.TurnDone = false })
	s3 := w3.session("c", state.Done)
	w3.handle(quiescent(s3, time.Hour, false))
	w3.want()
}

// REQ-PO-5 and REQ-PO-6, each behind its switch.
func TestTurnErrorAndCrash(t *testing.T) {
	w := newWorld(t)
	s := w.session("a", state.Error, func(s *state.Session) { s.Error = "rate_limit" })
	w.handle(state.Change{Key: s.Key, At: w.now, From: state.Working, To: state.Error, Cause: state.CauseFailure})
	c := w.session("b", state.Error, func(s *state.Session) { s.Error = "exited unexpectedly" })
	w.handle(state.Change{Key: c.Key, At: w.now, From: state.Idle, To: state.Error, Cause: state.CauseCrash})
	w.want("error: Turn failed · rate_limit", "error: Exited unexpectedly")

	off := newWorld(t, func(n *config.Notify) { n.Errors, n.Crashes = false, false })
	s = off.session("a", state.Error)
	off.handle(state.Change{Key: s.Key, At: off.now, From: state.Working, To: state.Error, Cause: state.CauseFailure},
		state.Change{Key: s.Key, At: off.now, From: state.Working, To: state.Error, Cause: state.CauseCrash})
	off.want()
}

// REQ-PO-1 / Q-12: a headless session never posts, whatever happens to it.
func TestHeadlessNeverPosts(t *testing.T) {
	w := newWorld(t)
	stop := w.now
	h := func(s *state.Session) { s.Kind = agent.Headless; s.StopAt = &stop }
	b := w.session("b", state.Blocked, h, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(b))
	d := w.session("d", state.Done, h)
	w.handle(quiescent(d, time.Hour, false))
	e := w.session("e", state.Error, h)
	w.handle(state.Change{Key: e.Key, At: w.now, To: state.Error, Cause: state.CauseFailure},
		state.Change{Key: e.Key, At: w.now, To: state.Error, Cause: state.CauseCrash})
	w.at(time.Minute)
	w.tick()
	w.want()
}

// REQ-C-2: one replaceable banner per session, cleared when it is seen or
// resumes working, or the operator otherwise shows up.
func TestBannerClearedWhenSeenOrWorking(t *testing.T) {
	for _, c := range []struct {
		to    state.Name
		cause state.Cause
	}{
		{state.Working, state.CausePrompt}, {state.Working, state.CauseTurn}, {state.Idle, state.CauseSeen},
		{state.Idle, state.CauseClear}, {state.Idle, state.CauseNoStop}, {state.Exited, state.CauseEnd},
		{state.Background, state.CauseRegistry},
	} {
		w := newWorld(t)
		stop := w.now
		s := w.session("a", state.Done, func(s *state.Session) { s.StopAt = &stop })
		w.handle(quiescent(s, time.Minute, false))
		s.State = c.to
		w.sessions[s.Key] = s
		w.handle(state.Change{Key: s.Key, At: w.now, From: state.Done, To: c.to, Cause: c.cause})
		calls := w.fake.Calls()
		if len(calls) != 2 || calls[1].Op != "remove" || calls[1].Banner.Key != s.Banner {
			t.Errorf("%s/%s: calls %+v, want the banner removed", c.to, c.cause, calls)
		}
		if _, ok := w.p.Banner(s.Key); ok {
			t.Errorf("%s/%s: record kept", c.to, c.cause)
		}
	}
	// A session that drops out of the engine loses its banner too.
	w := newWorld(t)
	s := w.session("a", state.Error)
	w.handle(state.Change{Key: s.Key, At: w.now, To: state.Error, Cause: state.CauseCrash})
	delete(w.sessions, s.Key)
	w.handle(state.Change{Key: s.Key, At: w.now, From: state.Exited, Cause: state.CauseDrop})
	if calls := w.fake.Calls(); len(calls) != 2 || calls[1].Op != "remove" {
		t.Errorf("drop: %+v", calls)
	}
}

// Sessions are read after the whole batch: a state left within it posts
// nothing.
func TestBatchReadsTheFinalState(t *testing.T) {
	w := newWorld(t)
	s := w.session("a", state.Working)
	w.handle(state.Change{Key: s.Key, At: w.now, From: state.Working, To: state.Blocked, Block: agent.BlockPermission, Cause: state.CauseBlocked},
		quiescent(s, time.Hour, false),
		state.Change{Key: s.Key, At: w.now, From: state.Working, To: state.Error, Cause: state.CauseFailure})
	w.at(time.Minute)
	w.tick()
	w.want()
}

// REQ-PO-7: a suppressed banner is recorded as posted but never shown; a
// done or error one sees its session (idle), a blocked one stays blocked.
func TestSuppressionBookkeeping(t *testing.T) {
	w := newWorld(t)
	w.sup = true
	stop := w.now
	d := w.session("d", state.Done, func(s *state.Session) { s.StopAt = &stop })
	w.handle(quiescent(d, time.Hour, false))
	if len(w.fake.Calls()) != 0 || len(w.seen) != 1 || w.sessions[d.Key].State != state.Idle {
		t.Errorf("done: calls %+v, seen %v, state %s", w.fake.Calls(), w.seen, w.sessions[d.Key].State)
	}
	if _, ok := w.p.Banner(d.Key); ok {
		t.Error("the seen session kept its suppressed record")
	}
	b := w.session("b", state.Blocked, blocked(agent.BlockPermission, w.now, "Bash", ""))
	w.handle(block(b))
	w.at(2 * time.Second)
	w.tick()
	r, ok := w.p.Banner(b.Key)
	if !ok || !r.Suppressed || !r.At.Equal(w.now) || len(w.seen) != 1 || len(w.fake.Calls()) != 0 {
		t.Errorf("blocked: record %+v %v, seen %v", r, ok, w.seen)
	}
	// Clearing a suppressed record removes nothing from the screen.
	b.State, b.Block = state.Working, nil
	w.sessions[b.Key] = b
	w.handle(state.Change{Key: b.Key, At: w.now, From: state.Blocked, To: state.Working, Cause: state.CauseUnblocked})
	if len(w.fake.Calls()) != 0 {
		t.Errorf("calls %+v", w.fake.Calls())
	}
}

// REQ-AR-7 / REQ-C-8: at start the notifier's list is the truth. A banner
// it shows from after the trigger is not posted again; banners of sessions
// that are gone or need nothing go; a blocked session without its banner
// gets its grace timer back.
func TestReconcileWithTheNotifiersList(t *testing.T) {
	w := newWorld(t)
	stop := w.now.Add(-time.Minute)
	done := w.session("done", state.Done, func(s *state.Session) { s.StopAt = &stop })
	idle := w.session("idle", state.Idle)
	blk := w.session("blk", state.Blocked, blocked(agent.BlockPermission, w.now.Add(-10*time.Second), "Bash", ""))
	w.fake.Post(notify.Banner{Key: done.Banner, Subtitle: "Finished · 1m"})
	w.fake.Post(notify.Banner{Key: idle.Banner, Subtitle: "Finished · 2m"})
	w.fake.Post(notify.Banner{Key: "beckon.000000000000", Subtitle: "gone"})
	w.fake.Post(notify.Banner{Key: notify.HealthKey, Subtitle: "Hooks missing"})
	listed, _ := w.fake.List()
	before := len(w.fake.Calls())
	w.p.Reconcile(listed, []state.Session{done, idle, blk}, w.now)
	w.handle(quiescent(done, time.Minute, false))
	w.tick()
	var got []string
	for _, c := range w.fake.Calls()[before:] {
		got = append(got, c.Op+" "+c.Banner.Key+" "+c.Banner.Subtitle)
	}
	want := []string{"remove " + idle.Banner + " ", "remove beckon.000000000000 ", "post " + blk.Banner + " Needs your permission · Bash"}
	slices.Sort(got[:2])
	slices.Sort(want[:2])
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("calls\n got %q\nwant %q", got, want)
	}
	if r, ok := w.p.Banner(done.Banner); ok || r.Subtitle != "" {
		t.Errorf("records are by session key, not banner key")
	}
	if r, ok := w.p.Banner(done.Key); !ok || r.Subtitle != "Finished · 1m" {
		t.Errorf("done record %+v %v: the listed banner was not adopted", r, ok)
	}
}

// CAP.1 seam S2: terminal-notifier lists a banner's delivery to the second.
// A banner degraded mode posted 0.4 s into a second, for a block that began
// 0.3 s into it, is adopted: the replayed events from before the post neither
// clear it nor post it again; a change after its second clears it.
func TestReconcileAdoptsASecondPrecisionListing(t *testing.T) {
	w := newWorld(t)
	since := w.now.Add(300 * time.Millisecond)
	blk := w.session("blk", state.Blocked, blocked(agent.BlockPermission, since, "Bash", ""))
	listed := []notify.Listed{{Key: blk.Banner, Subtitle: "Needs your permission · Bash", At: w.now, Precision: time.Second}}
	w.at(2 * time.Second)
	w.p.Reconcile(listed, []state.Session{blk}, w.now)
	w.handle(state.Change{Key: blk.Key, At: since.Add(-time.Millisecond), To: state.Idle, Cause: state.CauseNew},
		state.Change{Key: blk.Key, At: since.Add(-time.Millisecond), From: state.Idle, To: state.Working, Cause: state.CauseTurn},
		state.Change{Key: blk.Key, At: since, From: state.Working, To: state.Blocked, Cause: state.CauseBlocked})
	w.at(10 * time.Second)
	w.tick()
	if c := w.fake.Calls(); len(c) != 0 {
		t.Fatalf("the adopted banner was cleared or posted again: %+v", c)
	}
	if _, ok := w.p.Banner(blk.Key); !ok {
		t.Fatal("the listed banner was not adopted")
	}
	w.sessions[blk.Key] = w.session("blk", state.Working)
	w.handle(state.Change{Key: blk.Key, At: w.now, From: state.Blocked, To: state.Working, Cause: state.CauseUnblocked})
	if c := w.fake.Calls(); len(c) != 1 || c[0].Op != "remove" || c[0].Banner.Key != blk.Banner {
		t.Errorf("the answer did not take the adopted banner away: %+v", c)
	}
}

// The policy's records survive a restart through Snapshot and New.
func TestSnapshotRoundTrip(t *testing.T) {
	w := newWorld(t)
	s := w.session("a", state.Error)
	w.handle(state.Change{Key: s.Key, At: w.now, To: state.Error, Cause: state.CauseCrash})
	w.p.Health("x", notify.Banner{Subtitle: "Hooks missing"}, w.now)
	p := New(Options{Notify: config.Defaults().Notify, Notifier: w.fake}, ptr(w.p.Snapshot()))
	if r, ok := p.Banner(s.Key); !ok || r.Subtitle != "Exited unexpectedly" {
		t.Errorf("record %+v %v", r, ok)
	}
	if p.Health("x", notify.Banner{}, w.now) {
		t.Error("the health day was lost")
	}
}

func ptr[T any](v T) *T { return &v }

// REQ-AR-9 / REQ-PO-6: a health banner posts once per id per local day, in
// group beckon.health.
func TestHealthOncePerDay(t *testing.T) {
	w := newWorld(t)
	b := notify.Banner{Title: "claude-beckon", Subtitle: "Hooks missing"}
	if !w.p.Health("hooks /a", b, w.now) || w.p.Health("hooks /a", b, w.now.Add(time.Hour)) {
		t.Fatal("not once per day")
	}
	if !w.p.Health("hooks /b", b, w.now) || !w.p.Health("hooks /a", b, w.now.Add(24*time.Hour)) {
		t.Fatal("another file or another day must post")
	}
	for _, p := range w.fake.Posts() {
		if p.Key != notify.HealthKey || p.Kind != notify.KindHealth {
			t.Errorf("health banner %+v", p)
		}
	}
}

// The clear-banner command removes a banner whoever owns it.
func TestClearBanner(t *testing.T) {
	w := newWorld(t)
	s := w.session("a", state.Error)
	w.handle(state.Change{Key: s.Key, At: w.now, To: state.Error, Cause: state.CauseCrash})
	w.p.ClearBanner(s.Banner, w.now)
	w.p.ClearBanner("beckon.0123456789ab", w.now)
	calls := w.fake.Calls()
	if len(calls) != 3 || calls[1].Banner.Key != s.Banner || calls[2].Banner.Key != "beckon.0123456789ab" {
		t.Errorf("calls %+v", calls)
	}
	if _, ok := w.p.Banner(s.Key); ok {
		t.Error("record kept")
	}
}

// REQ-PO-13, REQ-D-10: title, subtitle and body.
func TestContent(t *testing.T) {
	w := newWorld(t)
	w.p.opt.Branch = func(cwd string) string {
		if cwd == "/src/beckon" {
			return "main"
		}
		return ""
	}
	cases := []struct {
		s     state.Session
		kind  notify.Kind
		title string
		body  string
	}{
		{state.Session{Name: "fix tests", Profile: "default", LastMessage: "ok"}, notify.KindDone, "fix tests", "ok"},
		{state.Session{Cwd: "/src/beckon", Profile: "episteme"}, notify.KindDone, "[episteme] beckon (main)", ""},
		{state.Session{Cwd: "/tmp/x"}, notify.KindDone, "x", ""},
		{state.Session{Banner: "beckon.0123456789ab"}, notify.KindDone, "beckon.0123456789ab", ""},
		{state.Session{Name: "a\nb\x1b[31m", LastMessage: strings.Repeat("é", 200)}, notify.KindDone, "a b[31m", strings.Repeat("é", 139) + "…"},
		{state.Session{Name: "bg", Kind: agent.Background, Needs: "approve the plan", LastMessage: "x"}, notify.KindDone, "bg", "approve the plan"},
		{state.Session{Name: "q", Block: &state.Block{Detail: "Tea or coffee?"}, LastMessage: "x"}, notify.KindBlocked, "q", "Tea or coffee?"},
	}
	for _, c := range cases {
		b := w.p.content(c.s, c.kind, "s\nt")
		if b.Title != c.title || b.Body != c.body || b.Subtitle != "s t" || b.Kind != c.kind {
			t.Errorf("%+v → %+v", c.s, b)
		}
	}
	w.p.opt.Notify.Snippet = false
	if b := w.p.content(cases[0].s, notify.KindDone, ""); b.Body != "" {
		t.Errorf("snippet off: body %q", b.Body)
	}
	for kind, want := range map[agent.BlockKind]string{agent.BlockPermission: "Needs your permission",
		agent.BlockQuestion: "Asked you a question", agent.BlockPlan: "Plan ready for approval",
		agent.BlockElicitation: "Needs input (MCP)", agent.BlockAuth: "Needs you to sign in", agent.BlockDialog: "Needs your input"} {
		if got := blockedPhrase(&state.Block{Kind: kind}); got != want {
			t.Errorf("%s: %q, want %q", kind, got, want)
		}
	}
	for d, want := range map[time.Duration]string{-time.Second: "0s", 45 * time.Second: "45s", 12 * time.Minute: "12m",
		5*time.Hour + 2*time.Minute: "5h 02m", 50 * time.Hour: "2d 02h"} {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestGitBranch(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("repo/.git/HEAD", "ref: refs/heads/feature/x\n")
	write("repo/sub/dir/f", "")
	write("detached/.git/HEAD", "0123456789abcdef\n")
	write("wt/.git", "gitdir: ../repo/.git/worktrees/wt\n")
	write("repo/.git/worktrees/wt/HEAD", "ref: refs/heads/wt-branch\n")
	for dir, want := range map[string]string{"repo/sub/dir": "feature/x", "repo": "feature/x", "detached": "",
		"wt": "wt-branch", "": ""} {
		if got := GitBranch(filepath.Join(root, dir)); dir != "" && got != want {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
	if GitBranch("relative") != "" {
		t.Error("a relative dir must not be resolved")
	}
}

// REQ-PO-14: beckon never touches Claude Code's own notification setting.
// Only doctor's Claude Code checks may name it: REQ-CL-8 has doctor report
// the channel as information (S-5), so that file reads it and must write
// nothing at all.
func TestBuiltinNotificationsLeftAlone(t *testing.T) {
	reader := filepath.Join("..", "..", "internal", "agent", "claudecode", "doctor.go")
	err := filepath.WalkDir("../..", func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && slices.Contains([]string{".git", "testdata", "docs"}, d.Name()) {
			return filepath.SkipDir
		}
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			switch {
			case !strings.Contains(string(b), "preferredNotifChannel"):
			case p != reader:
				t.Errorf("%s names preferredNotifChannel", p)
			default:
				for _, w := range []string{"WriteFile", "fileedit.Edit", "os.Create", "OpenFile", "Rename", "Remove"} {
					if strings.Contains(string(b), w) {
						t.Errorf("%s reads preferredNotifChannel and must write nothing, but calls %s", p, w)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Package policy decides which banners to post, replace and clear (spec §5).
// T6 owns its structure (ADR-014): the daemon hands it the state engine's
// Changes with a way to read the sessions, and advances it in time with Tick;
// it posts through a notify.Notifier and keeps one replaceable banner per
// session (REQ-C-2). Time only comes in with the calls, so a fake clock drives
// it exactly. T9 completes it: background-stop banners, escalation, the storm
// guard and its digest, mute and snooze, sounds and presence (ADR-021).
package policy

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// Record is the banner a session shows, as far as the policy knows.
type Record struct {
	Banner   string      `json:"banner"`
	Kind     notify.Kind `json:"kind"`
	Subtitle string      `json:"subtitle"`
	// Trigger is the time of what the banner reports: the block's start, the
	// Stop, the failure, or a crashed session's last sign of life.
	Trigger time.Time `json:"trigger"`
	// At is when it was posted, or suppressed.
	At time.Time `json:"at"`
	// Suppressed: recorded as posted but never shown (REQ-PO-7).
	Suppressed bool `json:"suppressed,omitempty"`
	// Digest: held back by the storm guard; the digest banner (Banner
	// beckon.digest) is its record (REQ-PO-8).
	Digest bool `json:"digest,omitempty"`
}

// Snapshot is the policy's durable state, kept in state.json (ADR-013).
type Snapshot struct {
	// Banners are the showing banners by live-session key.
	Banners map[string]Record `json:"banners,omitempty"`
	// Health is the local day each health banner id last posted, and
	// HealthText what it said: the group shows one banner, so a later
	// problem's banner names the day's earlier ones too (D-T7-4).
	Health     map[string]string `json:"health,omitempty"`
	HealthText map[string]string `json:"health_text,omitempty"`
}

// Sessions reads one session from the engine.
type Sessions func(key string) (state.Session, bool)

// Suppressor is the presence check at post time (REQ-D-6); T9 implements it.
type Suppressor interface {
	Suppress(s state.Session, now time.Time) bool
}

// Decision is one thing the policy did or declined to do, for events.log.
type Decision struct {
	At     time.Time      `json:"at"`
	Key    string         `json:"key,omitempty"`
	Op     string         `json:"op"` // post, remove, suppress, skip, pending, error
	Reason string         `json:"reason,omitempty"`
	Banner *notify.Banner `json:"banner,omitempty"`
}

// Options wire a Policy to the daemon.
type Options struct {
	Notify   config.Notify
	Notifier notify.Notifier
	// Suppress is the presence check; nil never suppresses.
	Suppress Suppressor
	// Seen marks a session seen (state.Engine.Seen); a suppressed done or
	// error banner sees its session (REQ-PO-7).
	Seen func(key string, at time.Time) []state.Change
	// Muted reports whether a session is muted or snoozed (REQ-PO-10): its
	// banners are skipped, its state still moves. nil mutes nothing.
	Muted func(s state.Session, now time.Time) bool
	// Log receives every decision; nil drops them.
	Log func(Decision)
	// Branch names cwd's git branch for titles; nil is GitBranch.
	Branch func(cwd string) string
}

// Policy is the notification policy. Not safe for concurrent use: the daemon
// is its only caller.
type Policy struct {
	opt        Options
	rec        map[string]*Record
	grace      map[string]time.Time // session key → the start of the block awaiting its grace (REQ-PO-1)
	health     map[string]string
	healthText map[string]string
	edits      int

	// start is the daemon's start (the first Reconcile); zero for a policy
	// that never reconciled. startGroup are the blocks found waiting then:
	// two or more go out as one digest, and none escalates (operator
	// decision 2026-12-10T08:34:53Z, ADR-021).
	start      time.Time
	startGroup map[string]bool
	// esc is each blocked session's escalation ladder (REQ-PO-4); bg the
	// time each session entered background, for background_stop =
	// "after_grace" (REQ-PO-3).
	esc map[string]*ladder
	bg  map[string]time.Time
	// queue holds the banners this call would post, for the storm guard;
	// window the times banners would have posted within storm_window
	// (storm.go, REQ-PO-8).
	queue  []queued
	window []sent
}

// ladder is one block's escalation: the block, its first (or suppressed)
// post, and the steps taken.
type ladder struct {
	since, first time.Time
	step         int
}

// Edits counts the changes to the durable state so far: the daemon writes a
// snapshot when it moves.
func (p *Policy) Edits() int { return p.edits }

// New returns a policy continuing from snap (nil for a fresh one).
func New(opt Options, snap *Snapshot) *Policy {
	if opt.Notifier == nil {
		opt.Notifier = notify.None{}
	}
	if opt.Branch == nil {
		opt.Branch = GitBranch
	}
	p := &Policy{opt: opt, rec: map[string]*Record{}, grace: map[string]time.Time{}, health: map[string]string{},
		healthText: map[string]string{}, esc: map[string]*ladder{}, bg: map[string]time.Time{}}
	if snap != nil {
		for k, r := range snap.Banners {
			r := r
			p.rec[k] = &r
		}
		maps.Copy(p.health, snap.Health)
		maps.Copy(p.healthText, snap.HealthText)
	}
	return p
}

// SetNotify applies a reloaded [notify] table (REQ-CF-3).
func (p *Policy) SetNotify(n config.Notify) { p.opt.Notify = n }

// SetNotifier applies a reloaded [notifier] table's adapter (REQ-CF-3,
// ADR-028): later posts and removals go through n.
func (p *Policy) SetNotifier(n notify.Notifier) {
	if n == nil {
		n = notify.None{}
	}
	p.opt.Notifier = n
}

// SetSuppressor applies a reloaded [focus] table's presence check (nil:
// none).
func (p *Policy) SetSuppressor(s Suppressor) { p.opt.Suppress = s }

// Snapshot is the state to persist.
func (p *Policy) Snapshot() Snapshot {
	s := Snapshot{Banners: map[string]Record{}, Health: maps.Clone(p.health), HealthText: maps.Clone(p.healthText)}
	for k, r := range p.rec {
		s.Banners[k] = *r
	}
	return s
}

// Banner is the record of the banner a session shows.
func (p *Policy) Banner(key string) (Record, bool) {
	r, ok := p.rec[key]
	if !ok {
		return Record{}, false
	}
	return *r, true
}

// Reconcile is the start-up reconciliation (REQ-AR-7, REQ-C-8): it takes the
// banners the notifier reports showing as the truth about what is posted, so a
// banner posted just before a crash is not posted again, and removes the
// banners of sessions that are gone or no longer need the operator. It then
// re-arms the grace timer of every blocked session without its banner, and
// the after_grace timer of every background session. The first call marks
// the daemon's start; it runs again after a wake (REQ-AR-8), when the timers
// it would re-arm are still held, and a block without its banner is one the
// operator has seen, so nothing is re-armed.
func (p *Policy) Reconcile(listed []notify.Listed, sessions []state.Session, now time.Time) {
	now = now.Round(0) // wall clock: a sleep stops the monotonic one
	p.edits++
	first := p.start.IsZero()
	if first {
		p.start, p.startGroup = now, map[string]bool{}
	}
	byKey, byBanner := map[string]state.Session{}, map[string]state.Session{}
	for _, s := range sessions {
		byKey[s.Key], byBanner[s.Banner] = s, s
	}
	removed := map[string]bool{}
	for k, r := range p.rec {
		if s, ok := byKey[k]; !ok || kindOf(s.State) == "" {
			p.clear(k, now, "stale")
			removed[r.Banner] = !r.Digest && !r.Suppressed
		}
	}
	for _, l := range listed {
		if l.Key == notify.DigestKey && !p.digesting() {
			p.remove("", l.Key, now, "stale digest") // its members' records were lost
		}
		if l.Key == notify.HealthKey || l.Key == notify.DigestKey || removed[l.Key] {
			continue
		}
		s, ok := byBanner[l.Key]
		if !ok || kindOf(s.State) == "" {
			p.remove(s.Key, l.Key, now, "stale")
			continue
		}
		if r := p.rec[s.Key]; r == nil || r.Subtitle != l.Subtitle || r.At.Before(l.At) {
			// It reports what happened up to its delivery, which a coarse list
			// time (terminal-notifier's, to the second) bounds from above: the
			// events the spool replays from before it neither clear it nor
			// post it again (CAP.3, seam S2; ADR-030).
			p.rec[s.Key] = &Record{Banner: l.Key, Kind: kindOf(s.State), Subtitle: l.Subtitle, Trigger: l.At.Add(l.Precision), At: l.At}
		}
	}
	if !first {
		return
	}
	n := p.opt.Notify
	for _, s := range sessions {
		r := p.rec[s.Key]
		switch {
		case s.State == state.Blocked && s.Block != nil && p.wants(s, n.Blocked):
			if r == nil || r.Kind != notify.KindBlocked || r.Trigger.Before(s.Block.Since) {
				p.grace[s.Key] = s.Block.Since
				if s.Block.Since.Before(now) {
					p.startGroup[s.Key] = true
				}
			}
		case s.State == state.Background && r == nil && p.wants(s, n.BackgroundStop == "after_grace"):
			p.bg[s.Key] = s.Since // its timer did not survive the restart (REQ-PO-3)
		}
	}
}

// kindOf is the banner kind a session in state n may show; "" for a state
// that shows none.
func kindOf(n state.Name) notify.Kind {
	switch n {
	case state.Blocked:
		return notify.KindBlocked
	case state.Done, state.Background: // a turn ended with work in flight (REQ-PO-3)
		return notify.KindDone
	case state.Error:
		return notify.KindError
	}
	return ""
}

// Step is one daemon step: Handle, then Tick, then the storm guard over every
// banner both would post, so banners deferred across a sleep meet it
// together (REQ-AR-8, REQ-PO-8).
func (p *Policy) Step(cs []state.Change, get Sessions, now time.Time) {
	now = now.Round(0)
	p.handle(cs, get, now)
	p.tick(get, now)
	p.flush(get, now)
}

// Handle acts on one batch of state changes. Sessions are read as they stand
// after the whole batch, so a banner is posted only for a state the session
// is still in: a block cleared within the batch never posts.
func (p *Policy) Handle(cs []state.Change, get Sessions, now time.Time) {
	now = now.Round(0)
	p.handle(cs, get, now)
	p.flush(get, now)
}

// handle is Handle without the storm guard's flush. Times are wall clock
// (Round(0)): escalation and the storm window measure across sleeps.
func (p *Policy) handle(cs []state.Change, get Sessions, now time.Time) {
	for _, c := range cs {
		s, ok := get(c.Key)
		if !ok {
			delete(p.grace, c.Key)
			delete(p.esc, c.Key)
			delete(p.bg, c.Key)
			p.clear(c.Key, now, string(c.Cause))
			continue
		}
		if c.To != state.Blocked || c.Cause == state.CauseSeen {
			delete(p.grace, c.Key)
		}
		if c.To != state.Blocked {
			delete(p.esc, c.Key) // the ladder ends with the block (REQ-PO-4)
		}
		if c.To != state.Background {
			delete(p.bg, c.Key)
		}
		if b, trigger, ok := p.trigger(c, s); ok {
			p.post(s, b, trigger, now, get)
			continue
		}
		if leaves(c) && !p.newer(c) {
			p.clear(c.Key, now, string(c.Cause))
		}
	}
}

// newer: the session's banner is for a moment after c — adopted from the
// notifier's list after degraded mode posted it while the daemon was down,
// with the spool replaying the events before it (REQ-AR-10) — so c cannot
// make it obsolete.
func (p *Policy) newer(c state.Change) bool {
	r := p.rec[c.Key]
	return r != nil && c.At.Before(r.Trigger)
}

// leaves reports whether a change makes the session's banner obsolete: it
// was seen, a prompt or /clear shows the operator is there, or the session
// moved to a state the banner does not report — working again, idle,
// background, done awaiting confirmation, gone (REQ-C-2).
func leaves(c state.Change) bool {
	switch c.Cause {
	case state.CauseSeen, state.CauseClear, state.CausePrompt, state.CauseUnblocked:
		return true
	}
	return c.From != c.To && c.To != state.Blocked
}

// trigger is the banner a change posts now, if any (§5.1). A block only arms
// its grace timer: Tick posts it.
func (p *Policy) trigger(c state.Change, s state.Session) (notify.Banner, time.Time, bool) {
	n := p.opt.Notify
	switch c.Cause {
	case state.CauseBlocked, state.CauseNew:
		if c.To == state.Blocked && s.State == state.Blocked && s.Block != nil && p.wants(s, n.Blocked) {
			p.grace[s.Key] = s.Block.Since
			p.log(Decision{At: c.At, Key: s.Key, Op: "pending", Reason: "blocked; grace " + n.BlockedGrace.String()})
		}
	case state.CauseStop:
		if c.To != state.Background || s.State != state.Background || !p.wants(s, n.BackgroundStop != "never") {
			break
		}
		if n.BackgroundStop == "after_grace" {
			if _, ok := p.bg[s.Key]; !ok {
				p.bg[s.Key] = c.At
			}
			break
		}
		if ep := episode(s, c.At); ep < n.MinTurn {
			p.log(Decision{At: c.At, Key: s.Key, Op: "skip", Reason: "episode " + ep.String() + " < min_turn"})
		} else {
			return p.content(s, notify.KindDone, turnEnded(s, ep)), c.At, true
		}
	case state.CauseQuiescent:
		if s.State != state.Done || !p.wants(s, n.TurnDone) {
			break
		}
		if c.Episode < n.MinTurn {
			p.log(Decision{At: c.At, Key: s.Key, Op: "skip", Reason: "episode " + c.Episode.String() + " < min_turn"})
			break
		}
		trigger := c.At
		if s.StopAt != nil {
			trigger = *s.StopAt
		}
		return p.content(s, notify.KindDone, finished(c)), trigger, true
	case state.CauseFailure:
		if s.State == state.Error && p.wants(s, n.Errors) {
			return p.content(s, notify.KindError, "Turn failed · "+orUnknown(s.Error)), c.At, true
		}
	case state.CauseCrash:
		if s.State == state.Error && p.wants(s, n.Crashes) {
			return p.content(s, notify.KindError, "Exited unexpectedly"), lastSign(s, c.At), true
		}
	}
	return notify.Banner{}, time.Time{}, false
}

// wants applies a trigger's switch, the rule that headless sessions never
// post (REQ-PO-9, Q-12), and notify.background_sessions.
func (p *Policy) wants(s state.Session, on bool) bool {
	return on && s.Kind != agent.Headless && (s.Kind != agent.Background || p.opt.Notify.BackgroundSessions)
}

// episode is how long s's episode has run at t.
func episode(s state.Session, t time.Time) time.Duration {
	if s.Episode == nil {
		return 0
	}
	return t.Sub(s.Episode.Start)
}

// lastSign is a crashed session's last sign of life: a crash banner the
// notifier already shows from after it is this crash's.
func lastSign(s state.Session, fallback time.Time) time.Time {
	var t time.Time
	for _, p := range []*time.Time{s.LastEvent, s.LastReading} {
		if p != nil && p.After(t) {
			t = *p
		}
	}
	if t.IsZero() {
		return fallback
	}
	return t
}

// Tick advances time: it posts every blocked banner whose grace has run out
// with the session still blocked on the same block (REQ-PO-1), the
// escalation steps that are due (REQ-PO-4), and background_stop =
// "after_grace" banners (REQ-PO-3).
func (p *Policy) Tick(get Sessions, now time.Time) {
	now = now.Round(0)
	p.tick(get, now)
	p.flush(get, now)
}

// tick is Tick without the storm guard's flush.
func (p *Policy) tick(get Sessions, now time.Time) {
	n := p.opt.Notify
	for key, since := range p.grace {
		if now.Before(since.Add(n.BlockedGrace)) {
			continue
		}
		delete(p.grace, key)
		s, ok := get(key)
		if !ok || s.State != state.Blocked || s.Block == nil || !s.Block.Since.Equal(since) || !p.wants(s, n.Blocked) {
			continue
		}
		p.post(s, p.content(s, notify.KindBlocked, blockedPhrase(s.Block)), since, now, get)
		if p.start.IsZero() || !since.Before(p.start) { // only blocks begun after the start escalate
			p.esc[key] = &ladder{since: since, first: now}
		}
	}
	steps := slices.Sorted(slices.Values(n.Escalate))
	for key, l := range p.esc {
		s, ok := get(key)
		if !ok || s.State != state.Blocked || s.Block == nil || !s.Block.Since.Equal(l.since) || l.step >= len(steps) {
			delete(p.esc, key)
			continue
		}
		if now.Before(l.first.Add(steps[l.step])) {
			continue
		}
		for l.step < len(steps) && !now.Before(l.first.Add(steps[l.step])) {
			l.step++ // a step missed in a sleep is not posted twice
		}
		if p.wants(s, n.Blocked) {
			// the trigger is the block's start: a change after it clears the banner (newer)
			p.post(s, p.content(s, notify.KindBlocked, "Still waiting on you · "+Duration(now.Sub(l.since))), l.since, now, get)
		}
	}
	for key, since := range p.bg {
		if now.Before(since.Add(n.BackgroundGrace)) {
			continue
		}
		delete(p.bg, key)
		if s, ok := get(key); ok && s.State == state.Background && p.wants(s, n.BackgroundStop == "after_grace") {
			p.post(s, p.content(s, notify.KindDone, turnEnded(s, episode(s, now))), since, now, get)
		}
	}
}

// Due is when Tick next has work.
func (p *Policy) Due() (due time.Time, ok bool) {
	note := func(t time.Time) {
		if !ok || t.Before(due) {
			due, ok = t, true
		}
	}
	n := p.opt.Notify
	for _, since := range p.grace {
		note(since.Add(n.BlockedGrace))
	}
	steps := slices.Sorted(slices.Values(n.Escalate))
	for _, l := range p.esc {
		if l.step < len(steps) {
			note(l.first.Add(steps[l.step]))
		}
	}
	for _, since := range p.bg {
		note(since.Add(n.BackgroundGrace))
	}
	if len(p.queue) > 0 { // start-up blocks held for the digest
		note(p.start.Add(n.BlockedGrace))
	}
	return due, ok
}

// post shows b for s, replacing its banner, unless that banner already says
// the same about the same moment (a replay after a restart), the session is
// muted (REQ-PO-10), or the operator is looking at it (REQ-D-6, REQ-PO-7).
// A banner that would show joins the queue the storm guard flushes at the
// end of the call (storm.go).
func (p *Policy) post(s state.Session, b notify.Banner, trigger, now time.Time, get Sessions) {
	if r := p.rec[s.Key]; r != nil && r.Subtitle == b.Subtitle && !r.At.Before(trigger.Truncate(time.Second)) {
		p.log(Decision{At: now, Key: s.Key, Op: "skip", Reason: "already showing", Banner: &b})
		return
	}
	if p.opt.Muted != nil && p.opt.Muted(s, now) {
		p.log(Decision{At: now, Key: s.Key, Op: "skip", Reason: "muted", Banner: &b})
		return
	}
	rec := &Record{Banner: b.Key, Kind: b.Kind, Subtitle: b.Subtitle, Trigger: trigger, At: now}
	if p.opt.Notify.SuppressWhenFocused && p.opt.Suppress != nil && p.opt.Suppress.Suppress(s, now) {
		rec.Suppressed = true
		p.unqueue(s.Key)
		if r := p.rec[s.Key]; r != nil && !r.Suppressed {
			p.clear(s.Key, now, "replaced by a suppressed banner")
		}
		p.rec[s.Key] = rec
		p.edits++
		p.log(Decision{At: now, Key: s.Key, Op: "suppress", Banner: &b})
		if b.Kind != notify.KindBlocked && p.opt.Seen != nil {
			p.handle(p.opt.Seen(s.Key, now), get, now) // the caller's flush covers it
		}
		return
	}
	p.unqueue(s.Key)
	p.queue = append(p.queue, queued{key: s.Key, banner: b, rec: rec,
		startup: p.startGroup[s.Key] && s.Block != nil && s.Block.Since.Before(p.start)})
}

// send posts one banner now.
func (p *Policy) send(key string, b notify.Banner, rec *Record, now time.Time) {
	if err := p.opt.Notifier.Post(b); err != nil {
		p.log(Decision{At: now, Key: key, Op: "error", Reason: err.Error(), Banner: &b})
		return
	}
	if r := p.rec[key]; r != nil && r.Digest { // out of the digest, which goes with its last session
		delete(p.rec, key)
		if !p.digesting() {
			p.remove(key, notify.DigestKey, now, "its sessions post on their own")
		}
	}
	p.rec[key] = rec
	p.edits++
	p.log(Decision{At: now, Key: key, Op: "post", Banner: &b})
}

// clear removes a session's banner.
func (p *Policy) clear(key string, now time.Time, why string) {
	p.unqueue(key)
	r := p.rec[key]
	if r == nil {
		return
	}
	delete(p.rec, key)
	p.edits++
	switch {
	case r.Suppressed:
	case r.Digest: // the digest goes with the last session it holds
		if !p.digesting() {
			p.remove(key, notify.DigestKey, now, why)
		}
	default:
		p.remove(key, r.Banner, now, why)
	}
}

func (p *Policy) remove(key, banner string, now time.Time, why string) {
	if err := p.opt.Notifier.Remove(banner); err != nil {
		p.log(Decision{At: now, Key: key, Op: "error", Reason: "remove " + banner + ": " + err.Error()})
		return
	}
	p.log(Decision{At: now, Key: key, Op: "remove", Reason: why, Banner: &notify.Banner{Key: banner}})
}

// Degraded is the banner degraded mode posts for s as its hook event left it
// at at (REQ-AR-10): needs-input at once (S-9: no grace), or for a Stop
// whose episode qualifies, finished or turn-ended. Storm guard, escalation
// and presence do not apply; mute is the caller's. The text is the daemon's
// for the same moment, so its reconciliation recognises the banner.
func (p *Policy) Degraded(s state.Session, at time.Time) (notify.Banner, bool) {
	n := p.opt.Notify
	switch {
	case s.State == state.Blocked && s.Block != nil && p.wants(s, n.Blocked):
		return p.content(s, notify.KindBlocked, blockedPhrase(s.Block)), true
	case s.State == state.Done && s.Provisional && s.StopAt != nil && s.Episode != nil && p.wants(s, n.TurnDone):
		if ep := episode(s, *s.StopAt); ep >= n.MinTurn {
			c := state.Change{Episode: ep, AfterBackground: s.Episode.Background}
			return p.content(s, notify.KindDone, finished(c)), true
		}
	case s.State == state.Background && n.BackgroundStop == "always" && p.wants(s, true):
		if ep := episode(s, at); ep >= n.MinTurn {
			return p.content(s, notify.KindDone, turnEnded(s, ep)), true
		}
	}
	return notify.Banner{}, false
}

// ClearBanner removes the banner with this key on request (the
// clear-banner command, REQ-AR-11), whether or not a session owns it.
func (p *Policy) ClearBanner(banner string, now time.Time) {
	if banner == notify.DigestKey { // the digest is the record of every session it holds
		for k, r := range p.rec {
			if r.Digest {
				delete(p.rec, k)
				p.edits++
			}
		}
		p.remove("", banner, now, "clear-banner")
		return
	}
	for k, r := range p.rec {
		if r.Banner == banner {
			p.clear(k, now, "clear-banner")
			return
		}
	}
	p.remove("", banner, now, "clear-banner")
}

// Health posts a beckon health banner (REQ-PO-6, REQ-AR-9) at most once per
// local day for id; it reports whether it posted. Health banners share one
// group, so each names the day's earlier problems too (D-T7-4).
func (p *Policy) Health(id string, b notify.Banner, now time.Time) bool {
	day := now.Local().Format(time.DateOnly)
	if p.health[id] == day {
		return false
	}
	text := b.Subtitle
	if b.Body != "" {
		text += ": " + b.Body
	}
	var earlier []string
	for k, d := range p.health {
		if d == day && p.healthText[k] != "" {
			earlier = append(earlier, p.healthText[k])
		}
	}
	if len(earlier) > 0 {
		slices.Sort(earlier)
		b.Subtitle = Plural(len(earlier)+1, "problem") + " need you"
		b.Body = strings.Join(append([]string{text}, earlier...), " · ")
	}
	b.Key, b.Kind = notify.HealthKey, notify.KindHealth
	if err := p.opt.Notifier.Post(b); err != nil {
		p.log(Decision{At: now, Op: "error", Reason: err.Error(), Banner: &b})
		return false
	}
	for k, d := range p.health {
		if d != day {
			delete(p.healthText, k)
		}
	}
	p.health[id], p.healthText[id] = day, text
	p.edits++
	p.log(Decision{At: now, Op: "post", Reason: id, Banner: &b})
	return true
}

// log records a decision; every time in events.log is UTC (OPEN FINDINGS
// 2026-12-10: decisions carried the clock's local zone).
func (p *Policy) log(d Decision) {
	if p.opt.Log != nil {
		d.At = d.At.UTC()
		p.opt.Log(d)
	}
}

// Package policy decides which banners to post, replace and clear (spec §5).
// T6 owns its structure (ADR-014): the daemon hands it the state engine's
// Changes with a way to read the sessions, and advances it in time with Tick;
// it posts through a notify.Notifier and keeps one replaceable banner per
// session (REQ-C-2). Time only comes in with the calls, so a fake clock drives
// it exactly. T9 extends it: background-stop banners, escalation, the storm
// guard, mute and snooze, presence.
package policy

import (
	"maps"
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
}

// Snapshot is the policy's durable state, kept in state.json (ADR-013).
type Snapshot struct {
	// Banners are the showing banners by live-session key.
	Banners map[string]Record `json:"banners,omitempty"`
	// Health is the local day each health banner id last posted.
	Health map[string]string `json:"health,omitempty"`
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
	// Log receives every decision; nil drops them.
	Log func(Decision)
	// Branch names cwd's git branch for titles; nil is GitBranch.
	Branch func(cwd string) string
}

// Policy is the notification policy. Not safe for concurrent use: the daemon
// is its only caller.
type Policy struct {
	opt    Options
	rec    map[string]*Record
	grace  map[string]time.Time // session key → the start of the block awaiting its grace (REQ-PO-1)
	health map[string]string
	edits  int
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
	p := &Policy{opt: opt, rec: map[string]*Record{}, grace: map[string]time.Time{}, health: map[string]string{}}
	if snap != nil {
		for k, r := range snap.Banners {
			r := r
			p.rec[k] = &r
		}
		maps.Copy(p.health, snap.Health)
	}
	return p
}

// SetNotify applies a reloaded [notify] table (REQ-CF-3).
func (p *Policy) SetNotify(n config.Notify) { p.opt.Notify = n }

// Snapshot is the state to persist.
func (p *Policy) Snapshot() Snapshot {
	s := Snapshot{Banners: map[string]Record{}, Health: maps.Clone(p.health)}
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
// re-arms the grace timer of every blocked session without its banner.
func (p *Policy) Reconcile(listed []notify.Listed, sessions []state.Session, now time.Time) {
	p.edits++
	byKey, byBanner := map[string]state.Session{}, map[string]state.Session{}
	for _, s := range sessions {
		byKey[s.Key], byBanner[s.Banner] = s, s
	}
	removed := map[string]bool{}
	for k, r := range p.rec {
		if s, ok := byKey[k]; !ok || kindOf(s.State) == "" {
			delete(p.rec, k)
			if !r.Suppressed {
				p.remove(k, r.Banner, now, "stale")
				removed[r.Banner] = true
			}
		}
	}
	for _, l := range listed {
		if l.Key == notify.HealthKey || l.Key == notify.DigestKey || removed[l.Key] {
			continue
		}
		s, ok := byBanner[l.Key]
		if !ok || kindOf(s.State) == "" {
			p.remove(s.Key, l.Key, now, "stale")
			continue
		}
		if r := p.rec[s.Key]; r == nil || r.Subtitle != l.Subtitle || r.At.Before(l.At) {
			p.rec[s.Key] = &Record{Banner: l.Key, Kind: kindOf(s.State), Subtitle: l.Subtitle, Trigger: l.At, At: l.At}
		}
	}
	for _, s := range sessions {
		if s.State == state.Blocked && s.Block != nil && p.wants(s, p.opt.Notify.Blocked) {
			if r := p.rec[s.Key]; r == nil || r.Kind != notify.KindBlocked || r.Trigger.Before(s.Block.Since) {
				p.grace[s.Key] = s.Block.Since
			}
		}
	}
}

// kindOf is the banner kind a session in state n may show; "" for a state
// that shows none.
func kindOf(n state.Name) notify.Kind {
	switch n {
	case state.Blocked:
		return notify.KindBlocked
	case state.Done:
		return notify.KindDone
	case state.Error:
		return notify.KindError
	}
	return ""
}

// Handle acts on one batch of state changes. Sessions are read as they stand
// after the whole batch, so a banner is posted only for a state the session
// is still in: a block cleared within the batch never posts.
func (p *Policy) Handle(cs []state.Change, get Sessions, now time.Time) {
	for _, c := range cs {
		s, ok := get(c.Key)
		if !ok {
			delete(p.grace, c.Key)
			p.clear(c.Key, now, string(c.Cause))
			continue
		}
		if c.To != state.Blocked || c.Cause == state.CauseSeen {
			delete(p.grace, c.Key)
		}
		if b, trigger, ok := p.trigger(c, s); ok {
			p.post(s, b, trigger, now, get)
			continue
		}
		if leaves(c) {
			p.clear(c.Key, now, string(c.Cause))
		}
	}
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

// wants applies a trigger's switch and the rule that headless sessions never
// post (REQ-PO-1, Q-12).
func (p *Policy) wants(s state.Session, on bool) bool {
	return on && s.Kind != agent.Headless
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

// Tick posts every blocked banner whose grace has run out with the session
// still blocked on the same block (REQ-PO-1).
func (p *Policy) Tick(get Sessions, now time.Time) {
	for key, since := range p.grace {
		if now.Before(since.Add(p.opt.Notify.BlockedGrace)) {
			continue
		}
		delete(p.grace, key)
		s, ok := get(key)
		if !ok || s.State != state.Blocked || s.Block == nil || !s.Block.Since.Equal(since) || !p.wants(s, p.opt.Notify.Blocked) {
			continue
		}
		p.post(s, p.content(s, notify.KindBlocked, blockedPhrase(s.Block)), since, now, get)
	}
}

// Due is when Tick next has work.
func (p *Policy) Due() (due time.Time, ok bool) {
	for _, since := range p.grace {
		if t := since.Add(p.opt.Notify.BlockedGrace); !ok || t.Before(due) {
			due, ok = t, true
		}
	}
	return due, ok
}

// post shows b for s, replacing its banner, unless that banner already says
// the same about the same moment (a replay after a restart).
func (p *Policy) post(s state.Session, b notify.Banner, trigger, now time.Time, get Sessions) {
	if r := p.rec[s.Key]; r != nil && r.Subtitle == b.Subtitle && !r.At.Before(trigger.Truncate(time.Second)) {
		p.log(Decision{At: now, Key: s.Key, Op: "skip", Reason: "already showing", Banner: &b})
		return
	}
	rec := &Record{Banner: b.Key, Kind: b.Kind, Subtitle: b.Subtitle, Trigger: trigger, At: now}
	if p.opt.Suppress != nil && p.opt.Suppress.Suppress(s, now) {
		rec.Suppressed = true
		if r := p.rec[s.Key]; r != nil && !r.Suppressed {
			p.remove(s.Key, r.Banner, now, "replaced by a suppressed banner")
		}
		p.rec[s.Key] = rec
		p.edits++
		p.log(Decision{At: now, Key: s.Key, Op: "suppress", Banner: &b})
		if b.Kind != notify.KindBlocked && p.opt.Seen != nil {
			p.Handle(p.opt.Seen(s.Key, now), get, now)
		}
		return
	}
	if err := p.opt.Notifier.Post(b); err != nil {
		p.log(Decision{At: now, Key: s.Key, Op: "error", Reason: err.Error(), Banner: &b})
		return
	}
	p.rec[s.Key] = rec
	p.edits++
	p.log(Decision{At: now, Key: s.Key, Op: "post", Banner: &b})
}

// clear removes a session's banner.
func (p *Policy) clear(key string, now time.Time, why string) {
	r := p.rec[key]
	if r == nil {
		return
	}
	delete(p.rec, key)
	p.edits++
	if r.Suppressed {
		return
	}
	p.remove(key, r.Banner, now, why)
}

func (p *Policy) remove(key, banner string, now time.Time, why string) {
	if err := p.opt.Notifier.Remove(banner); err != nil {
		p.log(Decision{At: now, Key: key, Op: "error", Reason: "remove " + banner + ": " + err.Error()})
		return
	}
	p.log(Decision{At: now, Key: key, Op: "remove", Reason: why, Banner: &notify.Banner{Key: banner}})
}

// ClearBanner removes the banner with this key on request (the
// clear-banner command, REQ-AR-11), whether or not a session owns it.
func (p *Policy) ClearBanner(banner string, now time.Time) {
	for k, r := range p.rec {
		if r.Banner == banner {
			p.clear(k, now, "clear-banner")
			return
		}
	}
	p.remove("", banner, now, "clear-banner")
}

// Health posts a beckon health banner (REQ-PO-6, REQ-AR-9) at most once per
// local day for id; it reports whether it posted.
func (p *Policy) Health(id string, b notify.Banner, now time.Time) bool {
	day := now.Local().Format(time.DateOnly)
	if p.health[id] == day {
		return false
	}
	b.Key, b.Kind = notify.HealthKey, notify.KindHealth
	if err := p.opt.Notifier.Post(b); err != nil {
		p.log(Decision{At: now, Op: "error", Reason: err.Error(), Banner: &b})
		return false
	}
	p.health[id] = day
	p.edits++
	p.log(Decision{At: now, Op: "post", Reason: id, Banner: &b})
	return true
}

func (p *Policy) log(d Decision) {
	if p.opt.Log != nil {
		p.opt.Log(d)
	}
}

package policy

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// The storm guard (REQ-PO-8, ADR-021). Banners a call would post wait in the
// queue until its end. If, with the banners that would have posted within
// storm_window before them, they are for more than storm_threshold sessions
// (one session's banners replace each other on screen, so they count once),
// one digest (group beckon.digest) posts instead: the queued banners never show, the
// window's still-showing ones are taken down, and the digest is the record of
// every session it holds. Banners deferred across a sleep arrive in one call
// at the wake (REQ-AR-8), so they meet the guard together.
//
// Blocks found waiting at the daemon's start are held until every start-up
// grace has run; two or more of them go out as one digest whatever the
// threshold (operator decision 2026-12-10T08:34:53Z).

// queued is a banner waiting for the end of the call.
type queued struct {
	key     string
	banner  notify.Banner
	rec     *Record
	startup bool
}

// sent is one banner that would have posted, at its time.
type sent struct {
	key string
	at  time.Time
}

func (p *Policy) unqueue(key string) {
	p.queue = slices.DeleteFunc(p.queue, func(q queued) bool { return q.key == key })
}

// digesting reports whether any session's record is the digest.
func (p *Policy) digesting() bool {
	for _, r := range p.rec {
		if r.Digest {
			return true
		}
	}
	return false
}

// flush posts the queue through the storm guard.
func (p *Policy) flush(get Sessions, now time.Time) {
	n := p.opt.Notify
	var held, ready []queued
	hold := len(p.startGroup) >= 2 && now.Before(p.start.Add(n.BlockedGrace))
	for _, q := range p.queue {
		if q.startup && hold {
			held = append(held, q)
		} else {
			ready = append(ready, q)
		}
	}
	p.queue = held
	if !hold {
		p.startGroup = nil
	}
	if len(ready) == 0 {
		return
	}
	p.window = slices.DeleteFunc(p.window, func(w sent) bool { return !w.at.After(now.Add(-n.StormWindow)) })
	startups := 0
	for _, q := range ready {
		if q.startup {
			startups++
		}
	}
	for _, q := range ready {
		p.window = append(p.window, sent{q.key, now})
	}
	sessions := map[string]bool{}
	for _, w := range p.window {
		sessions[w.key] = true
	}
	storm := len(sessions) > n.StormThreshold || startups >= 2
	if !storm {
		for _, q := range ready {
			p.send(q.key, q.banner, q.rec, now)
		}
		return
	}
	// the banners still showing from the window join the digest
	for _, w := range p.window {
		if r := p.rec[w.key]; r != nil && !r.Suppressed && !r.Digest {
			p.remove(w.key, r.Banner, now, "storm guard: in the digest")
			r.Banner, r.Digest = notify.DigestKey, true
			p.edits++
		}
	}
	for _, q := range ready {
		q.rec.Banner, q.rec.Digest = notify.DigestKey, true
		p.rec[q.key] = q.rec
		p.edits++
		p.log(Decision{At: now, Key: q.key, Op: "skip", Reason: "storm guard: in the digest", Banner: &q.banner})
	}
	b := p.digest(get)
	if err := p.opt.Notifier.Post(b); err != nil {
		p.log(Decision{At: now, Op: "error", Reason: err.Error(), Banner: &b})
		return
	}
	p.log(Decision{At: now, Op: "post", Reason: "storm guard", Banner: &b})
}

// digest is the storm guard's banner: "5 sessions need you", the count by
// kind, and the sessions' titles. Its click focuses the most urgent session
// (focus --banner beckon.digest).
func (p *Policy) digest(get Sessions) notify.Banner {
	count := map[notify.Kind]int{}
	var titles []string
	keys := make([]string, 0, len(p.rec))
	for k, r := range p.rec {
		if r.Digest {
			keys = append(keys, k)
			count[r.Kind]++
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		if s, ok := get(k); ok {
			titles = append(titles, p.title(s))
		}
	}
	var parts []string
	kind := notify.KindDone
	for _, c := range []struct {
		k    notify.Kind
		word string
	}{{notify.KindBlocked, "waiting"}, {notify.KindError, "failed"}, {notify.KindDone, "finished"}} {
		if count[c.k] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count[c.k], c.word))
			if len(parts) == 1 {
				kind = c.k
			}
		}
	}
	return notify.Banner{Key: notify.DigestKey, Kind: kind, Title: Plural(len(keys), "session") + " need you",
		Subtitle: strings.Join(parts, " · "), Body: truncate(strings.Join(titles, ", "), max(p.opt.Notify.SnippetChars, 80)),
		Sound: p.sound(kind)}
}

// Plural is "1 session", "2 sessions".
func Plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// turnEnded is the subtitle of a turn that ended with work in flight
// (REQ-PO-3, §5.3): "Turn ended · 1 shell still running · 12m".
func turnEnded(s state.Session, ep time.Duration) string {
	count, order := map[string]int{}, []string(nil)
	add := func(kind string) {
		if kind == "" {
			kind = "task"
		}
		if count[kind] == 0 {
			order = append(order, kind)
		}
		count[kind]++
	}
	for _, t := range s.Tasks {
		add(t.Type)
	}
	for range s.Subagents {
		add("subagent")
	}
	if len(order) == 0 {
		return "Turn ended · work still running · " + Duration(ep)
	}
	parts := make([]string, len(order))
	for i, k := range order {
		parts[i] = Plural(count[k], k)
	}
	return "Turn ended · " + strings.Join(parts, ", ") + " still running · " + Duration(ep)
}

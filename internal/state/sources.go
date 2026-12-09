package state

import (
	"context"
	"errors"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// Dir is one agent config dir to poll.
type Dir struct {
	Agent agent.Agent
	Path  string
}

// Sources polls the agents' own session sources into an Engine (§2.5,
// §3.3): the registry of every dir on each registry tick, then liveness
// (REQ-AR-13), and `agents --json` for one dir per reconcile tick, so that
// at most one runs at a time (§3.4). The daemon (T6) owns the timers; this
// owns what one tick does.
type Sources struct {
	Engine *Engine
	Dirs   []Dir
	next   int
}

// PollRegistry reads every dir's registry and checks liveness. A dir whose
// registry cannot be read degrades to hooks only, and is counted.
func (s *Sources) PollRegistry(now time.Time) []Change {
	var out []Change
	for _, d := range s.Dirs {
		obs, err := d.Agent.PollSessions(d.Path)
		s.count(err, agent.FromRegistry)
		for _, o := range obs {
			out = append(out, s.Engine.Observe(o, now)...)
		}
	}
	return append(out, s.Engine.CheckLiveness(now)...)
}

// Reconcile runs the next dir's `agents --json` (REQ-A-5), when its agent
// has one.
func (s *Sources) Reconcile(ctx context.Context, now time.Time) []Change {
	for range s.Dirs {
		d := s.Dirs[s.next%len(s.Dirs)]
		s.next++
		if l, ok := d.Agent.(agent.SessionLister); ok {
			return s.reconcile(ctx, l, d.Path, now)
		}
	}
	return nil
}

func (s *Sources) reconcile(ctx context.Context, l agent.SessionLister, dir string, now time.Time) []Change {
	obs, err := l.ListSessions(ctx, dir)
	s.count(err, agent.FromAgents)
	if err != nil {
		return nil
	}
	return s.Engine.Reconcile(dir, obs, now, true)
}

// Seed reads every source before any hook event is folded (REQ-A-10): the
// registries, then every dir's `agents --json`.
func (s *Sources) Seed(ctx context.Context, now time.Time) []Change {
	out := s.PollRegistry(now)
	for _, d := range s.Dirs {
		if l, ok := d.Agent.(agent.SessionLister); ok {
			out = append(out, s.reconcile(ctx, l, d.Path, now)...)
		}
	}
	return out
}

func (s *Sources) count(err error, src agent.ObservationSource) {
	if err == nil {
		return
	}
	h := &s.Engine.Health
	var pe *agent.PollError
	switch {
	case src == agent.FromAgents:
		h.AgentsFailed++
	case errors.As(err, &pe) && !pe.Unavailable:
		h.RegistrySkipped += pe.Skipped
	default:
		h.RegistryUnavailable++
	}
}

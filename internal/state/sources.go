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
	// Procs lists every process (pid, parent, command line) for the process
	// poll (REQ-AG-5); nil polls none. Start reads one process's start time;
	// nil leaves it zero.
	Procs func() ([]agent.Proc, error)
	Start func(pid int) time.Time
	next  int
}

// PollRegistry reads every dir's registry, checks liveness, then polls the
// processes of the probed sessions that need it. A dir whose registry cannot
// be read degrades to hooks only, and is counted.
func (s *Sources) PollRegistry(now time.Time) []Change {
	out := append(s.observeRegistries(now), s.Engine.CheckLiveness(now)...)
	return append(out, s.probeWork(now)...)
}

// probeWork reads, for every probed session between its Stop and its
// confirmation or in background, the work running under its process
// (REQ-AG-5). It lists the processes once, and only when such a session
// exists.
func (s *Sources) probeWork(now time.Time) []Change {
	var due []Session
	for _, x := range s.Engine.Sessions() {
		if x.Probe && x.Ended == nil && x.PID > 0 && (x.State == Background || x.State == Done && x.Provisional) {
			due = append(due, x)
		}
	}
	if len(due) == 0 || s.Procs == nil {
		return nil
	}
	procs, err := s.Procs()
	if err != nil {
		s.Engine.Health.WorkFailed++
		return nil
	}
	var out []Change
	for _, x := range due {
		w, ok := s.reporter(x.Agent)
		if !ok {
			continue
		}
		var kids []agent.Proc
		for _, p := range procs {
			if p.PPID == x.PID {
				if s.Start != nil {
					p.Start = s.Start(p.PID)
				}
				kids = append(kids, p)
			}
		}
		out = append(out, s.Engine.ObserveWork(x.Key, w.Work(kids), now)...)
	}
	return out
}

func (s *Sources) reporter(id string) (agent.WorkReporter, bool) {
	for _, d := range s.Dirs {
		if d.Agent.ID() == id {
			w, ok := d.Agent.(agent.WorkReporter)
			return w, ok
		}
	}
	return nil, false
}

func (s *Sources) observeRegistries(now time.Time) []Change {
	var out []Change
	for _, d := range s.Dirs {
		obs, err := d.Agent.PollSessions(d.Path)
		s.count(err, agent.FromRegistry)
		for _, o := range obs {
			out = append(out, s.Engine.Observe(o, now)...)
		}
	}
	return out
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
// registries, then every dir's `agents --json`. It does not check liveness:
// that is the caller's step after replaying the spool (REQ-AR-7), since a
// session that ended while the daemon was down left its SessionEnd there,
// and checking first would take that clean exit for a crash.
func (s *Sources) Seed(ctx context.Context, now time.Time) []Change {
	out := s.observeRegistries(now)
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

// Compute is the sessions' state without the daemon (REQ-UI-3, and focus's
// fallback in REQ-CL-4): a fresh engine folds the spool read-only (Peek),
// then reads every dir's registry once and checks liveness, and ticks to now.
// It writes nothing. The registry is folded as the daemon's last two polls,
// registry_poll apart, would have seen it: a reading whose status time is
// at or before the earlier poll was already there then, so a turn the
// registry has shown idle that long closes as the daemon would close it
// (REQ-A-15). `agents --json` is not run: it is the slow source, and this is
// for readers.
func Compute(spoolDir string, agents *agent.Registry, dirs []Dir, opt Options, now time.Time) ([]Session, Health, error) {
	e := New(opt)
	if _, _, err := Peek(spoolDir, agents, e); err != nil {
		return nil, e.Health, err
	}
	src := &Sources{Engine: e, Dirs: dirs}
	var obs []agent.Observation
	for _, d := range dirs {
		o, err := d.Agent.PollSessions(d.Path)
		src.count(err, agent.FromRegistry)
		obs = append(obs, o...)
	}
	earlier := now.Add(-e.opt.RegistryPoll)
	for _, o := range obs {
		if !o.UpdatedAt.IsZero() && !o.UpdatedAt.After(earlier) {
			e.Observe(o, earlier)
		}
	}
	for _, o := range obs {
		e.Observe(o, now)
	}
	e.CheckLiveness(now)
	e.Tick(now)
	return e.Sessions(), e.Health, nil
}

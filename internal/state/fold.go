package state

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// FoldStats counts one Fold pass.
type FoldStats struct {
	Applied, Ignored, Bad int
}

// Fold applies every spooled event in spool-name order (unixnano, then pid;
// REQ-AR-6) and deletes it. A file that fails to parse, names an unknown
// agent, or holds a payload its adapter cannot read is moved to spool/bad/
// and counted, never retried. An event the engine has no row for is deleted
// and counted as ignored. The error is a spool directory or file-system
// failure; the events folded before it stay folded.
func Fold(dir string, agents *agent.Registry, e *Engine) (FoldStats, []Change, error) {
	return fold(dir, agents, e, true)
}

// Peek applies the spool as Fold does but leaves it untouched: nothing is
// deleted or moved aside. It is for readers computing state while the daemon
// is down (REQ-UI-3), which never write (REQ-AR-2). A file that vanishes
// under it — the daemon folded it — is skipped.
func Peek(dir string, agents *agent.Registry, e *Engine) (FoldStats, []Change, error) {
	return fold(dir, agents, e, false)
}

func fold(dir string, agents *agent.Registry, e *Engine, consume bool) (FoldStats, []Change, error) {
	var st FoldStats
	var out []Change
	es, err := spool.List(dir)
	if err != nil {
		return st, nil, err
	}
	for _, ent := range es {
		r, err := spool.Read(ent)
		if !consume && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var ev agent.Event
		if err == nil {
			ev, err = ToEvent(r, agents)
		}
		act := spool.Remove
		switch {
		case errors.Is(err, agent.ErrUnsupportedEvent):
			st.Ignored++
			e.Health.SpoolIgnored++
		case err != nil:
			st.Bad++
			e.Health.SpoolBad++
			act = spool.Quarantine
		default:
			st.Applied++
			out = append(out, e.Apply(ev, terminalOf(r))...)
		}
		if !consume {
			continue
		}
		if err := act(ent); err != nil {
			return st, out, err
		}
	}
	return st, out, nil
}

// ToEvent turns a spool record into an event through the adapter that wrote
// it (ADR-005): the adapter reads its payload, and the identity the hook
// resolved — process, start time, config dir, profile, cwd — comes from the
// enrichment. The kind markers are handed back to the adapter as the
// environment it classifies (REQ-ST-1).
func ToEvent(r *spool.Record, agents *agent.Registry) (agent.Event, error) {
	a, ok := agents.Lookup(r.Agent)
	if !ok {
		return agent.Event{}, fmt.Errorf("spool record for unknown agent %q", r.Agent)
	}
	if r.Error != "" || len(r.Payload) == 0 {
		return agent.Event{}, fmt.Errorf("spool record without a payload: %s", r.Error)
	}
	markers := r.Enrich.Markers
	ev, err := a.ParseHookEvent(bytes.NewReader(r.Payload), func(k string) (string, bool) {
		v, ok := markers[k]
		return v, ok
	})
	if err != nil {
		return agent.Event{}, err
	}
	ev.Agent, ev.Time = a.ID(), r.TS
	ev.Session.ConfigDir, ev.Session.PID = r.Enrich.ConfigDir, r.Enrich.PID
	if r.Enrich.Start != nil {
		ev.Session.Start = *r.Enrich.Start
	}
	if ev.Profile == "" {
		ev.Profile = r.Enrich.Profile
	}
	if ev.Cwd == "" {
		ev.Cwd = r.Enrich.Cwd
	}
	if r.Enrich.Background {
		ev.SessionKind = agent.Background
	}
	return ev, nil
}

func terminalOf(r *spool.Record) *Terminal {
	e := r.Enrich
	if e.Background || len(e.Terminal) == 0 && e.TTY == "" && len(e.Ancestry) == 0 {
		return nil
	}
	return &Terminal{Env: e.Terminal, TTY: e.TTY, Ancestry: e.Ancestry}
}

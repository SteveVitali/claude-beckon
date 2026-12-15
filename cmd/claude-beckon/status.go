package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
	"github.com/SteveVitali/claude-beckon/internal/ui"
)

const statusLong = "status prints one row per live session: its state, what it is doing and for how\n" +
	"long, and where it runs. Sessions that need you come first: blocked (longest\n" +
	"wait first), then error, done, working, background, idle.\n\n" +
	"  ▲ !  blocked      ✖ x  error       ◆ *  done (finished, not yet seen)\n" +
	"  ● >  working      ◐ ~  background (its shells or agents are still running)\n" +
	"  ○ .  idle         ∙ -  exited\n\n" +
	"It reads the daemon's state.json. While the daemon is down it computes the state\n" +
	"from the spool and the session registry instead, and says so below the table,\n" +
	"where it also counts the commands (seen, mute, …) waiting for the daemon.\n" +
	"--line prints the one-line segment for claude-readout, or status.line_when_idle\n" +
	"when nothing needs you; --json prints the sessions as state.json holds them."

func newStatusCmd(g *globals) *cobra.Command {
	var o statusOpts
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show every live session's state",
		Long:  statusLong,
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return g.runStatus(cmd.OutOrStdout(), o) },
	}
	cmd.Flags().BoolVar(&o.json, "json", false, "emit machine-readable output")
	cmd.Flags().BoolVar(&o.all, "all", false, "include headless and recently exited sessions")
	cmd.Flags().BoolVar(&o.line, "line", false, "print one short line, for a status bar")
	cmd.Flags().BoolVar(&o.ascii, "ascii", false, "use ASCII instead of glyphs")
	cmd.MarkFlagsMutuallyExclusive("json", "line")
	cmd.MarkFlagsMutuallyExclusive("json", "ascii")
	cmd.MarkFlagsMutuallyExclusive("line", "all")
	return cmd
}

type statusOpts struct{ json, all, line, ascii bool }

// statusJSON is `status --json` (ADR-012): state.json's sessions (schema 1),
// in the legend order, and where they came from.
type statusJSON struct {
	Schema   int             `json:"schema"`
	Source   string          `json:"source"` // "daemon" | "computed"
	Sessions []state.Session `json:"sessions"`
}

func (g *globals) runStatus(w io.Writer, o statusOpts) error {
	cfg, _ := g.loadConfig()
	v, err := g.loadView(cfg)
	if err != nil {
		return err
	}
	ascii := o.ascii || !ui.UTF8(g.env)
	switch {
	case o.line:
		if l := ui.Line(v.sessions, ascii, cfg.Status.LineWhenIdle); l != "" {
			_, err = fmt.Fprintln(w, l)
		}
		return err
	case o.json:
		out := statusJSON{Schema: store.Schema, Source: "daemon", Sessions: []state.Session{}}
		if v.computed {
			out.Source = "computed"
		}
		for _, s := range v.sessions {
			if ui.Visible(s, o.all) {
				out.Sessions = append(out.Sessions, s)
			}
		}
		ui.Order(out.Sessions)
		b, err := json.MarshalIndent(out, "", " ")
		if err == nil {
			_, err = fmt.Fprintf(w, "%s\n", b)
		}
		return err
	}
	rows := ui.Rows(v.sessions, o.all, ascii, g.clock())
	if len(rows) == 0 {
		fmt.Fprintln(w, "no live sessions")
	} else if err := ui.Table(w, rows); err != nil {
		return err
	}
	if v.computed {
		_, err = fmt.Fprintf(w, "(%s: computed from the spool and the session registry)\n", v.why)
	}
	if v.pending > 0 && err == nil {
		_, err = fmt.Fprintf(w, "(%s waiting for the daemon to apply)\n", plural(v.pending, "command"))
	}
	return err
}

func plural(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

// view is what the readers show: the daemon's snapshot or, while the daemon
// is down, the state computed from the spool and the registry (REQ-UI-3).
// Readers write nothing (REQ-AR-2).
type view struct {
	sessions []state.Session
	computed bool
	why      string
	// pending counts the commands the daemon has not applied (REQ-AR-11).
	pending int
	// held are the sessions the storm guard's digest stands for (REQ-PO-8).
	held map[string]bool
}

func (g *globals) loadView(cfg config.Config) (view, error) {
	now := g.clock()
	dir := paths.StateDir(g.env, g.home)
	why := "daemon not running"
	if store.DaemonUp(dir, now) {
		snap, err := store.Read(store.Path(dir))
		switch {
		case err == nil:
			v := view{sessions: snap.Sessions, pending: pending(dir), held: map[string]bool{}}
			if snap.Policy != nil {
				for k, r := range snap.Policy.Banners {
					v.held[k] = r.Digest
				}
			}
			return v, nil
		case errors.Is(err, store.ErrSchema):
			return view{}, err // REQ-AR-3: refuse, never guess
		}
		why = "state.json unreadable"
	}
	agents := newAgents(agentSpec{ids: cfg.Sources.Agents, home: g.home, env: g.env,
		claude: []claudecode.Option{claudecode.WithConfigDirs(cfg.Sources.ConfigDirs)}})
	var dirs []state.Dir
	for _, a := range agents.All() {
		ds, _ := a.DiscoverConfigDirs() // an agent whose dirs cannot be found adds none
		for _, d := range ds {
			dirs = append(dirs, state.Dir{Agent: a, Path: d})
		}
	}
	alive := g.alive
	if alive == nil {
		alive = proc.Alive
	}
	ss, _, err := state.Compute(spool.Dir(dir), agents, dirs,
		state.Options{RegistryPoll: cfg.Sources.RegistryPoll, Alive: alive}, now)
	if err != nil {
		return view{}, fmt.Errorf("compute state from the spool: %w", err)
	}
	return view{sessions: ss, computed: true, why: why, pending: pending(dir)}, nil
}

// pending counts the commands waiting in the spool.
func pending(stateDir string) int {
	cs, _ := spool.ListCommands(spool.Dir(stateDir))
	return len(cs)
}

func (g *globals) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

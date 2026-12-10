package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// newMuteCmds are mute, unmute and snooze (REQ-PO-10): each asks the daemon,
// through the command channel (REQ-AR-11), to skip or resume a session's
// banners. The session keeps updating on every surface.
func newMuteCmds(g *globals) []*cobra.Command {
	var muteFor, snoozeFor time.Duration
	mute := &cobra.Command{
		Use:   "mute SESSION",
		Short: "Stop notifications for a session",
		Long: "mute stops a session's notifications until you unmute it, or for --for. SESSION is\n" +
			"its name (as status shows it), its pid, or its live-session or banner key.",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{annotNative: "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runMute(cmd.OutOrStdout(), spool.CmdMute, args[0], muteFor)
		},
	}
	mute.Flags().DurationVar(&muteFor, "for", 0, "unmute automatically after this long, e.g. 2h")
	unmute := &cobra.Command{
		Use:         "unmute SESSION",
		Short:       "Resume notifications for a session",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{annotNative: "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runMute(cmd.OutOrStdout(), spool.CmdUnmute, args[0], 0)
		},
	}
	snooze := &cobra.Command{
		Use:         "snooze SESSION",
		Short:       "Silence a session until its state next changes",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{annotNative: "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runMute(cmd.OutOrStdout(), spool.CmdSnooze, args[0], snoozeFor)
		},
	}
	snooze.Flags().DurationVar(&snoozeFor, "for", 0, "snooze for at most this long, e.g. 30m")
	return []*cobra.Command{mute, unmute, snooze}
}

func (g *globals) runMute(out io.Writer, verb, arg string, d time.Duration) error {
	if d < 0 {
		return usageErrorf("--for %s: want a positive duration", d)
	}
	cfg, _ := g.loadConfig()
	v, err := g.loadView(cfg)
	if err != nil {
		return err
	}
	s := findSession(v.sessions, arg)
	if s == nil {
		return fmt.Errorf("no session matches %q (claude-beckon status lists them)", arg)
	}
	what, err := g.request(verb, *s, d)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, what)
	return nil
}

// request spools one mute, unmute or snooze command for s, for d (zero: no
// expiry), and says what it asked for.
func (g *globals) request(verb string, s state.Session, d time.Duration) (string, error) {
	now, dir := g.clock(), paths.StateDir(g.env, g.home)
	c := spool.Command{Cmd: verb, Banner: s.Banner}
	if d > 0 {
		until := now.Add(d).UTC()
		c.Until = &until
	}
	if _, err := spool.WriteCommand(spool.Dir(dir), c, now, os.Getpid()); err != nil {
		return "", fmt.Errorf("ask the daemon: %w", err)
	}
	what := map[string]string{spool.CmdMute: "muted ", spool.CmdUnmute: "unmuted ", spool.CmdSnooze: "snoozed "}[verb] +
		sessionLabel(s)
	switch {
	case verb == spool.CmdSnooze && d > 0:
		what += fmt.Sprintf(" until its state next changes, or %s at the latest", c.Until.Local().Format("15:04"))
	case verb == spool.CmdSnooze:
		what += " until its state next changes"
	case verb == spool.CmdMute && d > 0:
		what += fmt.Sprintf(" until %s", c.Until.Local().Format("15:04"))
	case verb == spool.CmdMute:
		what += " until you unmute it"
	}
	if !store.DaemonUp(dir, now) {
		what += "\nthe daemon is not running: it applies this when it starts"
	}
	return what, nil
}

// findSession is the session arg names: a live one first (status's order),
// by banner key, live-session key, pid, name or label.
func findSession(ss []state.Session, arg string) *state.Session {
	sel := focusSel{name: arg}
	switch pid, err := strconv.Atoi(arg); {
	case spool.ValidBanner(arg):
		sel = focusSel{banner: arg}
	case err == nil && pid > 0:
		sel = focusSel{pid: pid}
	default:
		for _, s := range ss {
			if s.Key == arg {
				sel = focusSel{key: arg}
			}
		}
	}
	s, _ := resolveFocus(ss, nil, sel)
	return s
}

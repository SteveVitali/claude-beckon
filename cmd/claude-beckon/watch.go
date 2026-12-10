package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/store"
	"github.com/SteveVitali/claude-beckon/internal/ui"
)

const watchLong = "watch is status as a live full-screen view: the same rows, in the same order,\n" +
	"redrawn within a second of any change. Keys:\n\n" +
	"  ↑ ↓    select a session      enter  go to its terminal (as a banner click does)\n" +
	"  a      attach to a background session\n" +
	"  m      mute it for an hour    s      snooze it until its state next changes\n" +
	"  /      filter the rows        q      quit\n\n" +
	"It only reads state; focus, mute and snooze ask the daemon through the command\n" +
	"channel, as the commands of those names do. It needs no notifier, so it works\n" +
	"over SSH."

// watchTick is how often watch looks for a change of state.json; it reloads
// at least once a second whatever it finds (REQ-UI-4: ≤ 1 s).
const watchTick = 250 * time.Millisecond

func newWatchCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "watch",
		Short: "Live full-screen view of every session",
		Long:  watchLong,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runWatch(cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
}

// runWatch puts the terminal in raw mode on the alternate screen, runs the
// view until q, ctrl-C, a signal or the end of input, and restores the
// terminal. A test sets g.watchSize and drives the loop through plain
// streams instead.
func (g *globals) runWatch(in io.Reader, out io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	size := g.watchSize
	if size == nil {
		fin, okIn := in.(*os.File)
		fout, okOut := out.(*os.File)
		if !okIn || !okOut || !term.IsTerminal(int(fin.Fd())) || !term.IsTerminal(int(fout.Fd())) {
			return errors.New("watch needs a terminal; `claude-beckon status` prints the same rows")
		}
		old, err := term.MakeRaw(int(fin.Fd()))
		if err != nil {
			return fmt.Errorf("watch: %w", err)
		}
		// the alternate screen, no cursor, no line wrap (a row of wide
		// characters is cut, not wrapped onto the next)
		fmt.Fprint(out, "\x1b[?1049h\x1b[?25l\x1b[?7l")
		defer func() {
			fmt.Fprint(out, "\x1b[?7h\x1b[?25h\x1b[?1049l")
			term.Restore(int(fin.Fd()), old)
		}()
		size = func() (int, int) {
			w, h, err := term.GetSize(int(fout.Fd()))
			if err != nil {
				return 80, 24
			}
			return w, h
		}
	}
	return g.watchLoop(ctx, in, out, size)
}

// fileSig tells one version of state.json from the next.
type fileSig struct {
	mod  time.Time
	size int64
}

func sigOf(path string) fileSig {
	fi, err := os.Stat(path)
	if err != nil {
		return fileSig{}
	}
	return fileSig{fi.ModTime(), fi.Size()}
}

func (g *globals) watchLoop(ctx context.Context, in io.Reader, out io.Writer, size func() (int, int)) error {
	cfg, _ := g.loadConfig()
	_, noColor := paths.Lookup(g.env, "NO_COLOR")
	w := &ui.Watch{ASCII: !ui.UTF8(g.env), Color: !g.noColor && !noColor}
	keys := make(chan []byte)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				select {
				case keys <- bytes.Clone(buf[:n]):
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				close(keys)
				return
			}
		}
	}()
	stateFile := store.Path(paths.StateDir(g.env, g.home))
	var sig fileSig
	var loaded time.Time
	load := func() {
		sig, loaded = sigOf(stateFile), time.Now()
		v, err := g.loadView(cfg)
		w.Footer = ""
		switch {
		case err != nil:
			w.Footer = "cannot read the sessions: " + err.Error()
		case v.computed:
			w.Footer = "(" + v.why + ": computed from the spool and the session registry)"
		}
		if v.pending > 0 {
			w.Footer = strings.TrimSpace(w.Footer + " (" + plural(v.pending, "command") + " waiting for the daemon)")
		}
		w.SetSessions(v.sessions, g.clock())
	}
	var lastW, lastH int
	draw := func() {
		lastW, lastH = size()
		// one column short: an erase after a line that fills the last column
		// takes its last character on xterm-like terminals
		screen := strings.ReplaceAll(w.View(lastW-1, lastH, g.clock()), "\n", "\x1b[K\r\n")
		fmt.Fprint(out, "\x1b[H"+screen+"\x1b[K\x1b[J")
	}
	tick := g.watchTick
	if tick == 0 {
		tick = watchTick
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	load()
	draw()
	for {
		select {
		case <-ctx.Done():
			return nil
		case b, ok := <-keys:
			if !ok {
				return nil
			}
			for _, k := range ui.ParseKeys(b) {
				a := w.Key(k)
				if a.Kind == ui.ActQuit {
					return nil
				}
				if a.Kind != ui.ActNone {
					g.watchAct(w, a, draw)
					load()
				}
			}
			draw()
		case <-t.C:
			if sigOf(stateFile) != sig || time.Since(loaded) >= time.Second {
				load()
				draw()
			} else if cw, ch := size(); cw != lastW || ch != lastH {
				draw()
			}
		}
	}
}

// watchAct carries out a key's action, as the focus, mute and snooze
// commands do (REQ-AR-11: through the command channel), and puts the
// outcome in the message line.
func (g *globals) watchAct(w *ui.Watch, a ui.Action, draw func()) {
	s := a.Session
	var msg string
	var err error
	switch a.Kind {
	case ui.ActFocus, ui.ActAttach:
		w.Message = "focusing " + sessionLabel(s) + "…"
		draw()
		var buf bytes.Buffer
		err = g.runFocus(&buf, focusSel{key: s.Key})
		msg = buf.String()
	case ui.ActMute:
		msg, err = g.request(spool.CmdMute, s, time.Hour)
	case ui.ActSnooze:
		msg, err = g.request(spool.CmdSnooze, s, 0)
	}
	if err != nil {
		msg = err.Error()
	}
	w.Message = strings.ReplaceAll(strings.TrimSpace(msg), "\n", "; ")
}

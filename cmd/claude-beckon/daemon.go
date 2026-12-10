package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/presence"
)

const daemonLong = "The daemon is the single writer behind beckon: it folds every hook event and\n" +
	"session poll into state.json, decides which notifications to post and clears\n" +
	"them, and applies the commands other claude-beckon processes leave for it.\n" +
	"`init` installs it as the LaunchAgent " + daemon.Label + " (Homebrew's\n" +
	"`brew services` runs it as " + daemon.BrewLabel + " instead), and on Linux\n" +
	"as the systemd user unit " + daemon.Unit + ". Only one daemon\n" +
	"ever runs: a second one is refused."

// newDaemonCmd is `daemon run|start|stop|status` (§9, REQ-F-9).
func newDaemonCmd(g *globals) *cobra.Command {
	cmd := group("daemon", "Run or control the resident daemon", native)
	cmd.Long = daemonLong
	var asJSON bool
	status := &cobra.Command{
		Use:   "status",
		Short: "Report whether the daemon is running, and both service labels",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return g.daemonStatus(cmd.OutOrStdout(), asJSON) },
	}
	status.Flags().BoolVar(&asJSON, "json", false, "emit machine-readable output")
	cmd.AddCommand(
		&cobra.Command{
			Use:   "run",
			Short: "Run the daemon in the foreground (what the service invokes)",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, _ []string) error { return g.daemonRun(cmd.ErrOrStderr()) },
		},
		&cobra.Command{
			Use:   "start",
			Short: "Start the daemon service",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, _ []string) error { return g.daemonStart(cmd.OutOrStdout()) },
		},
		&cobra.Command{
			Use:   "stop",
			Short: "Stop the daemon service",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, _ []string) error { return g.daemonStop(cmd.OutOrStdout()) },
		},
		status,
	)
	return cmd
}

// service is the daemon's launchd service for this user. Its launchctl is
// g.launchctl, which only osGlobals sets: nothing else can touch launchd.
func (g *globals) service(exe string) daemon.Service {
	env := map[string]string{}
	for _, k := range daemon.PassEnv {
		if v, ok := paths.Lookup(g.env, k); ok {
			env[k] = v
		}
	}
	return daemon.Service{GOOS: g.goos, Home: g.home, UID: g.uid, Exe: exe,
		StateDir: paths.StateDir(g.env, g.home), Env: env, Launchctl: g.launchctl, Systemctl: g.systemctl}
}

// daemonOptions is what `daemon run` opens the daemon with.
func (g *globals) daemonOptions(exe string, stderr io.Writer) daemon.Options {
	cfg, _ := g.loadConfig()
	label, _ := paths.Lookup(g.env, "XPC_SERVICE_NAME") // set by launchd for its jobs
	if label != daemon.Label && label != daemon.BrewLabel {
		label = ""
	}
	if g.goos == "linux" && g.linux != nil {
		label = serviceUnit(g.linux.cgroup)
	}
	n := g.delivery(cfg, exe)
	withClick(n, g.clickFocus(exe), notify.IDFilePath(paths.StateDir(g.env, g.home)))
	o := daemon.Options{
		StateDir:   paths.StateDir(g.env, g.home),
		LoadConfig: func() (config.Config, config.Report) { return g.loadConfig() },
		Agents:     newAgents(g.agentOptions(cfg, exe)...),
		Notifier:   n, Alive: g.alive, Now: g.now,
		Exe: exe, Version: version, PID: os.Getpid(), Service: label, Stderr: stderr,
	}
	if p := g.presence(cfg); p != nil {
		o.Suppress, o.Presence = p, p
	}
	if g.usage != nil {
		o.Usage = func() any { return g.usage() }
	}
	return o
}

func (g *globals) daemonRun(stderr io.Writer) error {
	exe, err := g.executable()
	if err != nil {
		return err
	}
	d, err := daemon.Open(g.daemonOptions(exe, stderr))
	if errors.Is(err, daemon.ErrHeld) {
		return refused(err)
	}
	if err != nil {
		return err
	}
	ctx := g.daemonCtx
	if ctx == nil {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
	}
	return d.Run(ctx)
}

func (g *globals) daemonStart(out io.Writer) error {
	exe, err := g.executable()
	if err != nil {
		return err
	}
	if st := daemon.Inspect(paths.StateDir(g.env, g.home), g.clock()); st.Running {
		fmt.Fprintf(out, "the daemon is already running (%s)\n", daemon.Holder{PID: st.PID, Service: st.Service})
		return nil
	}
	msg, err := g.service(exe).Start()
	if err != nil {
		return err
	}
	fmt.Fprintln(out, msg)
	return nil
}

func (g *globals) daemonStop(out io.Writer) error {
	exe, err := g.executable()
	if err != nil {
		return err
	}
	stopped, err := g.service(exe).Stop()
	if errors.Is(err, daemon.ErrBrewManaged) {
		return refused(err)
	}
	if err != nil {
		return err
	}
	if stopped {
		fmt.Fprintln(out, "stopped "+daemon.Label)
		return nil
	}
	st := daemon.Inspect(paths.StateDir(g.env, g.home), g.clock())
	if !st.Running {
		fmt.Fprintln(out, "the daemon is not running")
		return nil
	}
	if g.signal == nil {
		return fmt.Errorf("the daemon (%s) runs outside launchd and cannot be signalled from here", daemon.Holder{PID: st.PID, Service: st.Service})
	}
	if err := g.signal(st.PID); err != nil {
		return fmt.Errorf("signal the daemon (pid %d): %w", st.PID, err)
	}
	fmt.Fprintf(out, "asked the daemon (pid %d) to stop\n", st.PID)
	return nil
}

// daemonStatusJSON is `daemon status --json`, for scripts.
type daemonStatusJSON struct {
	Daemon   daemon.Status        `json:"daemon"`
	Services []daemon.LabelStatus `json:"services"`
}

func (g *globals) daemonStatus(out io.Writer, asJSON bool) error {
	exe, err := g.executable()
	if err != nil {
		return err
	}
	now := g.clock()
	st := daemonStatusJSON{Daemon: daemon.Inspect(paths.StateDir(g.env, g.home), now), Services: g.service(exe).Labels()}
	if asJSON {
		b, err := json.MarshalIndent(st, "", " ")
		if err == nil {
			_, err = fmt.Fprintf(out, "%s\n", b)
		}
		return err
	}
	fmt.Fprintln(out, "daemon: "+st.Daemon.Summary(now))
	if st.Daemon.ConfigError != "" {
		fmt.Fprintln(out, "config: the last reload was refused, the previous configuration is kept: "+st.Daemon.ConfigError)
	}
	if st.Daemon.Pending > 0 {
		fmt.Fprintf(out, "commands waiting in the spool: %d\n", st.Daemon.Pending)
	}
	for _, l := range st.Services {
		state := "not installed"
		switch {
		case l.Loaded && l.PID > 0:
			state = fmt.Sprintf("loaded, pid %d", l.PID)
		case l.Loaded:
			state = "loaded, not running"
		case l.Installed:
			state = "installed, not loaded"
		}
		if g.goos != "darwin" {
			state = "launchd is macOS only"
		}
		fmt.Fprintf(out, "service %s: %s\n", l.Label, state)
	}
	return nil
}

// presenceTimeout bounds one terminal presence read: a slow answer must not
// hold a banner back long (REQ-PR-1).
const presenceTimeout = 2 * time.Second

// presence is the daemon's presence check (REQ-D-6, REQ-D-7, REQ-D-18):
// each terminal's current pane (focus.Presence), HID idle and
// the screen lock through ioreg. Only osGlobals sets the macOS tools, so no
// test reads the machine's presence; nil elsewhere.
func (g *globals) presence(cfg config.Config) *presence.Checker {
	if g.mac == nil || g.goos != "darwin" || g.mac.ioreg == "" {
		return nil
	}
	ioreg := g.mac.ioreg
	return &presence.Checker{
		Locate: focus.Presence{OSA: osa.Runner{Path: g.mac.osascript, Timeout: min(cfg.Focus.AppleScriptTimeout, presenceTimeout)},
			Tools: g.mac.apps.Tools()}.Locate,
		Idle:   func() (time.Duration, error) { return presence.Idle(ioreg) },
		Locked: func() (bool, error) { return presence.Locked(ioreg) },
	}
}

// executable is the claude-beckon the service and hooks run.
func (g *globals) executable() (string, error) {
	if g.exe != "" {
		return g.exe, nil
	}
	return selfPath()
}

// Usage is the daemon's resource use as events.log records it (REQ-PR-6):
// CPU seconds of its own and of its finished children (ioreg, osascript,
// terminal-notifier, `claude agents --json`), and its peak RSS in bytes.
type Usage struct {
	CPU         float64 `json:"cpu_s"`
	ChildrenCPU float64 `json:"children_cpu_s"`
	MaxRSS      int64   `json:"max_rss"`
}

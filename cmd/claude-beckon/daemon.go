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

	"github.com/SteveVitali/claude-beckon/internal/agent"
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
	w := g.wiring(cfg, exe)
	o := daemon.Options{
		StateDir:   paths.StateDir(g.env, g.home),
		LoadConfig: func() (config.Config, config.Report) { return g.loadConfig() },
		Agents:     w.Agents, Notifier: w.Notifier, Suppress: w.Suppress, Presence: w.Presence,
		Rewire: func(cfg config.Config) daemon.Wiring { return g.wiring(cfg, exe) },
		Alive:  g.alive, Now: g.now, Procs: g.listProcs,
		Exe: exe, Version: version, PID: os.Getpid(), Service: label, Stderr: stderr,
	}
	if g.usage != nil {
		o.Usage = func() any { return g.usage() }
	}
	return o
}

// psTimeout bounds one process listing for the daemon's process poll.
const psTimeout = 2 * time.Second

// listProcs lists every process for the daemon's process poll (REQ-AG-5):
// ps by absolute path, argv only.
func (g *globals) listProcs() ([]agent.Proc, error) {
	ps, err := focus.PS(focus.PSPath, psTimeout)
	if err != nil {
		return nil, err
	}
	out := make([]agent.Proc, len(ps))
	for i, p := range ps {
		out[i] = agent.Proc{PID: p.PID, PPID: p.PPID, Args: p.Args}
	}
	return out, nil
}

// wiring is what the daemon builds from the configuration: at start, and
// again when a reload changes [notifier], sources.config_dirs or [focus]
// (REQ-CF-3, ADR-028).
func (g *globals) wiring(cfg config.Config, exe string) daemon.Wiring {
	n := g.delivery(cfg, exe)
	withClick(n, g.clickFocus(exe), notify.IDFilePath(paths.StateDir(g.env, g.home)))
	w := daemon.Wiring{Notifier: n, Agents: newAgents(g.agentSpec(cfg, exe))}
	if p := g.presence(cfg); p != nil {
		w.Suppress, w.Presence = p, p
	}
	return w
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
	if errors.Is(err, daemon.ErrBrewManaged) || errors.Is(err, daemon.ErrForeignUnit) {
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
		fmt.Fprintf(out, "service %s: %s\n", l.Label, serviceState(g.goos, l))
	}
	return nil
}

// serviceState is one service's state as `daemon status` prints it: a
// launchd label on macOS, the systemd user unit on Linux (REQ-PL-2), whose
// Loaded is the unit's ActiveState being active.
func serviceState(goos string, l daemon.LabelStatus) string {
	switch goos {
	case "darwin":
		switch {
		case l.Loaded && l.PID > 0:
			return fmt.Sprintf("loaded, pid %d", l.PID)
		case l.Loaded:
			return "loaded, not running"
		case l.Installed:
			return "installed, not loaded"
		}
	case "linux":
		switch {
		case l.Loaded && l.PID > 0:
			return fmt.Sprintf("active, pid %d", l.PID)
		case l.Loaded:
			return "active"
		case l.Installed:
			return "installed, not active"
		}
	default:
		return "no daemon service on " + goos
	}
	return "not installed"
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

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/agent/codex"
	"github.com/SteveVitali/claude-beckon/internal/agent/devin"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/platform"
	"github.com/SteveVitali/claude-beckon/internal/presence"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// Command annotations the root acts on.
const (
	// annotNative marks a command that needs the hook, daemon or adapters,
	// which are no-ops off macOS and Linux (REQ-PL-3).
	annotNative = "beckon/native"
	// annotAlwaysZero marks hook and focus, which always exit 0 (REQ-CL-6).
	annotAlwaysZero = "beckon/always-zero"
	// annotSilent marks hook, which never writes to its streams (§4.2).
	annotSilent = "beckon/silent"
)

// globals are the global flags (§9) and the outside world the commands read,
// injected so tests never touch the developer's real environment or files.
type globals struct {
	configPath string
	noColor    bool

	env  paths.Env
	home string
	goos string
	// spoolWrite replaces spool.Write in tests that simulate a full disk, and
	// hookDeadline lifts the hook's deadline in tests that check content,
	// not timing (zero means hook.Deadline).
	spoolWrite   func(dir string, r *spool.Record, pid int) (string, error)
	hookDeadline time.Duration
	// spawn starts this binary detached with args (degraded mode's
	// hook-post, REQ-AR-10); only osGlobals sets it, so no test spawns. A
	// test's hookWait receives the hook's work, to wait for it to end.
	spawn    func(args ...string)
	hookWait func(done <-chan struct{})
	// usage reads this process's resource use for the daemon's events.log
	// (REQ-PR-6); only osGlobals sets it.
	usage func() Usage
	// exe is the executable init writes into each hook handler; empty
	// means this process's own (selfPath).
	exe string
	// now and alive replace the clock and the process-liveness check for
	// the readers (status); nil means time.Now and proc.Alive.
	now   func() time.Time
	alive func(pid int, start time.Time) bool
	// launchctl runs launchctl and uid is the user launchd serves, and
	// systemctl runs systemctl on Linux; only osGlobals sets them, so a test
	// can never touch launchd or systemd.
	launchctl daemon.Launchctl
	systemctl daemon.Systemctl
	uid       int
	// notifier replaces the delivery adapter in tests (nil: the one the
	// config and mac choose), daemonCtx ends `daemon run` (nil:
	// SIGINT/SIGTERM), and signal asks a daemon run by hand to stop (nil:
	// refused).
	notifier  notify.Notifier
	daemonCtx context.Context
	signal    func(pid int) error
	// mac are the programs that post on macOS, and managed Claude Code's
	// managed settings file doctor reads; only osGlobals sets them, so no
	// test posts a banner or reads the machine's files (notify.go).
	mac     *macTools
	managed string
	// linux are the programs that post and focus on Linux; only osGlobals
	// sets them (linux.go). click runs a clicked banner's focus (nil: the
	// real `claude-beckon focus --banner <key>`).
	linux *linuxTools
	click func(key string)
	// self is this process's ancestor pids and tty, for notify --test; nil
	// reads them from the process table.
	self func() (ancestors []int, tty string)
	// watchSize, when set, is the terminal size watch draws for, on its
	// streams as given (no raw mode); watchTick replaces its poll interval.
	watchSize func() (int, int)
	watchTick time.Duration
	// ran is set once cobra has parsed flags and arguments and is about to
	// run a command; an error before that point is a usage error.
	ran bool
}

func osGlobals() *globals {
	home, _ := os.UserHomeDir()
	var mac *macTools
	if runtime.GOOS == "darwin" {
		mac = &macTools{search: notify.SearchPath(home, paths.OSEnv), osascript: notify.OsascriptPath,
			lsregister: notify.LsregisterPath, iterm2: "/Applications/iTerm.app/Contents/Info.plist",
			open: focus.OpenPath, ps: focus.PSPath, apps: focus.DefaultApps(home), ioreg: presence.IORegPath,
			appDirs: []string{"/Applications", filepath.Join(home, "Applications")}, defaults: DefaultsPath}
	}
	var lt *linuxTools
	var systemctl daemon.Systemctl
	if runtime.GOOS == "linux" {
		lt = osLinuxTools(home)
		systemctl = osSystemctl
	}
	return &globals{env: paths.OSEnv, home: home, goos: runtime.GOOS, uid: os.Getuid(), spawn: osSpawn, usage: osUsage,
		managed: claudecode.ManagedSettingsPath(runtime.GOOS), mac: mac, linux: lt, systemctl: systemctl,
		launchctl: func(args ...string) ([]byte, error) {
			return exec.Command("/bin/launchctl", args...).CombinedOutput()
		},
		signal: func(pid int) error {
			p, err := os.FindProcess(pid)
			if err != nil {
				return err
			}
			return p.Signal(syscall.SIGTERM)
		},
	}
}

// defaultAgents is the agent registry this build ships: every adapter
// (REQ-AG-1).
func defaultAgents() *agent.Registry { return newAgents(agentSpec{}) }

// agentSpec is what the shipped adapters are built from.
type agentSpec struct {
	// ids are the agents to build (sources.agents, REQ-AG-7); nil builds
	// every one, an empty list none.
	ids  []string
	home string
	env  paths.Env
	exe  string
	// claude are Claude Code's options beyond home and environment.
	claude []claudecode.Option
	// seen reports whether an agent's hook events have reached beckon, for
	// doctor; nil is unknown.
	seen func(id string) bool
}

func (s agentSpec) wants(id string) bool { return s.ids == nil || slices.Contains(s.ids, id) }

// newAgents is the registry of the agents spec names, in the build's order.
func newAgents(spec agentSpec) *agent.Registry {
	var as []agent.Agent
	if spec.wants(claudecode.ID) {
		as = append(as, claudecode.New(append([]claudecode.Option{claudecode.WithHome(spec.home),
			claudecode.WithEnv(spec.env), claudecode.WithExecutable(spec.exe)}, spec.claude...)...))
	}
	if spec.wants(codex.ID) {
		opts := []codex.Option{codex.WithHome(spec.home), codex.WithEnv(spec.env), codex.WithExecutable(spec.exe)}
		if spec.seen != nil {
			opts = append(opts, codex.WithSeen(func() bool { return spec.seen(codex.ID) }))
		}
		as = append(as, codex.New(opts...))
	}
	if spec.wants(devin.ID) {
		as = append(as, devin.New(devin.WithHome(spec.home), devin.WithExecutable(spec.exe)))
	}
	r, err := agent.NewRegistry(as...)
	if err != nil {
		panic(err)
	}
	return r
}

func newRootCmd(g *globals) *cobra.Command {
	root := &cobra.Command{
		Use:   "claude-beckon",
		Short: "Native notifications and true state for every Claude Code session",
		Long: "claude-beckon watches every Claude Code session and posts a native notification,\n" +
			"whose click takes you to the session's terminal, when a session needs input,\n" +
			"finishes, has waited too long or fails. `status` shows every session at a glance.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			// cobra checks these after this hook; checked here so that they,
			// like every other flag error, are usage errors.
			for _, validate := range []func() error{cmd.ValidateRequiredFlags, cmd.ValidateFlagGroups} {
				if err := validate(); err != nil {
					return &exitError{exitUsage, err}
				}
			}
			g.ran = true
			if inherits(cmd, annotNative) {
				if err := platform.Check(g.goos); err != nil {
					return refused(err)
				}
			}
			return nil
		},
	}
	root.PersistentFlags().StringVar(&g.configPath, "config", "",
		"read this config file instead of "+paths.ConfigFile(g.env, g.home, ""))
	root.PersistentFlags().BoolVar(&g.noColor, "no-color", false,
		"print without colour (NO_COLOR in the environment does the same)")
	root.AddCommand(newInitCmds(g)...)
	root.AddCommand(newStatusCmd(g), newWatchCmd(g), newMenubarCmd(g), newDaemonCmd(g), newConfigCmd(g), newVersionCmd(), newHookCmd(g),
		newNotifyCmd(g), newDoctorCmd(g), newFocusCmd(g))
	root.AddCommand(newMuteCmds(g)...)
	root.AddCommand(newHookPostCmd(g))
	return root
}

// inherits reports whether cmd or any command above it carries annotation.
func inherits(cmd *cobra.Command, annotation string) bool {
	for c := cmd; c != nil; c = c.Parent() {
		if c.Annotations[annotation] != "" {
			return true
		}
	}
	return false
}

// run executes the command tree against the given streams and returns the
// exit code.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runWith(osGlobals(), args, stdin, stdout, stderr)
}

func runWith(g *globals, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRootCmd(g)
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	cmd, err := root.ExecuteC()
	code := exitCode(err, g.ran)
	if cmd != nil && cmd.Annotations[annotSilent] != "" {
		return exitOK
	}
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		if !g.ran && cmd != nil {
			fmt.Fprintf(stderr, "Run '%s --help' for usage.\n", cmd.CommandPath())
		}
	}
	if cmd != nil && cmd.Annotations[annotAlwaysZero] != "" {
		return exitOK
	}
	return code
}

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

const initLong = "init installs what beckon needs, one step at a time, each safe to run again:\n" +
	"it finds every Claude Code config dir (~/.claude, claude-as profiles ~/.claude-<name>,\n" +
	"$CLAUDE_CONFIG_DIR, sources.config_dirs / CLAUDE_BECKON_CONFIG_DIRS), resolves each\n" +
	"one's settings.json to the real file behind any symlink, backs that file up once\n" +
	"(settings.json.claude-beckon-backup) and adds beckon's hook handlers to it. No other\n" +
	"key, and no other program's handler, is touched. On macOS it then installs and starts\n" +
	"the daemon as the LaunchAgent com.claude-beckon.daemon, unless Homebrew's service\n" +
	"(brew services) already runs it; on Linux as the systemd user unit\n" +
	"claude-beckon.service. A menubar plugin already installed (`menubar\n" +
	"install`) is brought up to date. A second run changes nothing.\n\n" +
	"--dry-run prints every change and writes nothing; --uninstall (or `uninstall`)\n" +
	"removes exactly what init added."

// newInitCmds are init and its alias uninstall (§9, §11).
func newInitCmds(g *globals) []*cobra.Command {
	var o doctor.Options
	var remove bool
	initCmd := &cobra.Command{
		Use:         "init",
		Short:       "Install beckon's hooks, the daemon service and the notifier bootstrap",
		Long:        initLong,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{annotNative: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runInit(cmd.OutOrStdout(), o, remove)
		},
	}
	initCmd.Flags().BoolVar(&o.DryRun, "dry-run", false, "print what would change and change nothing")
	initCmd.Flags().BoolVar(&o.Force, "force", false, "reinstall even what is already in place")
	initCmd.Flags().BoolVar(&remove, "uninstall", false, "remove everything init installed")

	var uo doctor.Options
	uninstall := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove everything init installed (alias of init --uninstall)",
		Long: "uninstall removes exactly what init installed: the menubar plugin, beckon's banners,\n" +
			"the daemon's LaunchAgent (macOS) or systemd user unit (Linux), and beckon's hook\n" +
			"handlers in every settings.json and nothing else in them. It leaves beckon's config and state and prints the commands that remove\n" +
			"them, and it never restores a backup over the current file: it prints the cp\n" +
			"command instead.",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{annotNative: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runInit(cmd.OutOrStdout(), uo, true)
		},
	}
	uninstall.Flags().BoolVar(&uo.DryRun, "dry-run", false, "print what would change and change nothing")
	return []*cobra.Command{initCmd, uninstall}
}

// installSteps are init's steps in order (REQ-CL-7); uninstall runs them in
// reverse. Each later ticket appends its own (ADR-008). Install and doctor
// consider the agents sources.agents names; uninstall every agent, so that
// one dropped from the list keeps no handler (REQ-AG-7).
func (g *globals) installSteps(cfg config.Config, exe string, uninstall bool) []doctor.Step {
	spec := g.agentSpec(cfg, exe)
	if uninstall {
		spec.ids = nil
	}
	var hooks []agent.HookInstaller
	for _, a := range newAgents(spec).All() {
		if h, ok := a.(agent.HookInstaller); ok {
			hooks = append(hooks, h)
		}
	}
	hs := doctor.HooksStep{Agents: hooks, Exe: exe, Home: g.home}
	if g.goos == "linux" {
		// uninstall runs the steps in reverse: the banners are closed once
		// the daemon that posts them has stopped
		return []doctor.Step{hs, g.linuxNotifierStep(cfg), g.service(exe), g.menubarStep(exe)}
	}
	return []doctor.Step{hs, g.service(exe), g.bootstrapStep(cfg, exe), g.menubarStep(exe)}
}

// agentSpec is the adapters as cfg configures them, running exe.
func (g *globals) agentSpec(cfg config.Config, exe string) agentSpec {
	return agentSpec{ids: cfg.Sources.Agents, home: g.home, env: g.env, exe: exe, seen: g.agentSeen,
		claude: []claudecode.Option{claudecode.WithConfigDirs(cfg.Sources.ConfigDirs), claudecode.WithManagedSettings(g.managed)}}
}

// agentSeen reports whether state.json holds a session of agent id that hook
// events reached: proof that the agent runs beckon's hooks (Codex's trust,
// REQ-AG-3).
func (g *globals) agentSeen(id string) bool {
	snap, err := store.Read(store.Path(paths.StateDir(g.env, g.home)))
	if err != nil {
		return false
	}
	return slices.ContainsFunc(snap.Sessions, func(s state.Session) bool { return s.Agent == id && s.Hooked })
}

func (g *globals) runInit(out io.Writer, o doctor.Options, uninstall bool) error {
	cfg, _ := g.loadConfig()
	exe := g.exe
	if exe == "" {
		var err error
		if exe, err = selfPath(); err != nil {
			return err
		}
	}
	mode := doctor.Install
	if uninstall {
		mode = doctor.Uninstall
	}
	rep := doctor.Run(g.installSteps(cfg, exe, uninstall), mode, o)
	rep.Write(out)
	fmt.Fprintln(out)
	g.writeTrailer(out, rep, uninstall)
	switch rep.Worst() {
	case doctor.Failed:
		return errors.New("some changes could not be made; see above")
	case doctor.Refused:
		return refused(errors.New("some files were left alone; see above"))
	}
	return nil
}

// writeTrailer is what to do next.
func (g *globals) writeTrailer(out io.Writer, rep doctor.Report, uninstall bool) {
	cmd := "claude-beckon init"
	if uninstall {
		cmd = "claude-beckon uninstall"
	}
	switch {
	case rep.DryRun:
		fmt.Fprintf(out, "Nothing was written. Run `%s` without --dry-run to apply it.\n", cmd)
	case rep.Worst() >= doctor.Refused:
		// The error says what was not done; nothing reassuring goes here.
	case !uninstall && rep.Changed() > 0:
		fmt.Fprintln(out, "Running Claude Code sessions pick up the new hooks without a restart.")
	case !uninstall:
		fmt.Fprintln(out, "Nothing needed changing.")
	}
	if !uninstall {
		return
	}
	var lines []string
	cfgFile := paths.ConfigFile(g.env, g.home, g.configPath)
	_, cfgOverride := paths.Lookup(g.env, paths.EnvConfig)
	switch {
	case g.configPath != "" || cfgOverride:
		// A config file named by hand may live beside other files; only
		// the file itself is beckon's.
		if exists(cfgFile) {
			lines = append(lines, "rm "+doctor.ShellQuote(cfgFile))
		}
	case exists(filepath.Dir(cfgFile)):
		lines = append(lines, "rm -rf "+doctor.ShellQuote(filepath.Dir(cfgFile)))
	}
	if st := paths.StateDir(g.env, g.home); exists(st) {
		lines = append(lines, "rm -rf "+doctor.ShellQuote(st))
	}
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(out, "beckon's configuration and state are left in place. To remove them too:")
	for _, l := range lines {
		fmt.Fprintln(out, "  "+l)
	}
}

// selfPath is the executable the handlers run. Symlinks are not resolved: a
// Homebrew install is a symlink from bin/ into a versioned Cellar dir that
// the next upgrade deletes. Where the OS reports the resolved path (Linux),
// the PATH entry that resolves to the same file is preferred (ADR-009).
func selfPath() (string, error) {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return "", fmt.Errorf("cannot locate the claude-beckon executable: %v", err)
	}
	exe = filepath.Clean(exe)
	if p, err := exec.LookPath(paths.App); err == nil && filepath.IsAbs(p) && p != exe {
		a, errA := filepath.EvalSymlinks(p)
		b, errB := filepath.EvalSymlinks(exe)
		if errA == nil && errB == nil && a == b {
			return filepath.Clean(p), nil
		}
	}
	return exe, nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

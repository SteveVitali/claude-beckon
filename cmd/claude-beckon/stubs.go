package main

import "github.com/spf13/cobra"

// stubCommands registers every §9 command whose behaviour a later ticket
// owns, with its documented flags, so the command tree is final and later
// tickets fill in RunE without restructuring it. Until then a stub exits 2
// (REQ-CL-5) — except hook and focus, which always exit 0 (REQ-CL-6).
func stubCommands() []*cobra.Command {
	initCmd := stub("init", "Install beckon's hooks, the daemon service and the notifier bootstrap", native)
	initCmd.Flags().Bool("dry-run", false, "print what would change and change nothing")
	initCmd.Flags().Bool("force", false, "reinstall even what is already in place")
	initCmd.Flags().Bool("uninstall", false, "remove everything init installed")

	uninstall := stub("uninstall", "Remove everything init installed (alias of init --uninstall)", native)

	doctor := stub("doctor", "Check every part of the install and report the evidence")
	doctor.Flags().Bool("json", false, "emit machine-readable output")
	doctor.Flags().Bool("fix", false, "repair what can be repaired")

	status := stub("status", "Show every live session's state")
	status.Flags().Bool("json", false, "emit machine-readable output")
	status.Flags().Bool("all", false, "include headless and recently exited sessions")
	status.Flags().Bool("line", false, "print one short line, for a status bar")
	status.Flags().Bool("ascii", false, "use ASCII instead of glyphs")

	watch := stub("watch", "Live full-screen view of every session")

	focus := stub("focus [NAME]", "Bring you to a session's terminal", native)
	focus.Annotations[annotAlwaysZero] = "true"
	focus.Flags().String("banner", "", "the session whose banner was clicked (banner key)")
	focus.Flags().String("key", "", "the session with this live-session key")
	focus.Flags().Int("pid", 0, "the session with this process id")
	focus.MarkFlagsMutuallyExclusive("banner", "key", "pid")

	mute := stub("mute SESSION", "Stop notifications for a session")
	mute.Flags().String("for", "", "unmute automatically after this long, e.g. 2h")
	unmute := stub("unmute SESSION", "Resume notifications for a session")
	snooze := stub("snooze SESSION", "Silence a session until its state next changes")
	snooze.Flags().String("for", "", "snooze for at most this long, e.g. 30m")

	notify := stub("notify", "Post a sample banner whose click runs the real focus path", native)
	notify.Flags().Bool("test", false, "post a test banner for the current terminal session")
	notify.Flags().String("kind", "", "the banner to post: blocked, done or error")

	menubar := group("menubar", "Install or remove the SwiftBar/xbar menubar plugin")
	menubarInstall := stub("install", "Write the plugin into the menubar app's plugin folder")
	menubarInstall.Flags().String("app", "", "swiftbar or xbar (default: the one installed)")
	menubar.AddCommand(menubarInstall, stub("uninstall", "Remove the plugin"))

	daemon := group("daemon", "Run or control the resident daemon", native)
	daemon.AddCommand(
		stub("run", "Run the daemon in the foreground (what the service invokes)"),
		stub("start", "Start the daemon service"),
		stub("stop", "Stop the daemon service"),
		stub("status", "Report whether the daemon is running"),
	)

	hook := &cobra.Command{
		Use:                "hook",
		Short:              "Receive one hook event from Claude Code",
		Hidden:             true,
		DisableFlagParsing: true,
		Annotations:        map[string]string{annotAlwaysZero: "true", annotSilent: "true", annotNative: "true"},
		// Never harms a session: no output, exit 0, whatever it is given
		// (invariant 1). The hot path lands in T2.
		RunE: func(*cobra.Command, []string) error { return nil },
	}

	return []*cobra.Command{initCmd, uninstall, doctor, status, watch, focus, mute, unmute, snooze,
		notify, menubar, daemon, hook}
}

type stubOpt func(*cobra.Command)

// native marks a command, and every subcommand under it, as refusing to run
// off macOS and Linux (REQ-PL-3).
func native(c *cobra.Command) { c.Annotations[annotNative] = "true" }

func stub(use, short string, opts ...stubOpt) *cobra.Command {
	c := &cobra.Command{
		Use:         use,
		Short:       short,
		Args:        cobra.ArbitraryArgs,
		Annotations: map[string]string{},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return usageErrorf("%s: not implemented in this build", cmd.CommandPath())
		},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// group is a command that only holds subcommands. Run bare it prints its
// help; run with an argument that is not a subcommand it is a usage error.
func group(use, short string, opts ...stubOpt) *cobra.Command {
	c := stub(use, short, opts...)
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return usageErrorf("unknown command %q for %q", args[0], cmd.CommandPath())
		}
		return cmd.Help()
	}
	return c
}

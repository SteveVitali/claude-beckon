package main

import "github.com/spf13/cobra"

type groupOpt func(*cobra.Command)

// native marks a command, and every subcommand under it, as refusing to run
// off macOS and Linux (REQ-PL-3).
func native(c *cobra.Command) { c.Annotations[annotNative] = "true" }

// group is a command that only holds subcommands. Run bare it prints its
// help; run with an argument that is not a subcommand it is a usage error.
func group(use, short string, opts ...groupOpt) *cobra.Command {
	c := &cobra.Command{
		Use:         use,
		Short:       short,
		Args:        cobra.ArbitraryArgs,
		Annotations: map[string]string{},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErrorf("unknown command %q for %q", args[0], cmd.CommandPath())
			}
			return cmd.Help()
		},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

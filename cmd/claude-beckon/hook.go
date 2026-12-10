package main

import (
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/hook"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// newHookCmd is the handler `init` registers for every hook event (§4.1). It
// never harms a session: no output, exit 0, done inside the deadline,
// whatever it is given (invariant 1; REQ-A-2, REQ-CL-2).
func newHookCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:                "hook",
		Short:              "Receive one hook event from Claude Code",
		Hidden:             true,
		DisableFlagParsing: true,
		Annotations:        map[string]string{annotAlwaysZero: "true", annotSilent: "true", annotNative: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			deadline := hook.Deadline
			if g.hookDeadline > 0 {
				deadline = g.hookDeadline
			}
			done := hook.Run(g.hookInput(cmd.InOrStdin()), deadline)
			if g.hookWait != nil {
				g.hookWait(done)
			}
			return nil
		},
	}
}

// hookInput binds the hook to this process and the globals' environment.
func (g *globals) hookInput(stdin io.Reader) hook.Input {
	write := spool.Write
	if g.spoolWrite != nil {
		write = g.spoolWrite
	}
	a := claudecode.New(claudecode.WithHome(g.home))
	return hook.Input{
		Stdin:    stdin,
		Env:      g.env,
		Home:     g.home,
		Agent:    a,
		AgentID:  claudecode.ID,
		PID:      os.Getpid(),
		PPID:     os.Getppid(),
		Now:      time.Now,
		Getwd:    os.Getwd,
		Lookup:   proc.Lookup,
		Ancestry: proc.Ancestry,
		Write:    write,
		After:    g.degradedAfter(paths.StateDir(g.env, g.home), a),
	}
}

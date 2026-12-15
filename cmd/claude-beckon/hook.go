package main

import (
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/agent/codex"
	"github.com/SteveVitali/claude-beckon/internal/agent/devin"
	"github.com/SteveVitali/claude-beckon/internal/hook"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// newHookCmd is the handler `init` registers for every hook event (§4.1). It
// never harms a session: no output, exit 0, done inside the deadline,
// whatever it is given (invariant 1; REQ-A-2, REQ-CL-2). `--agent <id>` names
// the agent that runs it (default claude-code; REQ-AG-3, REQ-AG-4); an id it
// does not know spools nothing.
func newHookCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:                "hook [--agent <id>]",
		Short:              "Receive one hook event from a coding agent",
		Hidden:             true,
		DisableFlagParsing: true,
		Annotations:        map[string]string{annotAlwaysZero: "true", annotSilent: "true", annotNative: "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			a, ok := g.hookCapturer(hookAgentID(args))
			if !ok {
				return nil
			}
			deadline := hook.Deadline
			if g.hookDeadline > 0 {
				deadline = g.hookDeadline
			}
			done := hook.Run(g.hookInput(cmd.InOrStdin(), a), deadline)
			if g.hookWait != nil {
				g.hookWait(done)
			}
			return nil
		},
	}
}

// hookAgentID is the agent the hook's arguments name: `--agent <id>` or
// `--agent=<id>`, else claude-code.
func hookAgentID(args []string) string {
	for i, a := range args {
		if v, ok := strings.CutPrefix(a, "--agent="); ok {
			return v
		}
		if a == "--agent" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return claudecode.ID
}

// hookAgent is the hook side of one adapter.
type hookAgent struct {
	id string
	agent.HookCapturer
}

// hookCapturer is the hook side of the adapter with this id.
func (g *globals) hookCapturer(id string) (hookAgent, bool) {
	switch id {
	case claudecode.ID:
		return hookAgent{id, claudecode.New(claudecode.WithHome(g.home))}, true
	case codex.ID:
		return hookAgent{id, codex.New(codex.WithHome(g.home))}, true
	case devin.ID:
		return hookAgent{id, devin.New(devin.WithHome(g.home))}, true
	}
	return hookAgent{}, false
}

// hookInput binds the hook to this process, the globals' environment and the
// adapter a.
func (g *globals) hookInput(stdin io.Reader, a hookAgent) hook.Input {
	write := spool.Write
	if g.spoolWrite != nil {
		write = g.spoolWrite
	}
	return hook.Input{
		Stdin:    stdin,
		Env:      g.env,
		Home:     g.home,
		Agent:    a.HookCapturer,
		AgentID:  a.id,
		PID:      os.Getpid(),
		PPID:     os.Getppid(),
		Now:      time.Now,
		Getwd:    os.Getwd,
		Lookup:   proc.Lookup,
		Ancestry: proc.Ancestry,
		Write:    write,
		After:    g.degradedAfter(paths.StateDir(g.env, g.home), a.HookCapturer),
	}
}

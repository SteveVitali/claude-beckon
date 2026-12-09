// Package claudecode is the Claude Code adapter (spec §3.6, §4). It is the only
// package that reads Claude Code's payload and registry field names; everything
// it returns is in the agent package's normalized vocabulary (REQ-AG-2).
//
// This build registers the adapter; its methods are filled in by T2 (hook
// parsing), T3 (config dirs and hooks) and T4 (session polling).
package claudecode

import (
	"io"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// ID is the adapter id.
const ID = "claude-code"

// Adapter implements agent.Agent for Claude Code.
type Adapter struct{}

var _ agent.Agent = (*Adapter)(nil)

// New returns the Claude Code adapter.
func New() *Adapter { return &Adapter{} }

func (*Adapter) ID() string { return ID }

func (*Adapter) DiscoverConfigDirs() ([]string, error) { return nil, agent.ErrNotImplemented }

func (*Adapter) InstallHooks(string) error { return agent.ErrNotImplemented }

func (*Adapter) UninstallHooks(string) error { return agent.ErrNotImplemented }

func (*Adapter) HooksPresent(string) (bool, error) { return false, agent.ErrNotImplemented }

func (*Adapter) ParseHookEvent(io.Reader, paths.Env) (agent.Event, error) {
	return agent.Event{}, agent.ErrNotImplemented
}

func (*Adapter) PollSessions(string) ([]agent.Observation, error) {
	return nil, agent.ErrNotImplemented
}

func (*Adapter) AttachCommand(agent.SessionRef) ([]string, error) {
	return nil, agent.ErrNotImplemented
}

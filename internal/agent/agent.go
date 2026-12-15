// Package agent is the agent-adapter seam (spec §3.6, REQ-AG-1, REQ-AG-2). The
// daemon, hook and focus depend on the Agent interface and the normalized
// Event and Observation types, never on one agent's payloads: only the adapter
// package for an agent (claudecode for Claude Code) reads that agent's field
// names.
package agent

import (
	"errors"
	"fmt"
	"io"

	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// ErrNotImplemented is returned by adapter methods a later build fills in.
var ErrNotImplemented = errors.New("not implemented in this build")

// ClaudeCode is the id of the agent beckon was built for: its sessions'
// titles carry no agent tag (REQ-AG-7).
const ClaudeCode = "claude-code"

// Agent is one coding agent claude-beckon watches: Claude Code, Codex and
// Devin (REQ-AG-1).
type Agent interface {
	// ID is the stable adapter id, e.g. "claude-code".
	ID() string
	// DiscoverConfigDirs lists the agent's config dirs on this machine.
	DiscoverConfigDirs() ([]string, error)
	// InstallHooks adds beckon's handlers to the config dir's settings.
	InstallHooks(dir string) error
	// UninstallHooks removes exactly beckon's handlers and nothing else.
	UninstallHooks(dir string) error
	// HooksPresent reports whether beckon's handlers are installed in dir.
	HooksPresent(dir string) (bool, error)
	// ParseHookEvent turns one hook invocation (its stdin payload and
	// environment) into a normalized Event.
	ParseHookEvent(stdin io.Reader, env paths.Env) (Event, error)
	// PollSessions reads the agent's own record of its live sessions in dir.
	PollSessions(dir string) ([]Observation, error)
	// AttachCommand is the argv that opens an interactive view of a session
	// that has no terminal of its own (a background session).
	AttachCommand(s SessionRef) ([]string, error)
}

// Registry is the set of agents a build ships, in a fixed order.
type Registry struct{ agents []Agent }

// NewRegistry checks that every agent has a distinct, non-empty ID.
func NewRegistry(agents ...Agent) (*Registry, error) {
	seen := map[string]bool{}
	for _, a := range agents {
		id := a.ID()
		if id == "" {
			return nil, errors.New("agent with an empty ID")
		}
		if seen[id] {
			return nil, fmt.Errorf("agent %q registered twice", id)
		}
		seen[id] = true
	}
	return &Registry{agents: append([]Agent(nil), agents...)}, nil
}

// All returns the agents in registration order.
func (r *Registry) All() []Agent { return append([]Agent(nil), r.agents...) }

// Lookup finds an agent by ID.
func (r *Registry) Lookup(id string) (Agent, bool) {
	for _, a := range r.agents {
		if a.ID() == id {
			return a, true
		}
	}
	return nil, false
}

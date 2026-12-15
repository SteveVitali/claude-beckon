// Package claudecode is the Claude Code adapter (spec §3.6, §4). It is the only
// package that reads Claude Code's payload and registry field names; everything
// it returns is in the agent package's normalized vocabulary (REQ-AG-2).
//
// T2 fills in the hook side (CaptureHook); T3 adds config dirs and hooks
// (dirs.go, hooks.go); T4 event parsing (parse.go), the session registry
// (registry.go) and `claude agents --json` (agents.go).
package claudecode

import (
	"os"
	"sync"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// ID is the adapter id.
const ID = agent.ClaudeCode

// Adapter implements agent.Agent and agent.HookCapturer for Claude Code.
type Adapter struct {
	// home is the user's home directory, for the default config dir; empty
	// means os.UserHomeDir at the time of use.
	home string
	// env is the environment config-dir discovery reads (CLAUDE_CONFIG_DIR);
	// nil is the process environment.
	env paths.Env
	// extraDirs are the configured extra config dirs (sources.config_dirs).
	extraDirs []string
	// exe is the executable the handlers run; empty means this process's.
	exe string
	// claude is the claude executable `agents --json` runs; empty means
	// found on PATH, then ~/.local/bin/claude.
	claude string
	// claudeAs is the claude-as executable background attach runs, when
	// claudeAsSet; otherwise it is found on PATH or in the usual places.
	claudeAs    string
	claudeAsSet bool
	// agentsTimeout bounds one `claude agents --json` run.
	agentsTimeout time.Duration
	// managed is the managed settings file doctor reads; empty reads none.
	managed string
	// registry caches registry records by file, re-read on a size or mtime
	// change (REQ-A-4).
	mu       sync.Mutex
	registry map[string]cachedRecord
}

var (
	_ agent.Agent         = (*Adapter)(nil)
	_ agent.HookCapturer  = (*Adapter)(nil)
	_ agent.HookInstaller = (*Adapter)(nil)
	_ agent.SessionLister = (*Adapter)(nil)
)

// Option configures an Adapter.
type Option func(*Adapter)

// WithHome sets the home directory the default config dir is under, so tests
// never read the developer's own.
func WithHome(home string) Option { return func(a *Adapter) { a.home = home } }

// WithEnv sets the environment config-dir discovery reads.
func WithEnv(env paths.Env) Option { return func(a *Adapter) { a.env = env } }

// WithConfigDirs adds configured config dirs to discovery (REQ-F-3).
func WithConfigDirs(dirs []string) Option {
	return func(a *Adapter) { a.extraDirs = append([]string(nil), dirs...) }
}

// WithExecutable sets the absolute path the handlers run.
func WithExecutable(exe string) Option { return func(a *Adapter) { a.exe = exe } }

// WithClaude sets the claude executable `agents --json` runs.
func WithClaude(path string) Option { return func(a *Adapter) { a.claude = path } }

// WithAgentsTimeout bounds one `claude agents --json` run.
func WithAgentsTimeout(d time.Duration) Option { return func(a *Adapter) { a.agentsTimeout = d } }

// New returns the Claude Code adapter.
func New(opts ...Option) *Adapter {
	a := &Adapter{}
	for _, o := range opts {
		o(a)
	}
	return a
}

func (*Adapter) ID() string { return ID }

func (a *Adapter) homeDir() string {
	if a.home != "" {
		return a.home
	}
	h, _ := os.UserHomeDir()
	return h
}

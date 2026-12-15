// Package config is claude-beckon's TOML configuration (spec §10, REQ-CF-1,
// REQ-CF-2): the defaults, the precedence chain defaults → file → environment
// → flags, validation that reports every problem without ever failing the
// load, and the dump that prints the resolved result.
package config

import (
	"slices"
	"time"
)

// Config is the resolved configuration. Every key of §10 is here, typed.
type Config struct {
	Notify   Notify
	Notifier Notifier
	Focus    Focus
	Sources  Sources
	Status   Status
	// NoNotify is CLAUDE_BECKON_NO_NOTIFY: nothing is posted (tests, demos).
	// It is environment-only and not a file key.
	NoNotify bool
}

type Notify struct {
	Blocked             bool
	BlockedGrace        time.Duration
	TurnDone            bool
	MinTurn             time.Duration
	BackgroundStop      string
	BackgroundGrace     time.Duration
	Errors              bool
	Crashes             bool
	Escalate            []time.Duration
	SuppressWhenFocused bool
	StormThreshold      int
	StormWindow         time.Duration
	BackgroundSessions  bool
	Snippet             bool
	SnippetChars        int
	Sounds              Sounds
}

type Sounds struct {
	Blocked string
	Done    string
	Error   string
}

type Notifier struct {
	MacOS string
	Linux string
	// TerminalNotifierPath is "" for auto-discovery (REQ-F-8).
	TerminalNotifierPath string
}

type Focus struct {
	AttachTerminal     string
	AppleScriptTimeout time.Duration
}

type Sources struct {
	// Agents are the agents beckon watches (REQ-AG-7).
	Agents []string
	// ConfigDirs are extra agent config dirs; the defaults are discovered.
	ConfigDirs   []string
	RegistryPoll time.Duration
	AgentsPoll   time.Duration
}

type Status struct {
	LineWhenIdle string
}

// The closed value sets of §10.
var (
	BackgroundStopModes = []string{"always", "after_grace", "never"}
	MacOSNotifiers      = []string{"terminal-notifier", "osascript"}
	LinuxNotifiers      = []string{"dbus", "notify-send"}
	AttachTerminals     = []string{"auto", "iterm2", "terminal", "ghostty", "wezterm", "kitty"}
	// AgentIDs are the agents a build ships (REQ-AG-7), in registry order.
	AgentIDs = []string{"claude-code", "codex", "devin"}
)

// MaxSnippetChars bounds notify.snippet_chars: state.json keeps at most 1 KB
// of the last message (§3.2).
const MaxSnippetChars = 1024

// Defaults is the behaviour with no config file — exactly §10.
func Defaults() Config {
	return Config{
		Notify: Notify{
			Blocked:             true,
			BlockedGrace:        2 * time.Second,
			TurnDone:            true,
			MinTurn:             30 * time.Second,
			BackgroundStop:      "always",
			BackgroundGrace:     10 * time.Minute,
			Errors:              true,
			Crashes:             true,
			Escalate:            []time.Duration{10 * time.Minute, 30 * time.Minute, 2 * time.Hour},
			SuppressWhenFocused: true,
			StormThreshold:      4,
			StormWindow:         10 * time.Second,
			BackgroundSessions:  true,
			Snippet:             true,
			SnippetChars:        140,
			Sounds:              Sounds{Blocked: "Glass", Done: "default", Error: "Basso"},
		},
		Notifier: Notifier{MacOS: "terminal-notifier", Linux: "dbus"},
		Focus:    Focus{AttachTerminal: "auto", AppleScriptTimeout: 5 * time.Second},
		Sources:  Sources{Agents: slices.Clone(AgentIDs), RegistryPoll: 2 * time.Second, AgentsPoll: 30 * time.Second},
	}
}

// clone deep-copies the slices so a layer never aliases the one below it.
func (c Config) clone() Config {
	c.Notify.Escalate = slices.Clone(c.Notify.Escalate)
	c.Sources.ConfigDirs = slices.Clone(c.Sources.ConfigDirs)
	c.Sources.Agents = slices.Clone(c.Sources.Agents)
	return c
}

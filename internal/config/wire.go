package config

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// wire is the configuration as written: §10's tables and keys, in §10's
// order (Dump relies on the order), with durations as strings. Every layer is
// applied to a wire copy of the layer below and converted back by fromWire,
// so file, environment and flag values all pass the same validation.
type wire struct {
	Notify   wireNotify   `toml:"notify"`
	Notifier wireNotifier `toml:"notifier"`
	Focus    wireFocus    `toml:"focus"`
	Sources  wireSources  `toml:"sources"`
	Status   wireStatus   `toml:"status"`
}

type wireNotify struct {
	Blocked             bool       `toml:"blocked"`
	BlockedGrace        string     `toml:"blocked_grace"`
	TurnDone            bool       `toml:"turn_done"`
	MinTurn             string     `toml:"min_turn"`
	BackgroundStop      string     `toml:"background_stop"`
	BackgroundGrace     string     `toml:"background_grace"`
	Errors              bool       `toml:"errors"`
	Crashes             bool       `toml:"crashes"`
	Escalate            []string   `toml:"escalate"`
	SuppressWhenFocused bool       `toml:"suppress_when_focused"`
	StormThreshold      int        `toml:"storm_threshold"`
	StormWindow         string     `toml:"storm_window"`
	BackgroundSessions  bool       `toml:"background_sessions"`
	Snippet             bool       `toml:"snippet"`
	SnippetChars        int        `toml:"snippet_chars"`
	Sounds              wireSounds `toml:"sounds"`
}

type wireSounds struct {
	Blocked string `toml:"blocked"`
	Done    string `toml:"done"`
	Error   string `toml:"error"`
}

type wireNotifier struct {
	MacOS                string `toml:"macos"`
	Linux                string `toml:"linux"`
	TerminalNotifierPath string `toml:"terminal_notifier_path"`
}

type wireFocus struct {
	AttachTerminal     string `toml:"attach_terminal"`
	AppleScriptTimeout string `toml:"applescript_timeout"`
}

type wireSources struct {
	Agents       []string `toml:"agents"`
	ConfigDirs   []string `toml:"config_dirs"`
	RegistryPoll string   `toml:"registry_poll"`
	AgentsPoll   string   `toml:"agents_poll"`
}

type wireStatus struct {
	LineWhenIdle string `toml:"line_when_idle"`
}

func toWire(c Config) wire {
	n := c.Notify
	esc := make([]string, len(n.Escalate))
	for i, d := range n.Escalate {
		esc[i] = formatDuration(d)
	}
	return wire{
		Notify: wireNotify{
			Blocked: n.Blocked, BlockedGrace: formatDuration(n.BlockedGrace),
			TurnDone: n.TurnDone, MinTurn: formatDuration(n.MinTurn),
			BackgroundStop: n.BackgroundStop, BackgroundGrace: formatDuration(n.BackgroundGrace),
			Errors: n.Errors, Crashes: n.Crashes, Escalate: esc,
			SuppressWhenFocused: n.SuppressWhenFocused,
			StormThreshold:      n.StormThreshold, StormWindow: formatDuration(n.StormWindow),
			BackgroundSessions: n.BackgroundSessions, Snippet: n.Snippet, SnippetChars: n.SnippetChars,
			Sounds: wireSounds(n.Sounds),
		},
		Notifier: wireNotifier(c.Notifier),
		Focus: wireFocus{AttachTerminal: c.Focus.AttachTerminal,
			AppleScriptTimeout: formatDuration(c.Focus.AppleScriptTimeout)},
		Sources: wireSources{Agents: slices.Clone(c.Sources.Agents), ConfigDirs: slices.Clone(c.Sources.ConfigDirs),
			RegistryPoll: formatDuration(c.Sources.RegistryPoll),
			AgentsPoll:   formatDuration(c.Sources.AgentsPoll)},
		Status: wireStatus(c.Status),
	}
}

// fromWire converts and validates one layer. A value that fails keeps base's
// value for that key and records an Error against src; every other key of
// the layer still applies. base is always valid, so keys the layer did not
// change never produce a problem.
func fromWire(w wire, base Config, src string, ps *Problems) Config {
	v := validator{src: src, ps: ps}
	c := base.clone()
	n, b := &c.Notify, base.Notify

	n.Blocked = w.Notify.Blocked
	n.BlockedGrace = v.duration("notify.blocked_grace", w.Notify.BlockedGrace, b.BlockedGrace, false)
	n.TurnDone = w.Notify.TurnDone
	n.MinTurn = v.duration("notify.min_turn", w.Notify.MinTurn, b.MinTurn, false)
	n.BackgroundStop = v.oneOf("notify.background_stop", w.Notify.BackgroundStop, b.BackgroundStop, BackgroundStopModes)
	n.BackgroundGrace = v.duration("notify.background_grace", w.Notify.BackgroundGrace, b.BackgroundGrace, false)
	n.Errors = w.Notify.Errors
	n.Crashes = w.Notify.Crashes
	n.Escalate = v.ladder("notify.escalate", w.Notify.Escalate, b.Escalate)
	n.SuppressWhenFocused = w.Notify.SuppressWhenFocused
	n.StormThreshold = v.intRange("notify.storm_threshold", w.Notify.StormThreshold, b.StormThreshold, 1, -1)
	n.StormWindow = v.duration("notify.storm_window", w.Notify.StormWindow, b.StormWindow, true)
	n.BackgroundSessions = w.Notify.BackgroundSessions
	n.Snippet = w.Notify.Snippet
	n.SnippetChars = v.intRange("notify.snippet_chars", w.Notify.SnippetChars, b.SnippetChars, 1, MaxSnippetChars)
	n.Sounds = Sounds(w.Notify.Sounds)

	c.Notifier.MacOS = v.oneOf("notifier.macos", w.Notifier.MacOS, base.Notifier.MacOS, MacOSNotifiers)
	c.Notifier.Linux = v.oneOf("notifier.linux", w.Notifier.Linux, base.Notifier.Linux, LinuxNotifiers)
	c.Notifier.TerminalNotifierPath = w.Notifier.TerminalNotifierPath

	c.Focus.AttachTerminal = v.oneOf("focus.attach_terminal", w.Focus.AttachTerminal, base.Focus.AttachTerminal, AttachTerminals)
	c.Focus.AppleScriptTimeout = v.duration("focus.applescript_timeout", w.Focus.AppleScriptTimeout, base.Focus.AppleScriptTimeout, true)

	c.Sources.Agents = v.subset("sources.agents", w.Sources.Agents, base.Sources.Agents, AgentIDs)
	c.Sources.ConfigDirs = nilIfEmpty(slices.Clone(w.Sources.ConfigDirs))
	c.Sources.RegistryPoll = v.duration("sources.registry_poll", w.Sources.RegistryPoll, base.Sources.RegistryPoll, true)
	c.Sources.AgentsPoll = v.duration("sources.agents_poll", w.Sources.AgentsPoll, base.Sources.AgentsPoll, true)

	c.Status = Status(w.Status)
	return c
}

type validator struct {
	src string
	ps  *Problems
}

func (v validator) parse(key, s string, positive bool) (time.Duration, bool) {
	d, err := time.ParseDuration(s)
	switch {
	case err != nil:
		v.ps.errorf(v.src, key, "%q is not a duration (e.g. \"2s\", \"10m\", \"2h\")", s)
	case positive && d <= 0:
		v.ps.errorf(v.src, key, "%q must be positive", s)
	case d < 0:
		v.ps.errorf(v.src, key, "%q must not be negative", s)
	default:
		return d, true
	}
	return 0, false
}

func (v validator) duration(key, s string, fallback time.Duration, positive bool) time.Duration {
	if d, ok := v.parse(key, s, positive); ok {
		return d
	}
	return fallback
}

// subset is a list of distinct values from allowed; an empty list is allowed
// (it names none).
func (v validator) subset(key string, vals, fallback, allowed []string) []string {
	out := make([]string, 0, len(vals))
	for _, s := range vals {
		switch {
		case !slices.Contains(allowed, s):
			v.ps.errorf(v.src, key, "%q is not one of %s", s, strings.Join(allowed, ", "))
			return slices.Clone(fallback)
		case slices.Contains(out, s):
			v.ps.errorf(v.src, key, "%q is listed twice", s)
			return slices.Clone(fallback)
		}
		out = append(out, s)
	}
	return out
}

// ladder is an escalation ladder: positive, strictly increasing steps. An
// empty ladder disables escalation.
func (v validator) ladder(key string, steps []string, fallback []time.Duration) []time.Duration {
	out := make([]time.Duration, 0, len(steps))
	for _, s := range steps {
		d, ok := v.parse(key, s, true)
		if !ok {
			return slices.Clone(fallback)
		}
		if len(out) > 0 && d <= out[len(out)-1] {
			v.ps.errorf(v.src, key, "steps must increase; %q is not after %q", s, formatDuration(out[len(out)-1]))
			return slices.Clone(fallback)
		}
		out = append(out, d)
	}
	return nilIfEmpty(out)
}

func (v validator) oneOf(key, s, fallback string, allowed []string) string {
	if slices.Contains(allowed, s) {
		return s
	}
	v.ps.errorf(v.src, key, "%q is not one of %s", s, quoteAll(allowed))
	return fallback
}

// intRange checks lo <= n <= hi; hi < 0 means no upper bound.
func (v validator) intRange(key string, n, fallback, lo, hi int) int {
	if n >= lo && (hi < 0 || n <= hi) {
		return n
	}
	if hi < 0 {
		v.ps.errorf(v.src, key, "%d must be at least %d", n, lo)
	} else {
		v.ps.errorf(v.src, key, "%d must be between %d and %d", n, lo, hi)
	}
	return fallback
}

func quoteAll(vals []string) string {
	q := make([]string, len(vals))
	for i, s := range vals {
		q[i] = strconv.Quote(s)
	}
	return strings.Join(q, ", ")
}

func nilIfEmpty[S ~[]E, E any](s S) S {
	if len(s) == 0 {
		return nil
	}
	return s
}

// formatDuration writes a duration the way §10 does: in its largest whole
// unit ("2s", "10m", "2h"), falling back to Go's form for mixed values.
func formatDuration(d time.Duration) string {
	switch {
	case d == 0:
		return "0s"
	case d%time.Hour == 0:
		return fmt.Sprintf("%dh", d/time.Hour)
	case d%time.Minute == 0:
		return fmt.Sprintf("%dm", d/time.Minute)
	case d%time.Second == 0:
		return fmt.Sprintf("%ds", d/time.Second)
	case d%time.Millisecond == 0:
		return fmt.Sprintf("%dms", d/time.Millisecond)
	}
	return d.String()
}

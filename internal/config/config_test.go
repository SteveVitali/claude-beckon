package config

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/paths"
)

func envOf(m map[string]string) paths.Env {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

// load runs Load against a config file holding body ("" = no file) in a
// throwaway HOME.
func load(t *testing.T, body string, env map[string]string, flags func(*Config)) (Config, Report) {
	t.Helper()
	home := t.TempDir()
	if body != "" {
		p := filepath.Join(home, ".config", "claude-beckon", "config.toml")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Load(Options{Env: envOf(env), Home: home, Flags: flags})
}

// stripComments drops TOML comments and the alignment before them.
func stripComments(s string) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		out = append(out, strings.TrimRight(line, " "))
	}
	return strings.Join(out, "\n")
}

// The starter file is §10's block, byte for byte: the spec is the source and
// this is generated from it (an invariant, not a pin on a living record).
func TestStarterIsSpecSection10(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "claude-beckon-spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	spec := string(b)
	i := strings.Index(spec, "## 10. Configuration")
	if i < 0 {
		t.Fatal("spec has no §10")
	}
	m := regexp.MustCompile("(?s)```toml\n(.*?)```").FindStringSubmatch(spec[i:])
	if m == nil {
		t.Fatal("§10 has no toml block")
	}
	if m[1] != Starter {
		t.Errorf("Starter differs from spec §10:\n--- spec\n%s--- Starter\n%s", m[1], Starter)
	}
}

// REQ-CF-1: "the defaults below equal the behaviour with no file".
func TestDefaultsEqualSection10(t *testing.T) {
	got, rep := load(t, Starter, nil, nil)
	if len(rep.Problems) != 0 {
		t.Fatalf("§10 block has problems: %v", rep.Problems)
	}
	if !reflect.DeepEqual(got, Defaults()) {
		t.Errorf("§10 block resolves to\n%+v\nbut Defaults() is\n%+v", got, Defaults())
	}
	none, rep := load(t, "", nil, nil)
	if rep.Exists || len(rep.Problems) != 0 || !reflect.DeepEqual(none, Defaults()) {
		t.Errorf("no file: exists=%v problems=%v config=%+v", rep.Exists, rep.Problems, none)
	}
}

func TestDumpDefaultsIsSection10(t *testing.T) {
	if got, want := string(Dump(Defaults())), stripComments(Starter); got != want {
		t.Errorf("Dump(Defaults()):\n%s\nwant (§10 without comments):\n%s", got, want)
	}
}

func TestDumpRoundTrips(t *testing.T) {
	c := Defaults()
	c.Notify.Escalate = nil
	c.Notify.BlockedGrace = 1500 * time.Millisecond
	c.Notify.BackgroundStop = "after_grace"
	c.Notify.Sounds.Done = "say \"done\"\\\t\x01"
	c.Sources.ConfigDirs = []string{"/a b", "~/.claude-x"}
	c.Status.LineWhenIdle = "all quiet ✓"
	got, rep := load(t, string(Dump(c)), nil, nil)
	if len(rep.Problems) != 0 {
		t.Fatalf("dump does not parse cleanly: %v\n%s", rep.Problems, Dump(c))
	}
	if !reflect.DeepEqual(got, c) {
		t.Errorf("round trip:\n got %+v\nwant %+v", got, c)
	}
}

// REQ-CF-2: defaults → file → environment → flags.
func TestPrecedence(t *testing.T) {
	file := "[notifier]\nmacos = \"osascript\"\n[sources]\nregistry_poll = \"5s\"\nconfig_dirs = [\"/file\"]\n[notify]\nmin_turn = \"1m\"\n"
	env := map[string]string{EnvNotifier: "terminal-notifier", EnvConfigDirs: "/e1" + string(filepath.ListSeparator) + "/e2"}

	fileOnly, _ := load(t, file, nil, nil)
	if fileOnly.Notifier.MacOS != "osascript" || fileOnly.Sources.RegistryPoll != 5*time.Second {
		t.Fatalf("file did not beat defaults: %+v", fileOnly)
	}

	withEnv, rep := load(t, file, env, nil)
	if len(rep.Problems) != 0 {
		t.Fatal(rep.Problems)
	}
	if withEnv.Notifier.MacOS != "terminal-notifier" {
		t.Errorf("env did not beat the file: notifier.macos = %q", withEnv.Notifier.MacOS)
	}
	if !reflect.DeepEqual(withEnv.Sources.ConfigDirs, []string{"/e1", "/e2"}) {
		t.Errorf("env did not beat the file: config_dirs = %q", withEnv.Sources.ConfigDirs)
	}
	if withEnv.Notify.MinTurn != time.Minute {
		t.Errorf("a key env does not set lost its file value: min_turn = %v", withEnv.Notify.MinTurn)
	}

	withFlags, rep := load(t, file, env, func(c *Config) {
		c.Sources.RegistryPoll = 7 * time.Second
		c.Notifier.MacOS = "osascript"
	})
	if len(rep.Problems) != 0 {
		t.Fatal(rep.Problems)
	}
	if withFlags.Sources.RegistryPoll != 7*time.Second {
		t.Errorf("flag did not beat the file: registry_poll = %v", withFlags.Sources.RegistryPoll)
	}
	if withFlags.Notifier.MacOS != "osascript" {
		t.Errorf("flag did not beat the environment: notifier.macos = %q", withFlags.Notifier.MacOS)
	}
}

func TestUnknownKeysWarnNotFail(t *testing.T) {
	got, rep := load(t, "future = 1\n[notify]\nblocked = false\nshiny = true\n[later]\nx = 1\n", nil, nil)
	if rep.Problems.HasErrors() {
		t.Fatalf("unknown keys were fatal: %v", rep.Problems)
	}
	keys := map[string]bool{}
	for _, p := range rep.Problems {
		keys[p.Key] = true
	}
	for _, k := range []string{"future", "notify.shiny", "later"} {
		if !keys[k] {
			t.Errorf("unknown key %q not reported; got %v", k, rep.Problems)
		}
	}
	if got.Notify.Blocked {
		t.Error("the known key next to an unknown one was not applied")
	}
}

func TestInvalidValueKeepsLowerLayer(t *testing.T) {
	cases := []struct{ body, key string }{
		{"[notify]\nblocked_grace = \"soon\"", "notify.blocked_grace"},
		{"[notify]\nblocked_grace = \"-1s\"", "notify.blocked_grace"},
		{"[notify]\nstorm_window = \"0s\"", "notify.storm_window"},
		{"[notify]\nbackground_stop = \"sometimes\"", "notify.background_stop"},
		{"[notify]\nescalate = [\"30m\", \"10m\"]", "notify.escalate"},
		{"[notify]\nescalate = [\"0s\"]", "notify.escalate"},
		{"[notify]\nstorm_threshold = 0", "notify.storm_threshold"},
		{"[notify]\nsnippet_chars = 5000", "notify.snippet_chars"},
		{"[notifier]\nmacos = \"growl\"", "notifier.macos"},
		{"[notifier]\nlinux = \"osascript\"", "notifier.linux"},
		{"[focus]\nattach_terminal = \"xterm\"", "focus.attach_terminal"},
		{"[focus]\napplescript_timeout = \"0s\"", "focus.applescript_timeout"},
		{"[sources]\nregistry_poll = \"\"", "sources.registry_poll"},
		{"[sources]\nagents_poll = \"-30s\"", "sources.agents_poll"},
		{"[sources]\nagents = [\"claude-code\", \"aider\"]", "sources.agents"},
		{"[sources]\nagents = [\"codex\", \"codex\"]", "sources.agents"},
	}
	for _, c := range cases {
		got, rep := load(t, c.body+"\n[status]\nline_when_idle = \"ok\"\n", nil, nil)
		if len(rep.Problems) != 1 || rep.Problems[0].Severity != Error || rep.Problems[0].Key != c.key {
			t.Errorf("%s: problems = %v, want one error on %s", c.body, rep.Problems, c.key)
			continue
		}
		want := Defaults()
		want.Status.LineWhenIdle = "ok"
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the bad key did not fall back, or the good key was lost: %+v", c.body, got)
		}
	}
}

func TestBadFileCostsOnlyThatLayer(t *testing.T) {
	for _, body := range []string{"[notify\n", "[notify]\nblocked = \"yes\"\n"} {
		got, rep := load(t, body, map[string]string{EnvNotifier: "osascript"}, nil)
		if !rep.Exists || !rep.Problems.HasErrors() {
			t.Errorf("%q: exists=%v problems=%v", body, rep.Exists, rep.Problems)
		}
		want := Defaults()
		want.Notifier.MacOS = "osascript"
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: want defaults + env, got %+v", body, got)
		}
	}
}

func TestEnvironment(t *testing.T) {
	got, _ := load(t, "", map[string]string{EnvNotifier: "notify-send"}, nil)
	if got.Notifier.Linux != "notify-send" || got.Notifier.MacOS != "terminal-notifier" {
		t.Errorf("a Linux notifier name must set notifier.linux only: %+v", got.Notifier)
	}
	_, rep := load(t, "", map[string]string{EnvNotifier: "growl"}, nil)
	if len(rep.Problems) != 1 || rep.Problems[0].Source != SourceEnv || rep.Problems[0].Key != EnvNotifier {
		t.Errorf("bad notifier: %v", rep.Problems)
	}
	for v, want := range map[string]bool{"1": true, "true": true, "yes": true, "0": false, "false": false, "": false} {
		got, _ := load(t, "", map[string]string{EnvNoNotify: v}, nil)
		if got.NoNotify != want {
			t.Errorf("%s=%q: NoNotify = %v, want %v", EnvNoNotify, v, got.NoNotify, want)
		}
	}
	got, _ = load(t, "", map[string]string{EnvNoNotify: "1"}, func(c *Config) { c.Notify.Snippet = false })
	if !got.NoNotify {
		t.Error("the flag layer dropped NoNotify")
	}
}

func TestBadFlagValueKeepsLowerLayer(t *testing.T) {
	got, rep := load(t, "[notify]\nbackground_stop = \"never\"\n", nil, func(c *Config) { c.Notify.BackgroundStop = "bogus" })
	if len(rep.Problems) != 1 || rep.Problems[0].Source != SourceFlags {
		t.Fatalf("problems = %v", rep.Problems)
	}
	if got.Notify.BackgroundStop != "never" {
		t.Errorf("bad flag value replaced the file's: %q", got.Notify.BackgroundStop)
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0s", 2 * time.Second: "2s", 10 * time.Minute: "10m", 2 * time.Hour: "2h",
		90 * time.Second: "90s", 1500 * time.Millisecond: "1500ms", 1500 * time.Microsecond: "1.5ms",
	} {
		if got := formatDuration(d); got != want {
			t.Errorf("formatDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

// REQ-AG-7: sources.agents names a subset of the shipped agents, in the
// file's order; the default is every agent; an empty list names none.
func TestSourcesAgents(t *testing.T) {
	if d := Defaults().Sources.Agents; !reflect.DeepEqual(d, []string{"claude-code", "codex", "devin"}) {
		t.Errorf("default %v", d)
	}
	got, rep := load(t, "[sources]\nagents = [\"devin\", \"claude-code\"]\n", nil, nil)
	if len(rep.Problems) != 0 || !reflect.DeepEqual(got.Sources.Agents, []string{"devin", "claude-code"}) {
		t.Errorf("subset %v %v", got.Sources.Agents, rep.Problems)
	}
	got, rep = load(t, "[sources]\nagents = []\n", nil, nil)
	if len(rep.Problems) != 0 || len(got.Sources.Agents) != 0 {
		t.Errorf("empty %v %v", got.Sources.Agents, rep.Problems)
	}
}

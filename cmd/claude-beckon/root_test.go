package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

type result struct {
	code           int
	stdout, stderr string
}

// exec runs the CLI in a throwaway HOME with only the given environment.
func execCLI(t *testing.T, goos string, env map[string]string, args ...string) result {
	t.Helper()
	g := &globals{
		env:  func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		home: t.TempDir(),
		goos: goos,
	}
	var out, errOut bytes.Buffer
	code := runWith(g, args, strings.NewReader(""), &out, &errOut)
	return result{code, out.String(), errOut.String()}
}

func cli(t *testing.T, args ...string) result { t.Helper(); return execCLI(t, "darwin", nil, args...) }

// Every command of spec §9 (REQ-CL-5), as the help lists it.
var section9 = []string{"init", "uninstall", "doctor", "status", "watch", "focus", "mute", "unmute",
	"snooze", "notify", "menubar", "daemon", "config", "version", "completion"}

func TestHelpListsEverySection9Command(t *testing.T) {
	r := cli(t, "--help")
	if r.code != 0 {
		t.Fatalf("--help exit %d", r.code)
	}
	for _, c := range section9 {
		if !strings.Contains(r.stdout, "\n  "+c+" ") {
			t.Errorf("--help does not list %q", c)
		}
	}
	for _, f := range []string{"--config", "--no-color"} {
		if !strings.Contains(r.stdout, f) {
			t.Errorf("--help does not list the global %s", f)
		}
	}
	if strings.Contains(r.stdout, "\n  hook ") {
		t.Error("hook is listed; it is hidden (§9)")
	}
	for parent, subs := range map[string][]string{
		"daemon": {"run", "start", "stop", "status"}, "menubar": {"install", "uninstall"},
		"config": {"path", "edit", "validate", "dump"},
	} {
		h := cli(t, parent, "--help").stdout
		for _, s := range subs {
			if !strings.Contains(h, "\n  "+s+" ") {
				t.Errorf("%s --help does not list %q", parent, s)
			}
		}
	}
}

// The §9 flags are registered now, so later tickets fill in behaviour without
// changing the surface.
func TestSection9Flags(t *testing.T) {
	for cmd, flags := range map[string][]string{
		"init":            {"--dry-run", "--force", "--uninstall"},
		"doctor":          {"--json", "--fix"},
		"status":          {"--json", "--all", "--line", "--ascii"},
		"focus":           {"--banner", "--key", "--pid"},
		"mute":            {"--for"},
		"snooze":          {"--for"},
		"notify":          {"--test", "--kind"},
		"menubar install": {"--app"},
		"version":         {"--json"},
	} {
		h := cli(t, append(strings.Fields(cmd), "--help")...).stdout
		for _, f := range flags {
			if !strings.Contains(h, f) {
				t.Errorf("%s has no %s flag", cmd, f)
			}
		}
	}
}

// REQ-CL-6: hook and focus always exit 0, and the hook never writes anything
// (invariant 1), whatever it is given and wherever it runs.
func TestHookAndFocusAlwaysExitZero(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		for _, args := range [][]string{{"hook"}, {"hook", "--bogus", "x"}, {"hook", "--help"}} {
			if r := execCLI(t, goos, nil, args...); r.code != 0 || r.stdout != "" || r.stderr != "" {
				t.Errorf("%s %v: %+v, want exit 0 and no output", goos, args, r)
			}
		}
		for _, args := range [][]string{{"focus", "x"}, {"focus", "--bogus"}, {"focus", "--pid", "1", "--key", "k"}} {
			if r := execCLI(t, goos, nil, args...); r.code != 0 {
				t.Errorf("%s %v: exit %d, want 0", goos, args, r.code)
			}
		}
	}
}

func TestUsageErrorsExit2(t *testing.T) {
	for _, args := range [][]string{{"bogus"}, {"status", "--nope"}, {"daemon", "bogus"}, {"config", "bogus"},
		{"version", "extra"}, {"config", "dump", "--x"}} {
		if r := cli(t, args...); r.code != exitUsage {
			t.Errorf("%v: exit %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
	}
	for _, args := range [][]string{{}, {"daemon"}, {"config"}, {"menubar"}, {"version"}} {
		if r := cli(t, args...); r.code != exitOK {
			t.Errorf("%v: exit %d, want 0 (stderr %q)", args, r.code, r.stderr)
		}
	}
}

// REQ-PL-3: off macOS and Linux the readers and config work, and the
// platform-specific commands refuse with "unsupported platform".
func TestUnsupportedPlatform(t *testing.T) {
	for _, args := range [][]string{{"init"}, {"uninstall"}, {"daemon", "run"}, {"daemon", "status"}, {"notify", "--test"}} {
		r := execCLI(t, "windows", nil, args...)
		if r.code != exitUsage || !strings.Contains(r.stderr, "unsupported platform") {
			t.Errorf("windows %v: exit %d, stderr %q; want 2 and \"unsupported platform\"", args, r.code, r.stderr)
		}
	}
	if r := execCLI(t, "windows", nil, "config", "dump"); r.code != 0 {
		t.Errorf("windows config dump: exit %d", r.code)
	}
	if r := execCLI(t, "windows", nil, "status"); strings.Contains(r.stderr, "unsupported platform") {
		t.Error("windows status refused as unsupported; status must work there")
	}
}

func TestExitCode(t *testing.T) {
	plain := errors.New("boom")
	for _, c := range []struct {
		err  error
		ran  bool
		want int
	}{
		{nil, true, 0}, {nil, false, 0},
		{plain, true, exitFailure}, {plain, false, exitUsage},
		{usageErrorf("x"), true, exitUsage}, {refused(plain), true, exitUsage},
		{&exitError{exitFailure, plain}, false, exitFailure},
	} {
		if got := exitCode(c.err, c.ran); got != c.want {
			t.Errorf("exitCode(%v, ran=%v) = %d, want %d", c.err, c.ran, got, c.want)
		}
	}
}

// REQ-AG-1: the build registers every shipped agent, in config.AgentIDs
// order, each id once.
func TestShippedAgents(t *testing.T) {
	var ids []string
	for _, a := range defaultAgents().All() {
		ids = append(ids, a.ID())
	}
	if !slices.Equal(ids, []string{"claude-code", "codex", "devin"}) {
		t.Errorf("registered agents = %v", ids)
	}
}

// REQ-AG-7: sources.agents limits the registry (nil is every agent, an empty
// list none), and install considers only the listed agents while uninstall
// considers every one.
func TestSourcesAgentsLimitTheRegistry(t *testing.T) {
	for _, c := range []struct {
		ids  []string
		want int
	}{{nil, len(defaultAgents().All())}, {[]string{}, 0}, {[]string{"claude-code"}, 1}, {[]string{"devin", "codex"}, 2}} {
		if got := len(newAgents(agentSpec{ids: c.ids}).All()); got != c.want {
			t.Errorf("%v: %d agents, want %d", c.ids, got, c.want)
		}
	}
	g := hookGlobals(t, nil)
	cfg := config.Defaults()
	cfg.Sources.Agents = []string{}
	hooksOf := func(steps []doctor.Step) int {
		for _, s := range steps {
			if h, ok := s.(doctor.HooksStep); ok {
				return len(h.Agents)
			}
		}
		return -1
	}
	if n := hooksOf(g.installSteps(cfg, "/b/claude-beckon", false)); n != 0 {
		t.Errorf("install considers %d agents with none listed", n)
	}
	if n := hooksOf(g.installSteps(cfg, "/b/claude-beckon", true)); n != len(defaultAgents().All()) {
		t.Errorf("uninstall considers %d agents, want every one", n)
	}
}

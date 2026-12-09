package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The runner drives headless (-p) scenarios, like the spike's run.sh;
// interactive ones are driven by hand in a terminal with the same settings.

// hookEvents are the events the capture registers: every hook event Claude
// Code 2.1.340 documents, so traces show what the product hook skips too.
var hookEvents = []string{
	"SessionStart", "UserPromptSubmit", "UserPromptExpansion", "PreToolUse", "PermissionRequest",
	"PermissionDenied", "PostToolUse", "PostToolUseFailure", "PostToolBatch", "Notification",
	"SubagentStart", "SubagentStop", "TaskCreated", "TaskCompleted", "Stop", "StopFailure",
	"TeammateIdle", "PreCompact", "PostCompact", "SessionEnd", "CwdChanged", "Elicitation",
	"ElicitationResult", "ConfigChange", "InstructionsLoaded",
}

// captureSettings is the --settings file: one synchronous exec-form handler
// per event running this binary's hook (note 10 F1: async hooks lose Stop).
func captureSettings(self string) ([]byte, error) {
	handler := []map[string]any{{"hooks": []map[string]any{
		{"type": "command", "command": self, "args": []string{"hook"}, "async": false},
	}}}
	hooks := map[string]any{}
	for _, e := range hookEvents {
		hooks[e] = handler
	}
	return json.MarshalIndent(map[string]any{"hooks": hooks}, "", " ")
}

// checkSandbox refuses any sandbox from which run could write a live Claude
// Code settings file: the home directory itself, anything under a ~/.claude*
// config dir, or anything under one of the extra config dirs. Paths are
// compared as given and with symlinks resolved.
func checkSandbox(sandbox, home string, configDirs ...string) error {
	if !filepath.IsAbs(sandbox) {
		return errors.New("the sandbox must be an absolute path")
	}
	within := func(dir, p string) (string, bool) {
		rel, err := filepath.Rel(dir, p)
		return rel, err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	for _, p := range []string{filepath.Clean(sandbox), resolve(sandbox)} {
		for _, h := range []string{home, resolve(home)} {
			if rel, ok := within(h, p); ok {
				if rel == "." {
					return errors.New("the sandbox cannot be the home directory")
				}
				if first, _, _ := strings.Cut(rel, string(filepath.Separator)); strings.HasPrefix(first, ".claude") {
					return fmt.Errorf("sandbox %s is inside the Claude Code config dir ~/%s", sandbox, first)
				}
			}
		}
		for _, d := range configDirs {
			if _, ok := within(resolve(d), p); ok && d != "" {
				return fmt.Errorf("sandbox %s is inside the config dir %s", sandbox, d)
			}
		}
	}
	return nil
}

// resolve resolves symlinks in the longest existing prefix of p.
func resolve(p string) string {
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if dir := filepath.Dir(p); dir != p {
		return filepath.Join(resolve(dir), filepath.Base(p))
	}
	return p
}

// settingsPath is where run writes the capture settings: never a file named
// settings.json, always inside the sandbox.
func settingsPath(sandbox string) string { return filepath.Join(sandbox, "capture-settings.json") }

func runCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	scenario := fs.String("scenario", "", "scenario name, e.g. S1b-plain-turn-sync")
	sandbox := fs.String("sandbox", "/private/tmp/beckon-trace", "scratch dir for the runs (absolute)")
	cfg := fs.String("config-dir", "", "CLAUDE_CONFIG_DIR for the session (default: claude's own)")
	model := fs.String("model", "haiku", "model for the session")
	claude := fs.String("claude", "claude", "the claude executable")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *scenario == "" || strings.ContainsAny(*scenario, `/\`) {
		return errors.New("-scenario is required and is a plain name")
	}
	home, _ := os.UserHomeDir()
	if err := checkSandbox(*sandbox, home, *cfg); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	runDir, proj := filepath.Join(*sandbox, "runs", *scenario), filepath.Join(*sandbox, "proj")
	for _, d := range []string{filepath.Join(runDir, "trace"), proj} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	settings, err := captureSettings(self)
	if err != nil {
		return err
	}
	if err := os.WriteFile(settingsPath(*sandbox), settings, 0o600); err != nil {
		return err
	}
	stdout, err := os.Create(filepath.Join(runDir, "stdout.txt"))
	if err != nil {
		return err
	}
	defer stdout.Close()
	stderr, err := os.Create(filepath.Join(runDir, "stderr.txt"))
	if err != nil {
		return err
	}
	defer stderr.Close()
	cmd := exec.Command(*claude, append([]string{"--model", *model, "--settings", settingsPath(*sandbox)}, fs.Args()...)...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = proj, os.Stdin, stdout, stderr
	cmd.Env = append(os.Environ(), EnvTraceDir+"="+runDir, "BECKON_SPIKE_SCENARIO="+*scenario)
	if *cfg != "" {
		cmd.Env = append(cmd.Env, "CLAUDE_CONFIG_DIR="+*cfg)
	}
	err = cmd.Run()
	fmt.Fprintf(os.Stderr, "trace-capture: %s finished (%v); trace in %s\n", *scenario, err, runDir)
	return nil
}

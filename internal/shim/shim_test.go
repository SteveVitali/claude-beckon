package shim

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// The harness records every argv exactly — empty, spaced, quoted, multi-line
// and option-like arguments — with the named variables, and answers per
// first argument (REQ-TS-3).
func TestShim(t *testing.T) {
	s := New(t, "", "claude-as", "CLAUDE_CONFIG_DIR", "UNSET_VAR")
	s.Answer("", "default\n", 0)
	s.Answer("agents", "[]\n", 0)
	s.Answer("bad", "", 7)
	s.Stderr("bad", "boom")
	weird := []string{"", "two words", `"q" 'q' $(id) ` + "`id`", "line\nbreak", "-e", "--", `\x`}
	run := func(env []string, args ...string) (string, string, int) {
		cmd := exec.Command(s.Path, args...)
		cmd.Env = env
		var out, errOut strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err := cmd.Run()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return out.String(), errOut.String(), code
	}
	if out, _, code := run([]string{"CLAUDE_CONFIG_DIR=/c d"}, weird...); out != "default\n" || code != 0 {
		t.Errorf("default answer %q %d", out, code)
	}
	if out, _, _ := run(nil, "agents", "--json"); out != "[]\n" {
		t.Errorf("per-argument answer %q", out)
	}
	if _, errOut, code := run(nil, "bad"); errOut != "boom" || code != 7 {
		t.Errorf("stderr %q exit %d", errOut, code)
	}
	run(nil)
	calls := s.Calls()
	if len(calls) != 4 {
		t.Fatalf("calls %+v", calls)
	}
	if !slices.Equal(calls[0].Args, weird) || calls[0].Env["CLAUDE_CONFIG_DIR"] != "/c d" || calls[0].Env["UNSET_VAR"] != "" {
		t.Errorf("first call %q %q", calls[0].Args, calls[0].Env)
	}
	if !slices.Equal(calls[1].Args, []string{"agents", "--json"}) || len(calls[3].Args) != 0 {
		t.Errorf("argvs %q", s.Argvs())
	}
	if got := s.CallsOf("agents"); len(got) != 1 {
		t.Errorf("CallsOf %q", got)
	}
	s.Sleep("slow", "0.3")
	start := time.Now()
	run(nil, "slow")
	if d := time.Since(start); d < 300*time.Millisecond {
		t.Errorf("sleep answered after %s", d)
	}
}

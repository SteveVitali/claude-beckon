package main

import (
	"os/exec"
	"strings"
	"testing"
)

// REQ-AR-1: one binary, and the package layout T1 owns (ADR-001). Later
// tickets add files to these packages, not new layouts.
func TestLayout(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}} {{.Name}}", "../../...").Output()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		path, name, _ := strings.Cut(line, " ")
		rel := strings.TrimPrefix(path, strings.TrimSuffix(ourPrefix, "/"))
		have[rel] = true
		if name == "main" && rel != "/cmd/claude-beckon" && !strings.HasPrefix(rel, "/tools/") {
			t.Errorf("%s is a second main package; claude-beckon is one binary (REQ-AR-1)", path)
		}
	}
	for _, p := range []string{"agent", "agent/claudecode", "config", "paths", "platform", "spool", "proc",
		"state", "store", "daemon", "policy", "notify", "focus", "osa", "presence", "doctor", "ui"} {
		if !have["/internal/"+p] {
			t.Errorf("internal/%s is missing from the layout", p)
		}
	}
}

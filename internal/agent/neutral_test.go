package agent

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// claudeCodeFields are distinctive field names from Claude Code's hook payloads
// and session registry; Codex and Devin reuse many of them. REQ-AG-2: nothing
// outside an agent's adapter package reads them, so none may appear as a
// string literal or a struct-tag key in any other package. The trace-capture
// tool records raw payloads by design and is exempt, as are test fixtures.
var claudeCodeFields = []string{
	"hook_event_name", "tool_name", "tool_input", "tool_use_id", "tool_response",
	"background_tasks", "session_crons", "last_assistant_message", "prompt_id",
	"agent_id", "agent_type", "notification_type", "transcript_path",
	"stop_hook_active", "statusUpdatedAt", "waitingFor", "procStart",
}

// adapterPackages are the agent adapters under internal/agent (REQ-AG-1).
var adapterPackages = []string{"claudecode", "codex", "devin"}

func TestNoClaudeCodeFieldsOutsideAdapter(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	field := fieldPattern(claudeCodeFields)
	self, _ := filepath.Abs("neutral_test.go")
	exempt := []string{filepath.Join(root, "tools") + string(filepath.Separator)}
	for _, a := range adapterPackages {
		exempt = append(exempt, filepath.Join(root, "internal", "agent", a)+string(filepath.Separator))
	}

	scanned := 0
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "testdata" || n == ".git" || n == "docs" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || p == self {
			return nil
		}
		for _, e := range exempt {
			if strings.HasPrefix(p, e) {
				return nil
			}
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		scanned++
		for i, line := range strings.Split(string(b), "\n") {
			if m := field.FindStringSubmatch(line); m != nil {
				rel, _ := filepath.Rel(root, p)
				t.Errorf("%s:%d reads agent payload field %q outside an adapter package (REQ-AG-2)", rel, i+1, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned == 0 {
		t.Fatal("scanned no Go files; the walk is not looking at the module")
	}
}

// fieldPattern matches a name as a Go string literal or a struct-tag key.
func fieldPattern(names []string) *regexp.Regexp {
	alts := make([]string, len(names))
	for i, n := range names {
		alts[i] = regexp.QuoteMeta(n)
	}
	return regexp.MustCompile(`(?:"|json:\\?")(` + strings.Join(alts, "|") + `)[",]`)
}

// The pattern itself must catch both spellings, or the test above proves
// nothing.
func TestFieldPatternCatchesLiteralsAndTags(t *testing.T) {
	field := fieldPattern([]string{"tool_name"})
	for _, line := range []string{`m["tool_name"]`, "Name string `json:\"tool_name\"`", "`json:\"tool_name,omitempty\"`"} {
		if !field.MatchString(line) {
			t.Errorf("pattern missed %s", line)
		}
	}
	if field.MatchString(`toolName := x // tool_name`) {
		t.Error("pattern matched a comment mention")
	}
}

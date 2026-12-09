package claudecode

import "testing"

func TestID(t *testing.T) {
	if got := New().ID(); got != "claude-code" {
		t.Errorf("ID() = %q, want claude-code (spec §3.6)", got)
	}
}

package state_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/ui"
)

// AC2 / REQ-PR-4, REQ-UI-1, REQ-A-22: the drive-build case (spec §2.8) — a
// turn that ends with a background shell still running, then Claude Code's
// task-notification turn — replayed from the real traces (I1 step I5, and
// B1-bg, the same sequence in a background session). At every moment the
// session is background, status renders `◐ … 1 shell running` (ASCII `~`),
// never "waiting" or "idle", and the line does not count it as needing you.
func TestDriveBuildFixtureRendersInProgress(t *testing.T) {
	for _, fx := range []string{"I1-interactive", "B1-bg"} {
		moments := 0
		for _, sn := range state.ReplaySnapshots(t, filepath.Join("../../testdata/traces", fx)) {
			for _, s := range sn.Sessions {
				if s.State != state.Background {
					continue
				}
				moments++
				for _, c := range []struct {
					ascii bool
					glyph string
				}{{false, "◐"}, {true, "~"}} {
					var b bytes.Buffer
					if err := ui.Table(&b, ui.Rows([]state.Session{s}, false, c.ascii, sn.At)); err != nil {
						t.Fatal(err)
					}
					row := b.String()
					if !strings.HasPrefix(row, c.glyph+"  ") || !strings.Contains(row, "  1 shell running  ") {
						t.Errorf("%s at %s: row %q, want %s … 1 shell running", fx, sn.At.Format("15:04:05.000"), row, c.glyph)
					}
					if l := strings.ToLower(row); strings.Contains(l, "wait") || strings.Contains(l, "idle") {
						t.Errorf("%s: background rendered as %q (REQ-PR-4)", fx, row)
					}
				}
				if l := ui.Line([]state.Session{s}, false, ""); l != "" {
					t.Errorf("%s: the line counts a background session as needing you: %q", fx, l)
				}
			}
		}
		t.Logf("%s: %d background moments rendered", fx, moments)
		if moments == 0 {
			t.Errorf("%s: the replay never reached background", fx)
		}
	}
}

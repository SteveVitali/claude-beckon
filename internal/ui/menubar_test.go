package ui

import (
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/state"
)

// REQ-UI-6: with nothing live the bar shows the idle glyph and the menu says
// so; a computed state (daemon down) is named; headless and exited
// sessions are not counted or listed (REQ-UI-2); with no usable executable
// nothing is clickable; only SwiftBar gets symbolize=false (xbar refuses a
// line with a parameter it does not know). The full menu is cmd's golden test.
func TestMenubarEdges(t *testing.T) {
	got := Menubar(nil, MenubarOpts{Exe: "/bin/claude-beckon", Computed: true}, now)
	if !strings.HasPrefix(got, "○ | emojize=false\n") || !strings.Contains(got, "\nNo live sessions\n") ||
		!strings.Contains(got, "\nDaemon not running: states computed from the spool\n") {
		t.Errorf("empty, computed:\n%s", got)
	}
	ss := everyState() // its exited row is neither counted nor listed
	ss = append(ss, state.Session{Key: "k-hl", Banner: "beckon.0123456789ab", Kind: "headless", State: state.Blocked})
	got = Menubar(ss, MenubarOpts{}, now)
	if !strings.HasPrefix(got, "1▲ 1✖ 1◆ 1● 1◐ |") || strings.Contains(got, "old") || strings.Contains(got, "shell=") ||
		strings.Contains(got, "Daemon not running") {
		t.Errorf("menu:\n%s", got)
	}
	if strings.Contains(got, "symbolize") || !strings.Contains(Menubar(nil, MenubarOpts{SwiftBar: true}, now), "○ | emojize=false symbolize=false\n") {
		t.Error("symbolize=false: SwiftBar only")
	}
	for exe, ok := range map[string]bool{"/opt/homebrew/bin/claude-beckon": true, "/a b/claude-beckon": true,
		`/a"b`: false, `/a\b`: false, "/a|b": false, "/a\nb": false, "": false} {
		if PluginSafe(exe) != ok {
			t.Errorf("PluginSafe(%q) = %v", exe, !ok)
		}
	}
}

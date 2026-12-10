package focus

import (
	"slices"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// linuxTools is the tools rig focusing the Linux way.
func linuxTools(t *testing.T, tmuxScript string) *tools {
	x := newTools(t, tmuxScript)
	x.f.Linux = true
	x.f.Procs = nil
	return x
}

// REQ-PL-2: on Linux tmux, WezTerm and kitty select the session's pane with
// their own CLIs (the same argv as on macOS), and nothing ever activates or
// raises a window: no open, no AppleScript.
func TestFocusLinuxAdapters(t *testing.T) {
	x := linuxTools(t, paneAndClients(`100 0 /dev/pts/5\n300 0 /dev/pts/7`))
	tm := tmuxTarget()
	tm.Env = map[string]string{"TMUX": tm.Env["TMUX"], "TMUX_PANE": "%3"}
	if res := x.focus(tm); res.Adapter != Tmux || res.Level != Pane {
		t.Errorf("tmux: %+v", res)
	}
	want := [][]string{firstCall, append([]string{"switch-client", "-c", "/dev/pts/7", "-t", "%3"}, tmuxPick...)}
	if got := x.tmuxRuns(t); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("tmux argv %q", got)
	}
	wez := &Target{Kind: agent.Interactive, Env: map[string]string{"TERM_PROGRAM": "WezTerm", "WEZTERM_PANE": "4"}}
	if res := x.focus(wez); res.Adapter != WezTerm || res.Level != Pane ||
		!slices.Equal(x.wez.Argvs()[0], []string{"cli", "--no-auto-start", "activate-pane", "--pane-id", "4"}) {
		t.Errorf("wezterm: %+v %q", res, x.ran())
	}
	kit := &Target{Kind: agent.Interactive, Env: map[string]string{"KITTY_WINDOW_ID": "7", "KITTY_LISTEN_ON": "unix:@kitty-88"}}
	if res := x.focus(kit); res.Adapter != Kitty || res.Level != Pane ||
		!slices.Equal(x.kit.Argvs()[0], []string{"@", "--to", "unix:@kitty-88", "focus-window", "--match", "id:7"}) {
		t.Errorf("kitty: %+v %q", res, x.ran())
	}
	if len(x.open.Argvs()) != 0 || len(x.osa.Argvs()) != 0 {
		t.Errorf("a window was raised on Linux: %q", x.ran())
	}
}

// Everything else is none, with a step that says why; still nothing raised.
func TestFocusLinuxNone(t *testing.T) {
	for name, c := range map[string]struct {
		tmux string
		tg   *Target
		step string
	}{
		"no tmux client":  {paneAndClients(``), tmuxTarget(), "no tmux client is attached"},
		"switch fails":    {paneAndClients(`5 0 /dev/pts/9`) + "\nswitch-client:*) exit 1 ;;", tmuxTarget(), "tmux switch-client"},
		"wezterm fails":   {"", &Target{Kind: agent.Interactive, Env: map[string]string{"WEZTERM_PANE": "x"}}, "no WezTerm pane id"},
		"kitty no socket": {"", &Target{Kind: agent.Interactive, Env: map[string]string{"KITTY_WINDOW_ID": "7"}}, "no window raising on Linux (kitty)"},
		"gnome terminal":  {"", &Target{Kind: agent.Interactive, PID: 9, Env: map[string]string{"COLORTERM": "truecolor"}}, "no focus adapter for unknown on Linux"},
		"ghostty":         {"", &Target{Kind: agent.Interactive, Env: map[string]string{"TERM_PROGRAM": "ghostty"}}, "no focus adapter for ghostty on Linux"},
		"background":      {"", &Target{Kind: agent.Background, Job: "j1"}, "no terminal to focus on Linux"},
		"exited":          {"", nil, "no live session: nothing to focus"},
	} {
		t.Run(name, func(t *testing.T) {
			x := linuxTools(t, c.tmux)
			res := x.focus(c.tg)
			if res.Level != None || !strings.Contains(strings.Join(res.Steps, "; "), c.step) {
				t.Errorf("%+v, want none with %q", res, c.step)
			}
			if len(x.open.Argvs()) != 0 || len(x.osa.Argvs()) != 0 {
				t.Errorf("a window was raised on Linux: %q", x.ran())
			}
		})
	}
}

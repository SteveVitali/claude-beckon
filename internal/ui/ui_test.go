package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

var now = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return now.Add(-d) }

func iterm(pane string) *state.Terminal {
	return &state.Terminal{Env: map[string]string{"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": pane + ":E3C0CE82"}}
}

// everyState is one session in each state, the way the engine leaves it.
func everyState() []state.Session {
	return []state.Session{
		{Key: "k-idle", Kind: agent.Interactive, Name: "notes", Profile: "default", State: state.Idle,
			Since: ago(3 * time.Hour), Terminal: iterm("w0t1p0")},
		{Key: "k-bg", Kind: agent.Interactive, Name: "drive", Profile: "episteme", State: state.Background,
			Since: ago(4*time.Hour + 51*time.Minute), Terminal: iterm("w1t0p13"),
			Tasks: []agent.Task{{ID: "b7", Type: "shell", Detail: "while pgrep -f drive-build; do sleep 30; done"}}},
		{Key: "k-work", Kind: agent.Interactive, Name: "api", Profile: "episteme", State: state.Working,
			Since: ago(90 * time.Second), Detail: "Bash: make test", Terminal: iterm("w1t2p0"),
			Subagents: []state.Subagent{{ID: "a1", Type: "general-purpose"}, {ID: "a2", Type: "Explore"}}},
		{Key: "k-done", Kind: agent.Interactive, Name: "docs", State: state.Done, Since: ago(5 * time.Minute),
			LastEpisode: 5*time.Hour + 2*time.Minute, Terminal: &state.Terminal{Env: map[string]string{"TERM_PROGRAM": "zed"}}},
		{Key: "k-err", Kind: agent.Background, Name: "nightly", Job: "5d705e9a1234", State: state.Error,
			Since: ago(12 * time.Minute), Error: "rate_limit"},
		{Key: "k-block", Kind: agent.Interactive, Name: "infra", Profile: "episteme", State: state.Blocked,
			Since: ago(45 * time.Second), Block: &state.Block{Kind: agent.BlockPermission, Since: ago(45 * time.Second),
				Detail: "rm -rf build"}, Terminal: &state.Terminal{TTY: "/dev/ttys004", Env: map[string]string{"TERM_PROGRAM": "Apple_Terminal"}}},
		{Key: "k-exit", Kind: agent.Interactive, Name: "old", State: state.Exited, Since: ago(4 * time.Minute),
			Error: "prompt_input_exit"},
	}
}

func render(t *testing.T, ss []state.Session, all, ascii bool) string {
	t.Helper()
	var b bytes.Buffer
	if err := Table(&b, Rows(ss, all, ascii, now)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// AC1 / REQ-UI-1, REQ-UI-2: every state, UTF-8 and ASCII, in the legend
// order, with the §2.3 phrases, aligned in columns.
func TestGoldenRenderEveryState(t *testing.T) {
	utf := "" +
		"▲  infra    [episteme]  blocked: permission · rm -rf build    45s    Terminal ttys004\n" +
		"✖  nightly              error: rate_limit                     12m    bg 5d705e9a\n" +
		"◆  docs                 finished · 5h02m                      5m     Zed\n" +
		"●  api      [episteme]  working · Bash: make test · 2 agents  1m     iTerm2 w1t2p0\n" +
		"◐  drive    [episteme]  1 shell running                       4h51m  iTerm2 w1t0p13\n" +
		"○  notes    [default]   idle                                  3h00m  iTerm2 w0t1p0\n" +
		"∙  old                  exited: prompt_input_exit             4m\n"
	ascii := "" +
		"!  infra    [episteme]  blocked: permission - rm -rf build    45s    Terminal ttys004\n" +
		"x  nightly              error: rate_limit                     12m    bg 5d705e9a\n" +
		"*  docs                 finished - 5h02m                      5m     Zed\n" +
		">  api      [episteme]  working - Bash: make test - 2 agents  1m     iTerm2 w1t2p0\n" +
		"~  drive    [episteme]  1 shell running                       4h51m  iTerm2 w1t0p13\n" +
		".  notes    [default]   idle                                  3h00m  iTerm2 w0t1p0\n" +
		"-  old                  exited: prompt_input_exit             4m\n"
	for _, c := range []struct {
		ascii bool
		want  string
	}{{false, utf}, {true, ascii}} {
		got := render(t, everyState(), true, c.ascii)
		if got != c.want {
			t.Errorf("ascii=%v:\n%s\nwant:\n%s", c.ascii, got, c.want)
		}
		if c.ascii {
			for i := 0; i < len(got); i++ {
				if got[i] > 0x7f {
					t.Fatalf("ASCII render holds byte %#x at %d", got[i], i)
				}
			}
		}
	}
	// Without --all the exited row goes; nothing else changes.
	if got := render(t, everyState(), false, false); got != strings.TrimSuffix(utf, "∙  old                  exited: prompt_input_exit             4m\n") {
		t.Errorf("default render:\n%s", got)
	}
}

// A column no row fills is left out, and trailing blanks are trimmed.
func TestTableAligns(t *testing.T) {
	var b bytes.Buffer
	rows := []Row{{Glyph: "▲", Title: "a", Phrase: "blocked: question", Age: "1m", Term: "Zed"},
		{Glyph: "○", Title: "longer", Phrase: "idle", Age: "12h00m"}}
	if err := Table(&b, rows); err != nil {
		t.Fatal(err)
	}
	want := "▲  a       blocked: question  1m      Zed\n○  longer  idle               12h00m\n"
	if b.String() != want {
		t.Errorf("got:\n%q\nwant:\n%q", b.String(), want)
	}
}

func TestGlyphLegend(t *testing.T) {
	want := map[state.Name][2]string{state.Blocked: {"▲", "!"}, state.Error: {"✖", "x"}, state.Done: {"◆", "*"},
		state.Working: {"●", ">"}, state.Background: {"◐", "~"}, state.Idle: {"○", "."}, state.Exited: {"∙", "-"}}
	for _, n := range state.States {
		if g := [2]string{Glyph(n, false), Glyph(n, true)}; g != want[n] {
			t.Errorf("%s: %v, want %v (REQ-UI-1)", n, g, want[n])
		}
	}
	if Glyph("from-a-newer-daemon", false) != "?" {
		t.Error("an unknown state has a legend glyph")
	}
}

// REQ-UI-1: blocked first, the oldest wait first; then error, done,
// working, background, idle, exited; the oldest entry first within a state.
func TestOrder(t *testing.T) {
	ss := []state.Session{
		{Key: "idle", State: state.Idle, Since: ago(time.Minute)},
		{Key: "b-new", State: state.Blocked, Since: ago(time.Hour), Block: &state.Block{Since: ago(time.Second)}},
		{Key: "bg", State: state.Background, Since: ago(time.Minute)},
		{Key: "w-new", State: state.Working, Since: ago(time.Second)},
		{Key: "b-old", State: state.Blocked, Since: ago(time.Second), Block: &state.Block{Since: ago(time.Hour)}},
		{Key: "x", State: state.Exited, Since: ago(time.Minute)},
		{Key: "done", State: state.Done, Since: ago(time.Minute)},
		{Key: "w-old", State: state.Working, Since: ago(time.Hour)},
		{Key: "err", State: state.Error, Since: ago(time.Minute)},
	}
	Order(ss)
	var got []string
	for _, s := range ss {
		got = append(got, s.Key)
	}
	if g := strings.Join(got, " "); g != "b-old b-new err done w-old w-new bg idle x" {
		t.Errorf("order %s", g)
	}
}

// REQ-UI-2: headless and exited sessions only with --all, a headless row
// right under its attributed parent and indented; an unattributed one at
// the top level. A parent cycle, which the engine never makes, still lists
// every row, after the rest.
func TestRowsAllAndHeadlessChildren(t *testing.T) {
	ss := []state.Session{
		{Key: "parent", Kind: agent.Interactive, Name: "driver", State: state.Background, Since: ago(time.Hour)},
		{Key: "child", Kind: agent.Headless, Name: "worker", State: state.Working, Since: ago(time.Minute), Parent: "parent"},
		{Key: "grandchild", Kind: agent.Headless, Name: "sub", State: state.Done, Since: ago(time.Minute), Parent: "child"},
		{Key: "orphan", Kind: agent.Headless, Name: "lone", State: state.Working, Since: ago(time.Hour)},
		{Key: "gone", Kind: agent.Interactive, Name: "gone", State: state.Exited, Since: ago(time.Minute)},
		{Key: "c1", Kind: agent.Headless, Name: "c1", State: state.Idle, Parent: "c2"},
		{Key: "c2", Kind: agent.Headless, Name: "c2", State: state.Idle, Parent: "c1"},
	}
	titles := func(rs []Row) string {
		var out []string
		for _, r := range rs {
			out = append(out, r.Title)
		}
		return strings.Join(out, "|")
	}
	if got := titles(Rows(ss, false, false, now)); got != "driver" {
		t.Errorf("default rows %q, want only the non-headless live session", got)
	}
	if got := titles(Rows(ss, true, false, now)); got != "lone|driver|  worker|    sub|gone|c1|  c2" {
		t.Errorf("--all rows %q", got)
	}
	if Terminal(ss[1]) != "headless" {
		t.Errorf("headless terminal %q", Terminal(ss[1]))
	}
}

// REQ-PR-4 / REQ-UI-1: background is worded as work in progress whatever
// is in flight, and never as waiting or idle.
func TestBackgroundIsInProgress(t *testing.T) {
	for _, c := range []struct {
		s    state.Session
		want string
	}{
		{state.Session{Tasks: []agent.Task{{Type: "shell"}}}, "1 shell running"},
		{state.Session{Tasks: []agent.Task{{Type: "shell"}, {Type: "shell"}, {Type: "subagent"}}}, "2 shells, 1 agent running"},
		{state.Session{Tasks: []agent.Task{{Type: "monitor"}, {Type: "something-new"}}}, "1 monitor, 1 task running"},
		{state.Session{Subagents: []state.Subagent{{ID: "a"}, {ID: "b"}}}, "2 agents running"},
		{state.Session{}, "shell running"}, // a registry `shell` reading lists nothing
	} {
		c.s.State = state.Background
		for _, ascii := range []bool{false, true} {
			got := Phrase(c.s, ascii)
			if got != c.want {
				t.Errorf("%+v: %q, want %q", c.s.Tasks, got, c.want)
			}
			if strings.Contains(got, "wait") || strings.Contains(got, "idle") {
				t.Errorf("background phrased as %q (REQ-PR-4)", got)
			}
		}
	}
}

func TestPhrases(t *testing.T) {
	stop := ago(time.Minute)
	for _, c := range []struct {
		s    state.Session
		want string
	}{
		{state.Session{State: state.Working}, "working"},
		{state.Session{State: state.Blocked}, "blocked: input"},
		{state.Session{State: state.Blocked, Block: &state.Block{Kind: agent.BlockQuestion}}, "blocked: question"},
		// a provisional done measures its episode to the Stop
		{state.Session{State: state.Done, Episode: &state.Episode{Start: stop.Add(-44 * time.Second)}, StopAt: &stop}, "finished · 44s"},
		{state.Session{State: state.Done}, "finished"},
		{state.Session{State: state.Error, Error: "exited unexpectedly"}, "error: exited unexpectedly"},
		{state.Session{State: state.Exited}, "exited"},
		{state.Session{State: "paused"}, "paused"},
	} {
		if got := Phrase(c.s, false); got != c.want {
			t.Errorf("%s: %q, want %q", c.s.State, got, c.want)
		}
	}
}

// REQ-B-1, REQ-A-26: the state comes from the session's state, never from
// the title the agent or terminal shows (whose glyphs say "waiting").
func TestTitleNeverDecidesState(t *testing.T) {
	s := state.Session{Key: "k", Name: "✳ waiting for input", State: state.Working, Since: ago(time.Second),
		Terminal: &state.Terminal{Env: map[string]string{"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w0t0p0:X"}}}
	r := Rows([]state.Session{s}, false, false, now)[0]
	if r.Glyph != "●" || r.Phrase != "working" {
		t.Errorf("row %+v: the title decided the state", r)
	}
	if got := Line([]state.Session{s}, false, ""); got != "" {
		t.Errorf("line %q: a working session needs no attention", got)
	}
}

// REQ-UI-5: counts in the legend order; idle text when nothing needs the
// operator; headless and exited sessions are not counted.
func TestLine(t *testing.T) {
	ss := everyState()
	if got := Line(ss, false, "zz"); got != "beckon 1▲ 1✖ 1◆ 1● 1◐" {
		t.Errorf("line %q", got)
	}
	if got := Line(ss, true, "zz"); got != "beckon 1! 1x 1* 1> 1~" {
		t.Errorf("ascii line %q", got)
	}
	quiet := []state.Session{
		{Kind: agent.Interactive, State: state.Working}, {Kind: agent.Interactive, State: state.Background},
		{Kind: agent.Interactive, State: state.Idle}, {Kind: agent.Headless, State: state.Blocked},
		{Kind: agent.Interactive, State: state.Exited},
	}
	for _, idle := range []string{"", "beckon ok"} {
		if got := Line(quiet, false, idle); got != idle {
			t.Errorf("quiet line %q, want line_when_idle %q", got, idle)
		}
	}
	two := append(quiet, state.Session{Kind: agent.Interactive, State: state.Blocked},
		state.Session{Kind: agent.Background, State: state.Blocked})
	if got := Line(two, false, ""); got != "beckon 2▲ 1● 1◐" {
		t.Errorf("line %q", got)
	}
}

func TestUTF8(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{"LANG": "en_US.UTF-8"}, true},
		{map[string]string{"LC_CTYPE": "UTF-8"}, true},
		{map[string]string{"LC_ALL": "C", "LANG": "en_US.UTF-8"}, false},
		{map[string]string{"LC_ALL": "", "LC_CTYPE": "en_GB.utf8"}, true},
		{map[string]string{"LANG": "en_US.ISO8859-1"}, false},
		{map[string]string{}, false},
	} {
		if got := UTF8(func(k string) (string, bool) { v, ok := c.env[k]; return v, ok }); got != c.want {
			t.Errorf("%v: %v, want %v", c.env, got, c.want)
		}
	}
}

func TestTerminal(t *testing.T) {
	env := func(kv ...string) *state.Terminal {
		m := map[string]string{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return &state.Terminal{Env: m, TTY: "/dev/ttys007"}
	}
	for _, c := range []struct {
		s    state.Session
		want string
	}{
		{state.Session{Kind: agent.Background, Job: "5d705e9a-aaaa"}, "bg 5d705e9a"},
		{state.Session{Kind: agent.Background}, "bg"},
		{state.Session{}, ""},
		{state.Session{Terminal: env("TERM_PROGRAM", "iTerm.app", "ITERM_SESSION_ID", "w1t0p13:UUID")}, "iTerm2 w1t0p13"},
		{state.Session{Terminal: env("TERM_PROGRAM", "tmux", "TMUX", "/tmp/s,1,0", "TMUX_PANE", "%3")}, "tmux %3"},
		{state.Session{Terminal: env("WEZTERM_PANE", "4")}, "WezTerm pane 4"},
		{state.Session{Terminal: env("KITTY_WINDOW_ID", "2")}, "kitty window 2"},
		{state.Session{Terminal: env("ZED_TERM", "true")}, "Zed"},
		{state.Session{Terminal: env("TERM_PROGRAM", "Apple_Terminal")}, "Terminal ttys007"},
		{state.Session{Terminal: env("TERM_PROGRAM", "ghostty")}, "Ghostty ttys007"},
		{state.Session{Terminal: env("TERM_PROGRAM", "vscode")}, "VS Code ttys007"},
		{state.Session{Terminal: env("TERM_PROGRAM", "Hyper")}, "Hyper ttys007"},
		{state.Session{Terminal: env()}, "ttys007"},
	} {
		if got := Terminal(c.s); got != c.want {
			t.Errorf("%+v: %q, want %q", c.s.Terminal, got, c.want)
		}
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{-time.Second: "0s", 45 * time.Second: "45s", 12 * time.Minute: "12m",
		4*time.Hour + 51*time.Minute: "4h51m", 50*time.Hour + 10*time.Minute: "2d02h"} {
		if got := Duration(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

// Session-derived text never puts control sequences on the terminal, and
// long names and details are cut to the column.
func TestCleanAndTruncate(t *testing.T) {
	s := state.Session{Key: "k", Name: "evil\x1b]0;pwned\x07\nname\u202e", State: state.Working, Since: now,
		Detail: "Bash: " + strings.Repeat("x", 140)}
	for _, ascii := range []bool{false, true} {
		r := Rows([]state.Session{s}, false, ascii, now)[0]
		if strings.ContainsAny(r.Title, "\x1b\x07\n\u202e") || r.Title != "evil]0;pwned name" {
			t.Errorf("title %q", r.Title)
		}
		if n := len([]rune(r.Phrase)); n != phraseChars {
			t.Errorf("phrase is %d runes, want %d", n, phraseChars)
		}
	}
	long := state.Session{Name: strings.Repeat("n", 100), State: state.Idle}
	if r := Rows([]state.Session{long}, false, true, now)[0]; r.Title != strings.Repeat("n", titleChars-3)+"..." {
		t.Errorf("ascii title %q", r.Title)
	}
	if got := Phrase(state.Session{State: state.Error, Error: "über…"}, true); got != "error: ?ber..." {
		t.Errorf("ascii phrase %q", got)
	}
}

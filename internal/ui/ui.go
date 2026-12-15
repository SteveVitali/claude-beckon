// Package ui renders session rows for the status surfaces: status, watch and
// the menubar plugin (spec §8). T5 owns the legend, the order, the phrases
// and the status table and line (ADR-012); watch and the menubar (T11) reuse
// them. Everything here is pure: it reads sessions as state.json carries
// them and never a terminal's own status display (REQ-B-1) or a session's
// title glyphs (REQ-A-26).
package ui

import (
	"cmp"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// legend is REQ-UI-1's glyph per state, UTF-8 then ASCII, in state.States
// order.
var legend = map[state.Name][2]string{
	state.Blocked:    {"▲", "!"},
	state.Error:      {"✖", "x"},
	state.Done:       {"◆", "*"},
	state.Working:    {"●", ">"},
	state.Background: {"◐", "~"},
	state.Idle:       {"○", "."},
	state.Exited:     {"∙", "-"},
}

// Glyph is the state's legend glyph; a state this build does not know is "?".
func Glyph(n state.Name, ascii bool) string {
	g, ok := legend[n]
	switch {
	case !ok:
		return "?"
	case ascii:
		return g[1]
	}
	return g[0]
}

// UTF8 reports whether the locale is UTF-8: the first set of LC_ALL,
// LC_CTYPE and LANG names a UTF-8 codeset. With none set the locale is
// POSIX, which is not, so the surfaces fall back to ASCII (REQ-UI-1).
func UTF8(env paths.Env) bool {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v, ok := paths.Lookup(env, k); ok {
			v = strings.ToLower(v)
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return false
}

func rank(n state.Name) int {
	if i := slices.Index(state.States, n); i >= 0 {
		return i
	}
	return len(state.States)
}

// Order sorts sessions in the legend order (REQ-UI-1): blocked first, the
// longest wait first, then error, done, working, background, idle, exited.
// Within a state the oldest entry comes first; the key breaks ties.
func Order(ss []state.Session) {
	slices.SortStableFunc(ss, func(a, b state.Session) int {
		if c := cmp.Compare(rank(a.State), rank(b.State)); c != 0 {
			return c
		}
		if c := since(a).Compare(since(b)); c != 0 {
			return c
		}
		return cmp.Compare(a.Key, b.Key)
	})
}

func since(s state.Session) time.Time {
	if s.State == state.Blocked && s.Block != nil {
		return s.Block.Since
	}
	return s.Since
}

// Visible reports whether a surface shows the session: every non-exited,
// non-headless one, and with all the headless and recently exited ones too
// (REQ-UI-2).
func Visible(s state.Session, all bool) bool {
	return all || s.Kind != agent.Headless && s.State != state.Exited
}

// Row is one session as the table prints it.
type Row struct {
	Session state.Session
	// Depth is how far a headless row sits under its parent (REQ-A-27).
	Depth                                    int
	Glyph, Title, Profile, Phrase, Age, Term string
}

// Rows are the visible sessions in legend order, each attributed headless
// session right under its parent and indented (REQ-UI-2).
func Rows(ss []state.Session, all, ascii bool, now time.Time) []Row {
	var shown []state.Session
	for _, s := range ss {
		if Visible(s, all) {
			shown = append(shown, s)
		}
	}
	Order(shown)
	present := map[string]bool{}
	for _, s := range shown {
		present[s.Key] = true
	}
	children := map[string][]state.Session{}
	for _, s := range shown {
		if s.Parent != "" && s.Parent != s.Key && present[s.Parent] {
			children[s.Parent] = append(children[s.Parent], s)
		}
	}
	var rows []Row
	done := map[string]bool{}
	var add func(s state.Session, depth int)
	add = func(s state.Session, depth int) {
		if done[s.Key] {
			return
		}
		done[s.Key] = true
		rows = append(rows, row(s, depth, ascii, now))
		for _, c := range children[s.Key] {
			add(c, depth+1)
		}
	}
	for _, s := range shown {
		if !present[s.Parent] {
			add(s, 0)
		}
	}
	for _, s := range shown { // a parent cycle: shown at the top level
		add(s, 0)
	}
	return rows
}

func row(s state.Session, depth int, ascii bool, now time.Time) Row {
	r := Row{Session: s, Depth: depth, Glyph: Glyph(s.State, ascii),
		Title:  strings.Repeat("  ", depth) + truncate(clean(title(s), ascii), titleChars, ascii),
		Phrase: truncate(Phrase(s, ascii), phraseChars, ascii),
		Term:   clean(Terminal(s), ascii)}
	if s.Profile != "" {
		r.Profile = "[" + clean(s.Profile, ascii) + "]"
	}
	if !s.Since.IsZero() {
		r.Age = Duration(now.Sub(s.Since))
	}
	return r
}

// titleChars and phraseChars bound the free-text columns; agent names run
// long, and a working detail carries up to 140 characters.
const (
	titleChars  = 40
	phraseChars = 64
)

func title(s state.Session) string {
	switch {
	case s.Name != "":
		return s.AgentTag() + s.Name
	case s.Cwd != "":
		return s.AgentTag() + filepath.Base(s.Cwd)
	case s.SessionID != "":
		return s.AgentTag() + short(s.SessionID, 8)
	}
	return s.Banner
}

// Phrase is the state phrase and its detail (§2.3 "Presented as"). A
// background session is always worded as in progress, never as waiting or
// idle (REQ-PR-4).
func Phrase(s state.Session, ascii bool) string {
	sep := " · "
	if ascii {
		sep = " - "
	}
	var p []string
	switch s.State {
	case state.Working:
		p = append(p, "working")
		if s.Detail != "" {
			p = append(p, s.Detail)
		}
		if n := len(s.Subagents); n > 0 {
			p = append(p, plural(n, "agent"))
		}
	case state.Blocked:
		kind, detail := "input", ""
		if s.Block != nil {
			kind, detail = string(s.Block.Kind), s.Block.Detail
		}
		p = append(p, "blocked: "+kind)
		if detail != "" {
			p = append(p, detail)
		}
	case state.Background:
		p = append(p, work(s)+" running")
	case state.Done:
		p = append(p, "finished")
		d := s.LastEpisode
		if s.Episode != nil && s.StopAt != nil {
			d = s.StopAt.Sub(s.Episode.Start)
		}
		if d > 0 {
			p = append(p, Duration(d))
		}
	case state.Error, state.Exited:
		w := string(s.State)
		if s.Error != "" {
			w += ": " + s.Error
		}
		p = append(p, w)
	default:
		p = append(p, string(s.State))
	}
	return clean(strings.Join(p, sep), ascii)
}

// work names what a background session is waiting on: its tasks by kind,
// else its running subagents, else (a registry `shell` reading, which lists
// nothing) a shell.
func work(s state.Session) string {
	var nouns []string
	n := map[string]int{}
	for _, t := range s.Tasks {
		w := "task"
		switch t.Type {
		case "shell", "bash", "local_bash":
			w = "shell"
		case "subagent", "agent", "local_agent":
			w = "agent"
		case "monitor":
			w = "monitor"
		}
		if n[w] == 0 {
			nouns = append(nouns, w)
		}
		n[w]++
	}
	if len(nouns) == 0 && len(s.Subagents) > 0 {
		nouns, n["agent"] = []string{"agent"}, len(s.Subagents)
	}
	if len(nouns) == 0 {
		return "shell"
	}
	out := make([]string, len(nouns))
	for i, w := range nouns {
		out[i] = plural(n[w], w)
	}
	return strings.Join(out, ", ")
}

func plural(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

// Terminal names where the session runs, from the identity the hook
// captured (REQ-A-6): `iTerm2 w1t0p13`, `Zed`, `bg 5d705e9a`.
func Terminal(s state.Session) string {
	switch s.Kind {
	case agent.Background:
		return strings.TrimSpace("bg " + short(s.Job, 8))
	case agent.Headless:
		return "headless"
	}
	if s.Terminal == nil {
		return ""
	}
	env, tty := s.Terminal.Env, strings.TrimPrefix(s.Terminal.TTY, "/dev/")
	switch {
	case env["TMUX_PANE"] != "":
		return "tmux " + env["TMUX_PANE"]
	case env["ITERM_SESSION_ID"] != "":
		return "iTerm2 " + strings.SplitN(env["ITERM_SESSION_ID"], ":", 2)[0]
	case env["WEZTERM_PANE"] != "":
		return "WezTerm pane " + env["WEZTERM_PANE"]
	case env["KITTY_WINDOW_ID"] != "":
		return "kitty window " + env["KITTY_WINDOW_ID"]
	case env["ZED_TERM"] != "" || env["TERM_PROGRAM"] == "zed":
		return "Zed"
	}
	name := map[string]string{"Apple_Terminal": "Terminal", "ghostty": "Ghostty", "vscode": "VS Code",
		"WarpTerminal": "Warp"}[env["TERM_PROGRAM"]]
	if name == "" {
		name = env["TERM_PROGRAM"]
	}
	return strings.TrimSpace(name + " " + tty)
}

// Duration is a compact age: 45s, 12m, 4h51m, 2d03h.
func Duration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch s := int64(d / time.Second); {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	case s < 86400:
		return fmt.Sprintf("%dh%02dm", s/3600, s%3600/60)
	default:
		return fmt.Sprintf("%dd%02dh", s/86400, s%86400/3600)
	}
}

// Table writes the rows as aligned columns; a column no row fills is left
// out.
func Table(w io.Writer, rows []Row) error {
	cells := make([][]string, len(rows))
	for i, r := range rows {
		cells[i] = []string{r.Glyph, r.Title, r.Profile, r.Phrase, r.Age, r.Term}
	}
	width := make([]int, 6)
	for _, c := range cells {
		for j, v := range c {
			width[j] = max(width[j], utf8.RuneCountInString(v))
		}
	}
	var b strings.Builder
	for _, c := range cells {
		var line strings.Builder
		for j, v := range c {
			if width[j] == 0 {
				continue
			}
			if line.Len() > 0 {
				line.WriteString("  ")
			}
			line.WriteString(v + strings.Repeat(" ", width[j]-utf8.RuneCountInString(v)))
		}
		b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// lineStates are the states the line counts, in legend order; attention
// those that need the operator.
var (
	lineStates = []state.Name{state.Blocked, state.Error, state.Done, state.Working, state.Background}
	attention  = map[state.Name]bool{state.Blocked: true, state.Error: true, state.Done: true}
)

// Line is the claude-readout segment (REQ-UI-5), `beckon 2▲ 1◆ 5● 3◐`:
// the visible sessions counted by state, or idle when none needs the
// operator.
func Line(ss []state.Session, ascii bool, idle string) string {
	n := map[state.Name]int{}
	need := false
	for _, s := range ss {
		if Visible(s, false) {
			n[s.State]++
			need = need || attention[s.State]
		}
	}
	if !need {
		return idle
	}
	out := "beckon"
	for _, st := range lineStates {
		if n[st] > 0 {
			out += fmt.Sprintf(" %d%s", n[st], Glyph(st, ascii))
		}
	}
	return out
}

// clean makes session-derived text safe to print: control characters and
// invalid UTF-8 never reach the terminal, and in ASCII mode nothing beyond
// ASCII does either.
func clean(s string, ascii bool) string {
	s = strings.ToValidUTF8(s, "?")
	if ascii {
		s = strings.ReplaceAll(s, "…", "...")
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || r == '\r':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		case ascii && r > unicode.MaxASCII:
			return '?'
		}
		return r
	}, s)
}

func truncate(s string, n int, ascii bool) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	if ascii {
		return string([]rune(s)[:n-3]) + "..."
	}
	return string([]rune(s)[:n-1]) + "…"
}

func short(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

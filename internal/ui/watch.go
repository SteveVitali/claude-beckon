package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// Watch is the model behind `claude-beckon watch` (REQ-UI-4): status's rows,
// a selection, a filter and a message line. It is pure — keys in, actions
// and a screen out — so the command's loop only reads the terminal, writes
// the screen and carries out the actions. The selection follows its session
// across refreshes, not its position.

// KeyKind is a key the watch view acts on.
type KeyKind int

// Keys. Rune carries every printable character, including the command
// letters, which are text while the filter is being typed.
const (
	KeyRune KeyKind = iota
	KeyUp
	KeyDown
	KeyEnter
	KeyEsc
	KeyBackspace
	KeyInterrupt // ctrl-C
)

// Key is one key press.
type Key struct {
	Kind KeyKind
	Rune rune
}

// ParseKeys splits what one read from a raw terminal returned into keys.
// The arrows come as CSI or SS3 sequences; an ESC with nothing after it in
// the same read is the escape key. Sequences it does not know are dropped.
func ParseKeys(b []byte) []Key {
	var out []Key
	for len(b) > 0 {
		switch c := b[0]; {
		case c == 0x1b && len(b) >= 3 && (b[1] == '[' || b[1] == 'O'):
			n := 2
			for n < len(b) && (b[n] < 0x40 || b[n] > 0x7e) { // CSI parameters
				n++
			}
			if n < len(b) {
				switch b[n] {
				case 'A':
					out = append(out, Key{Kind: KeyUp})
				case 'B':
					out = append(out, Key{Kind: KeyDown})
				}
				n++
			}
			b = b[n:]
			continue
		case c == 0x1b && len(b) == 1:
			out = append(out, Key{Kind: KeyEsc})
		case c == 0x1b: // ESC + another key (alt-x): ignored
			b = b[1:]
		case c == '\r' || c == '\n':
			out = append(out, Key{Kind: KeyEnter})
		case c == 0x7f || c == 0x08:
			out = append(out, Key{Kind: KeyBackspace})
		case c == 0x03:
			out = append(out, Key{Kind: KeyInterrupt})
		case c >= 0x20:
			r, size := utf8.DecodeRune(b)
			if r != utf8.RuneError {
				out = append(out, Key{Kind: KeyRune, Rune: r})
			}
			b = b[size:]
			continue
		}
		if len(b) > 0 {
			b = b[1:]
		}
	}
	return out
}

// ActionKind is what a key asks the command to do.
type ActionKind int

// Actions.
const (
	ActNone ActionKind = iota
	ActFocus
	ActAttach
	ActMute
	ActSnooze
	ActQuit
)

// Action is a key's request; Session is the selected session.
type Action struct {
	Kind    ActionKind
	Session state.Session
}

// Watch holds the view's state.
type Watch struct {
	ASCII, Color bool
	// Footer is a line under the rows: why the state is computed, commands
	// waiting for the daemon.
	Footer string
	// Message is the last action's result, shown until the next key.
	Message string

	rows      []Row
	sel       string // the selected session's key
	filter    string
	filtering bool
}

// SetSessions replaces the rows (status's rows, REQ-UI-2) and keeps the
// selection on its session when it is still shown.
func (w *Watch) SetSessions(ss []state.Session, now time.Time) {
	w.rows = Rows(ss, false, w.ASCII, now)
	w.fix()
}

// shown are the rows the filter lets through.
func (w *Watch) shown() []Row {
	if w.filter == "" {
		return w.rows
	}
	f := strings.ToLower(w.filter)
	var out []Row
	for _, r := range w.rows {
		hay := strings.ToLower(strings.Join([]string{r.Title, r.Profile, r.Phrase, r.Term}, " "))
		if strings.Contains(hay, f) {
			out = append(out, r)
		}
	}
	return out
}

// index is the selected row's position among the shown, -1 for none.
func (w *Watch) index(rows []Row) int {
	for i, r := range rows {
		if r.Session.Key == w.sel {
			return i
		}
	}
	return -1
}

// fix moves the selection to the first shown row when its session is gone.
func (w *Watch) fix() {
	rows := w.shown()
	switch {
	case len(rows) == 0:
		w.sel = ""
	case w.index(rows) < 0:
		w.sel = rows[0].Session.Key
	}
}

// Selected is the selected session, if any.
func (w *Watch) Selected() (state.Session, bool) {
	rows := w.shown()
	if i := w.index(rows); i >= 0 {
		return rows[i].Session, true
	}
	return state.Session{}, false
}

func (w *Watch) move(d int) {
	rows := w.shown()
	if len(rows) == 0 {
		return
	}
	i := min(max(w.index(rows)+d, 0), len(rows)-1)
	w.sel = rows[i].Session.Key
}

// Key applies one key press (REQ-UI-4's keys): ↑↓ select, enter focus, a
// attach (background sessions), m mute 1 h, s snooze until the next change,
// / filter, q quit. While the filter is typed, letters are text; enter keeps
// it and esc clears it.
func (w *Watch) Key(k Key) Action {
	w.Message = ""
	switch k.Kind {
	case KeyInterrupt:
		return Action{Kind: ActQuit}
	case KeyUp:
		w.move(-1)
		return Action{}
	case KeyDown:
		w.move(1)
		return Action{}
	}
	if w.filtering {
		switch k.Kind {
		case KeyEnter:
			w.filtering = false
		case KeyEsc:
			w.filtering, w.filter = false, ""
		case KeyBackspace:
			if r := []rune(w.filter); len(r) > 0 {
				w.filter = string(r[:len(r)-1])
			}
		case KeyRune:
			w.filter += string(k.Rune)
		}
		w.fix()
		return Action{}
	}
	s, ok := w.Selected()
	switch {
	case k.Kind == KeyEsc && w.filter != "":
		w.filter = ""
		w.fix()
	case k.Kind == KeyRune && k.Rune == 'q':
		return Action{Kind: ActQuit}
	case k.Kind == KeyRune && k.Rune == '/':
		w.filtering = true
	case !ok && (k.Kind == KeyEnter || k.Kind == KeyRune && strings.ContainsRune("ams", k.Rune)):
		w.Message = "no session selected"
	case k.Kind == KeyEnter:
		return Action{Kind: ActFocus, Session: s}
	case k.Kind == KeyRune && k.Rune == 'a' && s.Kind != agent.Background:
		w.Message = "a attaches to a background session; enter focuses this one"
	case k.Kind == KeyRune && k.Rune == 'a':
		return Action{Kind: ActAttach, Session: s}
	case k.Kind == KeyRune && k.Rune == 'm':
		return Action{Kind: ActMute, Session: s}
	case k.Kind == KeyRune && k.Rune == 's':
		return Action{Kind: ActSnooze, Session: s}
	}
	return Action{}
}

// help is the key line.
func (w *Watch) help() string {
	if w.filtering {
		return "filter: " + w.filter + "_   (enter keep · esc clear)"
	}
	h := "↑↓ select · enter focus · a attach · m mute 1h · s snooze · / filter · q quit"
	if w.ASCII {
		h = "up/down select - enter focus - a attach - m mute 1h - s snooze - / filter - q quit"
	}
	if w.filter != "" {
		h = "[" + w.filter + "]  " + h
	}
	return h
}

// View is the screen: a title line, the rows (scrolled to keep the
// selection in sight), the footer, the message and the key line, each cut
// to width columns.
func (w *Watch) View(width, height int, now time.Time) string {
	rows := w.shown()
	title := fmt.Sprintf("claude-beckon watch · %s · %s", plural(len(rows), "session"), now.Format("15:04:05"))
	if w.ASCII {
		title = strings.ReplaceAll(title, "·", "-")
	}
	lines := []string{title, ""}
	tail := []string{}
	if w.Footer != "" {
		tail = append(tail, w.Footer)
	}
	tail = append(tail, w.Message, w.help())
	room := max(height-len(lines)-len(tail)-1, 1)
	var b strings.Builder
	if len(rows) == 0 {
		msg := "no live sessions"
		if len(w.rows) > 0 {
			msg = "no session matches the filter"
		}
		lines = append(lines, msg)
	} else {
		Table(&b, rows)
		body := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
		sel := max(w.index(rows), 0)
		top := min(max(sel-room+1, 0), max(len(body)-room, 0))
		for i := top; i < len(body) && i < top+room; i++ {
			mark := "  "
			if i == sel {
				mark = "▸ "
				if w.ASCII {
					mark = "> "
				}
			}
			line := cut(mark+body[i], width)
			if i == sel && w.Color {
				line = "\x1b[7m" + line + "\x1b[0m"
			}
			lines = append(lines, line)
		}
	}
	lines = append(lines, "")
	for _, t := range tail { // the footer and message may hold session text
		lines = append(lines, cut(clean(t, w.ASCII), width))
	}
	for i := range lines[:2] {
		lines[i] = cut(lines[i], width)
	}
	return strings.Join(lines, "\n")
}

// cut keeps the first n runes of s.
func cut(s string, n int) string {
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

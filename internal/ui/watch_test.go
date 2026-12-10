package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

func keys(s string) []Key { return ParseKeys([]byte(s)) }

func newWatch(ss []state.Session) *Watch {
	w := &Watch{}
	w.SetSessions(ss, now)
	return w
}

func selected(t *testing.T, w *Watch) string {
	t.Helper()
	s, ok := w.Selected()
	if !ok {
		return ""
	}
	return s.Key
}

// What a raw terminal sends becomes keys: arrows in CSI and SS3 form,
// enter as CR or LF, a lone ESC, backspace, ctrl-C, UTF-8 text; unknown
// sequences and alt-chords are dropped.
func TestParseKeys(t *testing.T) {
	got := ParseKeys([]byte("\x1b[A\x1bOB\r\n\x7f\x03q/é\x1b[1;5C\x1bx"))
	want := []Key{{Kind: KeyUp}, {Kind: KeyDown}, {Kind: KeyEnter}, {Kind: KeyEnter}, {Kind: KeyBackspace},
		{Kind: KeyInterrupt}, {Kind: KeyRune, Rune: 'q'}, {Kind: KeyRune, Rune: '/'}, {Kind: KeyRune, Rune: 'é'}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if got := ParseKeys([]byte{0x1b}); !slices.Equal(got, []Key{{Kind: KeyEsc}}) {
		t.Errorf("lone ESC: %v", got)
	}
}

// REQ-UI-4: ↑↓ move the selection through status's rows in the legend
// order, stopping at the ends, and the selection follows its session when
// the rows change under it.
func TestWatchSelection(t *testing.T) {
	w := newWatch(everyState())
	if got := selected(t, w); got != "k-block" {
		t.Fatalf("first selection %q, want the blocked row", got)
	}
	for _, k := range keys("\x1b[A") {
		w.Key(k)
	}
	if got := selected(t, w); got != "k-block" {
		t.Errorf("up at the top moved to %q", got)
	}
	for _, k := range keys("\x1b[B\x1b[B") {
		w.Key(k)
	}
	if got := selected(t, w); got != "k-done" {
		t.Fatalf("down twice: %q, want k-done", got)
	}
	ss := everyState()
	ss = slices.DeleteFunc(ss, func(s state.Session) bool { return s.Key == "k-block" })
	w.SetSessions(ss, now)
	if got := selected(t, w); got != "k-done" {
		t.Errorf("after a refresh that removed a row above: %q, want k-done", got)
	}
	w.SetSessions(slices.DeleteFunc(ss, func(s state.Session) bool { return s.Key == "k-done" }), now)
	if got := selected(t, w); got != "k-err" {
		t.Errorf("selected session gone: %q, want the first row", got)
	}
	for range 10 {
		w.Key(Key{Kind: KeyDown})
	}
	if got := selected(t, w); got != "k-idle" {
		t.Errorf("down past the end: %q, want the last row", got)
	}
}

// REQ-UI-4's keys ask for their action on the selected session: enter
// focus, a attach (background sessions only), m mute, s snooze, q and
// ctrl-C quit; with no session, nothing is asked.
func TestWatchKeys(t *testing.T) {
	bg := state.Session{Key: "k-job", Kind: agent.Background, Job: "5d705e9a", State: state.Working, Since: ago(time.Minute)}
	w := newWatch(append(everyState(), bg))
	for _, c := range []struct {
		key  Key
		want ActionKind
	}{
		{Key{Kind: KeyEnter}, ActFocus},
		{Key{Kind: KeyRune, Rune: 'm'}, ActMute},
		{Key{Kind: KeyRune, Rune: 's'}, ActSnooze},
		{Key{Kind: KeyRune, Rune: 'a'}, ActNone}, // the blocked row is interactive
		{Key{Kind: KeyRune, Rune: 'x'}, ActNone},
		{Key{Kind: KeyRune, Rune: 'q'}, ActQuit},
		{Key{Kind: KeyInterrupt}, ActQuit},
	} {
		a := w.Key(c.key)
		if a.Kind != c.want || c.want != ActNone && c.want != ActQuit && a.Session.Key != "k-block" {
			t.Errorf("%+v: %v on %q, want %v on k-block", c.key, a.Kind, a.Session.Key, c.want)
		}
	}
	w.Key(Key{Kind: KeyRune, Rune: 'a'})
	if !strings.Contains(w.Message, "background") {
		t.Errorf("a on an interactive session says %q", w.Message)
	}
	w.Key(Key{Kind: KeyDown}) // the message goes with the next key
	if w.Message != "" {
		t.Errorf("message kept: %q", w.Message)
	}
	for selected(t, w) != "k-job" {
		w.Key(Key{Kind: KeyDown})
	}
	if a := w.Key(Key{Kind: KeyRune, Rune: 'a'}); a.Kind != ActAttach || a.Session.Key != "k-job" {
		t.Errorf("a on a background session: %+v", a)
	}
	empty := newWatch(nil)
	for _, k := range keys("\rams") {
		if a := empty.Key(k); a.Kind != ActNone {
			t.Errorf("%+v with no session: %v", k, a.Kind)
		}
	}
	if empty.Message != "no session selected" {
		t.Errorf("message %q", empty.Message)
	}
}

// `/` filters the rows on title, profile, phrase and terminal; while it is
// typed the command letters are text; enter keeps it, esc clears it.
func TestWatchFilter(t *testing.T) {
	w := newWatch(everyState())
	for _, k := range keys("/epiQ\x7fsq") {
		if a := w.Key(k); a.Kind != ActNone {
			t.Fatalf("%+v while filtering: %v", k, a.Kind)
		}
	}
	shown := func() []string {
		var out []string
		for _, r := range w.shown() {
			out = append(out, r.Session.Key)
		}
		return out
	}
	if got := shown(); w.filter != "episq" || len(got) != 0 {
		t.Fatalf("filter %q shows %v; want \"episq\" (q is text here) matching nothing", w.filter, got)
	}
	w.Key(Key{Kind: KeyBackspace})
	w.Key(Key{Kind: KeyBackspace})
	w.Key(Key{Kind: KeyEnter})
	if got := shown(); w.filter != "epi" || !slices.Equal(got, []string{"k-block", "k-work", "k-bg"}) {
		t.Fatalf("filter %q shows %v", w.filter, got)
	}
	if !strings.Contains(w.View(100, 20, now), "[epi]") {
		t.Error("the kept filter is not shown")
	}
	if a := w.Key(Key{Kind: KeyRune, Rune: 'm'}); a.Kind != ActMute {
		t.Errorf("m after the filter is kept: %v", a.Kind)
	}
	for _, k := range keys("/zz\r") {
		w.Key(k)
	}
	if _, ok := w.Selected(); ok || !strings.Contains(w.View(100, 20, now), "no session matches the filter") {
		t.Error("a filter that matches nothing still selects or does not say so")
	}
	w.Key(Key{Kind: KeyEsc})
	if len(shown()) != 6 || selected(t, w) != "k-block" {
		t.Errorf("esc did not clear the filter: %v", shown())
	}
	for _, k := range keys("/inf\x1b") { // esc while typing drops what was typed
		w.Key(k)
	}
	if w.filter != "" || w.filtering || len(shown()) != 6 {
		t.Errorf("esc while typing: filter %q, filtering %v, %d rows", w.filter, w.filtering, len(shown()))
	}
}

// The screen: title, status's rows with the selection marked (reverse video
// with colour), the footer, the message and the key line, cut to the
// width; it scrolls to keep the selection in sight. `background` reads as
// in progress (REQ-PR-4), and ASCII mode is pure ASCII (REQ-UI-1).
func TestWatchView(t *testing.T) {
	w := newWatch(everyState())
	w.Footer = "(daemon not running: computed from the spool and the session registry)"
	got := w.View(200, 24, now)
	want := "" +
		"claude-beckon watch · 6 sessions · 12:00:00\n" +
		"\n" +
		"▸ ▲  infra    [episteme]  blocked: permission · rm -rf build    45s    Terminal ttys004\n" +
		"  ✖  nightly              error: rate_limit                     12m    bg 5d705e9a\n" +
		"  ◆  docs                 finished · 5h02m                      5m     Zed\n" +
		"  ●  api      [episteme]  working · Bash: make test · 2 agents  1m     iTerm2 w1t2p0\n" +
		"  ◐  drive    [episteme]  1 shell running                       4h51m  iTerm2 w1t0p13\n" +
		"  ○  notes    [default]   idle                                  3h00m  iTerm2 w0t1p0\n" +
		"\n" +
		"(daemon not running: computed from the spool and the session registry)\n" +
		"\n" +
		"↑↓ select · enter focus · a attach · m mute 1h · s snooze · / filter · q quit"
	if got != want {
		t.Errorf("view:\n%s\nwant:\n%s", got, want)
	}
	w.Color = true
	if !strings.Contains(w.View(200, 24, now), "\x1b[7m▸ ▲  infra") {
		t.Error("colour: the selected row is not in reverse video")
	}
	w = &Watch{ASCII: true}
	w.SetSessions(everyState(), now)
	got = w.View(30, 24, now)
	for i := 0; i < len(got); i++ {
		if got[i] > 0x7f {
			t.Fatalf("ASCII view holds byte %#x:\n%s", got[i], got)
		}
	}
	for _, l := range strings.Split(got, "\n") {
		if len(l) > 30 {
			t.Errorf("line wider than 30: %q", l)
		}
	}
	if !strings.Contains(got, "> !  infra") {
		t.Errorf("ASCII selection marker:\n%s", got)
	}
	// Six rows in a 7-line screen: the selection scrolls into sight.
	w = newWatch(everyState())
	for range 5 {
		w.Key(Key{Kind: KeyDown})
	}
	got = w.View(200, 7, now)
	if !strings.Contains(got, "▸ ○  notes") || strings.Contains(got, "infra") {
		t.Errorf("scrolled view:\n%s", got)
	}
	// The message and footer carry session names: cleaned like the rows.
	w = &Watch{ASCII: true, Message: "focusing evil\x1b[2Jname…", Footer: "x\x07y"}
	got = w.View(80, 24, now)
	if strings.ContainsAny(got, "\x1b\x07") || !strings.Contains(got, "focusing evil[2Jname...") || !strings.Contains(got, "\nxy\n") {
		t.Errorf("uncleaned message or footer: %q", got)
	}
	if !strings.Contains(newWatch(nil).View(80, 24, now), "no live sessions") {
		t.Error("empty view")
	}
}

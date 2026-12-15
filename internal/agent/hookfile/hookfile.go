// Package hookfile edits an agent's hook file: a JSON object whose "hooks"
// key maps each event to matcher groups of handlers — the shape Claude Code's
// settings.json, Codex's hooks.json and Devin's config.json share. It adds and
// removes beckon's handlers byte-preservingly: every byte outside them is kept,
// so other keys, other events and other programs' handlers come out exactly as
// they went in, and an install followed by an uninstall restores the file
// (REQ-A-9, REQ-CL-1, REQ-CL-9). Each adapter supplies a Spec (ADR-034).
package hookfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/fileedit"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// Event is one event the adapter registers, with its matcher ("" for none).
type Event struct{ Name, Matcher string }

// Spec is what one adapter's hook file needs.
type Spec struct {
	// Program names the agent in messages ("Claude Code").
	Program string
	// Events are the events install registers, in the order it writes them.
	Events []Event
	// Handler is the handler JSON install writes for executable exe.
	Handler func(exe string) string
	// Owns reports a handler beckon owns for exe; nothing else is ever
	// edited or removed.
	Owns func(raw, exe string) bool
	// Other returns the executable of a handler that runs some other copy of
	// beckon's hook, and whether it is named claude-beckon: reported, never
	// touched. nil reports none.
	Other func(raw, exe string) (string, bool)
	// DisabledKey is the top-level key whose true switches the agent's hooks
	// off ("" for none).
	DisabledKey string
}

const keyHooks = "hooks"

// group is the matcher group install writes for one event.
func (s Spec) group(ev Event, exe string) string {
	if ev.Matcher == "" {
		return fmt.Sprintf(`{"hooks": [%s]}`, s.Handler(exe))
	}
	return fmt.Sprintf(`{"matcher": %s, "hooks": [%s]}`, Quote(ev.Matcher), s.Handler(exe))
}

func (s Spec) other(raw, exe string) (string, bool) {
	if s.Other == nil {
		return "", false
	}
	return s.Other(raw, exe)
}

// Quote is s as a JSON string.
func Quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func sameJSON(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

// doc is a settings file's text with its hooks object outlined.
type doc struct {
	text      string
	hooks     string // the hooks object's text; "{}" when absent
	has       bool   // the file has a hooks key
	docLayout fileedit.Layout
	unit      string // one indentation level; "" for a compact file
}

func (s Spec) parse(src []byte) (doc, error) {
	d := doc{text: string(src)}
	if strings.TrimSpace(d.text) == "" {
		// An empty file is what a program that created settings.json and
		// never wrote it leaves behind: the empty object it was meant to be.
		d.text = "{}\n"
	}
	if !json.Valid([]byte(d.text)) {
		return d, fmt.Errorf("it is not valid JSON, so %s cannot read it either; fix it and run init again", s.Program)
	}
	if _, err := fileedit.Keys(d.text); err != nil {
		return d, fmt.Errorf("it is not a JSON object (%v)", err)
	}
	hooks, has, err := fileedit.Get(d.text, keyHooks)
	if err != nil {
		return d, err
	}
	d.hooks, d.has = "{}", has
	if has {
		if _, err := fileedit.Keys(hooks); err != nil {
			return d, fmt.Errorf("its %q value is not an object", keyHooks)
		}
		d.hooks = hooks
	}
	d.docLayout = fileedit.LayoutOf(d.text, "", "  ")
	if d.docLayout.Pretty {
		d.unit = d.docLayout.Indent
	}
	return d, nil
}

// event is one event's array text; "[]" when the event is absent.
func (d doc) event(name string) (string, bool, error) {
	raw, ok, err := fileedit.Get(d.hooks, name)
	if err != nil || !ok {
		return "[]", ok, err
	}
	if _, err := fileedit.Elements(raw); err != nil {
		return "", true, fmt.Errorf("its hooks.%s value is not an array", name)
	}
	return raw, true, nil
}

// stripOurs removes beckon's handlers from one event's array, splicing so
// that every other byte survives: a group left with no handler is removed, a
// group that keeps other handlers loses only beckon's. ours counts beckon's
// handlers; exact reports exactly one, alone in a group that is exactly what
// init writes for ev.
func (s Spec) stripOurs(arr string, ev Event, exe string) (out string, ours int, exact bool, err error) {
	groups, err := fileedit.Elements(arr)
	if err != nil {
		return "", 0, false, err
	}
	exactGroups := 0
	for i := len(groups) - 1; i >= 0; i-- {
		g := groups[i]
		hs, ok, _ := fileedit.Get(g, keyHooks)
		if !ok {
			continue
		}
		handlers, err := fileedit.Elements(hs)
		if err != nil {
			continue
		}
		var mine []int
		for j, h := range handlers {
			if s.Owns(h, exe) {
				mine = append(mine, j)
			}
		}
		if len(mine) == 0 {
			continue
		}
		ours += len(mine)
		if len(mine) == len(handlers) {
			if len(mine) == 1 && ev.Name != "" && sameJSON(g, s.group(ev, exe)) {
				exactGroups++
			}
			if arr, err = fileedit.Remove(arr, i); err != nil {
				return "", 0, false, err
			}
			continue
		}
		for j := len(mine) - 1; j >= 0; j-- {
			if hs, err = fileedit.Remove(hs, mine[j]); err != nil {
				return "", 0, false, err
			}
		}
		if g, err = fileedit.Set(g, keyHooks, hs, fileedit.Layout{}); err == nil {
			arr, err = fileedit.ReplaceElement(arr, i, g)
		}
		if err != nil {
			return "", 0, false, err
		}
	}
	return arr, ours, ours == 1 && exactGroups == 1, nil
}

// Edit adds (install) or removes beckon's handlers for exe, touching
// nothing else: every byte outside beckon's own handlers is kept, so other
// keys, other events and other programs' handlers come out exactly as they
// went in, and init followed by uninstall restores the file (REQ-A-9,
// REQ-CL-1, REQ-CL-9). What beckon adds is laid out in the file's own style.
func (s Spec) Edit(src []byte, exe string, install, force bool) (agent.HookEdit, error) {
	var e agent.HookEdit
	if !filepath.IsAbs(exe) {
		return e, fmt.Errorf("the hook executable %q is not an absolute path", exe)
	}
	d, err := s.parse(src)
	if err != nil {
		return e, err
	}
	hooks := d.hooks
	hl := fileedit.LayoutOf(hooks, d.docLayout.Indent, d.unit)
	unit := d.unit
	if !hl.Pretty {
		unit = ""
	}

	keys, _ := fileedit.Keys(d.hooks)
	for _, k := range keys {
		if s.isEvent(k) {
			continue
		}
		arr, _, err := d.event(k)
		if err != nil {
			continue // not an array: not beckon's to repair
		}
		out, ours, _, err := s.stripOurs(arr, Event{}, exe)
		if err != nil {
			return e, err
		}
		if ours > 0 {
			if hooks, err = setEvent(hooks, k, out, hl); err != nil {
				return e, err
			}
			e.Removed = append(e.Removed, k)
		}
	}
	for _, ev := range s.Events {
		arr, _, err := d.event(ev.Name)
		if err != nil && !install {
			continue // a value that is not an array holds no beckon handler
		}
		if err != nil {
			return e, err
		}
		out, ours, exact, err := s.stripOurs(arr, ev, exe)
		if err != nil {
			return e, err
		}
		switch {
		case install && exact && !force:
			continue
		case install:
			al := fileedit.ArrayLayoutOf(out, hl.Indent, unit)
			au := unit
			if !al.Pretty {
				au = ""
			}
			g, err := fileedit.Render(s.group(ev, exe), al.Indent, au)
			if err == nil {
				out, err = fileedit.Append(out, g, al)
			}
			if err != nil {
				return e, err
			}
			if ours > 0 {
				e.Updated = append(e.Updated, ev.Name)
			} else {
				e.Added = append(e.Added, ev.Name)
			}
		case ours == 0:
			continue
		default:
			e.Removed = append(e.Removed, ev.Name)
		}
		if hooks, err = setEvent(hooks, ev.Name, out, hl); err != nil {
			return e, err
		}
	}
	if !e.Changed() {
		e.Out = src
		return e, nil
	}

	out := d.text
	if k, _ := fileedit.Keys(hooks); len(k) == 0 && !install {
		out, _, err = fileedit.Delete(out, keyHooks)
	} else {
		out, err = fileedit.Set(out, keyHooks, hooks, d.docLayout)
	}
	if err != nil {
		return e, err
	}
	if err := s.Verify(d.text, out, exe, install); err != nil {
		return e, fmt.Errorf("the edit did not read back as intended (%v), so nothing was written", err)
	}
	e.Out = []byte(out)
	return e, nil
}

// setEvent writes one event's array back, removing the event when beckon's
// removal left it empty.
func setEvent(hooks, name, arr string, hl fileedit.Layout) (string, error) {
	if elems, err := fileedit.Elements(arr); err == nil && len(elems) == 0 {
		out, _, err := fileedit.Delete(hooks, name)
		return out, err
	}
	return fileedit.Set(hooks, name, arr, hl)
}

func (s Spec) isEvent(name string) bool {
	return slices.ContainsFunc(s.Events, func(ev Event) bool { return ev.Name == name })
}

// Verify reads an edit back the way the agent will and checks what it
// promised: beckon's handlers all in place (or all gone), every other
// top-level key byte-identical, and every handler that is not beckon's still
// there.
func (s Spec) Verify(before, after, exe string, install bool) error {
	if !json.Valid([]byte(after)) {
		return errors.New("the result is not valid JSON")
	}
	was, err := fileedit.Keys(before)
	if err != nil {
		return err
	}
	for _, k := range was {
		if k == keyHooks {
			continue
		}
		b, _, _ := fileedit.Get(before, k)
		a, ok, _ := fileedit.Get(after, k)
		if !ok || a != b {
			return fmt.Errorf("%q changed", k)
		}
	}
	now, _ := fileedit.Keys(after)
	if len(now) > len(was)+1 {
		return errors.New("keys appeared that were not there before")
	}
	st, err := s.Inspect([]byte(after), exe)
	if err != nil {
		return err
	}
	if install && !st.Complete() || !install && !st.Empty() {
		return errors.New("beckon's handlers did not come out as intended")
	}
	fb, err := s.Foreign([]byte(before), exe)
	if err != nil {
		return err
	}
	fa, err := s.Foreign([]byte(after), exe)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(fb, fa) {
		return errors.New("a handler that is not beckon's changed")
	}
	return nil
}

// Foreign lists, per event, every handler (and every group without a
// handler list) that is not beckon's, compacted.
func (s Spec) Foreign(src []byte, exe string) (map[string][]string, error) {
	d, err := s.parse(src)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	keys, _ := fileedit.Keys(d.hooks)
	for _, k := range keys {
		arr, _, err := d.event(k)
		groups, _ := fileedit.Elements(arr)
		if err != nil {
			raw, _, _ := fileedit.Get(d.hooks, k)
			out[k] = append(out[k], compact(raw))
			continue
		}
		for _, g := range groups {
			hs, ok, _ := fileedit.Get(g, keyHooks)
			elems, err := fileedit.Elements(hs)
			if !ok || err != nil {
				out[k] = append(out[k], compact(g))
				continue
			}
			matcher, _, _ := fileedit.Get(g, "matcher")
			for _, h := range elems {
				if !s.Owns(h, exe) {
					out[k] = append(out[k], compact(matcher)+" "+compact(h))
				}
			}
		}
	}
	return out, nil
}

func compact(s string) string {
	var b bytes.Buffer
	if json.Compact(&b, []byte(s)) != nil {
		return s
	}
	return b.String()
}

// Inspect reports which of beckon's handlers for exe a hook file holds, for
// doctor and for init's report.
func (s Spec) Inspect(src []byte, exe string) (agent.HookState, error) {
	var st agent.HookState
	d, err := s.parse(src)
	if err != nil {
		return st, err
	}
	if v, ok, _ := fileedit.Get(d.text, s.DisabledKey); s.DisabledKey != "" && ok && strings.TrimSpace(v) == "true" {
		st.Disabled = true
	}
	keys, _ := fileedit.Keys(d.hooks)
	for _, k := range keys {
		arr, _, err := d.event(k)
		if err != nil {
			continue
		}
		groups, _ := fileedit.Elements(arr)
		for _, g := range groups {
			hs, _, _ := fileedit.Get(g, keyHooks)
			elems, _ := fileedit.Elements(hs)
			for _, h := range elems {
				if p, ok := s.other(h, exe); ok && !slices.Contains(st.Others, p) {
					st.Others = append(st.Others, p)
				}
			}
		}
		if s.isEvent(k) {
			continue
		}
		if _, ours, _, _ := s.stripOurs(arr, Event{}, exe); ours > 0 {
			st.Extra = append(st.Extra, k)
		}
	}
	for _, ev := range s.Events {
		arr, _, err := d.event(ev.Name)
		if err != nil {
			st.Missing = append(st.Missing, ev.Name)
			continue
		}
		_, ours, exact, _ := s.stripOurs(arr, ev, exe)
		switch {
		case exact:
			st.Installed = append(st.Installed, ev.Name)
		case ours == 0:
			st.Missing = append(st.Missing, ev.Name)
		default:
			st.Differs = append(st.Differs, ev.Name)
		}
	}
	return st, nil
}

// ShellCommand is the handler command for an agent that runs handlers through
// a shell (Codex, Devin): exe quoted for sh, then `hook --agent <id>` (spec
// §4.1 v1.2 note, REQ-AG-3, REQ-AG-4).
func ShellCommand(exe, agentID string) string {
	return shellQuote(exe) + " hook --agent " + agentID
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// ShellHandler is the handler JSON for ShellCommand with an outer timeout in
// seconds.
func ShellHandler(exe, agentID string, timeout int) string {
	return fmt.Sprintf(`{"type": "command", "command": %s, "timeout": %d}`, Quote(ShellCommand(exe, agentID)), timeout)
}

type shellHandler struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func decodeShell(raw string) (string, bool) {
	var h shellHandler
	if !strings.HasPrefix(strings.TrimSpace(raw), "{") || json.Unmarshal([]byte(raw), &h) != nil || len(h.Args) > 0 {
		return "", false
	}
	return h.Command, true
}

// OwnsShell recognises beckon's ShellCommand handler for agentID and exe,
// exactly.
func OwnsShell(agentID string) func(raw, exe string) bool {
	return func(raw, exe string) bool {
		c, ok := decodeShell(raw)
		return ok && c == ShellCommand(exe, agentID)
	}
}

// OtherShell recognises a ShellCommand handler for agentID that runs another
// executable than exe.
func OtherShell(agentID string) func(raw, exe string) (string, bool) {
	suffix := " hook --agent " + agentID
	return func(raw, exe string) (string, bool) {
		c, ok := decodeShell(raw)
		if !ok || !strings.HasSuffix(c, suffix) {
			return "", false
		}
		p, ok := shellUnquote(strings.TrimSuffix(c, suffix))
		if !ok || p == exe {
			return "", false
		}
		return p, filepath.Base(p) == "claude-beckon"
	}
}

// shellUnquote reverses shellQuote; it accepts nothing else.
func shellUnquote(q string) (string, bool) {
	if len(q) < 2 || q[0] != '\'' || q[len(q)-1] != '\'' {
		return "", false
	}
	s := strings.ReplaceAll(q[1:len(q)-1], `'\''`, "\x00")
	if strings.Contains(s, "'") {
		return "", false
	}
	return strings.ReplaceAll(s, "\x00", "'"), true
}

// Apply installs (install) or removes beckon's handlers for exe in file,
// resolving a symlinked file to its real path and backing the original up
// once (REQ-A-8). A missing file is created on install and left alone on
// removal.
func (s Spec) Apply(file, exe string, install bool) error {
	t, err := fileedit.Resolve(file)
	if err != nil {
		return err
	}
	if !t.Exists && !install {
		return nil
	}
	_, err = fileedit.Edit(t, fileedit.Options{BackupSuffix: paths.BackupSuffix},
		func(src []byte, _ bool) ([]byte, bool, error) {
			e, err := s.Edit(src, exe, install, false)
			return e.Out, e.Changed(), err
		})
	return err
}

// Present reports whether every beckon handler for exe is in place in file.
func (s Spec) Present(file, exe string) (bool, error) {
	t, err := fileedit.Resolve(file)
	if err != nil || !t.Exists {
		return false, err
	}
	src, err := os.ReadFile(t.Real)
	if err != nil {
		return false, err
	}
	st, err := s.Inspect(src, exe)
	return err == nil && st.Complete(), err
}

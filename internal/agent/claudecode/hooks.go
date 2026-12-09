package claudecode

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

// SettingsFile is the file in a config dir that holds Claude Code's hooks.
const SettingsFile = "settings.json"

// HookTimeout is each handler's outer guard in seconds; the hook's own
// deadline is 50 ms (REQ-CL-1, REQ-A-23).
const HookTimeout = 5

// ToolMatcher is the PreToolUse / PostToolUse / PostToolUseFailure matcher
// (REQ-CL-1): the tools the state engine tells states apart by.
const ToolMatcher = "AskUserQuestion|ExitPlanMode|Bash|Agent"

// HookArg is the argument that marks a handler as beckon's hook (Appendix D:
// <abs path>/claude-beckon + args ["hook"]).
const HookArg = "hook"

// binaryName is beckon's executable name, for recognising a handler that
// looks like beckon's but runs another copy of it.
const binaryName = "claude-beckon"

// HookEvent is one event init registers, with its matcher ("" for none).
type HookEvent struct{ Name, Matcher string }

// HookEvents are the events init registers, in the order it writes them
// (REQ-CL-1).
var HookEvents = []HookEvent{
	{"SessionStart", ""},
	{"UserPromptSubmit", ""},
	{"PreToolUse", ToolMatcher},
	{"PostToolUse", ToolMatcher},
	{"PostToolUseFailure", ToolMatcher},
	{"PermissionRequest", ""},
	{"Notification", ""},
	{"SubagentStart", ""},
	{"SubagentStop", ""},
	{"Stop", ""},
	{"StopFailure", ""},
	{"SessionEnd", ""},
}

// The settings keys this file reads.
const (
	keyHooks    = "hooks"
	keyDisabled = "disableAllHooks"
)

// HookFile is <dir>/settings.json.
func (*Adapter) HookFile(dir string) string { return filepath.Join(dir, SettingsFile) }

// HandlerJSON is the handler init writes for executable exe: exec form,
// synchronous (`async` omitted), with the outer timeout (§4.1, REQ-A-23).
func HandlerJSON(exe string) string {
	return fmt.Sprintf(`{"type": "command", "command": %s, "args": [%q], "timeout": %d}`,
		quote(exe), HookArg, HookTimeout)
}

// groupJSON is the matcher group init writes for one event.
func groupJSON(ev HookEvent, exe string) string {
	if ev.Matcher == "" {
		return fmt.Sprintf(`{"hooks": [%s]}`, HandlerJSON(exe))
	}
	return fmt.Sprintf(`{"matcher": %s, "hooks": [%s]}`, quote(ev.Matcher), HandlerJSON(exe))
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// handler is the part of a handler that identifies it.
type handler struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func decodeHandler(raw string) (handler, bool) {
	var h handler
	if !strings.HasPrefix(strings.TrimSpace(raw), "{") || json.Unmarshal([]byte(raw), &h) != nil {
		return handler{}, false
	}
	return h, true
}

// isOurs reports a handler beckon owns: exactly this executable with exactly
// the hook argument (REQ-A-9). Nothing else is ever edited or removed.
func isOurs(raw, exe string) bool {
	h, ok := decodeHandler(raw)
	return ok && h.Command == exe && slices.Equal(h.Args, []string{HookArg})
}

// otherBeckon returns the executable of a handler that runs some other copy
// of claude-beckon's hook — reported, never touched.
func otherBeckon(raw, exe string) (string, bool) {
	h, ok := decodeHandler(raw)
	if !ok || h.Command == exe || !slices.Equal(h.Args, []string{HookArg}) {
		return "", false
	}
	return h.Command, filepath.Base(h.Command) == binaryName
}

func sameJSON(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

// settingsDoc is a settings file's text with its hooks object outlined.
type settingsDoc struct {
	text      string
	hooks     string // the hooks object's text; "{}" when absent
	has       bool   // the file has a hooks key
	docLayout fileedit.Layout
	unit      string // one indentation level; "" for a compact file
}

func parseSettings(src []byte) (settingsDoc, error) {
	d := settingsDoc{text: string(src)}
	if strings.TrimSpace(d.text) == "" {
		// An empty file is what a program that created settings.json and
		// never wrote it leaves behind: the empty object it was meant to be.
		d.text = "{}\n"
	}
	if !json.Valid([]byte(d.text)) {
		return d, errors.New("it is not valid JSON, so Claude Code cannot read it either; fix it and run init again")
	}
	if _, err := fileedit.Keys(d.text); err != nil {
		return d, fmt.Errorf("it is not a settings object (%v)", err)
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
func (d settingsDoc) event(name string) (string, bool, error) {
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
func stripOurs(arr string, ev HookEvent, exe string) (out string, ours int, exact bool, err error) {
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
			if isOurs(h, exe) {
				mine = append(mine, j)
			}
		}
		if len(mine) == 0 {
			continue
		}
		ours += len(mine)
		if len(mine) == len(handlers) {
			if len(mine) == 1 && ev.Name != "" && sameJSON(g, groupJSON(ev, exe)) {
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

// EditHooks adds (install) or removes beckon's handlers for exe, touching
// nothing else: every byte outside beckon's own handlers is kept, so other
// keys, other events and other programs' handlers come out exactly as they
// went in, and init followed by uninstall restores the file (REQ-A-9,
// REQ-CL-1, REQ-CL-9). What beckon adds is laid out in the file's own style.
func (*Adapter) EditHooks(src []byte, exe string, install, force bool) (agent.HookEdit, error) {
	var e agent.HookEdit
	if !filepath.IsAbs(exe) {
		return e, fmt.Errorf("the hook executable %q is not an absolute path", exe)
	}
	d, err := parseSettings(src)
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
		if isEvent(k) {
			continue
		}
		arr, _, err := d.event(k)
		if err != nil {
			continue // not an array: not beckon's to repair
		}
		out, ours, _, err := stripOurs(arr, HookEvent{}, exe)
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
	for _, ev := range HookEvents {
		arr, _, err := d.event(ev.Name)
		if err != nil && !install {
			continue // a value that is not an array holds no beckon handler
		}
		if err != nil {
			return e, err
		}
		out, ours, exact, err := stripOurs(arr, ev, exe)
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
			g, err := fileedit.Render(groupJSON(ev, exe), al.Indent, au)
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
	if err := verifyEdit(d.text, out, exe, install); err != nil {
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

func isEvent(name string) bool {
	return slices.ContainsFunc(HookEvents, func(ev HookEvent) bool { return ev.Name == name })
}

// verifyEdit reads an edit back the way Claude Code will and checks what it
// promised: beckon's handlers all in place (or all gone), every other
// top-level key byte-identical, and every handler that is not beckon's still
// there.
func verifyEdit(before, after, exe string, install bool) error {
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
	st, err := inspect([]byte(after), exe)
	if err != nil {
		return err
	}
	if install && !st.Complete() || !install && !st.Empty() {
		return errors.New("beckon's handlers did not come out as intended")
	}
	fb, err := foreign([]byte(before), exe)
	if err != nil {
		return err
	}
	fa, err := foreign([]byte(after), exe)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(fb, fa) {
		return errors.New("a handler that is not beckon's changed")
	}
	return nil
}

// foreign lists, per event, every handler (and every group without a
// handler list) that is not beckon's, compacted.
func foreign(src []byte, exe string) (map[string][]string, error) {
	d, err := parseSettings(src)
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
				if !isOurs(h, exe) {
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

// InspectHooks reports which of beckon's handlers for exe a settings file
// holds, for doctor and for init's report.
func (*Adapter) InspectHooks(src []byte, exe string) (agent.HookState, error) {
	return inspect(src, exe)
}

func inspect(src []byte, exe string) (agent.HookState, error) {
	var st agent.HookState
	d, err := parseSettings(src)
	if err != nil {
		return st, err
	}
	if v, ok, _ := fileedit.Get(d.text, keyDisabled); ok && strings.TrimSpace(v) == "true" {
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
				if p, ok := otherBeckon(h, exe); ok && !slices.Contains(st.Others, p) {
					st.Others = append(st.Others, p)
				}
			}
		}
		if isEvent(k) {
			continue
		}
		if _, ours, _, _ := stripOurs(arr, HookEvent{}, exe); ours > 0 {
			st.Extra = append(st.Extra, k)
		}
	}
	for _, ev := range HookEvents {
		arr, _, err := d.event(ev.Name)
		if err != nil {
			st.Missing = append(st.Missing, ev.Name)
			continue
		}
		_, ours, exact, _ := stripOurs(arr, ev, exe)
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

// InstallHooks writes beckon's handlers into dir's settings file, resolving
// a symlinked file to its real path and backing the original up once
// (REQ-AG-1, REQ-A-8). init uses the step framework instead, which shares a
// file across the dirs that link to it and supports --dry-run.
func (a *Adapter) InstallHooks(dir string) error { return a.applyHooks(dir, true) }

// UninstallHooks removes exactly beckon's handlers from dir's settings file.
func (a *Adapter) UninstallHooks(dir string) error { return a.applyHooks(dir, false) }

// HooksPresent reports whether every beckon handler is in place in dir.
func (a *Adapter) HooksPresent(dir string) (bool, error) {
	exe, err := a.executable()
	if err != nil {
		return false, err
	}
	t, err := fileedit.Resolve(a.HookFile(dir))
	if err != nil || !t.Exists {
		return false, err
	}
	src, err := os.ReadFile(t.Real)
	if err != nil {
		return false, err
	}
	st, err := inspect(src, exe)
	return err == nil && st.Complete(), err
}

func (a *Adapter) applyHooks(dir string, install bool) error {
	exe, err := a.executable()
	if err != nil {
		return err
	}
	t, err := fileedit.Resolve(a.HookFile(dir))
	if err != nil {
		return err
	}
	if !t.Exists && !install {
		return nil
	}
	_, err = fileedit.Edit(t, fileedit.Options{BackupSuffix: paths.BackupSuffix},
		func(src []byte, _ bool) ([]byte, bool, error) {
			e, err := a.EditHooks(src, exe, install, false)
			return e.Out, e.Changed(), err
		})
	return err
}

// executable is the path written into each handler: the one injected, else
// this process's own (symlinks not resolved, so a Homebrew install keeps
// naming its stable bin/ link).
func (a *Adapter) executable() (string, error) {
	if a.exe != "" {
		return a.exe, nil
	}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return "", fmt.Errorf("cannot locate the claude-beckon executable: %v", err)
	}
	return exe, nil
}

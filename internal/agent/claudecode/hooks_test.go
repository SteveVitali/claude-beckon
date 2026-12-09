package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const exe = "/opt/home brew/bin/claude-beckon"

// hibernate is a settings file as the operator's machine has it: another
// tool's SessionStart handler (claude-hibernate's), a status line and
// permissions, in Claude Code's two-space style with a one-line group.
const hibernate = `{
  "statusLine": {"type": "command", "command": "claude-readout render", "padding": 0},
  "hooks": {
    "SessionStart": [
      {"hooks": [{"type": "command", "command": "/u/claude-hibernate.sh _hook-session-start"}]}
    ],
    "SessionEnd": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "/u/claude-hibernate.sh _hook-session-end"
          }
        ]
      }
    ]
  },
  "permissions": {"allow": ["Bash(ls:*)"], "deny": []},
  "n": 1.50e3
}
`

func edit(t *testing.T, src string, install bool) (string, []string, []string, []string) {
	t.Helper()
	e, err := New().EditHooks([]byte(src), exe, install, false)
	if err != nil {
		t.Fatalf("EditHooks(install=%v): %v\n%s", install, err, src)
	}
	return string(e.Out), e.Added, e.Updated, e.Removed
}

type group struct {
	Matcher *string           `json:"matcher"`
	Hooks   []json.RawMessage `json:"hooks"`
}

func hooksOf(t *testing.T, src string) map[string][]group {
	t.Helper()
	var d struct {
		Hooks map[string][]group `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(src), &d); err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	return d.Hooks
}

func names() []string {
	var out []string
	for _, ev := range HookEvents {
		out = append(out, ev.Name)
	}
	return out
}

// REQ-CL-1, REQ-A-23, §4.1: exactly the twelve events, the tool matcher on
// the three tool events and no other, and each handler exec form,
// synchronous, `"timeout": 5`, running exactly <exe> hook.
func TestInstalledHandlerShape(t *testing.T) {
	want := []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "PostToolUseFailure",
		"PermissionRequest", "Notification", "SubagentStart", "SubagentStop", "Stop", "StopFailure", "SessionEnd"}
	if !slices.Equal(names(), want) {
		t.Fatalf("HookEvents = %v, want REQ-CL-1's %v", names(), want)
	}
	out, added, _, _ := edit(t, "", true)
	if !slices.Equal(added, want) {
		t.Errorf("added %v", added)
	}
	hooks := hooksOf(t, out)
	if len(hooks) != len(want) {
		t.Errorf("%d events written, want %d", len(hooks), len(want))
	}
	tools := map[string]bool{"PreToolUse": true, "PostToolUse": true, "PostToolUseFailure": true}
	for _, ev := range want {
		gs := hooks[ev]
		if len(gs) != 1 || len(gs[0].Hooks) != 1 {
			t.Errorf("%s: %d groups, want one group with one handler", ev, len(gs))
			continue
		}
		switch m := gs[0].Matcher; {
		case tools[ev] && (m == nil || *m != "AskUserQuestion|ExitPlanMode|Bash|Agent"):
			t.Errorf("%s matcher %v, want the REQ-CL-1 tool matcher", ev, m)
		case !tools[ev] && m != nil:
			t.Errorf("%s has a matcher %q; it should match every occurrence", ev, *m)
		}
		var h map[string]any
		if err := json.Unmarshal(gs[0].Hooks[0], &h); err != nil {
			t.Fatal(err)
		}
		wantH := map[string]any{"type": "command", "command": exe, "args": []any{"hook"}, "timeout": float64(5)}
		if !reflect.DeepEqual(h, wantH) {
			t.Errorf("%s handler %v, want %v (no async: synchronous)", ev, h, wantH)
		}
	}
}

// Idempotent: a second install changes nothing and returns the input.
func TestInstallIsIdempotent(t *testing.T) {
	for _, src := range []string{"", "{}", hibernate, `{"a":1}`, "{\n\t\"a\": 1\n}\n"} {
		once, _, _, _ := edit(t, src, true)
		e, err := New().EditHooks([]byte(once), exe, true, false)
		if err != nil || e.Changed() || string(e.Out) != once {
			t.Errorf("second install of %q changed it: %+v %v", src, e, err)
		}
		st, _ := New().InspectHooks([]byte(once), exe)
		if !st.Complete() || len(st.Installed) != len(HookEvents) {
			t.Errorf("after install %+v", st)
		}
	}
}

// AC 1 / REQ-CL-9 / REQ-F-2: every other top-level key comes out byte for
// byte, and install then uninstall restores the file exactly — in every
// layout a settings file comes in.
func TestInstallThenUninstallRestoresTheFile(t *testing.T) {
	for name, src := range map[string]string{
		"operator's":           hibernate,
		"empty object":         "{}\n",
		"no hooks, two spaces": "{\n  \"model\": \"opus\"\n}\n",
		"tabs":                 "{\n\t\"model\": \"opus\",\n\t\"hooks\": {\n\t\t\"Stop\": [\n\t\t\t{\"hooks\": []}\n\t\t]\n\t}\n}\n",
		"compact":              `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"x"}]}]}}`,
		"four spaces":          "{\n    \"model\": 1\n}",
		"other events only":    `{"hooks": {"PreCompact": [{"hooks": [{"type": "command", "command": "y"}]}]}}`,
	} {
		in, _, _, _ := edit(t, src, true)
		if !json.Valid([]byte(in)) {
			t.Errorf("%s: install produced invalid JSON:\n%s", name, in)
		}
		was := map[string]json.RawMessage{}
		now := map[string]json.RawMessage{}
		_ = json.Unmarshal([]byte(src), &was)
		_ = json.Unmarshal([]byte(in), &now)
		for k, v := range was {
			if k != "hooks" && string(now[k]) != string(v) {
				t.Errorf("%s: install changed %q", name, k)
			}
		}
		out, _, _, removed := edit(t, in, false)
		if out != src {
			t.Errorf("%s: install + uninstall did not restore the file:\n%s\nwant\n%s", name, out, src)
		}
		if len(removed) != len(HookEvents) {
			t.Errorf("%s: removed %v", name, removed)
		}
	}
}

// An empty hooks object (or event array) beckon's removal leaves behind is
// removed: uninstall cannot tell one init created from one that was there,
// and the two mean the same to Claude Code (REQ-CL-9: "identical in
// meaning"; ADR-009).
func TestUninstallDropsWhatItEmptied(t *testing.T) {
	in, _, _, _ := edit(t, "{\n    \"hooks\": {\"Stop\": []}\n}", true)
	out, _, _, _ := edit(t, in, false)
	if out != "{}" {
		t.Errorf("got %q, want the empty object", out)
	}
}

// AC 2: foreign handlers — claude-hibernate's above all — are never touched,
// wherever they sit, and survive install and uninstall.
func TestForeignHandlersAreUntouched(t *testing.T) {
	in, _, _, _ := edit(t, hibernate, true)
	for _, want := range []string{
		`{"hooks": [{"type": "command", "command": "/u/claude-hibernate.sh _hook-session-start"}]}`,
		"\"command\": \"/u/claude-hibernate.sh _hook-session-end\"",
	} {
		if !strings.Contains(in, want) {
			t.Errorf("install disturbed %s:\n%s", want, in)
		}
	}
	h := hooksOf(t, in)
	if len(h["SessionStart"]) != 2 || len(h["SessionEnd"]) != 2 {
		t.Errorf("SessionStart/End groups: %d/%d, want hibernate's + beckon's", len(h["SessionStart"]), len(h["SessionEnd"]))
	}

	// beckon's handler hand-merged into a foreign group: only it goes.
	mixed := `{"hooks": {"Stop": [{"matcher": "", "hooks": [` +
		`{"type": "command", "command": "/u/other"}, ` + HandlerJSON(exe) + `, {"type": "command", "command": "/u/third"}]}]}}`
	out, _, _, removed := edit(t, mixed, false)
	if want := `{"hooks": {"Stop": [{"matcher": "", "hooks": [{"type": "command", "command": "/u/other"}, {"type": "command", "command": "/u/third"}]}]}}`; out != want || !slices.Equal(removed, []string{"Stop"}) {
		t.Errorf("mixed group uninstall:\n%s\nwant\n%s (removed %v)", out, want, removed)
	}
	// ...and install moves beckon's into its own group, keeping the rest.
	in2, _, updated, _ := edit(t, mixed, true)
	if !slices.Contains(updated, "Stop") || !strings.Contains(in2, `"/u/other"`) || !strings.Contains(in2, `"/u/third"`) {
		t.Errorf("mixed group install: updated %v\n%s", updated, in2)
	}
}

// REQ-A-9: only exactly <exe> + ["hook"] is beckon's. Another copy of
// claude-beckon, other arguments, or the shell form are left alone (another
// copy is reported).
func TestOnlyTheExactHandlerIsBeckons(t *testing.T) {
	src := `{"hooks": {"Stop": [{"hooks": [
		{"type": "command", "command": "/old/bin/claude-beckon", "args": ["hook"]},
		{"type": "command", "command": "` + exe + `", "args": ["hook", "--x"]},
		{"type": "command", "command": "` + exe + ` hook"},
		{"type": "command", "command": "` + exe + `", "args": ["status"]}
	]}]}}`
	out, _, _, removed := edit(t, src, false)
	if out != src || len(removed) != 0 {
		t.Errorf("uninstall touched a handler that is not exactly beckon's: removed %v\n%s", removed, out)
	}
	in, _, _, _ := edit(t, src, true)
	for _, keep := range []string{`"/old/bin/claude-beckon"`, `["hook", "--x"]`, exe + ` hook"`, `["status"]`} {
		if !strings.Contains(in, keep) {
			t.Errorf("install lost %s", keep)
		}
	}
	st, _ := New().InspectHooks([]byte(in), exe)
	if !slices.Equal(st.Others, []string{"/old/bin/claude-beckon"}) || !st.Complete() {
		t.Errorf("inspect %+v, want the old copy reported and beckon complete", st)
	}
}

// A beckon handler that is not exactly what init writes (an older version's
// timeout, a hand edit) is rewritten; one in an event outside the set is
// removed; --force rewrites even an exact one.
func TestInstallConverges(t *testing.T) {
	src := `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "` + exe + `", "args": ["hook"], "timeout": 30}]}],` +
		` "PreCompact": [{"hooks": [` + HandlerJSON(exe) + `]}], "PreToolUse": [{"matcher": "Bash", "hooks": [` + HandlerJSON(exe) + `]}]}}`
	st, _ := New().InspectHooks([]byte(src), exe)
	if !slices.Equal(st.Differs, []string{"PreToolUse", "Stop"}) || !slices.Equal(st.Extra, []string{"PreCompact"}) {
		t.Errorf("inspect %+v", st)
	}
	in, added, updated, removed := edit(t, src, true)
	if !slices.Equal(updated, []string{"PreToolUse", "Stop"}) || !slices.Equal(removed, []string{"PreCompact"}) ||
		len(added) != len(HookEvents)-2 {
		t.Errorf("added %v updated %v removed %v", added, updated, removed)
	}
	if st, _ := New().InspectHooks([]byte(in), exe); !st.Complete() {
		t.Errorf("not converged: %+v", st)
	}
	if strings.Contains(in, "PreCompact") {
		t.Error("an emptied event outside beckon's set was kept")
	}

	e, err := New().EditHooks([]byte(in), exe, true, true)
	if err != nil || len(e.Updated) != len(HookEvents) {
		t.Fatalf("force: %+v %v", e, err)
	}
	if st, _ := New().InspectHooks(e.Out, exe); !st.Complete() {
		t.Errorf("force result not complete: %+v", st)
	}
}

// REQ-A-8 / contract deliverable 2: a file beckon cannot read as a settings
// object is refused, never rewritten.
func TestEditRefusesWhatItCannotParse(t *testing.T) {
	for _, src := range []string{
		`{"hooks": `, `[]`, `"x"`, `{"a": 1} trailing`, `{"hooks": []}`, `{"hooks": null}`,
		`{"hooks": {"Stop": {}}}`, `{"hooks": {}, "hooks": {}}`, `{"hooks": {"Stop": [], "Stop": []}}`,
	} {
		for _, install := range []bool{true, false} {
			e, err := New().EditHooks([]byte(src), exe, install, false)
			switch {
			case err == nil && e.Changed():
				t.Errorf("EditHooks(%q, install=%v) edited it: %s", src, install, e.Out)
			case err == nil && install:
				t.Errorf("EditHooks(%q) install accepted it", src)
			}
		}
	}
	if _, err := New().EditHooks([]byte("{}"), "bin/claude-beckon", true, false); err == nil {
		t.Error("a relative executable was accepted")
	}
	// Uninstall has nothing to remove from a value that is not an array, so
	// it leaves the file alone without refusing it.
	if e, err := New().EditHooks([]byte(`{"hooks": {"Stop": {}}}`), exe, false, false); err != nil || e.Changed() {
		t.Errorf("uninstall of a malformed beckon event: %+v %v", e, err)
	}
	if st, _ := New().InspectHooks([]byte(`{"hooks": {"Stop": {}}}`), exe); !slices.Contains(st.Missing, "Stop") || !st.Empty() {
		t.Errorf("inspect of a malformed event: %+v", st)
	}
	// An event outside beckon's set that is not an array is not beckon's
	// to repair: left alone, the edit goes on.
	src := `{"hooks": {"Custom": "x"}}`
	in, _, _, _ := edit(t, src, true)
	if !strings.Contains(in, `"Custom": "x"`) {
		t.Errorf("foreign malformed event changed:\n%s", in)
	}
}

func TestInspectHooks(t *testing.T) {
	st, err := New().InspectHooks([]byte(`{"disableAllHooks": true}`), exe)
	if err != nil || !st.Disabled || !st.Empty() || len(st.Missing) != len(HookEvents) {
		t.Errorf("%+v %v", st, err)
	}
	if _, err := New().InspectHooks([]byte(`{`), exe); err == nil {
		t.Error("invalid JSON inspected without error")
	}
}

// The REQ-AG-1 methods: InstallHooks / HooksPresent / UninstallHooks on one
// dir, through a symlinked settings file.
func TestAgentHookMethods(t *testing.T) {
	home := t.TempDir()
	real := filepath.Join(home, ".claude", "settings.json")
	writeFile(t, real, hibernate)
	prof := filepath.Join(home, ".claude-work")
	if err := os.MkdirAll(prof, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(prof, "settings.json")); err != nil {
		t.Fatal(err)
	}
	a := New(WithHome(home), WithExecutable(exe))
	if ok, err := a.HooksPresent(prof); ok || err != nil {
		t.Fatalf("present before install: %v %v", ok, err)
	}
	if err := a.InstallHooks(prof); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.HooksPresent(filepath.Join(home, ".claude")); !ok || err != nil {
		t.Errorf("not present in the real dir after installing through the link: %v %v", ok, err)
	}
	if fi, _ := os.Lstat(filepath.Join(prof, "settings.json")); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the profile's settings.json is no longer a symlink")
	}
	if err := a.UninstallHooks(prof); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, real); got != hibernate {
		t.Errorf("uninstall did not restore the file:\n%s", got)
	}
	if got := readFile(t, real+".claude-beckon-backup"); got != hibernate {
		t.Error("backup is not the original")
	}
	if err := a.UninstallHooks(filepath.Join(home, "absent")); err != nil {
		t.Errorf("uninstall from a dir with no settings: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "absent")); err == nil {
		t.Error("uninstall created a directory")
	}
}

// FuzzEditHooks: whatever the file holds, EditHooks never panics; an edit it
// makes is valid JSON that keeps every foreign handler, and uninstalling it
// leaves no beckon handler.
func FuzzEditHooks(f *testing.F) {
	for _, s := range []string{"", "{}", hibernate, `{"hooks": {"Stop": [1, {"hooks": 2}, {"hooks": [3]}]}}`,
		`{"hooks": {"Stop": [{"hooks": [` + HandlerJSON(exe) + `]}]}}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		a := New()
		e, err := a.EditHooks([]byte(src), exe, true, false)
		if err != nil {
			return
		}
		if !json.Valid(e.Out) {
			t.Fatalf("invalid JSON from %q: %s", src, e.Out)
		}
		before, err1 := foreign([]byte(src), exe)
		after, err2 := foreign(e.Out, exe)
		if err1 != nil || err2 != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("foreign handlers changed: %v → %v", before, after)
		}
		u, err := a.EditHooks(e.Out, exe, false, false)
		if err != nil {
			t.Fatalf("uninstall of an install failed: %v", err)
		}
		if st, err := a.InspectHooks(u.Out, exe); err != nil || !st.Empty() {
			t.Fatalf("beckon handlers left after uninstall: %+v %v", st, err)
		}
	})
}

func writeFile(t *testing.T, p, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The read-back guard rejects an edit that changed anything it promised to
// keep, or left beckon's handlers other than intended.
func TestVerifyEditCatchesBadEdits(t *testing.T) {
	good, _, _, _ := edit(t, hibernate, true)
	if err := verifyEdit(hibernate, good, exe, true); err != nil {
		t.Fatalf("a good edit rejected: %v", err)
	}
	for name, bad := range map[string]string{
		"other key changed":     strings.Replace(good, `"padding": 0`, `"padding": 1`, 1),
		"foreign handler lost":  strings.Replace(good, "_hook-session-end", "_hook-session-END", 1),
		"handler missing":       strings.Replace(good, `"StopFailure"`, `"StopFailureX"`, 1),
		"not JSON":              good[:len(good)-3],
		"key appeared":          strings.Replace(good, `"n": 1.50e3`, `"n": 1.50e3, "x": 1, "y": 2`, 1),
		"uninstall left beckon": good,
	} {
		install := name != "uninstall left beckon"
		if err := verifyEdit(hibernate, bad, exe, install); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

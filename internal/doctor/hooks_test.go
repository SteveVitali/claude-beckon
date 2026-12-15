package doctor_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/agent/codex"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

const exe = "/usr/local/bin/claude-beckon"

func write(t *testing.T, p, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
}

func step(home string, extra ...string) doctor.HooksStep {
	a := claudecode.New(claudecode.WithHome(home), claudecode.WithExecutable(exe),
		claudecode.WithEnv(func(string) (string, bool) { return "", false }), claudecode.WithConfigDirs(extra))
	return doctor.HooksStep{Agents: []agent.HookInstaller{a}, Exe: exe, Home: home}
}

func texts(r doctor.Result, o doctor.Outcome) []string {
	var out []string
	for _, a := range r.Actions {
		if a.Outcome == o {
			out = append(out, a.Text)
		}
	}
	return out
}

// REQ-CL-7 steps 1–3, REQ-A-8: three dirs sharing one real file are one
// edit; a dir with its own file is another; a configured dir that is absent
// is skipped.
func TestHooksStepDeduplicatesByRealFile(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".claude", "settings.json"), "{}\n")
	for _, p := range []string{".claude-a", ".claude-b"} {
		write(t, filepath.Join(home, p, ".claude-as"), "")
		link(t, "../.claude/settings.json", filepath.Join(home, p, "settings.json"))
	}
	write(t, filepath.Join(home, ".claude-own", ".claude-as"), "")
	write(t, filepath.Join(home, ".claude-own", "settings.json"), `{"model": "x"}`)

	s := step(home, filepath.Join(home, "gone"))
	r := s.Install(doctor.Options{})
	changed := texts(r, doctor.Changed)
	if len(changed) != 2 || !strings.HasPrefix(changed[0], "~/.claude/settings.json: added") ||
		!strings.HasPrefix(changed[1], "~/.claude-own/settings.json: added") {
		t.Errorf("changed actions %q, want one per real file", changed)
	}
	if info := texts(r, doctor.Info); len(info) != 4 || !strings.Contains(info[1], "(symlink)") ||
		!strings.Contains(info[1], "claude-as") {
		t.Errorf("dir lines %q", info)
	}
	if sk := texts(r, doctor.Skipped); len(sk) != 1 || !strings.Contains(sk[0], "gone") {
		t.Errorf("skipped %q", sk)
	}
	for _, p := range []string{".claude-a", ".claude-b"} {
		if fi, err := os.Lstat(filepath.Join(home, p, "settings.json")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s/settings.json is no longer a symlink", p)
		}
	}
	for _, f := range s.Check() {
		if f.Status != doctor.OK {
			t.Errorf("check after install: %+v", f)
		}
	}

	again := s.Install(doctor.Options{})
	if again.Worst() != doctor.Skipped || len(texts(again, doctor.Unchanged)) != 2 {
		t.Errorf("second install: %+v", again)
	}

	u := s.Uninstall(doctor.Options{})
	if len(texts(u, doctor.Changed)) != 2 || len(u.Notes) != 2 || !strings.Contains(u.Notes[0], "cp ") {
		t.Errorf("uninstall: %+v", u)
	}
	for _, f := range s.Check() {
		if f.Status != doctor.Fail || !strings.Contains(f.Evidence, "not installed") {
			t.Errorf("check after uninstall: %+v", f)
		}
	}
}

// A file beckon will not edit is refused and left alone; the other files are
// still installed.
func TestHooksStepRefusals(t *testing.T) {
	home := t.TempDir()
	bad := filepath.Join(home, ".claude", "settings.json")
	write(t, bad, `{"hooks": `)
	write(t, filepath.Join(home, ".claude-ok", "sessions", "x"), "")
	link(t, filepath.Join(home, "nowhere.json"), filepath.Join(home, ".claude-dangling", "settings.json"))
	write(t, filepath.Join(home, ".claude-dangling", ".claude-as"), "")

	r := step(home).Install(doctor.Options{})
	ref := texts(r, doctor.Refused)
	if r.Worst() != doctor.Refused || len(ref) != 2 {
		t.Fatalf("refused %q, worst %v", ref, r.Worst())
	}
	if !strings.Contains(strings.Join(ref, "\n"), "not valid JSON") || !strings.Contains(strings.Join(ref, "\n"), "does not exist") {
		t.Errorf("refusals do not say why: %q", ref)
	}
	if b, _ := os.ReadFile(bad); string(b) != `{"hooks": ` {
		t.Error("the unparseable file was changed")
	}
	if _, err := os.Stat(filepath.Join(home, "nowhere.json")); err == nil {
		t.Error("a dangling symlink's target was created")
	}
	if len(texts(r, doctor.Changed)) != 1 {
		t.Errorf("the good dir was not installed: %+v", r)
	}
	if fails := step(home).Check(); len(fails) < 2 || fails[0].Status != doctor.Fail {
		t.Errorf("check: %+v", fails)
	}
}

// The primary dir is installed into even when it does not exist yet; with
// --dry-run nothing at all is created.
func TestHooksStepCreatesThePrimaryDir(t *testing.T) {
	home := t.TempDir()
	r := step(home).Install(doctor.Options{DryRun: true})
	if ch := texts(r, doctor.Changed); len(ch) != 1 || !strings.Contains(ch[0], "would add") {
		t.Errorf("dry run: %+v", r)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Errorf("dry run created %v", entries)
	}
	r = step(home).Install(doctor.Options{})
	if len(texts(r, doctor.Changed)) != 1 {
		t.Fatalf("install: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); err != nil {
		t.Error(err)
	}
	if r := step(t.TempDir()).Uninstall(doctor.Options{}); r.Worst() > doctor.Skipped {
		t.Errorf("uninstall with nothing installed: %+v", r)
	}
}

// Remarks: hooks switched off, and another claude-beckon's handlers.
func TestHooksStepRemarks(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".claude", "settings.json"),
		`{"disableAllHooks": true, "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/old/claude-beckon", "args": ["hook"]}]}]}}`)
	s := step(home)
	r := s.Install(doctor.Options{})
	var details string
	for _, a := range r.Actions {
		details += strings.Join(a.Details, "\n")
	}
	if !strings.Contains(details, "disableAllHooks") || !strings.Contains(details, "/old/claude-beckon") {
		t.Errorf("remarks missing:\n%s", details)
	}
	if f := s.Check(); len(f) != 1 || f[0].Status != doctor.Warn {
		t.Errorf("check: %+v", f)
	}
}

// REQ-AG-3: an agent that needs a step before its handlers run (Codex's hook
// trust) gets its note under its file when init installs, not on uninstall.
func TestHooksStepAgentNote(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".codex"), 0o700)
	a := codex.New(codex.WithHome(home), codex.WithEnv(func(string) (string, bool) { return "", false }))
	s := doctor.HooksStep{Agents: []agent.HookInstaller{a}, Exe: exe, Home: home}
	details := func(r doctor.Result) string {
		var out string
		for _, x := range r.Actions {
			out += strings.Join(x.Details, "\n")
		}
		return out
	}
	if d := details(s.Install(doctor.Options{DryRun: true})); !strings.Contains(d, "open /hooks in Codex") {
		t.Errorf("install details miss the trust note:\n%s", d)
	}
	s.Install(doctor.Options{})
	if d := details(s.Uninstall(doctor.Options{})); strings.Contains(d, "open /hooks in Codex") {
		t.Errorf("uninstall printed the trust note:\n%s", d)
	}
}

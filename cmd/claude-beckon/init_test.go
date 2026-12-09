package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
)

// The operator's layout (note 07 F2): ~/.claude/settings.json holds the real
// file with claude-hibernate's handler and other keys; claude-as profile dirs
// link their settings.json to it; one more profile has a file of its own.
const realSettings = `{
  "env": {"CLAUDE_CODE_MAX_OUTPUT_TOKENS": "64000"},
  "statusLine": {"type": "command", "command": "/opt/homebrew/bin/claude-readout render"},
  "hooks": {
    "SessionStart": [
      {"hooks": [{"type": "command", "command": "/Users/me/claude-hibernate/scripts/claude-hibernate.sh _hook-session-start"}]}
    ],
    "SessionEnd": [
      {"hooks": [{"type": "command", "command": "/Users/me/claude-hibernate/scripts/claude-hibernate.sh _hook-session-end"}]}
    ]
  },
  "permissions": {"allow": ["Bash(git status:*)"], "defaultMode": "acceptEdits"},
  "model": "opus[1m]"
}
`

const ownSettings = "{\n\t\"model\": \"haiku\"\n}\n"

type machine struct {
	t    *testing.T
	home string
	exe  string
	env  map[string]string
}

// newMachine is a throwaway HOME with a space in its path, holding claude-as
// style profile dirs whose settings.json are symlinks.
func newMachine(t *testing.T) *machine {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := &machine{t: t, home: filepath.Join(root, "Steve V's home"), env: map[string]string{}}
	m.exe = filepath.Join(m.home, "brew bin", "claude-beckon")
	m.write(".claude/settings.json", realSettings)
	for _, p := range []string{".claude-episteme", ".claude-episteme-2", ".claude-episteme--dangerously"} {
		m.write(p+"/.claude-as", "")
		m.symlink("../.claude/settings.json", p+"/settings.json")
	}
	m.write(".claude-solo/.claude-as", "")
	m.write(".claude-solo/settings.json", ownSettings)
	return m
}

func (m *machine) path(rel string) string { return filepath.Join(m.home, filepath.FromSlash(rel)) }

func (m *machine) write(rel, data string) {
	m.t.Helper()
	p := m.path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) symlink(target, rel string) {
	m.t.Helper()
	if err := os.Symlink(target, m.path(rel)); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) read(rel string) string {
	m.t.Helper()
	b, err := os.ReadFile(m.path(rel))
	if err != nil {
		m.t.Fatal(err)
	}
	return string(b)
}

func (m *machine) run(args ...string) result {
	m.t.Helper()
	g := &globals{
		env:  func(k string) (string, bool) { v, ok := m.env[k]; return v, ok },
		home: m.home,
		goos: "darwin",
		exe:  m.exe,
	}
	var out, errOut bytes.Buffer
	code := runWith(g, args, strings.NewReader(""), &out, &errOut)
	return result{code, out.String(), errOut.String()}
}

// tree is every entry under the machine's home: mode, mtime and contents (or
// link target) — what "writes nothing" is checked against.
func (m *machine) tree() map[string]string {
	m.t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(m.home, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		v := fi.Mode().String() + " " + fi.ModTime().String()
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			l, _ := os.Readlink(p)
			v += " -> " + l
		case fi.Mode().IsRegular():
			b, _ := os.ReadFile(p)
			v += " " + string(b)
		}
		out[p] = v
		return nil
	})
	if err != nil {
		m.t.Fatal(err)
	}
	return out
}

func sameTree(t *testing.T, before, after map[string]string) {
	t.Helper()
	for p, v := range after {
		if b, ok := before[p]; !ok {
			t.Errorf("%s appeared", p)
		} else if b != v {
			t.Errorf("%s changed:\n  %s\n  %s", p, b, v)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			t.Errorf("%s disappeared", p)
		}
	}
}

func topKeys(t *testing.T, src string) map[string]string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(src), &m); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range m {
		out[k] = string(v)
	}
	return out
}

// AC 1 (REQ-A-8, REQ-F-2, REQ-CL-7 steps 1–3): init writes the real file
// once, every symlink survives, other keys are byte-for-byte unchanged, and a
// second init is a no-op.
func TestInitClaudeAsProfiles(t *testing.T) {
	m := newMachine(t)
	r := m.run("init")
	if r.code != 0 {
		t.Fatalf("init exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if n := strings.Count(r.stdout, "+ ~/.claude/settings.json: added beckon's handlers for 12 events"); n != 1 {
		t.Errorf("the shared real file was written %d times, want once:\n%s", n, r.stdout)
	}
	if !strings.Contains(r.stdout, "+ ~/.claude-solo/settings.json: added") {
		t.Errorf("the profile with its own file was not installed:\n%s", r.stdout)
	}
	for _, p := range []string{".claude-episteme", ".claude-episteme-2", ".claude-episteme--dangerously"} {
		fi, err := os.Lstat(m.path(p + "/settings.json"))
		if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
			t.Errorf("%s/settings.json is no longer a symlink (%v)", p, err)
		}
		if !strings.Contains(r.stdout, "config dir ~/"+p+" (profile ") {
			t.Errorf("%s not listed:\n%s", p, r.stdout)
		}
	}

	got := m.read(".claude/settings.json")
	before, after := topKeys(t, realSettings), topKeys(t, got)
	for k, v := range before {
		if k != "hooks" && after[k] != v {
			t.Errorf("%q changed: %s → %s", k, v, after[k])
		}
	}
	// Byte for byte: every line before "hooks" and after it is untouched.
	head := realSettings[:strings.Index(realSettings, `  "hooks"`)]
	tail := realSettings[strings.Index(realSettings, `  "permissions"`):]
	if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, tail) {
		t.Errorf("bytes outside hooks changed:\n%s", got)
	}
	st, err := claudecode.New().InspectHooks([]byte(got), m.exe)
	if err != nil || !st.Complete() {
		t.Errorf("hooks not complete: %+v %v", st, err)
	}
	if m.read(".claude/settings.json.claude-beckon-backup") != realSettings {
		t.Error("the backup is not the pre-install file")
	}
	for _, p := range []string{".claude-episteme", ".claude-episteme-2"} {
		if _, err := os.Lstat(m.path(p + "/settings.json.claude-beckon-backup")); err == nil {
			t.Errorf("a backup was written beside the %s symlink", p)
		}
	}

	snap := m.tree()
	r = m.run("init")
	if r.code != 0 || !strings.Contains(r.stdout, "Nothing needed changing.") || strings.Contains(r.stdout, "\n  + ") {
		t.Errorf("second init: exit %d\n%s", r.code, r.stdout)
	}
	sameTree(t, snap, m.tree())
}

// AC 2 (REQ-A-9, REQ-CL-9): uninstall after init restores the handler set
// exactly; foreign handlers (claude-hibernate's) are untouched; the config
// and state dirs stay, with the rm -rf lines printed; the backup is not
// restored, the cp line is printed instead.
func TestUninstallRestoresTheHandlerSet(t *testing.T) {
	m := newMachine(t)
	m.write(".config/claude-beckon/config.toml", "")
	m.write(".local/state/claude-beckon/spool/x.json", "{}")
	if r := m.run("init"); r.code != 0 {
		t.Fatal(r)
	}
	// Changes made after install must survive uninstall.
	newer := strings.Replace(m.read(".claude/settings.json"), `"model": "opus[1m]"`, `"model": "sonnet"`, 1)
	m.write(".claude/settings.json", newer)

	r := m.run("uninstall")
	if r.code != 0 {
		t.Fatalf("uninstall exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	want := strings.Replace(realSettings, `"model": "opus[1m]"`, `"model": "sonnet"`, 1)
	if got := m.read(".claude/settings.json"); got != want {
		t.Errorf("uninstall did not restore the handler set exactly:\n%s\nwant\n%s", got, want)
	}
	if got := m.read(".claude-solo/settings.json"); got != ownSettings {
		t.Errorf("solo profile:\n%s", got)
	}
	for _, h := range []string{"_hook-session-start", "_hook-session-end"} {
		if !strings.Contains(m.read(".claude/settings.json"), "claude-hibernate.sh "+h) {
			t.Errorf("claude-hibernate's %s handler was touched", h)
		}
	}
	if m.read(".claude/settings.json.claude-beckon-backup") != realSettings {
		t.Error("the backup was changed")
	}

	// The printed commands: each is exact and pastes as is, despite the
	// space and the quote in the home path.
	cp := "cp " + shq(m.path(".claude/settings.json.claude-beckon-backup")) + " " + shq(m.path(".claude/settings.json"))
	for _, line := range []string{cp, "rm -rf " + shq(m.path(".config/claude-beckon")),
		"rm -rf " + shq(m.path(".local/state/claude-beckon"))} {
		if !strings.Contains(r.stdout, "\n  "+line+"\n") {
			t.Errorf("uninstall did not print %s:\n%s", line, r.stdout)
		}
	}
	for _, d := range []string{".config/claude-beckon/config.toml", ".local/state/claude-beckon/spool/x.json"} {
		if _, err := os.Stat(m.path(d)); err != nil {
			t.Errorf("uninstall removed %s", d)
		}
	}
	if sh, err := exec.LookPath("sh"); err == nil {
		if out, err := exec.Command(sh, "-c", cp).CombinedOutput(); err != nil {
			t.Errorf("the printed cp line does not run: %v %s", err, out)
		} else if m.read(".claude/settings.json") != realSettings {
			t.Error("the printed cp line did not restore the backup")
		}
	}

	// Nothing left to remove: uninstall again is a no-op, exit 0.
	m.write(".claude/settings.json", want)
	snap := m.tree()
	if r := m.run("init", "--uninstall"); r.code != 0 || strings.Contains(r.stdout, "\n  + ") {
		t.Errorf("second uninstall: %+v", r)
	}
	sameTree(t, snap, m.tree())
}

// AC 3 (REQ-CL-7): init --dry-run lists every change and writes nothing.
func TestInitDryRunWritesNothing(t *testing.T) {
	m := newMachine(t)
	snap := m.tree()
	r := m.run("init", "--dry-run")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.stdout)
	}
	for _, want := range []string{
		"Dry run: nothing is written.",
		"config dir ~/.claude (profile default) → ~/.claude/settings.json",
		"config dir ~/.claude-episteme (profile episteme, claude-as) → ~/.claude/settings.json (symlink)",
		"+ ~/.claude/settings.json: would add beckon's handlers for 12 events",
		"+ SessionStart, UserPromptSubmit, PreToolUse, PostToolUse, PostToolUseFailure, PermissionRequest, " +
			"Notification, SubagentStart, SubagentStop, Stop, StopFailure, SessionEnd",
		"would back up the original first, to ~/.claude/settings.json.claude-beckon-backup",
		"one file for 4 config dirs",
		"+ ~/.claude-solo/settings.json: would add beckon's handlers for 12 events",
		"would back up the original first, to ~/.claude-solo/settings.json.claude-beckon-backup",
		"Nothing was written.",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("dry run does not list %q:\n%s", want, r.stdout)
		}
	}
	sameTree(t, snap, m.tree())

	// And for uninstall: the removals listed, nothing written.
	if r := m.run("init"); r.code != 0 {
		t.Fatal(r)
	}
	snap = m.tree()
	r = m.run("uninstall", "--dry-run")
	if r.code != 0 || !strings.Contains(r.stdout, "+ ~/.claude/settings.json: would remove beckon's handlers from 12 events") ||
		!strings.Contains(r.stdout, "- SessionStart, UserPromptSubmit") {
		t.Errorf("uninstall --dry-run:\n%s", r.stdout)
	}
	sameTree(t, snap, m.tree())
}

// A settings file beckon cannot parse is refused (exit 2) and left byte for
// byte; every other file is still installed.
func TestInitRefusesAnUnparseableFile(t *testing.T) {
	m := newMachine(t)
	m.write(".claude-solo/settings.json", "{\"model\": \"haiku\",\n")
	r := m.run("init")
	if r.code != exitUsage || !strings.Contains(r.stderr, "left alone") {
		t.Errorf("exit %d stderr %q, want 2", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "! ~/.claude-solo/settings.json: refused: it is not valid JSON") {
		t.Errorf("refusal not reported:\n%s", r.stdout)
	}
	if m.read(".claude-solo/settings.json") != "{\"model\": \"haiku\",\n" {
		t.Error("the unparseable file was changed")
	}
	if !strings.Contains(m.read(".claude/settings.json"), m.exe) {
		t.Error("the parseable file was not installed")
	}
	if strings.Contains(r.stdout, "Nothing needed changing") {
		t.Error("a refused run reads as if all was well")
	}
}

// A config file named by --config may sit among the user's other files:
// uninstall prints rm for that file, never rm -rf of its directory.
func TestUninstallWithAConfigOverride(t *testing.T) {
	m := newMachine(t)
	m.write("dotfiles/beckon.toml", "")
	m.write("dotfiles/other.toml", "")
	r := m.run("--config", m.path("dotfiles/beckon.toml"), "uninstall")
	if r.code != 0 || !strings.Contains(r.stdout, "\n  rm "+shq(m.path("dotfiles/beckon.toml"))+"\n") ||
		strings.Contains(r.stdout, "rm -rf "+shq(m.path("dotfiles"))) {
		t.Errorf("uninstall --config:\n%s", r.stdout)
	}
}

// REQ-F-3: CLAUDE_CONFIG_DIR and CLAUDE_BECKON_CONFIG_DIRS dirs are found and
// installed; --force rewrites handlers already in place.
func TestInitFindsEnvAndConfiguredDirs(t *testing.T) {
	m := newMachine(t)
	m.env["CLAUDE_CONFIG_DIR"] = m.path("cc dir")
	m.write("extra one/settings.json", "{}")
	m.env["CLAUDE_BECKON_CONFIG_DIRS"] = m.path("extra one") + string(os.PathListSeparator) + m.path("not there")
	r := m.run("init")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.stdout)
	}
	for _, f := range []string{"cc dir/settings.json", "extra one/settings.json"} {
		if !strings.Contains(m.read(f), m.exe) {
			t.Errorf("%s not installed", f)
		}
	}
	if !strings.Contains(r.stdout, "- config dir ~/not there (from beckon's config): no such directory; skipped") ||
		!strings.Contains(r.stdout, "config dir ~/cc dir (from the environment) → ~/cc dir/settings.json (directory to be created)") {
		t.Errorf("missing configured dir not reported:\n%s", r.stdout)
	}
	r = m.run("init", "--force")
	if r.code != 0 || !strings.Contains(r.stdout, "rewrote beckon's handlers for 12 events") {
		t.Errorf("--force:\n%s", r.stdout)
	}
	if m.read(".claude/settings.json.claude-beckon-backup") != realSettings {
		t.Error("--force replaced the backup")
	}
}

func TestInitArgs(t *testing.T) {
	m := newMachine(t)
	for _, args := range [][]string{{"init", "extra"}, {"uninstall", "--force"}, {"init", "--bogus"}} {
		if r := m.run(args...); r.code != exitUsage {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
}

// The handler's executable is absolute and not resolved through symlinks.
func TestSelfPath(t *testing.T) {
	p, err := selfPath()
	if err != nil || !filepath.IsAbs(p) {
		t.Errorf("selfPath() = %q, %v", p, err)
	}
}

func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

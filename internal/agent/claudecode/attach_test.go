package claudecode

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/shim"
)

// AttachCommand: a claude-as profile attaches through `claude-as <profile>
// attach <job>`; any other config dir (or no claude-as) through claude with
// CLAUDE_CONFIG_DIR; every program by absolute path; a job id or config dir
// that is not one is refused (REQ-D-4, REQ-D-9, REQ-C-7, REQ-AR-12).
func TestAttachCommand(t *testing.T) {
	home := "/Users/s"
	as := WithClaudeAs("/opt/homebrew/bin/claude-as")
	claude := WithClaude("/Users/s/.local/bin/claude")
	for _, c := range []struct {
		opts []Option
		ref  agent.SessionRef
		want []string
	}{
		{[]Option{as, claude}, agent.SessionRef{ConfigDir: "/Users/s/.claude-episteme", Job: "5d705e9a"},
			[]string{"/opt/homebrew/bin/claude-as", "episteme", "attach", "5d705e9a"}},
		{[]Option{as, claude}, agent.SessionRef{ConfigDir: "/Users/s/.claude", Job: "5d705e9a"},
			[]string{"/usr/bin/env", "-u", "CLAUDE_CONFIG_DIR", "/Users/s/.local/bin/claude", "attach", "5d705e9a"}}, // the default dir: unset
		{[]Option{WithClaudeAs(""), claude}, agent.SessionRef{ConfigDir: "/Users/s/.claude-episteme", Job: "5d705e9a"},
			[]string{"/usr/bin/env", "CLAUDE_CONFIG_DIR=/Users/s/.claude-episteme", "/Users/s/.local/bin/claude", "attach", "5d705e9a"}},
		{[]Option{as, claude}, agent.SessionRef{ConfigDir: "/work/.claude-x", Job: "ab"}, // not under home
			[]string{"/usr/bin/env", "CLAUDE_CONFIG_DIR=/work/.claude-x", "/Users/s/.local/bin/claude", "attach", "ab"}},
	} {
		a := New(append([]Option{WithHome(home)}, c.opts...)...)
		got, err := a.AttachCommand(c.ref)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%+v: %q, %v\nwant %q", c.ref, got, err, c.want)
		}
	}
	a := New(WithHome(home), as, claude)
	for _, ref := range []agent.SessionRef{{ConfigDir: "/Users/s/.claude", Job: ""}, {ConfigDir: "/Users/s/.claude", Job: "5d70; rm -rf ~"},
		{ConfigDir: "/Users/s/.claude", Job: "-x"}, {ConfigDir: "relative/.claude", Job: "5d705e9a"}} {
		if got, err := a.AttachCommand(ref); err == nil {
			t.Errorf("%+v: %q, want an error", ref, got)
		}
	}
}

// REQ-TS-3 (D-T7-3): the attach command, as the new tab's shell runs it,
// reaches claude-as and claude with exactly this argv and config dir — even
// a config dir with spaces and quotes.
func TestAttachCommandThroughAShell(t *testing.T) {
	bin, _ := filepath.EvalSymlinks(t.TempDir())
	home := filepath.Join(bin, "Steve's home")
	os.MkdirAll(home, 0o755)
	claudeAs := shim.New(t, bin, "claude-as", "CLAUDE_CONFIG_DIR")
	claude := shim.New(t, bin, "claude", "CLAUDE_CONFIG_DIR")
	a := New(WithHome(home), WithClaudeAs(claudeAs.Path), WithClaude(claude.Path))
	run := func(ref agent.SessionRef) {
		t.Helper()
		argv, err := a.AttachCommand(ref)
		if err != nil {
			t.Fatal(err)
		}
		line, err := osa.CommandLine(argv)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/bin/sh", "-c", line)
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", line, err, out)
		}
	}
	run(agent.SessionRef{ConfigDir: filepath.Join(home, ".claude-episteme"), Job: "5d705e9a"})
	if c := claudeAs.Calls(); len(c) != 1 || !slices.Equal(c[0].Args, []string{"episteme", "attach", "5d705e9a"}) {
		t.Errorf("claude-as ran %+v", c)
	}
	dir := filepath.Join(home, `my "beckon" dir`)
	run(agent.SessionRef{ConfigDir: dir, Job: "5d705e9a"})
	c := claude.Calls()
	if len(c) != 1 || !slices.Equal(c[0].Args, []string{"attach", "5d705e9a"}) || c[0].Env["CLAUDE_CONFIG_DIR"] != dir {
		t.Errorf("claude ran %+v", c)
	}
}

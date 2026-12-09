package claudecode

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func touch(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func envOf(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

// REQ-F-3: claude-hibernate's discovery — the primary dir, its sibling
// profile dirs that hold a claude-as marker, sessions/ or projects/ — plus
// beckon's configured dirs. Sibling dirs without any of those are not
// Claude Code profiles.
func TestConfigDirs(t *testing.T) {
	home := filepath.Join(t.TempDir(), "my home")
	mkdirs(t, home, ".claude", ".claude-episteme", ".claude-episteme-2/sessions", ".claude-work/projects",
		".claude-junk", ".claude-/sessions", "extra", ".claudeish/sessions")
	touch(t, filepath.Join(home, ".claude-episteme", ".claude-as"))
	touch(t, filepath.Join(home, ".claude-file"))

	a := New(WithHome(home), WithEnv(envOf(nil)),
		WithConfigDirs([]string{"~/extra", filepath.Join(home, "missing"), "relative/dir", "", filepath.Join(home, ".claude")}))
	dirs, err := a.ConfigDirs()
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		path, origin, profile string
		marked, exists, prim  bool
	}
	var got []row
	for _, d := range dirs {
		got = append(got, row{d.Path, d.Origin, d.Profile, d.Marked, d.Exists, d.Primary})
	}
	j := func(p string) string { return filepath.Join(home, p) }
	want := []row{
		{j(".claude"), agent.OriginDefault, "default", false, true, true},
		{j(".claude-episteme"), agent.OriginProfile, "episteme", true, true, false},
		{j(".claude-episteme-2"), agent.OriginProfile, "episteme-2", false, true, false},
		{j(".claude-work"), agent.OriginProfile, "work", false, true, false},
		{j("extra"), agent.OriginConfig, "", false, true, false},
		{j("missing"), agent.OriginConfig, "", false, false, false},
		{"relative/dir", agent.OriginConfig, "", false, false, false},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ConfigDirs:\n got %v\nwant %v", got, want)
	}

	paths, err := a.DiscoverConfigDirs()
	if err != nil {
		t.Fatal(err)
	}
	if wantP := []string{j(".claude"), j(".claude-episteme"), j(".claude-episteme-2"), j(".claude-work"), j("extra")}; !slices.Equal(paths, wantP) {
		t.Errorf("DiscoverConfigDirs = %v, want %v", paths, wantP)
	}
}

// $CLAUDE_CONFIG_DIR is the primary dir (installed into even before it
// exists); ~/.claude is still covered when it exists, and the env dir's own
// siblings are found too.
func TestConfigDirsFollowClaudeConfigDir(t *testing.T) {
	home := t.TempDir()
	mkdirs(t, home, ".claude", "alt/cc-a/sessions")
	a := New(WithHome(home), WithEnv(envOf(map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(home, "alt", "cc")})))
	dirs, _ := a.ConfigDirs()
	if len(dirs) != 3 {
		t.Fatalf("dirs = %+v", dirs)
	}
	if d := dirs[0]; d.Path != filepath.Join(home, "alt", "cc") || d.Origin != agent.OriginEnv || !d.Primary || d.Exists {
		t.Errorf("env dir %+v, want primary, not yet existing", d)
	}
	if d := dirs[1]; d.Path != filepath.Join(home, ".claude") || d.Primary || !d.Exists {
		t.Errorf("default dir %+v, want existing, not primary", d)
	}
	if d := dirs[2]; d.Path != filepath.Join(home, "alt", "cc-a") || d.Origin != agent.OriginProfile {
		t.Errorf("env sibling %+v", d)
	}

	// No ~/.claude, env set: ~/.claude is not invented.
	home2 := t.TempDir()
	a = New(WithHome(home2), WithEnv(envOf(map[string]string{"CLAUDE_CONFIG_DIR": "~/.claude-x"})))
	dirs, _ = a.ConfigDirs()
	if len(dirs) != 1 || dirs[0].Path != filepath.Join(home2, ".claude-x") || !dirs[0].Primary {
		t.Errorf("dirs = %+v", dirs)
	}

	// A relative CLAUDE_CONFIG_DIR is reported, not used; ~/.claude is
	// then the primary dir.
	a = New(WithHome(home2), WithEnv(envOf(map[string]string{"CLAUDE_CONFIG_DIR": "rel"})))
	dirs, _ = a.ConfigDirs()
	if len(dirs) != 2 || dirs[0].Primary || dirs[0].Exists || !dirs[1].Primary || dirs[1].Origin != agent.OriginDefault {
		t.Errorf("dirs = %+v", dirs)
	}
}

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/config"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfigDumpWithNoFileIsTheDefaults(t *testing.T) {
	r := cli(t, "config", "dump")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if want := string(config.Dump(config.Defaults())); r.stdout != want {
		t.Errorf("config dump:\n%s\nwant:\n%s", r.stdout, want)
	}
}

func TestConfigEnvAndFlagBeatTheFile(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, "env.toml")
	flagFile := filepath.Join(dir, "flag.toml")
	writeFile(t, envFile, "[notify]\nmin_turn = \"1m\"\n[notifier]\nmacos = \"osascript\"\n")
	writeFile(t, flagFile, "[notify]\nmin_turn = \"5m\"\n")

	// CLAUDE_BECKON_NOTIFIER beats the file's notifier.macos.
	r := execCLI(t, "darwin", map[string]string{"CLAUDE_BECKON_CONFIG": envFile, "CLAUDE_BECKON_NOTIFIER": "terminal-notifier"}, "config", "dump")
	if !strings.Contains(r.stdout, "macos = \"terminal-notifier\"") || !strings.Contains(r.stdout, "min_turn = \"1m\"") {
		t.Errorf("env did not override the file, or the file was not read:\n%s", r.stdout)
	}
	// --config beats CLAUDE_BECKON_CONFIG.
	r = execCLI(t, "darwin", map[string]string{"CLAUDE_BECKON_CONFIG": envFile}, "--config", flagFile, "config", "dump")
	if !strings.Contains(r.stdout, "min_turn = \"5m\"") || !strings.Contains(r.stdout, "macos = \"terminal-notifier\"") {
		t.Errorf("--config did not win over CLAUDE_BECKON_CONFIG:\n%s", r.stdout)
	}
}

func TestConfigValidate(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		body, out string
		code      int
	}{
		{"", "ok\n", 0},
		{"[notify]\nshiny = 1\n", "ok, with 1 warning(s)\n", 0},
		{"[notify]\nbackground_stop = \"sometimes\"\n", "", exitFailure},
	}
	for i, c := range cases {
		p := filepath.Join(dir, string(rune('a'+i))+".toml")
		if c.body != "" {
			writeFile(t, p, c.body)
		}
		r := cli(t, "--config", p, "config", "validate")
		if r.code != c.code || r.stdout != c.out {
			t.Errorf("%q: exit %d stdout %q stderr %q; want exit %d stdout %q", c.body, r.code, r.stdout, r.stderr, c.code, c.out)
		}
	}
}

func TestConfigPathAndEdit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub dir", "config.toml")
	if r := cli(t, "--config", p, "config", "path"); r.stdout != p+"\t(not present — using defaults)\n" {
		t.Errorf("path before edit: %q", r.stdout)
	}

	var opened, with string
	saved := runEditor
	t.Cleanup(func() { runEditor = saved })
	runEditor = func(editor, path string, _ io.Reader, _, _ io.Writer) error {
		opened, with = path, editor
		return nil
	}
	r := execCLI(t, "darwin", map[string]string{"EDITOR": "fake-editor -w"}, "--config", p, "config", "edit")
	if r.code != 0 || opened != p || with != "fake-editor -w" {
		t.Fatalf("edit: exit %d stderr %q; opened %q with %q", r.code, r.stderr, opened, with)
	}
	if b, _ := os.ReadFile(p); string(b) != config.Starter {
		t.Error("edit did not write the starter file")
	}

	writeFile(t, p, "[notify]\nblocked = false\n")
	if r := execCLI(t, "darwin", map[string]string{"EDITOR": "e"}, "--config", p, "config", "edit"); r.code != 0 {
		t.Fatal(r.stderr)
	}
	if b, _ := os.ReadFile(p); string(b) != "[notify]\nblocked = false\n" {
		t.Error("edit overwrote an existing config")
	}
	if r := cli(t, "--config", p, "config", "path"); r.stdout != p+"\t(exists)\n" {
		t.Errorf("path after edit: %q", r.stdout)
	}
}

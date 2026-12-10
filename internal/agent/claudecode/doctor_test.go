package claudecode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// doctor's Claude Code checks (REQ-CL-8, REQ-B-2, S-5): the managed
// settings that stop user hooks, each dir's registry, the agent's own
// notification channel and iTerm2's integration hook, as information.
func TestDoctorChecks(t *testing.T) {
	home := t.TempDir()
	managed := filepath.Join(home, "managed-settings.json")
	for _, d := range []string{".claude", ".claude-work"} {
		os.MkdirAll(filepath.Join(home, d), 0o700)
	}
	os.MkdirAll(filepath.Join(home, ".claude", "sessions"), 0o700)
	// A profile dir counts once it holds projects/ (REQ-ST-2): one that no
	// session has run from has no sessions/ yet.
	os.MkdirAll(filepath.Join(home, ".claude-work", "projects"), 0o700)
	os.WriteFile(filepath.Join(home, ".claude", "sessions", "123.json"), []byte("{}"), 0o600)
	os.WriteFile(filepath.Join(home, ".claude", "settings.json"),
		[]byte(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"it2 handle-agent-hook"}]}]}}`), 0o600)
	os.WriteFile(filepath.Join(home, ".claude-work", "settings.json"), []byte(`{"preferredNotifChannel":"terminal_bell"}`), 0o600)
	a := New(WithHome(home), WithEnv(func(string) (string, bool) { return "", false }), WithManagedSettings(managed))
	byName := func() map[string]agent.Check {
		m := map[string]agent.Check{}
		for _, c := range a.Doctor() {
			m[c.Name+"|"+c.Evidence[:min(len(c.Evidence), 40)]] = c
			m[c.Name] = c
		}
		return m
	}
	got := byName()
	if c := got["managed settings"]; c.Status != "ok" || !strings.Contains(c.Evidence, "no managed settings") {
		t.Errorf("managed %+v", c)
	}
	if c := got["registry "+filepath.Join(home, ".claude", "sessions")]; c.Status != "ok" || c.Evidence != "readable, 1 session record" {
		t.Errorf("registry %+v", c)
	}
	if c := got["registry "+filepath.Join(home, ".claude-work", "sessions")]; c.Status != "info" {
		t.Errorf("no sessions dir %+v", c)
	}
	var channels []string
	for _, c := range a.Doctor() {
		if c.Name == "claude code notifications" {
			if c.Status != "info" {
				t.Errorf("S-5: information only, got %s", c.Status)
			}
			channels = append(channels, c.Evidence[:strings.Index(c.Evidence, ":")])
		}
	}
	want := []string{"preferredNotifChannel auto in " + filepath.Join(home, ".claude"),
		"preferredNotifChannel terminal_bell in " + filepath.Join(home, ".claude-work")}
	if strings.Join(channels, "|") != strings.Join(want, "|") {
		t.Errorf("channels %q", channels)
	}
	if c := got["iterm2 integration hook"]; c.Status != "info" || !strings.Contains(c.Evidence, filepath.Join(home, ".claude", "settings.json")) {
		t.Errorf("integration %+v", c)
	}
	os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"preferredNotifChannel":"iterm2"}`), 0o600)
	if !strings.Contains(byName()["claude code notifications"].Evidence+strings.Join(evidence(a.Doctor()), ""), "preferredNotifChannel iterm2 in "+filepath.Join(home, ".claude")) {
		t.Error("the default dir's global config ~/.claude.json")
	}
	for _, c := range New(WithHome(home), WithEnv(func(string) (string, bool) { return "", false })).Doctor() {
		if c.Name == "managed settings" {
			t.Errorf("no managed settings file named, none read: %+v", c)
		}
	}
	for body, want := range map[string]string{`{"allowManagedHooksOnly":true}`: "FAIL", `{"disableAllHooks":true}`: "FAIL",
		`{"model":"x"}`: "ok", `{`: "warn"} {
		os.WriteFile(managed, []byte(body), 0o600)
		if c := byName()["managed settings"]; c.Status != want {
			t.Errorf("%s: %+v", body, c)
		}
	}
}

func evidence(cs []agent.Check) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Evidence)
	}
	return out
}

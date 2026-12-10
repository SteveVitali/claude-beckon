package claudecode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/shim"
)

// The shape `claude agents --json` printed on 2026-12-09 (note 01 F5).
const agentsJSON = `[
 {"id":"9b8673b8","cwd":"/w/a","kind":"background","startedAt":1795992424839,"sessionId":"9b8673b8-c24c","name":"parked","state":"blocked"},
 {"pid":35913,"cwd":"/w/b","kind":"interactive","startedAt":1796623167947,"sessionId":"c3f9b190","name":"live","status":"idle"},
 {"pid":51617,"id":"87e8496a","cwd":"/w","kind":"background","sessionId":"87e8496a","name":"poller","status":"waiting","waitingFor":"input needed","state":"blocked","needs":"Pick a branch","extra":1}
]`

func TestListSessions(t *testing.T) {
	claude := shim.New(t, "", "claude", "CLAUDE_CONFIG_DIR") // REQ-TS-3
	claude.Answer("", agentsJSON+"\n", 0)
	bin := claude.Path
	dir := "/Users/u/.claude episteme"
	t.Setenv("CLAUDE_CONFIG_DIR", "/should/not/leak")
	obs, err := New(WithClaude(bin)).ListSessions(context.Background(), dir)
	if err != nil || len(obs) != 3 {
		t.Fatalf("%v %v", obs, err)
	}
	if c := claude.Calls(); len(c) != 1 || !slices.Equal(c[0].Args, []string{"agents", "--json"}) || c[0].Env["CLAUDE_CONFIG_DIR"] != dir {
		t.Errorf("argv/env %+v", c)
	}
	if o := obs[0]; o.Session.PID != 0 || o.SessionKind != agent.Background || o.Job != "9b8673b8" || o.Status != agent.StatusUnknown || o.Unknown {
		t.Errorf("parked entry %+v", o)
	}
	if o := obs[1]; o.Session.PID != 35913 || o.Status != agent.StatusIdle || o.SessionKind != agent.Interactive || o.Session.ConfigDir != dir || o.Source != agent.FromAgents {
		t.Errorf("live entry %+v", o)
	}
	if o := obs[2]; o.Status != agent.StatusWaiting || o.Block != agent.BlockQuestion || o.Needs != "Pick a branch" || o.Profile != "claude episteme" {
		t.Errorf("waiting entry %+v", o)
	}
	for _, o := range obs {
		if !o.UpdatedAt.IsZero() {
			t.Errorf("agents --json has no status time, got %v", o.UpdatedAt)
		}
	}
}

func TestListSessionsFailures(t *testing.T) {
	var pe *agent.PollError
	for name, answer := range map[string]func(*shim.Shim){
		"exit":    func(s *shim.Shim) { s.Answer("", "", 3); s.Stderr("", "boom") },
		"garbage": func(s *shim.Shim) { s.Answer("", "not json\n", 0) },
	} {
		claude := shim.New(t, "", "claude")
		answer(claude)
		_, err := New(WithClaude(claude.Path)).ListSessions(context.Background(), "/d")
		if !errors.As(err, &pe) || !pe.Unavailable || pe.Source != agent.FromAgents {
			t.Errorf("%s: %v", name, err)
		}
	}
	slow := shim.New(t, "", "claude")
	slow.Sleep("", "5")
	start := time.Now()
	_, err := New(WithClaude(slow.Path), WithAgentsTimeout(200*time.Millisecond)).ListSessions(context.Background(), "/d")
	if err == nil || time.Since(start) > 3*time.Second {
		t.Errorf("timeout not enforced: %v after %v", err, time.Since(start))
	}
	a := New(WithHome(t.TempDir()))
	t.Setenv("PATH", t.TempDir())
	defer func(old []string) { systemClaudes = old }(systemClaudes)
	systemClaudes = nil
	if _, err := a.ListSessions(context.Background(), "/d"); !errors.As(err, &pe) {
		t.Errorf("no claude: %v", err)
	}
}

func TestClaudeBinaryFallback(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, ".local", "bin", "claude")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	t.Setenv("PATH", t.TempDir())
	if got, err := New(WithHome(home)).claudeBinary(); err != nil || got != p {
		t.Errorf("%q %v", got, err)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate(strings.Repeat("é", 10), 5); got != "éé" {
		t.Errorf("%q", got)
	}
	if got := truncate("abc", 5); got != "abc" {
		t.Errorf("%q", got)
	}
}

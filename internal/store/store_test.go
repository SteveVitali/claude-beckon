package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/hook"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

func sample() *Snapshot {
	start := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	e := state.New(state.Options{})
	e.Apply(agent.Event{Kind: agent.UserPromptSubmit, Agent: "claude-code", Time: start.Add(time.Hour), Origin: agent.OriginUser,
		Session: agent.SessionRef{ConfigDir: "/h/.claude", PID: 7, Start: start, SessionID: "s"}}, &state.Terminal{Env: map[string]string{"TERM_PROGRAM": "iTerm.app"}})
	return &Snapshot{Written: start, Daemon: Daemon{PID: 1, Version: "dev", Heartbeat: start}, Sources: e.Health, Sessions: e.Sessions()}
}

func TestRoundTrip(t *testing.T) {
	p := Path(filepath.Join(t.TempDir(), "state"))
	s := sample()
	s.Schema = 9 // Write sets the schema it writes
	if err := Write(p, s); err != nil {
		t.Fatal(err)
	}
	got, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Schema != Schema || len(got.Sessions) != 1 || got.Sessions[0].State != state.Working ||
		got.Sessions[0].Key != "/h/.claude:7:1796814000" || got.Sessions[0].Terminal.Env["TERM_PROGRAM"] != "iTerm.app" {
		t.Errorf("round trip: %+v", got)
	}
	fi, _ := os.Stat(p)
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".*tmp"))
	if len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
	// An empty engine still writes a sessions array.
	if err := Write(p, &Snapshot{}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `"sessions": []`) || !strings.Contains(string(b), `"schema": 1`) {
		t.Errorf("empty snapshot: %s", b)
	}
}

// REQ-AR-3: readers refuse an unknown major version with a clear message.
func TestReadRefusesOtherSchemas(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"newer": `{"schema":2,"sessions":[]}`, "none": `{"sessions":[]}`} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o600)
		_, err := Read(p)
		if !errors.Is(err, ErrSchema) || !strings.Contains(err.Error(), "reads schema 1") {
			t.Errorf("%s: %v", name, err)
		}
	}
	p := filepath.Join(dir, "torn")
	os.WriteFile(p, []byte(`{"schema":1,`), 0o600)
	if _, err := Read(p); err == nil || errors.Is(err, ErrSchema) {
		t.Errorf("torn: %v", err)
	}
	if _, err := Read(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

// Readers ignore fields they do not know: within schema 1 fields are only added.
func TestReadIgnoresUnknownFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), FileName)
	os.WriteFile(p, []byte(`{"schema":1,"future":true,"sessions":[{"key":"k","state":"idle","later":{"x":1}}]}`), 0o600)
	s, err := Read(p)
	if err != nil || len(s.Sessions) != 1 || s.Sessions[0].Key != "k" {
		t.Errorf("%+v %v", s, err)
	}
}

// A rename over the old file: a reader racing the writer sees a whole snapshot.
func TestWriteIsAtomic(t *testing.T) {
	p := Path(t.TempDir())
	if err := Write(p, sample()); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			if err := Write(p, sample()); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
			if _, err := Read(p); err != nil {
				t.Fatalf("reader saw a partial snapshot: %v", err)
			}
		}
	}
}

// The secrets rule (REQ-AR-4, §3.2): a snapshot built from hook captures of a
// session whose environment holds credentials carries none of them, only
// the allowlisted terminal keys, and bounds the last message at 1 KB.
func TestSnapshotHoldsNoSecrets(t *testing.T) {
	poison := map[string]string{
		"CLAUDE_CODE_MESSAGING_TOKEN": "poison-msg-token-7f3a",
		"ANTHROPIC_API_KEY":           "poison-api-key-91c2",
		"GITHUB_TOKEN":                "poison-gh-token-55e0",
	}
	env := map[string]string{"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w0t0p0:ABC", "CLAUDE_PID": "4242"}
	for k, v := range poison {
		env[k] = v
	}
	// A Stop payload (testdata: Claude Code's field names stay out of this
	// package, REQ-AG-2) whose last message is 5 KB.
	tmpl, err := os.ReadFile(filepath.Join("testdata", "stop.json"))
	if err != nil {
		t.Fatal(err)
	}
	stdin := strings.Replace(string(tmpl), "PAD", strings.Repeat("y", 5000), 1)
	ad := claudecode.New(claudecode.WithHome(t.TempDir()))
	start := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	r := hook.Capture(hook.Input{
		Stdin: strings.NewReader(stdin), Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		Agent: ad, AgentID: ad.ID(), PID: 1, PPID: 4242,
		Now:      func() time.Time { return start.Add(time.Hour) },
		Getwd:    func() (string, error) { return "/w", nil },
		Lookup:   func(int) (proc.Info, error) { return proc.Info{PID: 4242, Start: start, TTY: "/dev/ttys001"}, nil },
		Ancestry: func(int) []proc.Info { return []proc.Info{{PID: 9, Name: "iTerm2"}} },
	})
	reg, _ := agent.NewRegistry(ad)
	ev, err := state.ToEvent(r, reg)
	if err != nil {
		t.Fatal(err)
	}
	e := state.New(state.Options{})
	e.Apply(ev, &state.Terminal{Env: r.Enrich.Terminal, TTY: r.Enrich.TTY, Ancestry: r.Enrich.Ancestry})
	p := Path(t.TempDir())
	if err := Write(p, &Snapshot{Sessions: e.Sessions(), Sources: e.Health}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for k, v := range poison {
		if strings.Contains(string(b), v) || strings.Contains(string(b), k) {
			t.Errorf("state.json holds %s", k)
		}
	}
	s, _ := Read(p)
	if got := s.Sessions[0]; len(got.LastMessage) > claudecode.MaxText || got.Terminal.Env["ITERM_SESSION_ID"] != "w0t0p0:ABC" || len(got.Terminal.Env) != 2 {
		t.Errorf("last message %d bytes, terminal %v", len(got.LastMessage), got.Terminal.Env)
	}
}

// The readers' daemon check (REQ-UI-3, REQ-AR-10): the heartbeat's mtime at
// most StaleAfter old.
func TestDaemonUp(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	if DaemonUp(dir, now) {
		t.Error("up with no heartbeat")
	}
	hb := filepath.Join(dir, HeartbeatName)
	if err := os.WriteFile(hb, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		age time.Duration
		up  bool
	}{{0, true}, {StaleAfter, true}, {StaleAfter + time.Second, false}, {time.Hour, false}} {
		mt := now.Add(-c.age)
		if err := os.Chtimes(hb, mt, mt); err != nil {
			t.Fatal(err)
		}
		if got := DaemonUp(dir, now); got != c.up {
			t.Errorf("heartbeat %v old: up %v, want %v", c.age, got, c.up)
		}
	}
}

// ADR-019: registry_start_mismatch is additive to schema 1, both ways: it is
// always written, a reader built before it ignores it, and a state.json
// written before it reads with this code.
func TestHealthCompatibility(t *testing.T) {
	var old struct { // state.Health as schema 1 shipped it (T4-T8)
		Sources struct {
			RegistryUnavailable int `json:"registry_unavailable"`
			RegistrySkipped     int `json:"registry_skipped"`
			RegistryUnknown     int `json:"registry_unknown"`
			AgentsFailed        int `json:"agents_failed"`
			SpoolBad            int `json:"spool_bad"`
			SpoolIgnored        int `json:"spool_ignored"`
			EventsApplied       int `json:"events_applied"`
		} `json:"sources"`
	}
	b, _ := json.Marshal(Snapshot{Sources: state.Health{RegistryUnknown: 2, EventsApplied: 5}})
	if err := json.Unmarshal(b, &old); err != nil || old.Sources.EventsApplied != 5 || old.Sources.RegistryUnknown != 2 || !strings.Contains(string(b), `"registry_start_mismatch":0`) {
		t.Errorf("new → schema-1 reader: %s %v", b, err)
	}
	p := filepath.Join(t.TempDir(), FileName)
	os.WriteFile(p, []byte(`{"schema":1,"sources":{"registry_unavailable":0,"registry_skipped":0,"registry_unknown":0,"agents_failed":0,
"spool_bad":0,"spool_ignored":0,"events_applied":2756},"sessions":[{"key":"/h/.claude:6659:1796866570","pid":6659,"state":"error"}]}`), 0o600)
	if s, err := Read(p); err != nil || s.Sources.EventsApplied != 2756 || s.Sources.RegistryStartMismatch != 0 || len(s.Sessions) != 1 {
		t.Errorf("schema-1 state.json: %+v %v", s, err)
	}
}

package codex_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/codex"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// row is one recorded hook run: seconds since the first, and its payload
// (testdata/traces/agents/codex-sandbox, ADR-034; sanitised).
type row struct {
	DT      float64         `json:"dt"`
	Payload json.RawMessage `json:"payload"`
}

func trace(t *testing.T) []row {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "..", "testdata", "traces", "agents", "codex-sandbox", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []row
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var r row
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}
	return rows
}

// event runs one payload through the hook side and the daemon side, as the
// spool would carry it.
func event(t *testing.T, a *codex.Adapter, raw []byte) (agent.Event, error) {
	t.Helper()
	c, err := a.CaptureHook(raw, func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	return a.ParseHookEvent(bytes.NewReader(c.Payload), nil)
}

// Every recorded event parses; the subagent's own prompt is not the
// operator's; its tool events belong to its thread; the capture keeps no
// prompt, transcript path or tool output.
func TestParseRecordedEvents(t *testing.T) {
	a := codex.New(codex.WithHome("/Users/operator"))
	var kinds []string
	for _, r := range trace(t) {
		c, _ := a.CaptureHook(r.Payload, nil)
		for _, gone := range []string{"prompt", "transcript_path", "tool_response", "model", "permission_mode"} {
			if bytes.Contains(c.Payload, []byte(`"`+gone+`"`)) {
				t.Errorf("capture kept %q: %s", gone, c.Payload)
			}
		}
		if c.ConfigDir != "/Users/operator/.codex" {
			t.Errorf("config dir %q", c.ConfigDir)
		}
		ev, err := event(t, a, r.Payload)
		if errors.Is(err, agent.ErrUnsupportedEvent) {
			kinds = append(kinds, "-")
			continue
		}
		if err != nil {
			t.Fatalf("%.3f: %v", r.DT, err)
		}
		k := string(ev.Kind)
		if ev.Thread != "" {
			k += "@sub"
		}
		kinds = append(kinds, k)
		if ev.Kind == agent.PermissionRequest && (ev.Block != agent.BlockPermission || ev.Tool.Detail != "touch /Users/operator/beckon-codex-approval-test") {
			t.Errorf("permission %+v %+v", ev, ev.Tool)
		}
		if ev.Kind == agent.SubagentStart && (ev.Subagent == nil || ev.Subagent.ID == "" || ev.Subagent.Type != "default") {
			t.Errorf("subagent %+v", ev.Subagent)
		}
	}
	want := "SessionStart UserPromptSubmit PreToolUse PostToolUse Stop SubagentStart - PreToolUse@sub PostToolUse@sub SubagentStop " +
		"UserPromptSubmit PreToolUse Stop UserPromptSubmit PreToolUse PermissionRequest Interrupt SessionEnd"
	if got := strings.Join(kinds, " "); got != want {
		t.Errorf("kinds\n got: %s\nwant: %s", got, want)
	}
}

// The recorded session through the engine, with the process table Codex had:
// the background `zsh -c sleep 45` ran from 92.3 s to 137.3 s. Each turn
// that left work running goes background and is done only when that work
// ends; the denied approval closes with no banner (REQ-AG-3, REQ-AG-5).
func TestReplayRecordedSession(t *testing.T) {
	a := codex.New(codex.WithHome("/Users/operator"))
	t0 := time.Date(2026, 12, 15, 18, 53, 8, 0, time.UTC)
	start := t0.Add(-time.Minute)
	e := state.New(state.Options{Probed: func(id string) bool { return id == codex.ID }})
	key := state.Key("/Users/operator/.codex", 4242, start)
	shellFrom, shellTo := 92.289, 137.3
	var log []string
	note := func(dt float64, cs []state.Change) {
		for _, c := range cs {
			s := string(c.To) + "/" + string(c.Cause)
			if c.Cause == state.CauseQuiescent && c.AfterBackground {
				s += "+bg"
			}
			log = append(log, s)
		}
	}
	poll := func(dt float64) {
		now := t0.Add(time.Duration(dt * float64(time.Second)))
		var kids []agent.Proc
		if dt >= shellFrom && dt < shellTo {
			kids = append(kids, agent.Proc{PID: 31563, PPID: 4242, Args: "/bin/zsh -c sleep 45; echo second-bg",
				Start: t0.Add(time.Duration(shellFrom * float64(time.Second)))})
		}
		note(dt, e.ObserveWork(key, a.Work(kids), now))
		note(dt, e.Tick(now))
	}
	next := 2.0
	for _, r := range trace(t) {
		for ; next < r.DT; next += 2 {
			poll(next)
		}
		ev, err := event(t, a, r.Payload)
		if err != nil {
			continue
		}
		ev.Time = t0.Add(time.Duration(r.DT * float64(time.Second)))
		ev.Session.ConfigDir, ev.Session.PID, ev.Session.Start = "/Users/operator/.codex", 4242, start
		note(r.DT, e.Apply(ev, nil))
	}
	want := "idle/new working/prompt done/stop background/stop " + // the subagent is reported after the Stop
		"done/stop done/quiescent+bg " + // its SubagentStop, then a poll and the confirmation
		"working/prompt done/stop background/stop done/stop done/quiescent+bg " + // the background shell
		"working/prompt blocked/blocked idle/ended-without-stop " + // the denied approval
		"exited/end"
	if got := strings.Join(log, " "); got != want {
		t.Errorf("changes\n got: %s\nwant: %s", got, want)
	}
}

// init then uninstall restores a hooks.json with the operator's own hooks
// byte for byte; a missing file is created on install.
func TestHooksRoundTrip(t *testing.T) {
	dir := t.TempDir()
	exe := "/opt/homebrew/bin/claude-beckon"
	a := codex.New(codex.WithExecutable(exe))
	file := a.HookFile(dir)
	if err := a.InstallHooks(dir); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.HooksPresent(dir); !ok || err != nil {
		t.Fatalf("present after install into a new file: %v %v", ok, err)
	}
	b, _ := os.ReadFile(file)
	if !strings.Contains(string(b), `"'/opt/homebrew/bin/claude-beckon' hook --agent codex"`) || strings.Count(string(b), "hook --agent codex") != len(codex.HookEvents) {
		t.Fatalf("hooks.json:\n%s", b)
	}
	own := `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "~/bin/ding.sh", "timeout": 3}]}]}}` + "\n"
	os.WriteFile(file, []byte(own), 0o600)
	if err := a.InstallHooks(dir); err != nil {
		t.Fatal(err)
	}
	if err := a.UninstallHooks(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != own {
		t.Errorf("uninstall did not restore the file:\n%s", b)
	}
}

func TestConfigDirs(t *testing.T) {
	home := t.TempDir()
	a := codex.New(codex.WithHome(home), codex.WithEnv(func(string) (string, bool) { return "", false }))
	if ds, _ := a.DiscoverConfigDirs(); len(ds) != 0 {
		t.Errorf("a missing ~/.codex was discovered: %v", ds)
	}
	os.Mkdir(filepath.Join(home, ".codex"), 0o700)
	if ds, _ := a.DiscoverConfigDirs(); len(ds) != 1 || ds[0] != filepath.Join(home, ".codex") {
		t.Errorf("dirs %v", ds)
	}
	other := t.TempDir()
	a = codex.New(codex.WithHome(home), codex.WithEnv(func(k string) (string, bool) { return other, k == "CODEX_HOME" }))
	if cds, _ := a.ConfigDirs(); len(cds) != 1 || cds[0].Path != other || cds[0].Origin != agent.OriginEnv || !cds[0].Exists {
		t.Errorf("CODEX_HOME %+v", cds)
	}
}

// Degraded mode posts for a permission request and the operator's turn
// ending, never for a subagent's.
func TestCritical(t *testing.T) {
	a := codex.New()
	for raw, want := range map[string]bool{
		`{"hook_event_name":"PermissionRequest"}`:             true,
		`{"hook_event_name":"Stop"}`:                          true,
		`{"hook_event_name":"Stop","agent_id":"x"}`:           false,
		`{"hook_event_name":"PreToolUse","tool_name":"Bash"}`: false,
	} {
		if got := a.Critical(json.RawMessage(raw)); got != want {
			t.Errorf("%s: %v", raw, got)
		}
	}
}

func TestDoctorTrust(t *testing.T) {
	for seen, want := range map[bool]string{true: "ok", false: "warn"} {
		c := codex.New(codex.WithSeen(func() bool { return seen })).Doctor()
		if len(c) != 1 || c[0].Status != want {
			t.Errorf("seen=%v: %+v", seen, c)
		}
	}
	if c := codex.New().Doctor(); c[0].Status != "info" || !strings.Contains(c[0].Evidence, "/hooks") {
		t.Errorf("unknown: %+v", c)
	}
}

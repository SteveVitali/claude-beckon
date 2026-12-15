package devin_test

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
	"github.com/SteveVitali/claude-beckon/internal/agent/devin"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// row is one recorded hook run (testdata/traces/agents/devin-sandbox,
// ADR-034; sanitised).
type row struct {
	DT      float64         `json:"dt"`
	Payload json.RawMessage `json:"payload"`
}

func trace(t *testing.T) []row {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "..", "testdata", "traces", "agents", "devin-sandbox", "events.jsonl"))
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

func event(t *testing.T, a *devin.Adapter, raw []byte) (agent.Event, json.RawMessage, error) {
	t.Helper()
	c, err := a.CaptureHook(raw, nil)
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	ev, err := a.ParseHookEvent(bytes.NewReader(c.Payload), nil)
	return ev, c.Payload, err
}

// Every recorded event parses: the background run_subagent starts an inferred
// subagent, the question blocks until its answer, approvals block; the
// capture keeps no prompt and no tool output but run_subagent's.
func TestParseRecordedEvents(t *testing.T) {
	a := devin.New(devin.WithHome("/Users/operator"))
	var kinds []string
	for _, r := range trace(t) {
		ev, p, err := event(t, a, r.Payload)
		if bytes.Contains(p, []byte(`"prompt"`)) || bytes.Contains(p, []byte("User answered")) || bytes.Contains(p, []byte("Command running")) {
			t.Errorf("%.3f: capture kept text it must drop: %s", r.DT, p)
		}
		if errors.Is(err, agent.ErrUnsupportedEvent) {
			kinds = append(kinds, "-")
			continue
		}
		if err != nil {
			t.Fatalf("%.3f: %v", r.DT, err)
		}
		k := string(ev.Kind)
		if ev.Block != "" {
			k += ":" + string(ev.Block)
		}
		kinds = append(kinds, k)
		if ev.Kind == agent.SubagentStart && (ev.Subagent.ID != "9450c42b" || !ev.Subagent.Inferred || ev.Subagent.Type != "general") {
			t.Errorf("subagent %+v", ev.Subagent)
		}
		if ev.Block == agent.BlockQuestion && ev.Tool.Detail != "Pick a colour" {
			t.Errorf("question detail %q", ev.Tool.Detail)
		}
	}
	want := "SessionStart UserPromptSubmit PreToolUse SubagentStart Stop PreToolUse Stop " +
		"UserPromptSubmit PreToolUse PermissionRequest:permission PostToolUse Stop " +
		"UserPromptSubmit PreToolUse PermissionRequest:permission PostToolUse Stop " +
		"UserPromptSubmit PermissionRequest:question PostToolUse Stop SessionEnd"
	if got := strings.Join(kinds, " "); got != want {
		t.Errorf("kinds\n got: %s\nwant: %s", got, want)
	}
}

// The recorded session through the engine, with the process table Devin had:
// `bash -c sleep 30` from 345.1 s to 375.1 s and `bash -c sleep 45` from
// 437.0 s to 482.0 s, under the acp process. The background subagent holds
// its turn until the continuation Stop; each background shell holds its turn
// until it ends, the second one across the next prompt (REQ-AG-4, REQ-AG-5).
func TestReplayRecordedSession(t *testing.T) {
	a := devin.New(devin.WithHome("/Users/operator"))
	t0 := time.Date(2026, 12, 15, 18, 43, 0, 0, time.UTC)
	start := t0.Add(-time.Minute)
	e := state.New(state.Options{Probed: func(id string) bool { return id == devin.ID }})
	dir := "/Users/operator/.config/devin"
	key := state.Key(dir, 68226, start)
	shells := []struct{ from, to float64 }{{345.122, 375.122}, {436.958, 481.958}}
	sec := func(dt float64) time.Time { return t0.Add(time.Duration(dt * float64(time.Second))) }
	var log []string
	note := func(cs []state.Change) {
		for _, c := range cs {
			s := string(c.To) + "/" + string(c.Cause)
			if c.Cause == state.CauseQuiescent && c.AfterBackground {
				s += "+bg"
			}
			log = append(log, s)
		}
	}
	poll := func(dt float64) {
		var kids []agent.Proc
		for i, sh := range shells {
			if dt >= sh.from && dt < sh.to {
				kids = append(kids, agent.Proc{PID: 66370 + i, PPID: 68226, Args: "bash -c sleep 30; echo bg-finished .", Start: sec(sh.from)})
			}
		}
		note(e.ObserveWork(key, a.Work(kids), sec(dt)))
		note(e.Tick(sec(dt)))
	}
	next := 2.0
	for _, r := range trace(t) {
		for ; next < r.DT; next += 2 {
			poll(next)
		}
		ev, _, err := event(t, a, r.Payload)
		if err != nil {
			continue
		}
		ev.Time = sec(r.DT)
		ev.Session.ConfigDir, ev.Session.PID, ev.Session.Start = dir, 68226, start
		note(e.Apply(ev, nil))
	}
	want := "idle/new working/prompt background/stop working/turn done/stop done/quiescent+bg " + // background subagent
		"working/prompt blocked/blocked working/unblocked done/stop background/stop done/stop done/quiescent+bg " + // shell 1
		"working/prompt blocked/blocked working/unblocked done/stop background/stop " + // shell 2 starts
		"working/prompt blocked/blocked working/unblocked done/stop background/stop done/stop done/quiescent+bg " + // question, then shell 2 ends
		"exited/end"
	if got := strings.Join(log, " "); got != want {
		t.Errorf("changes\n got: %s\nwant: %s", got, want)
	}
}

// init then uninstall restores a config.json holding the operator's settings
// and own hooks byte for byte.
func TestHooksRoundTrip(t *testing.T) {
	home := t.TempDir()
	exe := "/opt/homebrew/bin/claude-beckon"
	a := devin.New(devin.WithHome(home), devin.WithExecutable(exe))
	dir := filepath.Join(home, ".config", "devin")
	os.MkdirAll(dir, 0o700)
	own := `{
  "permission_mode": "auto",
  "hooks": {
    "Stop": [
      {
        "matcher": "",
        "hooks": [
          {
            "type": "command",
            "command": "/Users/operator/.config/devin/hooks/iterm-title.sh"
          }
        ]
      }
    ]
  }
}
`
	os.WriteFile(a.HookFile(dir), []byte(own), 0o600)
	if ds, _ := a.DiscoverConfigDirs(); len(ds) != 1 || ds[0] != dir {
		t.Fatalf("dirs %v", ds)
	}
	if err := a.InstallHooks(dir); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(a.HookFile(dir))
	if ok, _ := a.HooksPresent(dir); !ok || !strings.Contains(string(b), "iterm-title.sh") || !strings.Contains(string(b), `"permission_mode": "auto"`) {
		t.Fatalf("after install:\n%s", b)
	}
	if err := a.UninstallHooks(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(a.HookFile(dir)); string(b) != own {
		t.Errorf("uninstall did not restore the file:\n%s", b)
	}
}

func TestCritical(t *testing.T) {
	a := devin.New()
	for raw, want := range map[string]bool{
		`{"hook_event_name":"PermissionRequest"}`:                          true,
		`{"hook_event_name":"Stop"}`:                                       true,
		`{"hook_event_name":"PreToolUse","tool_name":"ask_user_question"}`: true,
		`{"hook_event_name":"PreToolUse","tool_name":"exec"}`:              false,
	} {
		if got := a.Critical(json.RawMessage(raw)); got != want {
			t.Errorf("%s: %v", raw, got)
		}
	}
}

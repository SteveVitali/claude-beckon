package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Token-shaped strings are assembled at run time so none is ever committed
// as a literal (secret scanners would flag the test, and rightly).
func tokens() map[string]string {
	r := func(s string, n int) string { return strings.Repeat(s, n) }
	return map[string]string{
		"anthropic": "sk-" + "ant-api03-" + r("Ab9_", 10),
		"openai":    "sk-" + r("a1B2", 8),
		"github":    "gh" + "p_" + r("x7Y9", 9),
		"aws":       "AK" + "IA" + r("Q7", 8),
		"slack":     "xo" + "xb-" + r("12ab-", 4),
		"bearer":    "Bearer " + r("eyJ0eXAi", 4),
		"pem":       "-----BEGIN RSA " + "PRIVATE KEY-----",
	}
}

func rec(t float64, env map[string]string, payload string) captured {
	return captured{T: t, PPIDComm: "claude", PPIDTTY: "ttys025", Env: env, Payload: json.RawMessage(payload)}
}

// The ticket's fourth AC: a fixture holding a token-shaped string anywhere is
// rejected whole, and nothing is written.
func TestSanitiseRejectsTokens(t *testing.T) {
	for name, tok := range tokens() {
		for where, recs := range map[string][]captured{
			"payload": {rec(1, nil, `{"prompt":"use `+tok+` please"}`)},
			"env":     {rec(1, map[string]string{"TERM_PROGRAM": tok}, `{}`)},
		} {
			if _, _, err := sanitise(recs, nil, "/Users/someone", SandboxRoot); !errors.Is(err, ErrTokenShaped) {
				t.Errorf("%s in %s: err = %v, want ErrTokenShaped", name, where, err)
			}
		}
		reg := [][]byte{[]byte(`{"t":2,"pid":1,"status":"` + tok + `"}`)}
		r := rec(1, nil, `{}`)
		r.PPID = 1
		if _, _, err := sanitise([]captured{r}, reg, "/h", SandboxRoot); !errors.Is(err, ErrTokenShaped) {
			t.Errorf("%s in registry: err = %v", name, err)
		}
	}
	out := filepath.Join(t.TempDir(), "S")
	run := t.TempDir()
	os.MkdirAll(filepath.Join(run, "trace"), 0o700)
	b, _ := json.Marshal(rec(1, nil, `{"x":"`+tokens()["github"]+`"}`))
	os.WriteFile(filepath.Join(run, "trace", "1_1_Stop.json"), b, 0o600)
	if err := sanitiseCmd([]string{"-run", run, "-out", out}); !errors.Is(err, ErrTokenShaped) {
		t.Errorf("sanitiseCmd err = %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("a rejected fixture was written")
	}
}

func TestSanitise(t *testing.T) {
	env := map[string]string{"TERM_PROGRAM": "iTerm.app", "CLAUDE_CONFIG_DIR": "/Users/someone/.claude-x",
		"CLAUDE_CODE_MESSAGING_TOKEN": "opaque", "PATH": "/usr/bin", "HOME": "/Users/someone"}
	recs := []captured{rec(100.0, env, `{"cwd":"/Users/someone/p"}`), rec(101.25, nil, `{}`)}
	recs[0].PPID = 7
	reg := [][]byte{[]byte(`{"t":100.5,"pid":7,"status":"busy"}`), []byte(`not json`)}
	events, registry, err := sanitise(recs, reg, "/Users/someone/", "/Users/someone/")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(events)), "\n")
	var e0, e1 event
	json.Unmarshal([]byte(lines[0]), &e0)
	json.Unmarshal([]byte(lines[1]), &e1)
	if len(lines) != 2 || e0.DT != 0 || e1.DT != 1.25 {
		t.Errorf("events %s", events)
	}
	if len(e0.Env) != 2 || e0.Env["CLAUDE_CONFIG_DIR"] != "/Users/u/.claude-x" {
		t.Errorf("env %v; want only allowlisted keys, home rewritten", e0.Env)
	}
	if bytes.Contains(events, []byte("steve")) || !bytes.Contains(events, []byte(`"/Users/u/p"`)) {
		t.Errorf("home not rewritten: %s", events)
	}
	if strings.TrimSpace(string(registry)) != `{"dt":0.5,"pid":7,"status":"busy"}` {
		t.Errorf("registry %s", registry)
	}
}

// OPEN FINDINGS 2026-12-10 (T9): the sanitiser passed registry names and
// prompts through. A session outside the sandbox root is refused whole (its
// prompts are real); other sessions' registry lines are dropped; names
// become session-N.
func TestSanitisePrivacy(t *testing.T) {
	for _, cwd := range []string{"/Users/someone/work/private-proj", "/private/tmpx/p", "/private/tmp/../../Users/someone"} {
		_, _, err := sanitise([]captured{rec(1, nil, `{"cwd":"`+cwd+`","prompt":"real words"}`)}, nil, "/Users/someone", SandboxRoot)
		if !errors.Is(err, ErrOutsideSandbox) {
			t.Errorf("cwd %s: err = %v, want ErrOutsideSandbox", cwd, err)
		}
	}
	r := rec(1, map[string]string{"CLAUDE_PID": "42"}, `{"cwd":"/private/tmp/beckon-t9/proj"}`)
	reg := [][]byte{
		[]byte(`{"t":1,"pid":42,"name":"Real Title A"}`),
		[]byte(`{"t":2,"pid":99,"name":"Someone Else's Session"}`),
		[]byte(`{"t":3,"pid":42,"name":"Real Title B"}`),
		[]byte(`{"t":4,"pid":42,"name":"Real Title A"}`),
	}
	_, out, err := sanitise([]captured{r}, reg, "/Users/someone", SandboxRoot)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"dt":0,"name":"session-1","pid":42}` + "\n" + `{"dt":2,"name":"session-2","pid":42}` + "\n" + `{"dt":3,"name":"session-1","pid":42}` + "\n"
	if string(out) != want {
		t.Errorf("registry\n%s\nwant\n%s", out, want)
	}
}

func traceFiles(t *testing.T) []string {
	files, _ := filepath.Glob("../../testdata/traces/*/*.jsonl")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	return files
}

// The committed fixtures pass the sanitiser's own checks: nothing
// token-shaped, no env key outside CaptureEnv. (An invariant over the fixture
// set, not a count of it.)
func TestCommittedFixturesAreClean(t *testing.T) {
	for _, f := range traceFiles(t) {
		b, _ := os.ReadFile(f)
		if m := tokenShapes.Find(b); m != nil {
			t.Errorf("%s holds a token-shaped string", f)
		}
		if bytes.Contains(b, []byte("MESSAGING_TOKEN")) {
			t.Errorf("%s names the messaging token", f)
		}
		if filepath.Base(f) != "events.jsonl" {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var e event
			json.Unmarshal(sc.Bytes(), &e)
			for k := range e.Env {
				if !slices.Contains(CaptureEnv, k) {
					t.Errorf("%s: env key %s is outside CaptureEnv", f, k)
				}
			}
		}
	}
	if slices.ContainsFunc(CaptureEnv, func(k string) bool { return strings.Contains(k, "TOKEN") || strings.Contains(k, "KEY") }) {
		t.Error("CaptureEnv holds a credential key")
	}
}

func TestCaptureHook(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "trace")
	env := map[string]string{"TERM_PROGRAM": "iTerm.app", "CLAUDE_CODE_MESSAGING_TOKEN": "tok-7", "AWS_SECRET_ACCESS_KEY": "aws-7"}
	captureHook(strings.NewReader(`{"hook_event_name":"Stop","session_id":"s"}`), func(k string) string { return env[k] }, dir)
	captureHook(strings.NewReader(`not json`), func(string) string { return "" }, dir)
	captureHook(strings.NewReader(`{}`), func(string) string { return "" }, "") // no trace dir: nothing, no panic
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	slices.Sort(files)
	if len(files) != 2 || !strings.HasSuffix(files[0], "_Stop.json") && !strings.HasSuffix(files[1], "_Stop.json") {
		t.Fatalf("files %v", files)
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		var r captured
		if json.Unmarshal(b, &r) != nil || r.PPID != os.Getppid() || r.PPIDComm == "" {
			t.Errorf("%s: %s", f, b)
		}
		if bytes.Contains(b, []byte("tok-7")) || bytes.Contains(b, []byte("aws-7")) {
			t.Errorf("%s recorded a credential", f)
		}
	}
}

func TestCheckSandbox(t *testing.T) {
	home := t.TempDir()
	os.Mkdir(filepath.Join(home, ".claude"), 0o700)
	os.Symlink(filepath.Join(home, ".claude"), filepath.Join(home, "link"))
	cfg := t.TempDir()
	for sandbox, ok := range map[string]bool{
		"/private/tmp/beckon-trace":                  true,
		filepath.Join(home, "scratch", "trace"):      true,
		home:                                         false,
		filepath.Join(home, ".claude", "x"):          false,
		filepath.Join(home, ".claude-episteme", "x"): false,
		filepath.Join(home, "link", "x"):             false, // a symlink into ~/.claude
		filepath.Join(cfg, "sub"):                    false, // inside -config-dir
		"relative/dir":                               false,
	} {
		if err := checkSandbox(sandbox, home, cfg); (err == nil) != ok {
			t.Errorf("checkSandbox(%s) = %v, want ok=%v", sandbox, err, ok)
		}
	}
	if filepath.Base(settingsPath("/s")) == "settings.json" {
		t.Error("the capture settings file is named settings.json")
	}
}

func TestCaptureSettings(t *testing.T) {
	b, err := captureSettings("/abs/trace-capture")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Hooks map[string][]struct {
			Hooks []map[string]any `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &s); err != nil || len(s.Hooks) != len(hookEvents) {
		t.Fatalf("settings %s (%v)", b, err)
	}
	for ev, groups := range s.Hooks {
		h := groups[0].Hooks[0]
		if len(groups) != 1 || h["command"] != "/abs/trace-capture" || h["async"] != false || h["type"] != "command" {
			t.Errorf("%s: %v", ev, groups)
		}
	}
	var top map[string]any
	json.Unmarshal(b, &top)
	if len(top) != 1 {
		t.Errorf("settings set more than hooks: %v", top)
	}
}

func TestSamplerLogsChangesUnderRoot(t *testing.T) {
	cfg := t.TempDir()
	os.Mkdir(filepath.Join(cfg, "sessions"), 0o700)
	write := func(name, cwd, status string) {
		b, _ := json.Marshal(map[string]any{"pid": 42, "cwd": cwd, "status": status, "sessionId": "s", "messagingSocketPath": "/x"})
		os.WriteFile(filepath.Join(cfg, "sessions", name), b, 0o600)
	}
	write("42.json", "/private/tmp/beckon-trace/proj", "busy")
	write("43.json", "/Users/u/elsewhere", "busy")
	s := &sampler{dirs: []string{cfg}, root: "/private/tmp/beckon-trace", children: func(int) []string { return []string{} }, last: map[int]string{}}
	var out bytes.Buffer
	now := time.Unix(100, 0)
	s.poll(now, &out)
	s.poll(now, &out) // unchanged: no line
	write("42.json", "/private/tmp/beckon-trace/proj", "idle")
	s.poll(now, &out)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"busy"`) || !strings.Contains(lines[1], `"idle"`) {
		t.Errorf("sampler wrote %q", out.String())
	}
	if strings.Contains(out.String(), "messagingSocketPath") {
		t.Error("the sampler recorded a field outside its schema")
	}
}

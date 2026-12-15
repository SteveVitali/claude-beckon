package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/hook"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// Values no spool file may ever contain (REQ-AR-4): they stand for the
// messaging token and credentials Claude Code's environment can hold.
var poison = map[string]string{
	"CLAUDE_CODE_MESSAGING_TOKEN": "poison-messaging-token-7f3a",
	"ANTHROPIC_API_KEY":           "poison-api-key-91c2",
	"GITHUB_TOKEN":                "poison-gh-token-55e0",
	"AWS_SECRET_ACCESS_KEY":       "poison-aws-secret-0b8d",
}

type traceLine struct {
	Env     map[string]string `json:"env"`
	Payload json.RawMessage   `json:"payload"`
}

func readTraces(t *testing.T) map[string][]traceLine {
	files, _ := filepath.Glob("../../testdata/traces/*/events.jsonl")
	out := map[string][]traceLine{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var l traceLine
			if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			out[filepath.Base(filepath.Dir(f))] = append(out[filepath.Base(filepath.Dir(f))], l)
		}
	}
	if len(out) == 0 {
		t.Fatal("no traces under testdata/traces")
	}
	return out
}

func hookGlobals(t *testing.T, env map[string]string) *globals {
	return &globals{env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, home: t.TempDir(), goos: "darwin"}
}

// The ticket's first AC (fixture-verified): every committed trace payload,
// replayed through `hook` with its recorded environment plus credentials,
// yields one well-formed spool file with the enrichment present and nothing
// from outside the allowlist.
func TestHookReplaysEveryTrace(t *testing.T) {
	state := t.TempDir()
	allowedKeys := append(slices.Clone(hook.TerminalEnv), claudecode.KindMarkers...)
	n := 0
	for scenario, lines := range readTraces(t) {
		for i, l := range lines {
			env := map[string]string{paths.EnvStateDir: state}
			for k, v := range l.Env {
				env[k] = v
			}
			for k, v := range poison {
				env[k] = v
			}
			if _, ok := env["CLAUDE_PID"]; ok {
				env["CLAUDE_PID"] = strconv.Itoa(os.Getpid()) // the recorded pid is gone; use a live one
			}
			g := hookGlobals(t, env)
			g.hookDeadline = time.Minute // a content check: never lose an event to a slow machine
			wantDir := filepath.Join(g.home, ".claude")
			if d, ok := env["CLAUDE_CONFIG_DIR"]; ok {
				wantDir = filepath.Clean(d)
			}
			var out, errOut bytes.Buffer
			if code := runWith(g, []string{"hook"}, bytes.NewReader(l.Payload), &out, &errOut); code != 0 || out.Len()+errOut.Len() > 0 {
				t.Fatalf("%s[%d]: exit %d, output %q %q", scenario, i, code, out.String(), errOut.String())
			}
			n++
			es, err := spool.List(spool.Dir(state))
			if err != nil || len(es) != n {
				t.Fatalf("%s[%d]: %d spool files after %d events (%v)", scenario, i, len(es), n, err)
			}
			last := es[len(es)-1]
			raw, _ := os.ReadFile(last.Path)
			r, err := spool.Read(last)
			if err != nil {
				t.Fatalf("%s[%d]: %v", scenario, i, err)
			}
			checkRecord(t, scenario+"["+strconv.Itoa(i)+"]", r, raw, l, env, wantDir, allowedKeys)
		}
	}
}

func checkRecord(t *testing.T, at string, r *spool.Record, raw []byte, l traceLine, env map[string]string, wantDir string, allowedKeys []string) {
	t.Helper()
	e := r.Enrich
	if r.V != 1 || r.Agent != claudecode.ID || r.TS.IsZero() || r.Error != "" {
		t.Errorf("%s: head %+v", at, r)
	}
	if e.PID <= 0 || e.Start == nil || e.ConfigDir != wantDir || e.Profile == "" || e.Cwd == "" {
		t.Errorf("%s: enrichment missing: %+v", at, e)
	}
	_, bg := env["CLAUDE_JOB_DIR"]
	if bg != e.Background || (bg && (e.Terminal != nil || e.TTY != "" || e.Ancestry != nil)) || (!bg && len(e.Ancestry) != len(proc.Ancestry(e.PID))) {
		t.Errorf("%s: background %v, terminal identity %v %q %v", at, bg, e.Terminal, e.TTY, e.Ancestry)
	}
	for k := range e.Terminal {
		if !slices.Contains(hook.TerminalEnv, k) {
			t.Errorf("%s: terminal key %s outside the allowlist", at, k)
		}
	}
	for _, k := range hook.TerminalEnv {
		if v, ok := env[k]; ok && !bg && e.Terminal[k] != v {
			t.Errorf("%s: terminal %s = %q, want the session's %q (REQ-A-6)", at, k, e.Terminal[k], v)
		}
	}
	for k := range e.Markers {
		if !slices.Contains(claudecode.KindMarkers, k) {
			t.Errorf("%s: marker %s outside the allowlist", at, k)
		}
	}
	for k := range env {
		if !slices.Contains(allowedKeys, k) && bytes.Contains(raw, []byte(`"`+k+`"`)) {
			t.Errorf("%s: env key %s was recorded", at, k)
		}
	}
	for _, v := range poison {
		if bytes.Contains(raw, []byte(v)) {
			t.Errorf("%s: a credential value reached the spool", at)
		}
	}
	want, _ := claudecode.TrimPayload(l.Payload)
	var got, wantV any
	json.Unmarshal(r.Payload, &got)
	json.Unmarshal(want, &wantV)
	if !reflect.DeepEqual(got, wantV) {
		t.Errorf("%s: payload is not the trimmed trace payload", at)
	}
}

// The never-fail matrix (REQ-TS-4, REQ-CL-2, REQ-A-23): every case exits 0
// within 50 ms of in-process time and prints nothing. The 50 ms holds under
// strictTiming (the CI hook-gate step); elsewhere the deadline and the bound
// are both lifted, so the spool checks stay exact and a hang is still caught.
func TestHookNeverFails(t *testing.T) {
	big := func(n int) []byte { // a valid payload of exactly n bytes
		head, tail := `{"event":"UserPromptSubmit","prompt":"`, `"}`
		return []byte(head + strings.Repeat("a", n-len(head)-len(tail)) + tail)
	}
	never, neverW := io.Pipe() // a stdin that never closes (until the test ends)
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	roState, roSpool := t.TempDir(), t.TempDir()
	os.Mkdir(filepath.Join(roSpool, "spool"), 0o500)
	os.Chmod(roState, 0o500)
	t.Cleanup(func() { os.Chmod(roState, 0o700); os.Chmod(filepath.Join(roSpool, "spool"), 0o700) })

	type tc struct {
		stdin   io.Reader
		state   string // CLAUDE_BECKON_STATE_DIR; "" = a fresh dir
		write   func(string, *spool.Record, int) (string, error)
		spooled int // events expected in the spool; -1 = don't check
	}
	full := func(string, *spool.Record, int) (string, error) { return "", syscall.ENOSPC }
	cases := map[string]tc{
		"valid":                 {stdin: strings.NewReader(`{"event":"Stop"}`), spooled: 1},
		"malformed JSON":        {stdin: strings.NewReader(`{"event":`), spooled: 1},
		"not an object":         {stdin: strings.NewReader(`[1,2]`), spooled: 1},
		"empty stdin":           {stdin: strings.NewReader(""), spooled: 1},
		"binary stdin":          {stdin: bytes.NewReader([]byte{0, 0xff, 0xfe, '{'}), spooled: 1},
		"stdin never closes":    {stdin: never, spooled: 0},
		"missing state dir":     {stdin: strings.NewReader(`{}`), state: filepath.Join(t.TempDir(), "a", "b"), spooled: 1},
		"state dir unavailable": {stdin: strings.NewReader(`{}`), state: filepath.Join(file, "state"), spooled: -1},
		"read-only state dir":   {stdin: strings.NewReader(`{}`), state: roState, spooled: 0},
		"read-only spool dir":   {stdin: strings.NewReader(`{}`), state: roSpool, spooled: 0},
		"full disk":             {stdin: strings.NewReader(`{}`), write: full, spooled: 0},
		"write panics":          {stdin: strings.NewReader(`{}`), write: func(string, *spool.Record, int) (string, error) { panic("x") }, spooled: 0},
		"4 MiB payload":         {stdin: bytes.NewReader(big(hook.MaxPayload)), spooled: -1},
		"payload over 4 MiB":    {stdin: bytes.NewReader(big(hook.MaxPayload + 4096)), spooled: -1},
	}
	if os.Geteuid() == 0 {
		delete(cases, "read-only state dir")
		delete(cases, "read-only spool dir")
	}
	deadline, budget := hook.Deadline, 50*time.Millisecond
	if !strictTiming() {
		deadline, budget = time.Second, 2*time.Second
	}
	// The hook returns at its deadline and leaves its work running, as in
	// production, where the process then exits. Here the work outlives the
	// case, so the test waits for every one to end before the temp dirs it
	// writes into are removed (OPEN FINDINGS 2026-12-10: TempDir race).
	var works []<-chan struct{}
	defer func() {
		neverW.Close()
		for _, w := range works {
			select {
			case <-w:
			case <-time.After(30 * time.Second):
				t.Error("a hook's work never ended")
			}
		}
	}()
	for name, c := range cases {
		state := c.state
		if state == "" {
			state = t.TempDir()
		}
		g := hookGlobals(t, map[string]string{paths.EnvStateDir: state})
		g.spoolWrite, g.hookDeadline = c.write, deadline
		g.hookWait = func(done <-chan struct{}) { works = append(works, done) }
		var out, errOut bytes.Buffer
		t0 := time.Now()
		code := runWith(g, []string{"hook"}, c.stdin, &out, &errOut)
		if d := time.Since(t0); code != 0 || out.Len()+errOut.Len() > 0 || d > budget {
			t.Errorf("%s: exit %d in %v, output %q %q; want 0 within %v, silent", name, code, d, out.String(), errOut.String(), budget)
		}
		if c.spooled >= 0 {
			if es, _ := spool.List(spool.Dir(state)); len(es) != c.spooled {
				t.Errorf("%s: %d spool files, want %d", name, len(es), c.spooled)
			}
		}
	}
}

// A 4 MiB payload is read whole and spooled with its text trimmed, and a
// larger one is cut at 4 MiB and spooled as malformed (REQ-CL-2). Untimed:
// under the race detector the 4 MiB parse can exceed the deadline.
func TestHookPayloadLimit(t *testing.T) {
	for _, extra := range []int{0, 1} {
		payload := []byte(`{"prompt":"` + strings.Repeat("p", hook.MaxPayload-13+extra) + `"}`)
		g := hookGlobals(t, nil)
		a, _ := g.hookCapturer(claudecode.ID)
		in := g.hookInput(bytes.NewReader(payload), a)
		r := hook.Capture(in)
		if extra == 0 && (r.Error != "" || len(r.Payload) > 2*claudecode.MaxText) {
			t.Errorf("4 MiB payload: error %q, %d payload bytes", r.Error, len(r.Payload))
		}
		if extra == 1 && (r.Error == "" || r.Payload != nil) {
			t.Errorf("over 4 MiB: %q; want a malformed record", r.Error)
		}
	}
}

// The real binary, with real streams: exit 0 and nothing on stdout or stderr.
func TestHookBinaryIsSilent(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	bin := filepath.Join(t.TempDir(), "claude-beckon")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	stdin := `{"event":"Stop","session_id":"s"}`
	for name, c := range map[string]struct{ stdin, state string }{
		"event":       {stdin, t.TempDir()},
		"malformed":   {"{", t.TempDir()},
		"unavailable": {stdin, filepath.Join(file, "x")},
	} {
		cmd := exec.Command(bin, "hook")
		cmd.Stdin = strings.NewReader(c.stdin)
		cmd.Env = []string{"HOME=" + t.TempDir(), paths.EnvStateDir + "=" + c.state, "PATH=/usr/bin:/bin"}
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		if err := cmd.Run(); err != nil || out.Len()+errOut.Len() > 0 {
			t.Errorf("%s: %v, stdout %q, stderr %q", name, err, out.String(), errOut.String())
		}
		if name != "unavailable" {
			if es, _ := spool.List(spool.Dir(c.state)); len(es) != 1 {
				t.Errorf("%s: %d spool files, want 1", name, len(es))
			}
		}
	}
}

// strictTiming says whether timing assertions hold to the spec's numbers: the
// CI hook-gate step sets BECKON_HOOK_GATE=1 and runs the timed tests one
// package at a time without the race detector. Anywhere else (-race, a loaded
// laptop, every package at once) the bounds are loose and only a hang fails.
func strictTiming() bool { return os.Getenv("BECKON_HOOK_GATE") == "1" && !raceEnabled }

// `--agent` picks the adapter; no argument is Claude Code; an unknown id is
// refused, and the hook then spools nothing and still exits 0 (REQ-AG-3,
// REQ-AG-4, ADR-002).
func TestHookAgentArgument(t *testing.T) {
	for args, want := range map[string]string{"": claudecode.ID, "--agent claude-code": claudecode.ID,
		"--agent=nobody": "nobody", "--agent": claudecode.ID} {
		if got := hookAgentID(strings.Fields(args)); got != want {
			t.Errorf("%q → %q, want %q", args, got, want)
		}
	}
	g := hookGlobals(t, nil)
	if _, ok := g.hookCapturer("nobody"); ok {
		t.Error("an unknown agent has a capturer")
	}
}

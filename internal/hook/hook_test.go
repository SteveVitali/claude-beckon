package hook

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

var started = time.Unix(1796795900, 250000).UTC()

// fakeInput is a hook run with fake processes and the given environment.
func fakeInput(t testing.TB, stdin io.Reader, env map[string]string) Input {
	home := t.TempDir()
	return Input{
		Stdin: stdin, Home: home,
		Env:   func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		Agent: claudecode.New(claudecode.WithHome(home)), AgentID: claudecode.ID,
		PID: 900, PPID: 800,
		Now:   func() time.Time { return time.Unix(1796795979, 5) },
		Getwd: func() (string, error) { return "/w/proj", nil },
		Lookup: func(pid int) (proc.Info, error) {
			return proc.Info{PID: pid, PPID: 700, Start: started, TTY: "/dev/ttys025", Name: "claude"}, nil
		},
		Ancestry: func(int) []proc.Info { return []proc.Info{{PID: 700, Name: "zsh"}, {PID: 600, Name: "iTerm2"}} },
		Write:    spool.Write,
	}
}

func TestCaptureEnrichment(t *testing.T) {
	env := map[string]string{"CLAUDE_PID": "4242", "CLAUDE_CONFIG_DIR": "/Users/u/.claude-episteme",
		"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w1t0p13:E3", "CLAUDE_CODE_ENTRYPOINT": "cli",
		"TERM": "xterm-256color", "CLAUDE_CODE_MESSAGING_TOKEN": "tok-should-never-appear"}
	r := Capture(fakeInput(t, strings.NewReader(`{"a":1}`), env))
	e := r.Enrich
	if r.V != 1 || r.Agent != "claude-code" || !r.TS.Equal(time.Unix(1796795979, 5)) || r.Error != "" || string(r.Payload) != `{"a":1}` {
		t.Errorf("record head %+v", r)
	}
	if e.PID != 4242 || e.PIDFrom != "env" || e.Start == nil || !e.Start.Equal(started) || e.TTY != "/dev/ttys025" {
		t.Errorf("process identity %+v", e)
	}
	if e.ConfigDir != "/Users/u/.claude-episteme" || e.Profile != "episteme" || e.Cwd != "/w/proj" || e.Markers["CLAUDE_CODE_ENTRYPOINT"] != "cli" {
		t.Errorf("profile/cwd/markers %+v", e)
	}
	if len(e.Terminal) != 2 || e.Terminal["TERM_PROGRAM"] != "iTerm.app" || len(e.Ancestry) != 2 || e.Ancestry[1].Name != "iTerm2" {
		t.Errorf("terminal identity %+v", e)
	}
	b, _ := spool.Encode(r)
	if bytes.Contains(b, []byte("tok-should-never-appear")) || bytes.Contains(b, []byte(`"TERM"`)) {
		t.Errorf("a key outside the allowlist was recorded: %s", b)
	}
}

func TestCaptureFallsBackToParent(t *testing.T) {
	in := fakeInput(t, strings.NewReader(`{}`), nil)
	in.Lookup = func(int) (proc.Info, error) { return proc.Info{}, proc.ErrNoProcess }
	e := Capture(in).Enrich
	if e.PID != 800 || e.PIDFrom != "ppid" || e.Start != nil || e.TTY != "" {
		t.Errorf("%+v; want the parent, and no start or tty when it cannot be read", e)
	}
}

// REQ-D-8: a background session keeps its process identity but no terminal
// identity at all.
func TestCaptureBackgroundDiscardsTerminal(t *testing.T) {
	env := map[string]string{"CLAUDE_JOB_DIR": "/Users/u/.claude/jobs/5d", "TERM_SESSION_ID": "w1t0p5:D1", "TERM_PROGRAM": "iTerm.app"}
	e := Capture(fakeInput(t, strings.NewReader(`{}`), env)).Enrich
	if !e.Background || e.Terminal != nil || e.TTY != "" || e.Ancestry != nil {
		t.Errorf("background capture kept terminal identity: %+v", e)
	}
	if e.Start == nil || e.Markers["CLAUDE_JOB_DIR"] == "" {
		t.Errorf("background capture lost process identity or markers: %+v", e)
	}
}

func TestCaptureMalformedStillRecords(t *testing.T) {
	r := Capture(fakeInput(t, strings.NewReader(`{"hook`), nil))
	if r.Payload != nil || r.Error == "" || r.Enrich.PID != 800 {
		t.Errorf("%+v; want no payload, an error and the identity", r)
	}
}

// REQ-AR-4: the hook reads only allowlisted environment keys, so nothing else
// can reach the state dir.
func TestHookReadsOnlyAllowlistedEnv(t *testing.T) {
	allowed := append(append(slices.Clone(TerminalEnv), claudecode.IdentityEnv...),
		paths.EnvStateDir, "XDG_STATE_HOME")
	var asked []string
	in := fakeInput(t, strings.NewReader(`{}`), nil)
	in.Env = func(k string) (string, bool) { asked = append(asked, k); return "", false }
	in.Write = func(string, *spool.Record, int) (string, error) { return "", nil }
	Run(in, time.Second)
	for _, k := range asked {
		if !slices.Contains(allowed, k) {
			t.Errorf("the hook read %s", k)
		}
	}
	if !slices.Contains(asked, "CLAUDE_PID") || !slices.Contains(asked, "ITERM_SESSION_ID") {
		t.Errorf("env reads %v miss the identity keys", asked)
	}
}

func TestRunSpoolsIntoTheStateDir(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	in := fakeInput(t, strings.NewReader(`{"x":true}`), map[string]string{paths.EnvStateDir: state})
	Run(in, time.Second)
	es, err := spool.List(spool.Dir(state))
	if err != nil || len(es) != 1 || es[0].Name != "1796795979000000005-900.json" {
		t.Fatalf("spool = %v, %v", es, err)
	}
	if r, err := spool.Read(es[0]); err != nil || string(r.Payload) != `{"x":true}` {
		t.Errorf("Read = %+v, %v", r, err)
	}
}

// REQ-A-23: a stdin that never closes, a stuck write and a panic all end
// the run by the deadline, without a panic escaping.
func TestRunEndsByTheDeadline(t *testing.T) {
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	with := func(f func(*Input)) func() Input {
		return func() Input {
			in := fakeInput(t, strings.NewReader(`{}`), nil)
			f(&in)
			return in
		}
	}
	cases := map[string]func() Input{
		// Released at cleanup, after the temp dirs are gone, so it must not write.
		"stdin never closes": with(func(in *Input) {
			pr, pw := io.Pipe()
			t.Cleanup(func() { pw.Close() })
			in.Stdin = pr
			in.Write = func(string, *spool.Record, int) (string, error) { return "", nil }
		}),
		"write blocks": with(func(in *Input) {
			in.Write = func(string, *spool.Record, int) (string, error) { <-stuck; return "", nil }
		}),
		"write panics": with(func(in *Input) {
			in.Write = func(string, *spool.Record, int) (string, error) { panic("boom") }
		}),
		"lookup panics": with(func(in *Input) { in.Lookup = func(int) (proc.Info, error) { panic("boom") } }),
	}
	budget := 50 * time.Millisecond
	if !strictTiming() {
		budget = time.Second
	}
	// Each case gets up to timingAttempts runs and must end inside the budget
	// once: a scheduler stall only adds time, so the fastest run is the one
	// that measures Run. No run may pass the ceiling: a stall costs tens of
	// milliseconds, a Run that waits for its work, even one time in three,
	// costs far more (CAP.3, OPEN FINDINGS 2026-12-09, ADR-030).
	ceiling := 20 * budget
	for name, in := range cases {
		var took []time.Duration
		for len(took) < timingAttempts {
			t0 := time.Now()
			Run(in(), Deadline)
			took = append(took, time.Since(t0))
			if d := took[len(took)-1]; d > ceiling {
				t.Errorf("%s: Run took %v, past the ceiling %v: it waited for its work", name, d, ceiling)
			}
			if took[len(took)-1] <= budget {
				break
			}
		}
		if d := slices.Min(took); d > budget {
			t.Errorf("%s: Run took %v; the budget is %v", name, took, budget)
		} else if len(took) > 1 {
			t.Logf("%s: Run took %v; within the budget %v on run %d", name, took, budget, len(took))
		}
	}
}

// timingAttempts is how many runs (TestRunEndsByTheDeadline) or rounds
// (TestHookGate) a timing gate may take, its budget unchanged (ADR-030).
const timingAttempts = 3

type traceLine struct {
	Env     map[string]string
	Payload json.RawMessage
}

func traces(t testing.TB) []traceLine {
	files, _ := filepath.Glob("../../testdata/traces/*/events.jsonl")
	var out []traceLine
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
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		t.Fatal("no traces")
	}
	return out
}

// REQ-A-24 / REQ-TS-4, the hook gate: the hook's in-process work — read,
// trim, enrich with real process lookups, spool to a real directory — has
// p99 ≤ 10 ms over the trace corpus. It is asserted under strictTiming (the
// CI hook-gate step) and only reported elsewhere.
func TestHookGate(t *testing.T) {
	corpus := traces(t)
	const runs = 2000
	// A round is 2000 runs; a busy runner's stall inflates one round's tail,
	// a slower hook every round's. The gate is the median of timingAttempts
	// rounds' p99: it passes once two rounds meet the budget and fails once
	// two miss it (CAP.3, OPEN FINDINGS 2026-12-09, ADR-030). Every round
	// spools all its events.
	var p99s []time.Duration
	met := 0
	for round := 1; round <= timingAttempts; round++ {
		state := t.TempDir()
		ds := make([]time.Duration, 0, runs)
		for i := 0; i < runs; i++ {
			l := corpus[i%len(corpus)]
			env := map[string]string{paths.EnvStateDir: state}
			for k, v := range l.Env {
				env[k] = v
			}
			delete(env, "CLAUDE_PID") // the trace's pid is gone; look up a live one (the parent)
			in := Input{
				Stdin: bytes.NewReader(l.Payload), Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
				Home: state, Agent: claudecode.New(claudecode.WithHome(state)), AgentID: claudecode.ID,
				PID: 100000 + i, PPID: os.Getpid(), Now: time.Now, Getwd: os.Getwd,
				Lookup: proc.Lookup, Ancestry: proc.Ancestry, Write: spool.Write,
			}
			// Timed whole, not cut at Deadline (TestRunEndsByTheDeadline covers
			// that): an outlier must count at its real length, and finish.
			t0 := time.Now()
			Run(in, time.Minute)
			ds = append(ds, time.Since(t0))
		}
		if es, _ := spool.List(spool.Dir(state)); len(es) != runs {
			t.Fatalf("round %d: spooled %d of %d events", round, len(es), runs)
		}
		sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
		p50, p99, max := ds[runs/2], ds[runs*99/100], ds[runs-1]
		t.Logf("hook gate round %d over %d runs (%d payloads): p50 %v, p99 %v, max %v (strict %v)", round, runs, len(corpus), p50, p99, max, strictTiming())
		p99s = append(p99s, p99)
		if !strictTiming() {
			return
		}
		if p99 <= 10*time.Millisecond {
			met++
		}
		if met*2 > timingAttempts {
			return
		}
		if (len(p99s)-met)*2 > timingAttempts {
			break
		}
	}
	t.Errorf("hook in-process p99 %v: the median of %d rounds is > 10 ms (REQ-A-24)", p99s, timingAttempts)
}

// REQ-TS-4 fuzzed stdin: whatever arrives, the run spools a well-formed
// record or nothing, and never panics.
func FuzzRun(f *testing.F) {
	for _, l := range traces(f) {
		f.Add([]byte(l.Payload))
	}
	f.Add([]byte("\x00\xff{"))
	f.Fuzz(func(t *testing.T, stdin []byte) {
		var got []byte
		in := fakeInput(t, bytes.NewReader(stdin), nil)
		in.Write = func(_ string, r *spool.Record, _ int) (string, error) {
			b, err := spool.Encode(r)
			got = b
			return "", err
		}
		Run(in, time.Second)
		if !json.Valid(got) {
			t.Fatalf("spooled an invalid record %q for stdin %q", got, stdin)
		}
	})
}

// REQ-CL-2: nothing on the hook's path writes to the process's streams or
// opens the controlling terminal. The packages it runs are scanned; tests,
// which may print, are not.
func TestHookPathNeverTouchesTheTerminal(t *testing.T) {
	bad := regexp.MustCompile(`os\.Std(out|err)|"/dev/tty"|fmt\.Print|log\.|println\(`)
	dirs := []string{".", "../spool", "../proc", "../agent", "../agent/claudecode", "../paths"}
	files := []string{"../../cmd/claude-beckon/hook.go"}
	for _, d := range dirs {
		m, _ := filepath.Glob(filepath.Join(d, "*.go"))
		files = append(files, m...)
	}
	scanned := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		scanned++
		for i, line := range strings.Split(string(b), "\n") {
			if code, _, _ := strings.Cut(line, "//"); bad.MatchString(code) {
				t.Errorf("%s:%d touches a terminal or stream: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
	if scanned < 10 {
		t.Fatalf("scanned only %d files", scanned)
	}
	if !bad.MatchString(`fmt.Println("x")`) || !bad.MatchString(`os.Open("/dev/tty")`) {
		t.Fatal("the pattern misses what it guards against")
	}
}

// strictTiming says whether timing assertions hold to the spec's numbers: the
// CI hook-gate step sets BECKON_HOOK_GATE=1 and runs the timed tests one
// package at a time without the race detector. Anywhere else (-race, a loaded
// laptop, every package at once) the bounds are loose and only a hang fails.
func strictTiming() bool { return os.Getenv("BECKON_HOOK_GATE") == "1" && !raceEnabled }

// namedAgent is a capturer for an agent that runs hooks through a shell and
// names its process (REQ-AG-3, REQ-AG-4).
type namedAgent struct {
	name string
	err  error
}

func (a namedAgent) CaptureHook([]byte, paths.Env) (agent.Capture, error) {
	return agent.Capture{Payload: json.RawMessage(`{}`), ConfigDir: "/u/.codex"}, a.err
}
func (a namedAgent) ProcessName() string { return a.name }

// The session process is the nearest ancestor with the agent's name: the
// parent when it is the agent, else the first named one above it.
func TestCaptureFindsTheNamedAncestor(t *testing.T) {
	in := fakeInput(t, strings.NewReader(`{}`), nil)
	in.Agent, in.AgentID = namedAgent{name: "codex"}, "codex"
	in.Lookup = func(pid int) (proc.Info, error) { return proc.Info{PID: pid, Start: started, Name: "sh"}, nil }
	in.Ancestry = func(int) []proc.Info {
		return []proc.Info{{PID: 700, Name: "devin"}, {PID: 650, Name: "codex"}, {PID: 600, Name: "codex"}}
	}
	if e := Capture(in).Enrich; e.PID != 650 || e.PIDFrom != "ancestor" {
		t.Errorf("ancestor %+v", e)
	}
	in.Lookup = func(pid int) (proc.Info, error) { return proc.Info{PID: pid, Start: started, Name: "codex"}, nil }
	if e := Capture(in).Enrich; e.PID != 800 || e.PIDFrom != "ancestor" {
		t.Errorf("parent %+v", e)
	}
	in.Agent = namedAgent{name: "nobody"}
	if e := Capture(in).Enrich; e.PID != 800 || e.PIDFrom != "ppid" {
		t.Errorf("no named ancestor %+v", e)
	}
}

// REQ-AG-6: a run the adapter refuses as another agent's spools nothing.
func TestRunSpoolsNothingForAForeignRun(t *testing.T) {
	in := fakeInput(t, strings.NewReader(`{}`), nil)
	in.Agent = namedAgent{name: "codex", err: agent.ErrForeign}
	wrote := false
	in.Write = func(string, *spool.Record, int) (string, error) { wrote = true; return "", nil }
	<-Run(in, time.Second)
	if Capture(in) != nil || wrote {
		t.Error("a foreign run was spooled")
	}
}

// REQ-AG-6: Devin runs Claude Code's hooks too; that run is Devin's.
func TestClaudeCodeRefusesDevinsRun(t *testing.T) {
	in := fakeInput(t, strings.NewReader(`{}`), map[string]string{"DEVIN_PROJECT_DIR": "/w/proj", "CLAUDE_PROJECT_DIR": "/w/proj"})
	if r := Capture(in); r != nil {
		t.Errorf("Devin's run of Claude Code's hook was captured: %+v", r)
	}
	in = fakeInput(t, strings.NewReader(`{}`), map[string]string{"CLAUDE_PROJECT_DIR": "/w/proj"})
	if Capture(in) == nil {
		t.Error("Claude Code's own run was refused")
	}
}

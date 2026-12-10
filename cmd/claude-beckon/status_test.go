package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// box is a throwaway HOME for the readers, with a fixed clock.
type box struct {
	t     *testing.T
	home  string
	env   map[string]string
	now   time.Time
	alive func(int, time.Time) bool
}

func newBox(t *testing.T) *box {
	return &box{t: t, home: t.TempDir(), env: map[string]string{"LANG": "en_US.UTF-8"},
		now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
}

func (b *box) getenv(k string) (string, bool) { v, ok := b.env[k]; return v, ok }
func (b *box) stateDir() string               { return paths.StateDir(b.getenv, b.home) }

func (b *box) run(args ...string) result {
	b.t.Helper()
	g := &globals{env: b.getenv, home: b.home, goos: "darwin", now: func() time.Time { return b.now }, alive: b.alive}
	var out, errOut bytes.Buffer
	code := runWith(g, args, strings.NewReader(""), &out, &errOut)
	return result{code, out.String(), errOut.String()}
}

// heartbeat touches the daemon's heartbeat, age old.
func (b *box) heartbeat(age time.Duration) {
	b.t.Helper()
	p := filepath.Join(b.stateDir(), store.HeartbeatName)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		b.t.Fatal(err)
	}
	mt := b.now.Add(-age)
	if err := os.Chtimes(p, mt, mt); err != nil {
		b.t.Fatal(err)
	}
}

func (b *box) snapshot(ss ...state.Session) {
	b.t.Helper()
	if err := store.Write(store.Path(b.stateDir()), &store.Snapshot{Written: b.now, Sessions: ss}); err != nil {
		b.t.Fatal(err)
	}
}

// tree is every file under HOME with its mtime and contents.
func (b *box) tree() map[string]string {
	b.t.Helper()
	out := map[string]string{}
	filepath.Walk(b.home, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			c, _ := os.ReadFile(p)
			out[p] = fi.ModTime().String() + "|" + string(c)
		}
		return err
	})
	return out
}

func (b *box) ago(d time.Duration) time.Time { return b.now.Add(-d) }

func liveSessions(b *box) []state.Session {
	return []state.Session{
		{Key: "k1", Kind: agent.Interactive, Name: "api", Profile: "episteme", State: state.Working, Since: b.ago(2 * time.Minute),
			Detail: "Bash: make test", Terminal: &state.Terminal{Env: map[string]string{"ITERM_SESSION_ID": "w1t0p13:U"}}},
		{Key: "k2", Kind: agent.Interactive, Name: "infra", State: state.Blocked, Since: b.ago(time.Minute),
			Block: &state.Block{Kind: agent.BlockPermission, Since: b.ago(time.Minute)}},
		{Key: "k3", Kind: agent.Headless, Name: "child", State: state.Working, Since: b.ago(time.Minute), Parent: "k1"},
		{Key: "k4", Kind: agent.Interactive, Name: "old", State: state.Exited, Since: b.ago(3 * time.Minute)},
		{Key: "k5", Kind: agent.Background, Name: "drive", Job: "5d705e9a", State: state.Background, Since: b.ago(time.Hour),
			Tasks: []agent.Task{{Type: "shell"}}},
	}
}

// REQ-UI-2: with the daemon up, status prints state.json's sessions — the
// default set, then --all with the headless row under its parent — and
// --json carries them in schema 1.
func TestStatusReadsStateJSON(t *testing.T) {
	b := newBox(t)
	b.heartbeat(5 * time.Second)
	b.snapshot(liveSessions(b)...)
	r := b.run("status")
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if r.code != 0 || len(lines) != 3 || !strings.HasPrefix(lines[0], "▲  infra") ||
		!strings.HasPrefix(lines[1], "●  api") || !strings.Contains(lines[1], "iTerm2 w1t0p13") ||
		!strings.HasPrefix(lines[2], "◐  drive") || !strings.Contains(lines[2], "1 shell running") || !strings.HasSuffix(lines[2], "bg 5d705e9a") {
		t.Fatalf("status: %+v", r)
	}
	if strings.Contains(r.stdout, "computed") {
		t.Error("a footer with the daemon up")
	}
	r = b.run("status", "--all")
	lines = strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[2], "●    child") || !strings.HasPrefix(lines[4], "∙  old") {
		t.Errorf("status --all:\n%s", r.stdout)
	}

	for _, c := range []struct {
		args []string
		keys string
	}{{[]string{"status", "--json"}, "k2 k1 k5"}, {[]string{"status", "--json", "--all"}, "k2 k1 k3 k5 k4"}} {
		r = b.run(c.args...)
		var out struct {
			Schema   int             `json:"schema"`
			Source   string          `json:"source"`
			Sessions []state.Session `json:"sessions"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || r.code != 0 {
			t.Fatalf("%v: %v %+v", c.args, err, r)
		}
		var keys []string
		for _, s := range out.Sessions {
			keys = append(keys, s.Key)
		}
		if out.Schema != store.Schema || out.Source != "daemon" || strings.Join(keys, " ") != c.keys {
			t.Errorf("%v: schema %d source %q keys %v", c.args, out.Schema, out.Source, keys)
		}
	}
	b.snapshot()
	if r = b.run("status"); r.stdout != "no live sessions\n" {
		t.Errorf("empty: %q", r.stdout)
	}
	if r = b.run("status", "--json"); !strings.Contains(r.stdout, `"sessions": []`) {
		t.Errorf("empty json: %q", r.stdout)
	}
}

// REQ-AR-3: a state.json of another major version is refused, clearly.
func TestStatusRefusesAnotherSchema(t *testing.T) {
	b := newBox(t)
	b.heartbeat(0)
	if err := os.WriteFile(store.Path(b.stateDir()), []byte(`{"schema":2,"sessions":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"status"}, {"status", "--line"}, {"status", "--json"}} {
		if r := b.run(args...); r.code != exitFailure || !strings.Contains(r.stderr, "schema 2") || r.stdout != "" {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

// AC2 + REQ-UI-3, end to end: the drive-build trace (I1 up to step I5's Stop
// with one shell running) goes through the real hook into the spool; with
// the daemon down, status computes the state itself, renders `◐ … 1 shell
// running`, says so in its footer, and writes nothing.
func TestStatusComputesWhileTheDaemonIsDown(t *testing.T) {
	b := newBox(t)
	b.now = time.Now()
	b.env[paths.EnvStateDir] = filepath.Join(b.home, "state dir")
	// Through step I5's Stop (dt 203.124, the 34th event): the turn ended
	// with the loop still running.
	for _, l := range readTraces(t)["I1-interactive"][:34] {
		env := map[string]string{paths.EnvStateDir: b.env[paths.EnvStateDir]}
		for k, v := range l.Env {
			env[k] = strings.Replace(v, "/Users/u", b.home, 1)
		}
		delete(env, "CLAUDE_PID") // the recorded pid is gone: the hook's parent is live
		g := hookGlobals(t, env)
		g.home, g.hookDeadline = b.home, time.Minute
		runWith(g, []string{"hook"}, bytes.NewReader(l.Payload), &bytes.Buffer{}, &bytes.Buffer{})
	}
	b.snapshot(state.Session{Key: "stale", Kind: agent.Interactive, Name: "from-the-dead-daemon", State: state.Blocked})
	b.heartbeat(time.Minute) // the daemon stopped a minute ago
	before := b.tree()

	r := b.run("status")
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if r.code != 0 || len(lines) != 2 || !strings.HasPrefix(lines[0], "◐  proj") ||
		!strings.Contains(lines[0], "  1 shell running  ") || !strings.HasSuffix(lines[0], "iTerm2 w1t0p13") ||
		lines[1] != "(daemon not running: computed from the spool and the session registry)" {
		t.Fatalf("status:\n%s\n%s", r.stdout, r.stderr)
	}
	if strings.Contains(strings.ToLower(lines[0]), "wait") {
		t.Errorf("background rendered as waiting: %q", lines[0])
	}
	if r := b.run("status", "--json"); !strings.Contains(r.stdout, `"source": "computed"`) || !strings.Contains(r.stdout, `"state": "background"`) {
		t.Errorf("--json:\n%s", r.stdout)
	}
	if r := b.run("status", "--line"); r.stdout != "" {
		t.Errorf("--line %q: a background session needs no attention", r.stdout)
	}
	after := b.tree()
	if len(after) != len(before) {
		t.Errorf("status wrote files: %d → %d", len(before), len(after))
	}
	for p, v := range before {
		if after[p] != v {
			t.Errorf("status changed %s", p)
		}
	}

	// The daemon up but its state.json gone: computed, and said why.
	os.Remove(store.Path(b.stateDir()))
	b.heartbeat(0)
	if r := b.run("status"); !strings.HasSuffix(r.stdout, "(state.json unreadable: computed from the spool and the session registry)\n") {
		t.Errorf("no state.json:\n%s", r.stdout)
	}
	if es, _ := spool.List(spool.Dir(b.stateDir())); len(es) == 0 {
		t.Error("the spool emptied")
	}
}

// REQ-UI-5: --line, its idle text from the config, and the locale/--ascii
// legend.
func TestStatusLine(t *testing.T) {
	b := newBox(t)
	b.heartbeat(0)
	b.snapshot(liveSessions(b)...)
	if r := b.run("status", "--line"); r.code != 0 || r.stdout != "beckon 1▲ 1● 1◐\n" {
		t.Errorf("line %+v", r)
	}
	if r := b.run("status", "--line", "--ascii"); r.stdout != "beckon 1! 1> 1~\n" {
		t.Errorf("ascii line %q", r.stdout)
	}
	delete(b.env, "LANG") // POSIX locale: ASCII everywhere
	if r := b.run("status", "--line"); r.stdout != "beckon 1! 1> 1~\n" {
		t.Errorf("POSIX-locale line %q", r.stdout)
	}
	if r := b.run("status"); !strings.HasPrefix(r.stdout, "!  infra") {
		t.Errorf("POSIX-locale table %q", r.stdout)
	}
	b.env["LANG"] = "en_US.UTF-8"
	b.snapshot(state.Session{Key: "w", Kind: agent.Interactive, State: state.Working})
	if r := b.run("status", "--line"); r.code != 0 || r.stdout != "" {
		t.Errorf("idle line %+v, want nothing at all", r)
	}
	cfg := filepath.Join(b.home, "c.toml")
	os.WriteFile(cfg, []byte("[status]\nline_when_idle = \"beckon ok\"\n"), 0o600)
	if r := b.run("--config", cfg, "status", "--line"); r.stdout != "beckon ok\n" {
		t.Errorf("line_when_idle: %q", r.stdout)
	}
}

func TestStatusFlagConflicts(t *testing.T) {
	b := newBox(t)
	for _, args := range [][]string{{"status", "--json", "--line"}, {"status", "--json", "--ascii"},
		{"status", "--line", "--all"}, {"status", "extra"}} {
		if r := b.run(args...); r.code != exitUsage {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
}

// AC3 / REQ-UI-5: `status --line` in-process — the command tree, the config,
// the heartbeat, a 30-session state.json read and decoded, the line — has
// p99 ≤ 10 ms. Asserted under strictTiming (the CI gate step), reported
// elsewhere.
func TestStatusLineGate(t *testing.T) {
	b := newBox(t)
	b.now = time.Now()
	b.heartbeat(0)
	var ss []state.Session
	anc := make([]spool.Proc, 6)
	for i := range anc {
		anc[i] = spool.Proc{PID: 100 + i, Name: "zsh"}
	}
	states := []state.Name{state.Blocked, state.Done, state.Working, state.Working, state.Background, state.Idle}
	for i := 0; i < 30; i++ {
		ss = append(ss, state.Session{Key: "/Users/u/.claude:" + strconv.Itoa(1000+i) + ":1796814000", Kind: agent.Interactive,
			Name: fmt.Sprintf("session %d", i), Profile: "episteme", Cwd: "/Users/u/src/project", State: states[i%len(states)],
			Since: b.now.Add(-time.Duration(i) * time.Minute), Detail: "Bash: " + strings.Repeat("x", 140),
			LastMessage: strings.Repeat("m", 1024), Tasks: []agent.Task{{ID: "t", Type: "shell", Detail: strings.Repeat("c", 200)}},
			Terminal: &state.Terminal{TTY: "/dev/ttys001", Ancestry: anc, Env: map[string]string{
				"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w1t0p13:E3C0CE82-A799-49EF-977F-E3DE5CF6A9F7"}}})
	}
	b.snapshot(ss...)
	if fi, err := os.Stat(store.Path(b.stateDir())); err == nil {
		t.Logf("state.json: 30 sessions, %d bytes", fi.Size())
	}
	g := &globals{env: b.getenv, home: b.home, goos: "darwin"}
	const runs = 500
	ds := make([]time.Duration, 0, runs)
	hb := filepath.Join(b.stateDir(), store.HeartbeatName)
	beat := time.Now()
	for i := 0; i < runs; i++ {
		// The daemon touches its heartbeat every 5 s; so does this loop,
		// outside the timed run. On a loaded machine (or under -race) the 500
		// runs outlast store.StaleAfter, and a stale heartbeat would turn the
		// line into the daemon-down one: the gate times the line, not the
		// clock (CAP.3, OPEN FINDINGS 2026-12-10, T10).
		if now := time.Now(); now.Sub(beat) >= time.Second {
			if err := os.Chtimes(hb, now, now); err != nil {
				t.Fatal(err)
			}
			beat = now
		}
		var out bytes.Buffer
		t0 := time.Now()
		code := runWith(g, []string{"status", "--line"}, strings.NewReader(""), &out, &bytes.Buffer{})
		ds = append(ds, time.Since(t0))
		if code != 0 || out.String() != "beckon 5▲ 5◆ 10● 5◐\n" {
			t.Fatalf("run %d: exit %d, %q", i, code, out.String())
		}
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	p50, p99, max := ds[runs/2], ds[runs*99/100], ds[runs-1]
	t.Logf("status --line over %d runs: p50 %v, p99 %v, max %v (strict %v)", runs, p50, p99, max, strictTiming())
	if p99 > 10*time.Millisecond && strictTiming() {
		t.Errorf("status --line p99 %v > 10 ms (REQ-UI-5)", p99)
	}
}

package state

import (
	"bufio"
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/spool"
)

// The golden traces (REQ-TS-1, REQ-A-18): every fixture under
// testdata/traces is replayed end to end — each payload through the adapter's
// CaptureHook into a real spool file, folded by Fold through ParseHookEvent
// into the engine — while a simulated daemon polls the fixture's registry
// readings every registry_poll through the adapter's PollSessions, checks
// liveness and ticks. Only the events beckon's installed handlers receive are
// replayed (claudecode.Delivered). Each fixture asserts its state sequence.

const tracesDir = "../../testdata/traces"

// golden is each fixture's expected sequence: one label per transition (see
// label). Every fixture directory must have a row, so a new fixture cannot
// land without its assertion.
var golden = map[string]struct {
	kind agent.SessionKind
	seq  string
	keys int // live sessions in the fixture; 0 means 1
}{
	"S0-usage-limit":       {agent.Headless, "new:idle working exited", 0},
	"S0b-usage-limit-sync": {agent.Headless, "new:idle working exited", 0},
	"S1-plain-turn":        {agent.Headless, "new:idle working exited", 0},
	"S1b-plain-turn-sync":  {agent.Headless, "new:idle working done exited", 0},
	"S2-foreground-shell":  {agent.Headless, "new:idle working done exited", 0},
	"S3-subagent":          {agent.Headless, "new:idle working done exited", 0},
	"S4-stopfailure":       {agent.Headless, "new:idle working done exited", 0},
	"I2-crash":             {agent.Interactive, "new:idle error", 0},
	// §15.1 items 1, 2, 5, 6 and 9, recorded by T9 (D-T4-1…D-T4-5;
	// TestGoldenT9InteractiveFixtures): plan approval; an MCP elicitation
	// (the registry's block, named by elicitation_dialog — a kind change,
	// so no label — cleared at elicitation_response); a /loop cron's Stop
	// (done, scheduled); a monitor's Stop (background) and its three event
	// turns; a StopFailure from a 429.
	"I3-plan-approval":   {agent.Interactive, "new:idle working blocked:plan working done finished exited", 0},
	"I4-mcp-elicitation": {agent.Interactive, "new:idle working blocked:question working done finished exited", 0},
	"I5-loop-crons":      {agent.Interactive, "new:idle working done finished exited", 0},
	"I6-monitor": {agent.Interactive, "new:idle working background working background working background working " +
		"background working done finished exited", 0},
	"I7-stopfailure-rate-limit": {agent.Interactive, "new:idle working error exited", 0},
	// §15.1 item 11, recorded with tools/trace-capture in T4: two Bash calls
	// in one message, both open before either completes.
	"P1-parallel-tools": {agent.Headless, "new:idle working done exited", 0},
	// §15.1 items 3 and 4: three processes on one session id — startup,
	// --resume, then --resume with /compact (PreCompact → SessionStart(compact)).
	"P2-resume-compact": {agent.Headless,
		"new:idle working done exited new:idle working done exited new:idle exited", 3},
	// §15.1 item 7: a background subagent is a Stop task like a shell; its
	// completion is a <task-notification> turn.
	"P3-background-subagent": {agent.Headless, "new:idle working background working done exited", 0},
	// §15.1 item 8: a background shell that fails notifies like one that
	// succeeds (<status>failed</status>), and the episode then ends.
	"P4-failed-background-task": {agent.Headless, "new:idle working background working done exited", 0},
	// §15.1 item 12: a headless child run in the foreground by the parent's
	// Bash tool; two live sessions, the child's turn nested in the parent's.
	"P5-headless-child": {agent.Headless,
		"new:idle working new:idle working done exited done exited", 2},
	"B1-bg": {agent.Background,
		"new:idle working blocked:permission working background working done finished exited", 0},
	"I1-interactive": {agent.Interactive, strings.Join([]string{
		"new:idle",
		// I1 plain
		"working done finished",
		// I2 permission (cleared by the registry's busy reading)
		"working blocked:permission working done finished",
		// I3 AskUserQuestion
		"working blocked:question working done finished",
		// I4: a turn with no tool call, then a foreground loop
		"working done finished",
		"working done finished",
		// I5 background shell, then the task-notification turn
		"working background working done finished",
		// I7 Esc interrupt: closed by the registry
		"working idle",
		// I8 /clear, then /exit
		"clear exited",
	}, " "), 0},
}

// label names a Change for the sequence: its new state (with the block
// kind), or the policy-relevant event for a change that moves no state.
func label(c Change) string {
	switch c.Cause {
	case CauseNew:
		return "new:" + string(c.To)
	case CauseQuiescent:
		return "finished"
	case CauseClear:
		return "clear"
	case CauseSeen:
		return "seen"
	}
	if c.From == c.To {
		return ""
	}
	if c.Block != "" {
		return string(c.To) + ":" + string(c.Block)
	}
	return string(c.To)
}

func sequence(cs []Change) string {
	var out []string
	for _, c := range cs {
		if l := label(c); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, " ")
}

type traceEvent struct {
	DT      float64           `json:"dt"`
	Env     map[string]string `json:"env"`
	Payload json.RawMessage   `json:"payload"`
}

type traceReading struct {
	DT  float64
	PID int
	Raw []byte // the record as the registry file holds it
	UA  float64
}

type replayed struct {
	changes []Change
	// sid is each change's session id right after it applied.
	sid     []string
	engine  *Engine
	t0      time.Time
	configs []string
	// snaps are the sessions, as state.json holds them, after every step
	// that changed something (export_test.go).
	snaps []snap
}

type snap struct {
	at       time.Time
	sessions []byte
}

func readJSONL(t *testing.T, path string) [][]byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		if len(bytes.TrimSpace(sc.Bytes())) > 0 {
			out = append(out, slices.Clone(sc.Bytes()))
		}
	}
	return out
}

func at(t0 time.Time, dt float64) time.Time {
	return t0.Add(time.Duration(math.Round(dt * 1e9)))
}

// replay runs one fixture directory. The registry readings carry no
// procStart (the sampler did not record it), so the engine matches them to
// the hook's sessions by config dir and pid, as it does for any registry
// record without one.
func replay(t *testing.T, dir string) replayed {
	t.Helper()
	return replayWith(t, dir, nil)
}

// replayWith is replay with onStep called after every step — each event, and
// each poll with its tick — with that step's changes and the engine.
func replayWith(t *testing.T, dir string, onStep func(now time.Time, cs []Change, e *Engine)) replayed {
	t.Helper()
	home := t.TempDir()
	spoolDir := filepath.Join(t.TempDir(), "spool")

	var events []traceEvent
	for _, l := range readJSONL(t, filepath.Join(dir, "events.jsonl")) {
		var e traceEvent
		if err := json.Unmarshal(l, &e); err != nil {
			t.Fatal(err)
		}
		events = append(events, e)
	}
	var readings []traceReading
	t0 := time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)
	best := math.Inf(-1)
	for _, l := range readJSONL(t, filepath.Join(dir, "registry.jsonl")) {
		var m map[string]any
		if err := json.Unmarshal(l, &m); err != nil {
			t.Fatal(err)
		}
		r := traceReading{DT: m["dt"].(float64), Raw: l}
		r.PID = int(m["pid"].(float64))
		if ua, ok := statusTime(l); ok {
			r.UA = ua
			best = math.Max(best, ua-r.DT)
		}
		readings = append(readings, r)
	}
	if !math.IsInf(best, -1) {
		// Every reading was sampled after its status changed, so the latest
		// statusTime − dt is the tightest bound on the trace's clock origin.
		t0 = time.UnixMilli(int64(math.Round(best * 1000))).UTC()
	}

	// The registry lives in the fixture's config dir, re-rooted under home.
	fixPID := 4242
	if len(readings) > 0 {
		fixPID = readings[0].PID
	}
	var configs []string
	// A sandbox config dir (T9's interactive recordings ran with
	// CLAUDE_CONFIG_DIR under /private/tmp) moves under home too, so the
	// replay never reads or writes a real directory outside it.
	reroot := func(v string) string {
		if rest, ok := strings.CutPrefix(v, "/private/tmp/"); ok {
			return filepath.Join(home, "sandbox", rest)
		}
		return strings.Replace(v, "/Users/u", home, 1)
	}
	cfgOf := func(env map[string]string) string {
		if d, ok := env["CLAUDE_CONFIG_DIR"]; ok {
			return reroot(d)
		}
		return filepath.Join(home, ".claude")
	}
	if len(events) > 0 {
		configs = append(configs, cfgOf(events[0].Env))
	}
	if len(readings) > 0 {
		if err := os.MkdirAll(claudecode.RegistryDir(configs[0]), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	ad := claudecode.New(claudecode.WithHome(home))
	reg, err := agent.NewRegistry(ad)
	if err != nil {
		t.Fatal(err)
	}
	now := t0
	death := map[int]time.Time{}
	alive := func(pid int, _ time.Time) bool {
		d, ok := death[pid]
		return !ok || now.Before(d)
	}
	e := New(Options{Alive: alive})
	src := &Sources{Engine: e}
	for _, c := range configs {
		src.Dirs = append(src.Dirs, Dir{Agent: ad, Path: c})
	}
	starts := map[int]time.Time{}
	var r replayed
	record := func(cs []Change) {
		if len(cs) > 0 {
			b, err := json.Marshal(e.Sessions())
			if err != nil {
				t.Fatal(err)
			}
			r.snaps = append(r.snaps, snap{now, b})
		}
		for _, c := range cs {
			s, _ := e.Session(c.Key)
			r.changes, r.sid = append(r.changes, c), append(r.sid, s.SessionID)
			if c.To == Exited {
				if _, ok := death[s.PID]; !ok {
					death[s.PID] = c.At.Add(200 * time.Millisecond)
				}
			}
		}
	}

	end := 0.0
	for _, ev := range events {
		end = math.Max(end, ev.DT)
	}
	for _, rd := range readings {
		end = math.Max(end, rd.DT)
	}
	// A process that never ended in the trace was killed at its end.
	killAt := at(t0, end+1)

	type step struct {
		t     time.Time
		event *traceEvent
	}
	var steps []step
	for i := range events {
		steps = append(steps, step{at(t0, events[i].DT), &events[i]})
	}
	first := math.Min(0, func() float64 {
		if len(readings) > 0 {
			return readings[0].DT
		}
		return 0
	}())
	for p := math.Floor(first/2) * 2; p <= end+12; p += 2 {
		steps = append(steps, step{at(t0, p), nil})
	}
	sort.SliceStable(steps, func(i, j int) bool {
		if !steps[i].t.Equal(steps[j].t) {
			return steps[i].t.Before(steps[j].t)
		}
		return steps[i].event != nil && steps[j].event == nil // events before polls
	})

	written := -1
	for i, st := range steps {
		now = st.t
		if !now.Before(killAt) {
			for _, rd := range append([]traceReading{{PID: fixPID}}, readings...) {
				if _, ok := death[rd.PID]; !ok {
					death[rd.PID] = killAt
				}
			}
		}
		if ev := st.event; ev != nil {
			if !claudecode.Delivered(ev.Payload) {
				continue
			}
			env := map[string]string{}
			for k, v := range ev.Env {
				env[k] = reroot(v)
			}
			c, _ := ad.CaptureHook(ev.Payload, func(k string) (string, bool) { v, ok := env[k]; return v, ok })
			pid := c.PID
			if pid == 0 {
				pid = fixPID
			}
			if _, ok := starts[pid]; !ok {
				starts[pid] = t0.Add(-10 * time.Second).Truncate(time.Second)
			}
			start := starts[pid]
			rec := &spool.Record{V: spool.Version, TS: now, Agent: ad.ID(), Payload: c.Payload, Enrich: spool.Enrich{
				PID: pid, PIDFrom: "env", Start: &start, ConfigDir: c.ConfigDir, Profile: c.Profile,
				Markers: c.Markers, Background: c.Background, Cwd: "/private/tmp/beckon-spike/proj",
			}}
			if _, err := spool.Write(spoolDir, rec, 1000+i); err != nil {
				t.Fatal(err)
			}
			_, cs, err := Fold(spoolDir, reg, e)
			if err != nil {
				t.Fatal(err)
			}
			record(cs)
			if onStep != nil {
				onStep(now, cs, e)
			}
			continue
		}
		// A poll: the registry file holds the latest reading by now.
		latest := -1
		for k, rd := range readings {
			if !at(t0, rd.DT).After(now) {
				latest = k
			}
		}
		if latest >= 0 && latest != written {
			rd := readings[latest]
			path := filepath.Join(claudecode.RegistryDir(configs[0]), itoa(rd.PID)+".json")
			if err := os.WriteFile(path, rd.Raw, 0o600); err != nil {
				t.Fatal(err)
			}
			mt := at(t0, rd.DT)
			if err := os.Chtimes(path, mt, mt); err != nil {
				t.Fatal(err)
			}
			written = latest
		}
		polled := src.PollRegistry(now)
		record(polled)
		ticked := e.Tick(now)
		record(ticked)
		if onStep != nil {
			onStep(now, append(polled, ticked...), e)
		}
	}
	r.engine, r.t0, r.configs = e, t0, configs
	return r
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// statusTime reads a sampler line's status time in seconds. The key is
// Claude Code's, so it is found by value shape rather than named here.
func statusTime(line []byte) (float64, bool) {
	var m map[string]any
	if json.Unmarshal(line, &m) != nil {
		return 0, false
	}
	for k, v := range m {
		if f, ok := v.(float64); ok && strings.HasPrefix(k, "status") && f > 1e12 {
			return f / 1000, true
		}
	}
	return 0, false
}

func TestGoldenTraces(t *testing.T) {
	dirs, _ := filepath.Glob(filepath.Join(tracesDir, "*", "events.jsonl"))
	if len(dirs) == 0 {
		t.Fatal("no fixtures under testdata/traces")
	}
	for _, f := range dirs {
		name := filepath.Base(filepath.Dir(f))
		t.Run(name, func(t *testing.T) {
			want, ok := golden[name]
			if !ok {
				t.Fatalf("fixture %s has no expected sequence in the golden table", name)
			}
			r := replay(t, filepath.Dir(f))
			if got := sequence(r.changes); got != want.seq {
				t.Errorf("state sequence\n got: %s\nwant: %s", got, want.seq)
			}
			keys := map[string]bool{}
			for _, c := range r.changes {
				keys[c.Key] = true
			}
			if n := max(want.keys, 1); len(keys) != n {
				t.Errorf("%d live-session keys, want %d: %v", len(keys), n, keys)
			}
			for k := range keys {
				if s, ok := r.engine.Session(k); ok && s.Kind != want.kind {
					t.Errorf("kind %s, want %s (REQ-ST-1)", s.Kind, want.kind)
				}
			}
		})
	}
}

// indexOf returns the first change at or after from satisfying ok.
func indexOf(cs []Change, from int, ok func(Change) bool) int {
	for i := from; i < len(cs); i++ {
		if ok(cs[i]) {
			return i
		}
	}
	return -1
}

// I1 step I5: background while the shell runs; done only after the
// <task-notification> turn, as one episode measured from the user's prompt.
func TestGoldenI5BackgroundThenTaskNotification(t *testing.T) {
	r := replay(t, filepath.Join(tracesDir, "I1-interactive"))
	cs := r.changes
	bg := indexOf(cs, 0, func(c Change) bool { return c.To == Background && c.Cause == CauseStop })
	if bg < 0 {
		t.Fatal("no background state after the Stop with a running shell")
	}
	turn := indexOf(cs, bg, func(c Change) bool { return c.To == Working })
	fin := indexOf(cs, bg, func(c Change) bool { return c.Cause == CauseQuiescent })
	if turn < 0 || fin < 0 || fin < turn {
		t.Fatalf("background at %d, next working at %d, finished at %d: finished must follow the task-notification turn", bg, turn, fin)
	}
	if cs[turn].Cause != CauseTurn {
		t.Errorf("the task-notification turn opened as %s, want %s (REQ-A-20: same episode)", cs[turn].Cause, CauseTurn)
	}
	if !cs[fin].AfterBackground {
		t.Error("finished does not say the episode passed through background (REQ-PO-2)")
	}
	// The episode runs from the user's prompt (dt 200.369) to the final
	// Stop (dt 244.403), not from the 2 s self-started turn (REQ-A-21).
	if d := cs[fin].Episode; d < 44*time.Second || d > 44100*time.Millisecond {
		t.Errorf("episode %v, want about 44.03 s", d)
	}
	for i := bg; i < turn; i++ {
		if cs[i].To == Done || cs[i].To == Idle {
			t.Errorf("change %d presents the running shell as %s (REQ-PR-4)", i, cs[i].To)
		}
	}
}

// I1 step I7: an Esc interrupt fires no closing hook; the registry's idle
// reading closes the turn on its second poll, with no finished event.
func TestGoldenI7InterruptClosedByRegistry(t *testing.T) {
	r := replay(t, filepath.Join(tracesDir, "I1-interactive"))
	cs := r.changes
	start := at(r.t0, 371.512)
	p := indexOf(cs, 0, func(c Change) bool { return c.Cause == CausePrompt && !c.At.Before(start) })
	if p < 0 {
		t.Fatal("no prompt at I7")
	}
	idle := indexOf(cs, p, func(c Change) bool { return c.To == Idle })
	clear := indexOf(cs, p, func(c Change) bool { return c.Cause == CauseClear })
	if idle < 0 || cs[idle].Cause != CauseNoStop {
		t.Fatalf("I7 turn not closed ended-without-stop: %+v", cs[p:])
	}
	// REQ-ST-8: the idle state's entry time is the reading's status time.
	if want := at(r.t0, 380.631); cs[idle].At.Sub(want).Abs() > 300*time.Millisecond {
		t.Errorf("idle entered at %v, want the reading's status time %v", cs[idle].At, want)
	}
	for i := p; i < clear; i++ {
		if cs[i].Cause == CauseQuiescent || cs[i].To == Done {
			t.Errorf("change %d: %s/%s — an interrupted turn never finishes (REQ-A-15)", i, cs[i].To, cs[i].Cause)
		}
	}
}

// I1 step I8: /clear keeps the live-session key and rotates the session id.
func TestGoldenClearKeepsKeyRotatesSession(t *testing.T) {
	r := replay(t, filepath.Join(tracesDir, "I1-interactive"))
	cs := r.changes
	k := indexOf(cs, 0, func(c Change) bool { return c.Cause == CauseClear })
	if k < 1 {
		t.Fatal("no /clear change")
	}
	before, after := r.sid[k-1], r.sid[k]
	if before == "" || after == "" || before == after {
		t.Errorf("session id %q → %q, want a new id", before, after)
	}
	if !strings.HasPrefix(before, "6cc98f7a") || !strings.HasPrefix(after, "40d308fd") {
		t.Errorf("session ids %q → %q do not match the trace", before, after)
	}
	if cs[k].Key != cs[0].Key || cs[k].To != Idle {
		t.Errorf("clear change %+v: want the same key %s, idle", cs[k], cs[0].Key)
	}
}

// sessionAt is the fixture's one session as state.json held it after the
// last step at or before dt.
func (r replayed) sessionAt(t *testing.T, dt float64) Session {
	t.Helper()
	var ss []Session
	for _, s := range r.snaps {
		if s.at.After(at(r.t0, dt)) {
			break
		}
		ss = nil
		if err := json.Unmarshal(s.sessions, &ss); err != nil {
			t.Fatal(err)
		}
	}
	if len(ss) != 1 {
		t.Fatalf("%d sessions at dt %.3f", len(ss), dt)
	}
	return ss[0]
}

// The §15.1 fixtures T4 could not record (D-T4-1…D-T4-5), recorded by T9 in
// interactive sandbox sessions of Claude Code 2.1.341 driven through a pty,
// with a local stub model (the account was at its limit) and
// tools/trace-capture's hooks; each asserts its DEFERRALS row's criterion.
func TestGoldenT9InteractiveFixtures(t *testing.T) {
	t.Run("D-T4-1 plan approval", func(t *testing.T) {
		r := replay(t, filepath.Join(tracesDir, "I3-plan-approval"))
		b := indexOf(r.changes, 0, func(c Change) bool { return c.To == Blocked && c.Block == agent.BlockPlan })
		w := indexOf(r.changes, max(b, 0), func(c Change) bool { return c.To == Working })
		if b < 0 || w < 0 {
			t.Fatalf("no blocked:plan then working: %s", sequence(r.changes))
		}
		// working again at the approval's PostToolUse (dt 14.090)
		if d := r.changes[w].At.Sub(at(r.t0, 14.090)).Abs(); d > 100*time.Millisecond {
			t.Errorf("working at %v, want the approval at dt 14.090", r.changes[w].At.Sub(r.t0))
		}
	})
	t.Run("D-T4-2 MCP elicitation", func(t *testing.T) {
		r := replay(t, filepath.Join(tracesDir, "I4-mcp-elicitation"))
		// the registry's "input needed" (dt 11.214) blocks first; the
		// elicitation_dialog notification (dt 17.713) names the block
		if s := r.sessionAt(t, 18); s.State != Blocked || s.Block == nil || s.Block.Kind != agent.BlockElicitation {
			t.Errorf("after elicitation_dialog: %s %+v", s.State, s.Block)
		}
		w := indexOf(r.changes, 0, func(c Change) bool { return c.From == Blocked && c.To == Working })
		if w < 0 || r.changes[w].At.Sub(at(r.t0, 21.191)).Abs() > 100*time.Millisecond {
			t.Errorf("the block did not clear at elicitation_response (dt 21.191): %s", sequence(r.changes))
		}
	})
	t.Run("D-T4-3 loop crons", func(t *testing.T) {
		r := replay(t, filepath.Join(tracesDir, "I5-loop-crons"))
		if s := r.sessionAt(t, 7.3); s.State != Done || !s.Scheduled {
			t.Errorf("after the Stop with session_crons: %s scheduled=%v (REQ-A-19)", s.State, s.Scheduled)
		}
	})
	t.Run("D-T4-5 StopFailure rate_limit", func(t *testing.T) {
		r := replay(t, filepath.Join(tracesDir, "I7-stopfailure-rate-limit"))
		e := indexOf(r.changes, 0, func(c Change) bool { return c.To == Error })
		if s := r.sessionAt(t, 7.2); e < 0 || s.State != Error || s.Error != "rate_limit" {
			t.Errorf("after StopFailure: %s error %q", s.State, s.Error)
		}
	})
}

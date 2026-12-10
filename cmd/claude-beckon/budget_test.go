//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

func must(b []byte, _ error) []byte { return b }

// BudgetEnv sets how long TestDaemonResourceBudget measures, e.g. "10m" for
// REQ-PR-6's full ten minutes; unset, it measures briefly.
const BudgetEnv = "BECKON_BUDGET_DURATION"

// REQ-PR-6 (T9 AC3): with 30 live sessions the daemon averages < 1 % of one
// CPU and < 50 MB RSS. The real binary runs `daemon run` in a throwaway HOME
// over 30 registry records whose processes are live, while every session
// works a two-minute turn every three minutes (prompt, permission, answer,
// stop, each with its registry update) through the spool: 40 events and 20
// banners a minute, against the ~1.7 changes and ~0.15 banners a minute
// GATE-G1's dogfood daemon logged over 3.6 h with 24 sessions (T9 run
// ledger). Banners go to a terminal-notifier stand-in. CPU is the daemon's and its children's (ioreg, osascript,
// terminal-notifier, `claude agents --json`) between the "usage" lines it
// logs once started and at its stop, over that wall time; RSS is its peak.
// REQ-PR-6's CPU budget is an average over 10 minutes, so only a run that
// long (BudgetEnv=10m, run 2 in the T9 run ledger) is held to it, steady and
// whole. The default 20 s run (CI) checks the reading itself, the sessions
// and the RSS budget, and logs its CPU: a 20 s window on a shared runner is
// not the budget's measurement (PR #12's first macOS run read 1.010 % steady
// over 15 events).
func TestDaemonResourceBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("measures the daemon in real time")
	}
	dur := 20 * time.Second
	if v := os.Getenv(BudgetEnv); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			t.Fatalf("%s: %v", BudgetEnv, err)
		}
		dur = d
	}
	bin := builtBinary(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home, state := filepath.Join(root, "home"), filepath.Join(root, "state")
	cfgDir := filepath.Join(home, ".claude")
	reg := filepath.Join(cfgDir, "sessions")
	binDir := filepath.Join(root, "bin")
	for _, d := range []string{reg, binDir, spool.Dir(state)} {
		os.MkdirAll(d, 0o700)
	}
	// terminal-notifier: a stand-in that only counts posts, with shell
	// builtins. The shim harness forks cat and rm per run, several times the
	// real terminal-notifier's ~2 ms of CPU, which would charge the daemon
	// for the test's own instrument.
	tn := filepath.Join(binDir, "terminal-notifier")
	os.WriteFile(tn, []byte("#!/bin/sh\n[ \"$1\" = -title ] && echo >> \"$0.posts\"\nexit 0\n"), 0o755)
	cl := shim.New(t, binDir, "claude")
	cl.Answer("agents", "[]", 0)
	cfg := filepath.Join(root, "config.toml")
	os.WriteFile(cfg, []byte(fmt.Sprintf("[notifier]\nterminal_notifier_path = %q\n", tn)), 0o600)

	// 30 live processes, one registry record each.
	const n = 30
	pids := make([]int, n)
	for i := range pids {
		c := exec.Command("/bin/sleep", "3600")
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Process.Kill(); c.Wait() })
		pids[i] = c.Process.Pid
	}
	traces := readTraces(t)["I1-interactive"]
	payloads := map[string]json.RawMessage{}
	for i, name := range map[int]string{3: "prompt", 5: "perm", 7: "answered", 9: "stop"} {
		p, err := claudecode.TrimPayload(traces[i].Payload)
		if err != nil {
			t.Fatal(err)
		}
		payloads[name] = p
	}
	// Registry records: I1's own, one per status, for each session's pid,
	// with the status time (its only epoch-milliseconds number) moved to now.
	tmpl := map[string][]byte{}
	for _, l := range bytes.Split(must(os.ReadFile("../../testdata/traces/I1-interactive/registry.jsonl")), []byte("\n")) {
		var m map[string]any
		if json.Unmarshal(l, &m) == nil {
			if st, _ := m["status"].(string); tmpl[st] == nil {
				tmpl[st] = l
			}
		}
	}
	status := map[string]string{"prompt": "busy", "perm": "waiting", "answered": "busy", "stop": "idle"}
	step := func(i int, ev string, at time.Time) {
		pid := pids[i]
		var rec map[string]any
		if err := json.Unmarshal(tmpl[status[ev]], &rec); err != nil {
			t.Fatalf("no %s record in I1: %v", status[ev], err)
		}
		for k, v := range rec {
			if f, ok := v.(float64); ok && f > 1e12 {
				rec[k] = at.UnixMilli()
			}
		}
		rec["pid"], rec["sessionId"], rec["name"] = pid, fmt.Sprintf("s-%d", i), "session-"+strconv.Itoa(i)
		delete(rec, "dt")
		b, _ := json.Marshal(rec)
		os.WriteFile(filepath.Join(reg, strconv.Itoa(pid)+".json"), b, 0o600)
		spool.Write(spool.Dir(state), &spool.Record{V: spool.Version, TS: at, Agent: claudecode.ID, Payload: payloads[ev],
			Enrich: spool.Enrich{PID: pid, PIDFrom: "env", ConfigDir: cfgDir, Profile: "default", Cwd: "/private/tmp/proj-" + strconv.Itoa(i),
				Markers:  map[string]string{"CLAUDE_CODE_ENTRYPOINT": "cli", "CLAUDE_CODE_SESSION_ATTENDED": "1"},
				Terminal: map[string]string{"TERM_PROGRAM": "iTerm.app"}, TTY: "/dev/ttys0" + strconv.Itoa(10+i)}}, pid)
	}
	for i := range pids {
		step(i, "stop", time.Now())
	}

	d := exec.Command(bin, "daemon", "run")
	d.Env = []string{"HOME=" + home, paths.EnvStateDir + "=" + state, "CLAUDE_BECKON_CONFIG=" + cfg,
		"PATH=" + binDir + ":/usr/bin:/bin:/usr/sbin:/sbin"}
	var errOut bytes.Buffer
	d.Stderr = &errOut
	start := time.Now()
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	defer d.Process.Kill()
	for i := 0; i < 500 && !daemon.Inspect(state, time.Now()).Running; i++ {
		time.Sleep(10 * time.Millisecond)
	}

	// Each session's turn, the sessions staggered across the period:
	// prompt at 0 s, permission at 30 s, answered at 40 s, stop at 2 min.
	const period = 3 * time.Minute
	phases := []struct {
		at time.Duration
		ev string
	}{{0, "prompt"}, {30 * time.Second, "perm"}, {40 * time.Second, "answered"}, {2 * time.Minute, "stop"}}
	events := 0
	for el := time.Duration(0); el < dur; el += 500 * time.Millisecond {
		for i := range pids {
			off := time.Duration(i) * period / n
			for _, p := range phases {
				if t0 := (el + period - off) % period; t0 >= p.at && t0 < p.at+500*time.Millisecond {
					step(i, p.ev, time.Now())
					events++
				}
			}
		}
		time.Sleep(time.Until(start.Add(el + 500*time.Millisecond)))
	}
	d.Process.Signal(syscall.SIGTERM)
	if err := d.Wait(); err != nil {
		t.Fatalf("daemon run: %v\n%s", err, errOut.String())
	}
	wall := time.Since(start)
	type usage struct {
		T     time.Time `json:"t"`
		Usage struct {
			At    string `json:"at"`
			Usage Usage  `json:"usage"`
		} `json:"usage"`
	}
	var us []usage
	log, _ := os.ReadFile(filepath.Join(state, daemon.EventsLogName))
	for _, l := range bytes.Split(log, []byte("\n")) {
		var u usage
		if bytes.Contains(l, []byte(`"kind":"usage"`)) && json.Unmarshal(l, &u) == nil {
			us = append(us, u)
		}
	}
	if len(us) != 2 || us[0].Usage.At != "started" || us[1].Usage.At != "stop" {
		t.Fatalf("usage lines %+v", us)
	}
	a, b := us[0].Usage.Usage, us[1].Usage.Usage
	steady := 100 * (b.CPU + b.ChildrenCPU - a.CPU - a.ChildrenCPU) / us[1].T.Sub(us[0].T).Seconds()
	whole := 100 * (b.CPU + b.ChildrenCPU) / wall.Seconds()
	snap, _ := store.Read(store.Path(state))
	t.Logf("REQ-PR-6: %d sessions, %d events over %s: CPU %.3f%% steady, %.3f%% whole run (daemon %.3fs + children %.3fs), peak RSS %.1f MB, %d banner posts",
		len(snap.Sessions), events, wall.Round(time.Second), steady, whole, b.CPU, b.ChildrenCPU,
		float64(b.MaxRSS)/(1<<20), bytes.Count(must(os.ReadFile(tn+".posts")), []byte("\n")))
	if len(snap.Sessions) != n {
		t.Errorf("tracked %d sessions, want %d", len(snap.Sessions), n)
	}
	if b.CPU <= 0 || steady < 0 {
		t.Errorf("no CPU reading: %+v → %+v", a, b)
	}
	if dur >= 10*time.Minute && (steady >= 1 || whole >= 1) {
		t.Errorf("CPU %.3f%% steady, %.3f%% whole, of one core over %s: budget < 1%%", steady, whole, wall.Round(time.Second))
	}
	if b.MaxRSS <= 0 || b.MaxRSS >= 50<<20 {
		t.Errorf("peak RSS %d bytes, budget < 50 MB", b.MaxRSS)
	}
}

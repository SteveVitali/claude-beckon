package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/hook"
	"github.com/SteveVitali/claude-beckon/internal/proc"
)

// EnvTraceDir is where the capture hook writes, set by `run`.
const EnvTraceDir = "BECKON_TRACE_DIR"

// researchEnv are the keys the Phase 0 traces recorded beyond what the
// product hook reads: what Claude Code exports to hooks, minus credentials.
var researchEnv = []string{
	"GHOSTTY_RESOURCES_DIR", "CLAUDECODE", "CLAUDE_PROJECT_DIR", "CLAUDE_EFFORT", "TERM",
	"BECKON_SPIKE_SCENARIO", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_CHILD_SESSION",
	"CLAUDE_CODE_CHILD_NOTES_DIR", "CLAUDE_CODE_MESSAGING_SOCKET",
}

// CaptureEnv is the allowlist of environment keys a trace may hold (REQ-AR-4):
// the product hook's own keys plus researchEnv. Nothing else is recorded, and
// the sanitiser drops anything else it finds.
var CaptureEnv = slices.Concat(hook.TerminalEnv, claudecode.IdentityEnv, researchEnv)

// captured is one raw trace record, as the Phase 0 capture.py wrote it.
type captured struct {
	T        float64           `json:"t"`
	PID      int               `json:"pid"`
	PPID     int               `json:"ppid"`
	PPIDComm string            `json:"ppid_comm"`
	PPIDTTY  string            `json:"ppid_tty"`
	PPIDPPID int               `json:"ppid_ppid"`
	Env      map[string]string `json:"env"`
	Payload  json.RawMessage   `json:"payload"`
}

func traceDir() string {
	if d := os.Getenv(EnvTraceDir); d != "" {
		return filepath.Join(d, "trace")
	}
	return ""
}

// captureHook records one hook event into dir/<unixmicro>_<pid>_<event>.json.
// Like the product hook it prints nothing and never fails the session; unlike
// it, it keeps the whole payload (the sanitiser trims what must not be kept).
func captureHook(stdin io.Reader, getenv func(string) string, dir string) {
	defer func() { _ = recover() }()
	if dir == "" {
		return
	}
	now := time.Now()
	raw, _ := io.ReadAll(io.LimitReader(stdin, hook.MaxPayload))
	rec := captured{T: float64(now.UnixMicro()) / 1e6, PID: os.Getpid(), PPID: os.Getppid(), Env: map[string]string{}}
	var head struct {
		Event string `json:"hook_event_name"`
	}
	if json.Unmarshal(raw, &head) == nil {
		rec.Payload = raw
	} else {
		rec.Payload, _ = json.Marshal(map[string]string{"_raw": string(raw[:min(len(raw), 2000)])})
	}
	if p, err := proc.Lookup(rec.PPID); err == nil {
		rec.PPIDComm, rec.PPIDPPID, rec.PPIDTTY = p.Name, p.PPID, "??"
		if p.TTY != "" {
			rec.PPIDTTY = filepath.Base(p.TTY)
		}
	}
	for _, k := range CaptureEnv {
		if v := getenv(k); v != "" {
			rec.Env[k] = v
		}
	}
	b, err := json.Marshal(rec)
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	event := head.Event
	if event == "" {
		event = "x"
	}
	_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d_%d_%s.json", now.UnixMicro(), rec.PID, filepath.Base(event))), b, 0o600)
}

package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// DefaultAgentsTimeout bounds one `claude agents --json` run; it takes about
// half a second on the operator's machine (note 01 F5).
const DefaultAgentsTimeout = 10 * time.Second

// agentsEntry is one element of `claude agents --json` (agent-view docs).
// Background sessions whose process has exited have no pid.
type agentsEntry struct {
	PID        int     `json:"pid"`
	ID         string  `json:"id"`
	Cwd        string  `json:"cwd"`
	Kind       string  `json:"kind"`
	SessionID  string  `json:"sessionId"`
	Name       string  `json:"name"`
	Status     *string `json:"status"`
	WaitingFor *string `json:"waitingFor"`
	Needs      string  `json:"needs"`
}

// ListSessions runs `claude agents --json` for config dir dir (REQ-A-5),
// which lists only the dir in CLAUDE_CONFIG_DIR. Its readings carry no
// status time, so they seed and reconcile but never outrank a hook event
// (REQ-ST-5); it reports registry `shell` as busy (note 01 F5).
func (a *Adapter) ListSessions(ctx context.Context, dir string) ([]agent.Observation, error) {
	fail := func(err error) error {
		return &agent.PollError{Source: agent.FromAgents, Dir: dir, Unavailable: true, Err: err}
	}
	bin, err := a.claudeBinary()
	if err != nil {
		return nil, fail(err)
	}
	timeout := a.agentsTimeout
	if timeout <= 0 {
		timeout = DefaultAgentsTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "agents", "--json")
	cmd.Env = append(withoutEnv(os.Environ(), envConfigDir), envConfigDir+"="+dir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			err = fmt.Errorf("%w: %.200s", err, msg)
		}
		return nil, fail(err)
	}
	var entries []agentsEntry
	if err := json.Unmarshal(stdout.Bytes(), &entries); err != nil {
		return nil, fail(fmt.Errorf("agents --json output: %w", err))
	}
	profile := profileOf(dir)
	out := make([]agent.Observation, 0, len(entries))
	for _, e := range entries {
		o := agent.Observation{
			Agent:   ID,
			Source:  agent.FromAgents,
			Session: agent.SessionRef{ConfigDir: dir, PID: e.PID, SessionID: e.SessionID},
			Status:  agent.StatusUnknown,
			Cwd:     e.Cwd,
			Name:    e.Name,
			Profile: profile,
			Job:     e.ID,
			Needs:   truncate(e.Needs, MaxText),
		}
		o.SessionKind = agent.Interactive
		if e.Kind == "background" || e.Kind == "bg" {
			o.SessionKind = agent.Background
		}
		if e.Status != nil {
			if s, ok := statuses[*e.Status]; ok {
				o.Status = s
			} else {
				o.Unknown = true
			}
		}
		if o.Status == agent.StatusWaiting {
			o.Block = waitBlock(e.WaitingFor, &o.Unknown)
		}
		out = append(out, o)
	}
	return out, nil
}

// claudeBinary is the configured claude, else the one on PATH, else
// ~/.local/bin/claude (the native installer's place), Homebrew's or
// /usr/local's: a LaunchAgent's or a banner click's PATH is short.
func (a *Adapter) claudeBinary() (string, error) {
	if a.claude != "" {
		return a.claude, nil
	}
	if p, err := exec.LookPath("claude"); err == nil {
		return p, nil
	}
	var cands []string
	if home := a.homeDir(); home != "" {
		cands = append(cands, filepath.Join(home, ".local", "bin", "claude"))
	}
	for _, p := range append(cands, systemClaudes...) {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("claude not found on PATH, in ~/.local/bin, /opt/homebrew/bin or /usr/local/bin")
}

// systemClaudes are Homebrew's and /usr/local's claude (a variable for tests).
var systemClaudes = []string{"/opt/homebrew/bin/claude", "/usr/local/bin/claude"}

func withoutEnv(env []string, key string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, key+"=") {
			out = append(out, kv)
		}
	}
	return out
}

// truncate cuts s to at most n bytes at a rune boundary.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

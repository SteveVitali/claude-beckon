package claudecode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// shim writes a fake claude (REQ-TS-3) that records its argv and
// CLAUDE_CONFIG_DIR and prints body.
func shim(t *testing.T, body string) (bin, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell shims")
	}
	dir := t.TempDir()
	bin, log = filepath.Join(dir, "claude"), filepath.Join(dir, "argv.log")
	script := "#!/bin/sh\nprintf '%s|%s\\n' \"$*\" \"$CLAUDE_CONFIG_DIR\" >> '" + log + "'\n" + body + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

// The shape `claude agents --json` printed on 2026-12-09 (note 01 F5).
const agentsJSON = `[
 {"id":"9b8673b8","cwd":"/w/a","kind":"background","startedAt":1795992424839,"sessionId":"9b8673b8-c24c","name":"parked","state":"blocked"},
 {"pid":35913,"cwd":"/w/b","kind":"interactive","startedAt":1796623167947,"sessionId":"c3f9b190","name":"live","status":"idle"},
 {"pid":51617,"id":"87e8496a","cwd":"/w","kind":"background","sessionId":"87e8496a","name":"poller","status":"waiting","waitingFor":"input needed","state":"blocked","needs":"Pick a branch","extra":1}
]`

func TestListSessions(t *testing.T) {
	bin, log := shim(t, "cat <<'EOF'\n"+agentsJSON+"\nEOF")
	dir := "/Users/u/.claude episteme"
	t.Setenv("CLAUDE_CONFIG_DIR", "/should/not/leak")
	obs, err := New(WithClaude(bin)).ListSessions(context.Background(), dir)
	if err != nil || len(obs) != 3 {
		t.Fatalf("%v %v", obs, err)
	}
	got, _ := os.ReadFile(log)
	if strings.TrimSpace(string(got)) != "agents --json|"+dir {
		t.Errorf("argv/env %q", got)
	}
	if o := obs[0]; o.Session.PID != 0 || o.SessionKind != agent.Background || o.Job != "9b8673b8" || o.Status != agent.StatusUnknown || o.Unknown {
		t.Errorf("parked entry %+v", o)
	}
	if o := obs[1]; o.Session.PID != 35913 || o.Status != agent.StatusIdle || o.SessionKind != agent.Interactive || o.Session.ConfigDir != dir || o.Source != agent.FromAgents {
		t.Errorf("live entry %+v", o)
	}
	if o := obs[2]; o.Status != agent.StatusWaiting || o.Block != agent.BlockQuestion || o.Needs != "Pick a branch" || o.Profile != "claude episteme" {
		t.Errorf("waiting entry %+v", o)
	}
	for _, o := range obs {
		if !o.UpdatedAt.IsZero() {
			t.Errorf("agents --json has no status time, got %v", o.UpdatedAt)
		}
	}
}

func TestListSessionsFailures(t *testing.T) {
	var pe *agent.PollError
	for name, body := range map[string]string{
		"exit":    "echo 'boom' >&2; exit 3",
		"garbage": "echo 'not json'",
	} {
		bin, _ := shim(t, body)
		_, err := New(WithClaude(bin)).ListSessions(context.Background(), "/d")
		if !errors.As(err, &pe) || !pe.Unavailable || pe.Source != agent.FromAgents {
			t.Errorf("%s: %v", name, err)
		}
	}
	bin, _ := shim(t, "exec sleep 5")
	start := time.Now()
	_, err := New(WithClaude(bin), WithAgentsTimeout(200*time.Millisecond)).ListSessions(context.Background(), "/d")
	if err == nil || time.Since(start) > 3*time.Second {
		t.Errorf("timeout not enforced: %v after %v", err, time.Since(start))
	}
	a := New(WithHome(t.TempDir()))
	t.Setenv("PATH", t.TempDir())
	if _, err := a.ListSessions(context.Background(), "/d"); !errors.As(err, &pe) {
		t.Errorf("no claude: %v", err)
	}
}

func TestClaudeBinaryFallback(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, ".local", "bin", "claude")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	t.Setenv("PATH", t.TempDir())
	if got, err := New(WithHome(home)).claudeBinary(); err != nil || got != p {
		t.Errorf("%q %v", got, err)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate(strings.Repeat("é", 10), 5); got != "éé" {
		t.Errorf("%q", got)
	}
	if got := truncate("abc", 5); got != "abc" {
		t.Errorf("%q", got)
	}
}

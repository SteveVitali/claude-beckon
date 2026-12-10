package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// tokenShapes are the credential formats a fixture must never contain. The
// sanitiser rejects the whole fixture on a match rather than redacting, so a
// leak is seen and fixed at the source.
var tokenShapes = regexp.MustCompile(strings.Join([]string{
	`sk-ant-[A-Za-z0-9_-]{16,}`,
	`sk-[A-Za-z0-9]{20,}`,
	`gh[pousr]_[A-Za-z0-9]{36}`,
	`github_pat_[A-Za-z0-9_]{22,}`,
	`AKIA[0-9A-Z]{16}`,
	`xox[baprs]-[A-Za-z0-9-]{10,}`,
	`-----BEGIN [A-Z ]*PRIVATE KEY-----`,
	`(?i)bearer [A-Za-z0-9._~+/-]{20,}`,
}, "|"))

// ErrTokenShaped is returned when a fixture holds a token-shaped string.
var ErrTokenShaped = errors.New("fixture contains a token-shaped string")

// fixtureHome is what the user's home directory becomes in a fixture.
const fixtureHome = "/Users/u"

// SandboxRoot is where a recorded session must have run: a sandbox whose
// prompts are synthetic by construction. A hook payload whose cwd is
// elsewhere is from a real session — its prompts and messages private — and
// the whole fixture is refused (OPEN FINDINGS 2026-12-10, T9).
const SandboxRoot = "/private/tmp/"

// ErrOutsideSandbox is returned for a fixture with a session outside root.
var ErrOutsideSandbox = errors.New("fixture holds a session outside the sandbox root")

type event struct {
	DT       float64           `json:"dt"`
	PPIDComm string            `json:"ppid_comm"`
	PPIDTTY  string            `json:"ppid_tty"`
	Env      map[string]string `json:"env"`
	Payload  json.RawMessage   `json:"payload"`
}

// sanitise turns raw capture records (in time order) and sampler lines into
// fixture files: times relative to the first event, only CaptureEnv keys, the
// home directory rewritten, and nothing token-shaped anywhere. Every payload
// cwd must lie under root; registry lines are kept only for the recorded
// processes (the sampler sees every session on the machine), and each
// distinct registry name becomes session-1, session-2, … (a name is the
// operator's title for the session).
func sanitise(records []captured, registry [][]byte, home, root string) (events, reg []byte, err error) {
	if len(records) == 0 {
		return nil, nil, errors.New("no trace records")
	}
	t0 := records[0].T
	var ev, rg bytes.Buffer
	pids := map[float64]bool{}
	for _, r := range records {
		var p struct {
			Cwd *string `json:"cwd"`
		}
		if json.Unmarshal(r.Payload, &p) == nil && p.Cwd != nil && !strings.HasPrefix(filepath.Clean(*p.Cwd)+"/", root) {
			return nil, nil, fmt.Errorf("%w %s", ErrOutsideSandbox, root)
		}
		for _, pid := range []int{r.PID, r.PPID, r.PPIDPPID} {
			pids[float64(pid)] = pid > 0
		}
		if v, err := strconv.Atoi(r.Env["CLAUDE_PID"]); err == nil {
			pids[float64(v)] = true
		}
	}
	for _, r := range records {
		e := event{DT: round3(r.T - t0), PPIDComm: r.PPIDComm, PPIDTTY: r.PPIDTTY, Env: map[string]string{}, Payload: r.Payload}
		for k, v := range r.Env {
			if slices.Contains(CaptureEnv, k) {
				e.Env[k] = v
			}
		}
		b, err := json.Marshal(e)
		if err != nil {
			return nil, nil, err
		}
		ev.Write(b)
		ev.WriteByte('\n')
	}
	names := map[string]string{}
	for _, line := range registry {
		var s map[string]any
		if json.Unmarshal(line, &s) != nil {
			continue
		}
		if pid, _ := s["pid"].(float64); !pids[pid] {
			continue
		}
		if n, ok := s["name"].(string); ok {
			if names[n] == "" {
				names[n] = fmt.Sprintf("session-%d", len(names)+1)
			}
			s["name"] = names[n]
		}
		t, _ := s["t"].(float64)
		delete(s, "t")
		s["dt"] = round3(t - t0)
		b, _ := json.Marshal(s)
		rg.Write(b)
		rg.WriteByte('\n')
	}
	events, reg = rewriteHome(ev.Bytes(), home), rewriteHome(rg.Bytes(), home)
	for _, b := range [][]byte{events, reg} {
		if m := tokenShapes.Find(b); m != nil {
			return nil, nil, fmt.Errorf("%w (%d chars at %.8s…)", ErrTokenShaped, len(m), m)
		}
	}
	return events, reg, nil
}

func rewriteHome(b []byte, home string) []byte {
	home = strings.TrimSuffix(home, "/")
	if home == "" || home == fixtureHome {
		return b
	}
	return bytes.ReplaceAll(b, []byte(home), []byte(fixtureHome))
}

func round3(f float64) float64 { return math.Round(f*1000) / 1000 }

func sanitiseCmd(args []string) error {
	fs := flag.NewFlagSet("sanitise", flag.ContinueOnError)
	run := fs.String("run", "", "the run dir `run` wrote (holds trace/)")
	registry := fs.String("registry", "", "the sampler's output (optional)")
	out := fs.String("out", "", "the fixture dir, e.g. testdata/traces/S1b-plain-turn-sync")
	root := fs.String("root", SandboxRoot, "every recorded session's cwd must lie under this dir")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *run == "" || *out == "" {
		return errors.New("-run and -out are required")
	}
	files, _ := filepath.Glob(filepath.Join(*run, "trace", "*.json"))
	slices.Sort(files) // names start with the capture time in microseconds
	var recs []captured
	for _, f := range files {
		b, err := os.ReadFile(f)
		var r captured
		if err != nil || json.Unmarshal(b, &r) != nil {
			return fmt.Errorf("unreadable trace record %s", f)
		}
		recs = append(recs, r)
	}
	var lines [][]byte
	if *registry != "" {
		b, err := os.ReadFile(*registry)
		if err != nil {
			return err
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			lines = append(lines, slices.Clone(sc.Bytes()))
		}
	}
	home, _ := os.UserHomeDir()
	events, reg, err := sanitise(recs, lines, home, strings.TrimSuffix(*root, "/")+"/")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*out, "events.jsonl"), events, 0o644); err != nil {
		return err
	}
	if len(reg) > 0 {
		return os.WriteFile(filepath.Join(*out, "registry.jsonl"), reg, 0o644)
	}
	return nil
}

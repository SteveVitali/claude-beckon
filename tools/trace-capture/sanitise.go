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

type event struct {
	DT       float64           `json:"dt"`
	PPIDComm string            `json:"ppid_comm"`
	PPIDTTY  string            `json:"ppid_tty"`
	Env      map[string]string `json:"env"`
	Payload  json.RawMessage   `json:"payload"`
}

// sanitise turns raw capture records (in time order) and sampler lines into
// fixture files: times relative to the first event, only CaptureEnv keys, the
// home directory rewritten, and nothing token-shaped anywhere.
func sanitise(records []captured, registry [][]byte, home string) (events, reg []byte, err error) {
	if len(records) == 0 {
		return nil, nil, errors.New("no trace records")
	}
	t0 := records[0].T
	var ev, rg bytes.Buffer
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
	for _, line := range registry {
		var s map[string]any
		if json.Unmarshal(line, &s) != nil {
			continue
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
	events, reg, err := sanitise(recs, lines, home)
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

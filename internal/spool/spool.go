// Package spool is the hook-to-daemon queue (spec §3.2): one file per hook
// event, <unixnano>-<pid>.json, written temp + rename (REQ-A-25), read back by
// the daemon in name order (REQ-AR-6). T6 adds the command files of the CLI →
// daemon channel (REQ-AR-11) here.
//
// The record schema is owned by T2 (ADR-005); changing a field after T2 needs
// an ADR.
package spool

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Version is the record schema's major version.
const Version = 1

// Record is one spooled hook event.
type Record struct {
	V int `json:"v"`
	// TS is when the hook ran; its UnixNano is the file name's first part.
	TS time.Time `json:"ts"`
	// Agent is the adapter id that reads Payload, e.g. "claude-code".
	Agent string `json:"agent"`
	// Error says why Payload is absent: the hook's stdin was not a JSON
	// object. The record still says that a hook fired, and for which process.
	Error  string `json:"error,omitempty"`
	Enrich Enrich `json:"enrich"`
	// Payload is the agent's own hook payload, trimmed by its adapter to what
	// the state engine reads. Only the adapter interprets it (REQ-AG-2).
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Enrich is what the hook adds to every event (REQ-CL-3), in beckon's own
// vocabulary.
type Enrich struct {
	// PID is the agent process; PIDFrom says how it was found: "env" (the
	// agent exported it) or "ppid" (the hook's parent).
	PID     int    `json:"pid"`
	PIDFrom string `json:"pid_from"`
	// Start is the agent process's start time (REQ-A-16), absent when the
	// process could not be read.
	Start *time.Time `json:"start,omitempty"`
	// ConfigDir and Profile name the agent profile (REQ-ST-2).
	ConfigDir string `json:"config_dir"`
	Profile   string `json:"profile"`
	// Markers are the agent's session-kind markers, recorded raw and
	// classified by the state engine (REQ-ST-1).
	Markers map[string]string `json:"markers,omitempty"`
	// Background is true when the agent says the session is a background
	// one; its terminal identity is then discarded (REQ-D-8).
	Background bool   `json:"background,omitempty"`
	Cwd        string `json:"cwd,omitempty"`

	// Terminal identity (REQ-A-6): the allowlisted terminal environment
	// (REQ-CL-3, REQ-AR-4), the agent's controlling tty, and the processes
	// above it, nearest first, which include its GUI terminal.
	Terminal map[string]string `json:"terminal,omitempty"`
	TTY      string            `json:"tty,omitempty"`
	Ancestry []Proc            `json:"ancestry,omitempty"`
}

// Proc is one ancestor process.
type Proc struct {
	PID  int    `json:"pid"`
	Name string `json:"name"`
}

// Dir is the spool directory under a state dir.
func Dir(stateDir string) string { return filepath.Join(stateDir, "spool") }

// Encode renders a record. The payload is spliced in as is rather than
// re-validated: it is large, and the adapter that produced it emits valid
// JSON. Encode is also how tests build fixtures, so both paths agree.
func Encode(r *Record) ([]byte, error) {
	head := *r
	head.Payload = nil
	b, err := json.Marshal(&head)
	if err != nil || len(r.Payload) == 0 {
		return b, err
	}
	out := make([]byte, 0, len(b)+len(r.Payload)+12)
	out = append(out, b[:len(b)-1]...)
	out = append(out, `,"payload":`...)
	out = append(out, r.Payload...)
	return append(out, '}'), nil
}

// file is the part of *os.File Write uses; a test swaps create to simulate a
// full disk.
type file interface {
	io.Writer
	Close() error
}

var create = func(name string) (file, error) {
	return os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

const tempSuffix = ".tmp"

// Write spools one record as <TS unixnano>-<pid>.json: it writes a hidden
// temp file and renames it into place, so a reader never sees a partial
// event (REQ-A-25). pid is the writing process, which makes the name unique.
// On any failure nothing is left behind and the error is returned.
func Write(dir string, r *Record, pid int) (string, error) {
	b, err := Encode(r)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%d-%d.json", r.TS.UnixNano(), pid)
	tmp := filepath.Join(dir, "."+name+tempSuffix)
	f, err := create(tmp)
	if err != nil {
		return "", err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	final := filepath.Join(dir, name)
	if err == nil {
		err = os.Rename(tmp, final)
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return final, nil
}

// Entry is one spooled event file.
type Entry struct {
	Name     string
	Path     string
	UnixNano int64
	PID      int
}

// parseName accepts exactly <unixnano>-<pid>.json.
func parseName(name string) (int64, int, bool) {
	base, ok := strings.CutSuffix(name, ".json")
	ts, pid, found := strings.Cut(base, "-")
	if !ok || !found {
		return 0, 0, false
	}
	n, err1 := strconv.ParseInt(ts, 10, 64)
	p, err2 := strconv.Atoi(pid)
	return n, p, err1 == nil && err2 == nil && n > 0 && p > 0
}

// List returns the spooled events in apply order: unixnano, then pid
// (REQ-AR-6). Temp files, command files, bad/ and anything else are skipped.
// A missing spool directory is an empty spool.
func List(dir string) ([]Entry, error) {
	des, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, de := range des {
		if n, p, ok := parseName(de.Name()); ok && de.Type().IsRegular() {
			out = append(out, Entry{de.Name(), filepath.Join(dir, de.Name()), n, p})
		}
	}
	sortEntries(out)
	return out, nil
}

func sortEntries(es []Entry) {
	slices.SortFunc(es, func(a, b Entry) int {
		if c := cmp.Compare(a.UnixNano, b.UnixNano); c != 0 {
			return c
		}
		return cmp.Compare(a.PID, b.PID)
	})
}

// ErrVersion is returned for a record of an unknown major version.
var ErrVersion = errors.New("unknown spool record version")

// Read parses one spooled event. A malformed record, or one of another major
// version, is an error: the caller moves it aside with Quarantine.
func Read(e Entry) (*Record, error) {
	b, err := os.ReadFile(e.Path)
	if err != nil {
		return nil, err
	}
	var r Record
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", e.Name, err)
	}
	if r.V != Version {
		return nil, fmt.Errorf("%s: %w %d", e.Name, ErrVersion, r.V)
	}
	return &r, nil
}

// Remove deletes a folded event.
func Remove(e Entry) error { return os.Remove(e.Path) }

// Quarantine moves an event that failed to parse to bad/, so it is counted
// once and never retried (REQ-AR-6).
func Quarantine(e Entry) error {
	bad := filepath.Join(filepath.Dir(e.Path), "bad")
	if err := os.MkdirAll(bad, 0o700); err != nil {
		return err
	}
	return os.Rename(e.Path, filepath.Join(bad, e.Name))
}

// SweepTemps removes temp files older than before: what a hook left when it
// was killed, or abandoned its work at the deadline, between create and
// rename. It returns how many it removed.
func SweepTemps(dir string, before time.Time) (int, error) {
	des, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n := 0
	for _, de := range des {
		name := de.Name()
		if !strings.HasPrefix(name, ".") || !strings.HasSuffix(name, tempSuffix) {
			continue
		}
		if fi, err := de.Info(); err == nil && fi.ModTime().Before(before) &&
			os.Remove(filepath.Join(dir, name)) == nil {
			n++
		}
	}
	return n, nil
}

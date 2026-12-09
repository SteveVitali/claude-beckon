// Package store reads and writes the daemon's snapshot, state.json, atomically
// and with a schema version (spec §3.2, REQ-AR-3). The daemon is its only
// writer (REQ-AR-2); readers (status, watch, menubar) only Read. mutes.json
// joins it with the policy (T6, T9).
//
// The schema is owned by T4 (ADR-010). Within schema 1, fields are only
// added, optional, and readers ignore what they do not know; renaming or
// removing one is schema 2.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/policy"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// Schema is the state.json major version this build writes and reads.
const Schema = 1

// FileName is the snapshot's name in the state dir (§3.2).
const FileName = "state.json"

// Path is state.json under a state dir.
func Path(stateDir string) string { return filepath.Join(stateDir, FileName) }

// HeartbeatName is the file whose mtime the daemon touches every 5 s (§3.2).
const HeartbeatName = "heartbeat"

// StaleAfter is how old the heartbeat may be before the daemon counts as down
// (REQ-AR-10).
const StaleAfter = 30 * time.Second

// DaemonUp reports whether the daemon's heartbeat in stateDir is at most
// StaleAfter old at now. A missing heartbeat is a daemon that is down.
func DaemonUp(stateDir string, now time.Time) bool {
	fi, err := os.Stat(filepath.Join(stateDir, HeartbeatName))
	return err == nil && now.Sub(fi.ModTime()) <= StaleAfter
}

// Snapshot is state.json. Nothing in it is a secret (REQ-AR-4): sessions
// carry only the hook's allowlisted terminal environment, and free text is
// bounded (the last message at 1 KB).
type Snapshot struct {
	Schema   int             `json:"schema"`
	Written  time.Time       `json:"written"`
	Daemon   Daemon          `json:"daemon"`
	Sources  state.Health    `json:"sources"`
	Sessions []state.Session `json:"sessions"`
	// Policy is the policy's durable state: the banner each session shows
	// (§3.2's banner record) and the health banners' last days (ADR-013).
	Policy *policy.Snapshot `json:"policy,omitempty"`
	// Applied names the spool files whose effect this snapshot holds and
	// that the daemon deletes next; a daemon that restarts deletes them
	// before replaying the spool, so none applies twice (ADR-013).
	Applied []string `json:"applied,omitempty"`
}

// Daemon identifies the writer.
type Daemon struct {
	PID       int       `json:"pid"`
	Version   string    `json:"version"`
	Heartbeat time.Time `json:"heartbeat"`
	// Service is the launchd label that started the daemon, empty when run
	// by hand (REQ-F-9).
	Service string `json:"service,omitempty"`
	// Config is the config file the daemon runs with; ConfigError says why
	// its last reload was refused and the last good configuration kept
	// (REQ-CF-3), for doctor.
	Config      string `json:"config,omitempty"`
	ConfigError string `json:"config_error,omitempty"`
}

// ErrSchema is Read's error for a snapshot of another major version.
var ErrSchema = errors.New("unsupported state.json schema")

// Write replaces path with s, through a temp file in the same directory and a
// rename, so a reader sees the old snapshot or the new one, never a part
// (REQ-AR-3). s.Schema is set to Schema.
func Write(path string, s *Snapshot) error {
	s.Schema = Schema
	if s.Sessions == nil {
		s.Sessions = []state.Session{}
	}
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}

// writeAtomic replaces path with b through a temp file and a rename.
func writeAtomic(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(append(b, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o600)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// Read loads a snapshot. A snapshot of another major version is refused with
// ErrSchema and a message saying which build can read it.
func Read(path string) (*Snapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var head struct {
		Schema *int `json:"schema"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if head.Schema == nil || *head.Schema != Schema {
		v := "none"
		if head.Schema != nil {
			v = fmt.Sprint(*head.Schema)
		}
		return nil, fmt.Errorf("%w: %s has schema %s; this claude-beckon reads schema %d — run the claude-beckon that wrote it, or restart the daemon to rewrite it",
			ErrSchema, path, v, Schema)
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &s, nil
}

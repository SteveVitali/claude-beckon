package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// MutesName is the daemon's mute and snooze file in the state dir (§3.2).
const MutesName = "mutes.json"

// MutesPath is mutes.json under a state dir.
func MutesPath(stateDir string) string { return filepath.Join(stateDir, MutesName) }

// Mute is one muted or snoozed session (REQ-PO-10), by banner key. T6 writes
// it from the command channel; T9's policy honours it.
type Mute struct {
	// Snooze marks a mute that also ends at the session's next state change.
	Snooze bool `json:"snooze,omitempty"`
	// Until is when it ends; nil is never.
	Until *time.Time `json:"until"`
	// Since is when the command asking for it was spooled.
	Since time.Time `json:"since"`
}

// Active reports whether the mute still holds at now.
func (m Mute) Active(now time.Time) bool { return m.Until == nil || now.Before(*m.Until) }

// Mutes is mutes.json.
type Mutes struct {
	Schema int             `json:"schema"`
	Mutes  map[string]Mute `json:"mutes"`
}

// ReadMutes loads mutes.json; a missing file is no mutes.
func ReadMutes(path string) (Mutes, error) {
	m := Mutes{Schema: Schema, Mutes: map[string]Mute{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return Mutes{Schema: Schema, Mutes: map[string]Mute{}}, fmt.Errorf("%s: %w", path, err)
	}
	if m.Schema != Schema {
		return Mutes{Schema: Schema, Mutes: map[string]Mute{}}, fmt.Errorf("%w: %s has schema %d", ErrSchema, path, m.Schema)
	}
	if m.Mutes == nil {
		m.Mutes = map[string]Mute{}
	}
	return m, nil
}

// WriteMutes replaces mutes.json atomically.
func WriteMutes(path string, m Mutes) error {
	m.Schema = Schema
	if m.Mutes == nil {
		m.Mutes = map[string]Mute{}
	}
	b, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}

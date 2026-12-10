package focus

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// RecordFile is focus's own file in the state dir: what the last focus did
// and each application's last AppleScript result, which doctor reports
// (REQ-CL-4 "failures are logged for doctor", REQ-D-12). Only focus writes
// it (ADR-018).
const RecordFile = "focus.json"

// Record is focus.json.
type Record struct {
	V    int   `json:"v"`
	Last *Last `json:"last,omitempty"`
	// Scripts holds each terminal's last AppleScript result.
	Scripts map[string]Script `json:"scripts,omitempty"`
}

// Last is the most recent focus.
type Last struct {
	At       time.Time `json:"at"`
	Selector string    `json:"selector"`
	Session  string    `json:"session,omitempty"`
	Adapter  string    `json:"adapter"`
	Level    Level     `json:"level"`
	Steps    []string  `json:"steps"`
	// Millis is how long the focus took, from start to the last step.
	Millis int64 `json:"ms"`
}

// LoadRecord reads focus.json; a missing or unreadable one is empty.
func LoadRecord(stateDir string) Record {
	var r Record
	if b, err := os.ReadFile(filepath.Join(stateDir, RecordFile)); err == nil {
		_ = json.Unmarshal(b, &r)
	}
	if r.V != 1 {
		r = Record{V: 1}
	}
	return r
}

// Add folds one focus into the record: the new last focus, and this run's
// AppleScript results replacing each terminal's previous one.
func (r *Record) Add(res Result, last Last) {
	last.Adapter, last.Level, last.Steps = res.Adapter, res.Level, res.Steps
	r.Last = &last
	for term, s := range res.Scripts {
		if r.Scripts == nil {
			r.Scripts = map[string]Script{}
		}
		r.Scripts[term] = s
	}
}

// Save writes the record through a temp file and a rename.
func (r Record) Save(stateDir string) error {
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(stateDir, ".focus-*.json")
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(stateDir, RecordFile))
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

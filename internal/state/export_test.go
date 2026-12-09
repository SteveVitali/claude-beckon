package state

import (
	"encoding/json"
	"testing"
	"time"
)

// Snapshot is the sessions at one moment of a golden replay.
type Snapshot struct {
	At       time.Time
	Sessions []Session
}

// ReplaySnapshots replays a golden fixture (golden_test.go) and returns the
// sessions, round-tripped through their state.json encoding, after every
// step that changed something: what a reader would have read then. It lets
// the status surfaces render the real traces (present_test.go).
func ReplaySnapshots(t *testing.T, dir string) []Snapshot {
	t.Helper()
	var out []Snapshot
	for _, s := range replay(t, dir).snaps {
		var ss []Session
		if err := json.Unmarshal(s.sessions, &ss); err != nil {
			t.Fatal(err)
		}
		out = append(out, Snapshot{s.at, ss})
	}
	return out
}

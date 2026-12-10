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

// TracesDir is the golden fixtures' directory.
const TracesDir = tracesDir

// ReplaySteps replays a golden fixture and calls step after every step — each
// event, and each registry poll with its tick — with the step's changes and
// the engine, so another package's policy can follow the replay
// (banners_test.go).
func ReplaySteps(t *testing.T, dir string, step func(now time.Time, cs []Change, e *Engine)) {
	t.Helper()
	replayWith(t, dir, step)
}

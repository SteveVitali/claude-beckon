package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/policy"
)

func TestMutesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := MutesPath(dir)
	if m, err := ReadMutes(p); err != nil || len(m.Mutes) != 0 {
		t.Fatalf("missing file: %+v %v", m, err)
	}
	until := time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)
	m := Mutes{Mutes: map[string]Mute{"beckon.0123456789ab": {Until: &until}, "beckon.ba9876543210": {Snooze: true}}}
	if err := WriteMutes(p, m); err != nil {
		t.Fatal(err)
	}
	got, err := ReadMutes(p)
	if err != nil || got.Schema != Schema || len(got.Mutes) != 2 || !got.Mutes["beckon.ba9876543210"].Snooze {
		t.Fatalf("round trip %+v %v", got, err)
	}
	if mu := got.Mutes["beckon.0123456789ab"]; !mu.Active(until.Add(-time.Second)) || mu.Active(until) {
		t.Error("expiry")
	}
	if !got.Mutes["beckon.ba9876543210"].Active(until.Add(1000 * time.Hour)) {
		t.Error("no expiry is forever")
	}
	os.WriteFile(p, []byte(`{"schema":2,"mutes":{}}`), 0o600)
	if _, err := ReadMutes(p); !errors.Is(err, ErrSchema) {
		t.Errorf("schema 2: %v", err)
	}
	os.WriteFile(p, []byte(`{`), 0o600)
	if m, err := ReadMutes(p); err == nil || m.Mutes == nil {
		t.Errorf("torn file: %+v %v", m, err)
	}
}

// The daemon's own fields round-trip in state.json, and readers that do not
// know them still read it (additive within schema 1, ADR-010).
func TestSnapshotDaemonFields(t *testing.T) {
	p := Path(filepath.Join(t.TempDir(), "state"))
	s := sample()
	s.Applied = []string{"1-1.json", "cmd-2-2.json"}
	s.Daemon.Service, s.Daemon.ConfigError = "com.claude-beckon.daemon", "bad toml"
	s.Policy = &policy.Snapshot{Banners: map[string]policy.Record{"k": {Banner: "beckon.0123456789ab", Subtitle: "x"}}}
	if err := Write(p, s); err != nil {
		t.Fatal(err)
	}
	got, err := Read(p)
	if err != nil || len(got.Applied) != 2 || got.Daemon.Service != s.Daemon.Service || got.Daemon.ConfigError != "bad toml" ||
		got.Policy.Banners["k"].Subtitle != "x" {
		t.Errorf("round trip %+v %v", got, err)
	}
}

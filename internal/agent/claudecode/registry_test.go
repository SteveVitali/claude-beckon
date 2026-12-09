package claudecode

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// liveRecord has the shape of a live registry record (2.1.332–2.1.340,
// read 2026-12-09), every field included.
const liveRecord = `{"pid":19315,"sessionId":"41db53c5-78b5-4e0b-ab0e-3327f8e537b4","cwd":"/Users/u/work",
"startedAt":1796832007944,"procStart":"Wed Dec  9 16:00:07 2026","version":"2.1.332","peerProtocol":1,
"peerFeatures":["notify_idle"],"kind":"interactive","entrypoint":"cli","pidDomain":"darwin",
"asksForConvertedSkills":false,"messagingSocketPath":"/tmp/cc-socks/19315.sock","name":"work-18",
"nameSource":"derived","nameSince":1796832007944,"status":"waiting","waitingFor":"input needed",
"updatedAt":1796836019652,"statusUpdatedAt":1796836019652}`

func registryFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".claude-work")
	reg := RegistryDir(dir)
	if err := os.MkdirAll(reg, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(reg, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPollSessionsLiveRecord(t *testing.T) {
	dir := registryFixture(t, map[string]string{"19315.json": liveRecord, "19315.abc.key": "secret-ish", "notes.txt": "x"})
	obs, err := New().PollSessions(dir)
	if err != nil || len(obs) != 1 {
		t.Fatalf("%v %v", obs, err)
	}
	o := obs[0]
	start := time.Date(2026, 12, 9, 16, 0, 7, 0, time.UTC) // procStart is UTC; startedAt agrees
	if o.Source != agent.FromRegistry || o.Agent != ID || o.Session.ConfigDir != dir || o.Session.PID != 19315 ||
		o.Session.SessionID != "41db53c5-78b5-4e0b-ab0e-3327f8e537b4" || !o.Session.Start.Equal(start) ||
		o.Status != agent.StatusWaiting || o.Block != agent.BlockQuestion || o.SessionKind != agent.Interactive ||
		o.UpdatedAt != time.UnixMilli(1796836019652).UTC() || o.Name != "work-18" || o.Version != "2.1.332" ||
		o.Cwd != "/Users/u/work" || o.Profile != "work" || o.Unknown {
		t.Errorf("%+v", o)
	}
}

// REQ-ST-11, REQ-ST-1, REQ-ST-6.
func TestPollSessionsMapping(t *testing.T) {
	dir := registryFixture(t, map[string]string{
		"1.json": `{"pid":1,"status":"waiting","waitingFor":"permission prompt"}`,
		"2.json": `{"pid":2,"status":"waiting","waitingFor":"sandbox request"}`,
		"3.json": `{"pid":3,"status":"waiting","waitingFor":"worker request"}`,
		"4.json": `{"pid":4,"status":"waiting","waitingFor":"a brand new reason"}`,
		"5.json": `{"pid":5,"status":"shell","kind":"bg","jobId":"5d705e9a"}`,
		"6.json": `{"pid":6,"status":"busy","entrypoint":"sdk-cli"}`,
		"7.json": `{"pid":7,"status":"napping","future":{"x":1}}`,
		"8.json": `{"pid":8,"status":null,"procStart":"garbage"}`,
		"9.json": `{"pid":9,"status":"waiting","waitingFor":"dialog open"}`,
	})
	obs, err := New().PollSessions(dir)
	if err != nil {
		t.Fatal(err)
	}
	by := map[int]agent.Observation{}
	for _, o := range obs {
		by[o.Session.PID] = o
	}
	check := func(pid int, st agent.SessionStatus, b agent.BlockKind, kind agent.SessionKind, unknown bool) {
		t.Helper()
		o := by[pid]
		if o.Status != st || o.Block != b || o.SessionKind != kind || o.Unknown != unknown {
			t.Errorf("pid %d: %s/%s %s unknown=%v", pid, o.Status, o.Block, o.SessionKind, o.Unknown)
		}
	}
	check(1, agent.StatusWaiting, agent.BlockPermission, agent.Interactive, false)
	check(2, agent.StatusWaiting, agent.BlockPermission, agent.Interactive, false)
	check(3, agent.StatusWaiting, agent.BlockDialog, agent.Interactive, false)
	check(4, agent.StatusWaiting, agent.BlockDialog, agent.Interactive, true)
	check(5, agent.StatusShell, "", agent.Background, false)
	check(6, agent.StatusBusy, "", agent.Headless, false)
	check(7, agent.StatusUnknown, "", agent.Interactive, true)
	check(8, agent.StatusUnknown, "", agent.Interactive, false)
	check(9, agent.StatusWaiting, agent.BlockDialog, agent.Interactive, false)
	if by[5].Job != "5d705e9a" || !by[8].Session.Start.IsZero() {
		t.Errorf("job %q, start %v", by[5].Job, by[8].Session.Start)
	}
}

func TestPollSessionsDegrades(t *testing.T) {
	_, err := New().PollSessions(filepath.Join(t.TempDir(), "nope"))
	var pe *agent.PollError
	if !errors.As(err, &pe) || !pe.Unavailable || pe.Source != agent.FromRegistry {
		t.Errorf("missing dir: %v", err)
	}
	dir := registryFixture(t, map[string]string{"1.json": `{"pid":1,"status":"idle"}`, "2.json": `{"pid":`, "3.json": `{"status":"idle"}`})
	obs, err := New().PollSessions(dir)
	if !errors.As(err, &pe) || pe.Unavailable || pe.Skipped != 2 || len(obs) != 1 {
		t.Errorf("torn records: %v %v", obs, err)
	}
}

// REQ-A-4: polled by mtime; a file is re-read only when its size or mtime moved.
func TestPollSessionsMtimeCache(t *testing.T) {
	dir := registryFixture(t, map[string]string{"1.json": `{"pid":1,"status":"idle"}`})
	path := filepath.Join(RegistryDir(dir), "1.json")
	mt := time.Now().Add(-time.Minute).Truncate(time.Second)
	os.Chtimes(path, mt, mt)
	a := New()
	if obs, _ := a.PollSessions(dir); obs[0].Status != agent.StatusIdle {
		t.Fatal(obs)
	}
	// Same size, same mtime: the cached reading stands.
	os.WriteFile(path, []byte(`{"pid":1,"status":"busy"}`), 0o600)
	os.Chtimes(path, mt, mt)
	if obs, _ := a.PollSessions(dir); obs[0].Status != agent.StatusIdle {
		t.Errorf("re-read an unchanged file: %s", obs[0].Status)
	}
	os.Chtimes(path, mt.Add(time.Second), mt.Add(time.Second))
	if obs, _ := a.PollSessions(dir); obs[0].Status != agent.StatusBusy {
		t.Errorf("missed a changed file: %s", obs[0].Status)
	}
	os.Remove(path)
	if obs, err := a.PollSessions(dir); len(obs) != 0 || err != nil || len(a.registry) != 0 {
		t.Errorf("removed file still read: %v %v %d", obs, err, len(a.registry))
	}
}

// procStart is UTC (a live check found every record 5 h off when it was read
// as local time); startedAt disambiguates a local rendering.
func TestProcStart(t *testing.T) {
	started := time.Date(2026, 12, 9, 16, 0, 7, 944e6, time.UTC).UnixMilli()
	if got := procStart("Wed Dec  9 16:00:07 2026", started); !got.Equal(time.Date(2026, 12, 9, 16, 0, 7, 0, time.UTC)) {
		t.Errorf("utc: %v", got)
	}
	if got := procStart("Wed Dec  9 16:00:07 2026", 0); got.Location() != time.UTC || got.Hour() != 16 {
		t.Errorf("no startedAt: %v", got)
	}
	loc := time.FixedZone("X", -5*3600)
	old := time.Local
	time.Local = loc
	defer func() { time.Local = old }()
	if got := procStart("Wed Dec  9 11:00:07 2026", started); !got.Equal(time.Date(2026, 12, 9, 16, 0, 7, 0, time.UTC)) {
		t.Errorf("local rendering: %v", got)
	}
	if !procStart("yesterday", started).IsZero() {
		t.Error("garbage parsed")
	}
}

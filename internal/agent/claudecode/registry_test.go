package claudecode

import (
	"errors"
	"fmt"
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
// as local time). A process can start hours before its session (a bg-spare
// is claimed later), so only an impossible reading, after startedAt, is
// re-read as local (ADR-019).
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
	// Converted pin (BM-TEST-01, T8a): this reading, 5 h before startedAt in
	// UTC-5, was taken for a local rendering of 16:00:07Z. A process that
	// started 5 h before its session renders the same text, and that is what
	// it is: the UTC reading (GATE-G1 evidence 9(b), ADR-019).
	if got := procStart("Wed Dec  9 11:00:07 2026", started); !got.Equal(time.Date(2026, 12, 9, 11, 0, 7, 0, time.UTC)) {
		t.Errorf("pre-started process: %v", got)
	}
	if !procStart("yesterday", started).IsZero() {
		t.Error("garbage parsed")
	}
}

// TestProcStartReadings is the GATE-G1 live case (evidence 9(b)) and the rule
// around it (ADR-019): the UTC reading, whatever the zone and however long
// before startedAt the process started; local only when the UTC reading is
// impossible (after startedAt + slack) and the local one is not; else zero.
func TestProcStartReadings(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	zone := func(m int) *time.Location { return time.FixedZone("", m*60) }
	west5, east9 := zone(-300), zone(540)
	render := func(at time.Time, loc *time.Location) string { return at.In(loc).Format(procStartLayout) }
	liveStart := time.Date(2026, 12, 9, 20, 36, 10, 0, time.UTC)     // pid 6659, a bg-spare
	liveClaim := time.Date(2026, 12, 10, 2, 12, 12, 500e6, time.UTC) // its startedAt, 5.6 h later
	type row struct {
		name      string
		loc       *time.Location
		text      string
		startedAt time.Time
		want      time.Time
	}
	var rows []row
	for _, m := range []int{-720, -480, -300, 0, 330, 540, 840} { // UTC-12, -8, -5, 0, +5:30, +9, +14
		rows = append(rows, row{fmt.Sprintf("live case UTC%+dmin", m), zone(m), "Wed Dec  9 20:36:10 2026", liveClaim, liveStart})
	}
	for _, gap := range []time.Duration{0, 59 * time.Minute, 61 * time.Minute, 4 * time.Hour, 6 * time.Hour, 9*time.Hour + 40*time.Minute} {
		start := liveClaim.Add(-gap).Truncate(time.Second)
		rows = append(rows, row{"gap " + gap.String(), west5, render(start, time.UTC), liveClaim, start})
	}
	east := time.Date(2026, 12, 9, 16, 0, 7, 0, time.UTC)
	rows = append(rows,
		// A local rendering east of UTC reads after its session in UTC.
		row{"local rendering UTC+9", east9, render(east, east9), east.Add(944 * time.Millisecond), east},
		row{"both impossible UTC-5", west5, render(liveClaim.Add(3*time.Hour), time.UTC), liveClaim, time.Time{}},
		row{"both impossible UTC+9", east9, render(liveClaim.Add(12*time.Hour), time.UTC), liveClaim, time.Time{}},
		row{"no startedAt", west5, "Wed Dec  9 20:36:10 2026", time.Time{}, liveStart},
		row{"garbage", west5, "yesterday", liveClaim, time.Time{}},
		// US DST ends 2026-11-01 06:00Z: started 01:30 EDT, claimed 05:00
		// EST. The old 1 h window took the local reading (10:30Z).
		row{"New York across DST", ny, "Sun Nov  1 05:30:00 2026", time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC),
			time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC)},
		// West of UTC a local reading is later than the UTC one, so the
		// fallback finds no possible reading: zero, matched by pid.
		row{"New York local fallback, after the DST change", ny, "Sun Nov  1 12:00:00 2026", time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC), time.Time{}},
	)
	old := time.Local
	defer func() { time.Local = old }()
	for _, r := range rows {
		time.Local = r.loc
		var ms int64
		if !r.startedAt.IsZero() {
			ms = r.startedAt.UnixMilli()
		}
		got := procStart(r.text, ms)
		if !got.Equal(r.want) || !got.IsZero() && got.Location() != time.UTC {
			t.Errorf("%s: procStart(%q, %s) = %v, want %v", r.name, r.text, r.startedAt.Format(time.RFC3339), got, r.want)
		}
	}
}

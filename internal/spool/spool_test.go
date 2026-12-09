package spool

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func record(ts time.Time) *Record {
	start := ts.Add(-time.Minute).UTC()
	return &Record{
		V: Version, TS: ts, Agent: "claude-code",
		Enrich: Enrich{PID: 42, PIDFrom: "ppid", Start: &start, ConfigDir: "/h/.claude", Profile: "default",
			Terminal: map[string]string{"TERM_PROGRAM": "iTerm.app"}, TTY: "/dev/ttys001",
			Ancestry: []Proc{{PID: 7, Name: "iTerm2"}}, Cwd: "/w"},
		Payload: json.RawMessage(`{"a":[1,"x"],"b":{"c":null}}`),
	}
}

func TestWriteReadRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spool") // created on demand
	ts := time.Unix(1796795979, 123456789)
	path, err := Write(dir, record(ts), 4242)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "1796795979123456789-4242.json"); path != want {
		t.Errorf("path %s, want %s (REQ-A-25 <unixnano>-<pid>.json)", path, want)
	}
	for p, mode := range map[string]os.FileMode{dir: 0o700 | os.ModeDir, path: 0o600} {
		if fi, err := os.Stat(p); err != nil || fi.Mode() != mode {
			t.Errorf("%s mode %v, want %v", p, fi.Mode(), mode)
		}
	}
	b, _ := os.ReadFile(path)
	if !json.Valid(b) {
		t.Fatalf("spooled file is not valid JSON: %s", b)
	}
	es, err := List(dir)
	if err != nil || len(es) != 1 {
		t.Fatalf("List = %v, %v", es, err)
	}
	got, err := Read(es[0])
	if err != nil {
		t.Fatal(err)
	}
	want := record(ts)
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("round trip\n got %s\nwant %s", g, w)
	}
}

func TestEncodeWithoutPayload(t *testing.T) {
	r := record(time.Unix(1, 0))
	r.Payload, r.Error = nil, "payload is not a JSON object"
	b, err := Encode(r)
	if err != nil || !json.Valid(b) || strings.Contains(string(b), `"payload"`) {
		t.Errorf("Encode = %s, %v", b, err)
	}
}

func TestListOrderAndFilter(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{
		"200-9.json", "100-30.json", "100-4.json", // apply order: 100-4, 100-30, 200-9
		".100-5.json.tmp", "cmd-150-1.json", "x.json", "100.json", "0-1.json", "1-0.json", "notes.txt",
	} {
		os.WriteFile(filepath.Join(dir, n), []byte("{}"), 0o600)
	}
	os.Mkdir(filepath.Join(dir, "bad"), 0o700)
	os.Mkdir(filepath.Join(dir, "300-1.json"), 0o700) // a directory, not an event
	es, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name)
	}
	if got := strings.Join(names, " "); got != "100-4.json 100-30.json 200-9.json" {
		t.Errorf("List order = %s", got)
	}
	if es, err := List(filepath.Join(dir, "missing")); es != nil || err != nil {
		t.Errorf("List(missing) = %v, %v; want an empty spool", es, err)
	}
}

func TestReadRejectsMalformedAndUnknownVersion(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "1-1.json"), []byte(`{"v":1,`), 0o600)
	os.WriteFile(filepath.Join(dir, "2-1.json"), []byte(`{"v":2,"agent":"x"}`), 0o600)
	es, _ := List(dir)
	if _, err := Read(es[0]); err == nil {
		t.Error("malformed record read without error")
	}
	if _, err := Read(es[1]); !errors.Is(err, ErrVersion) {
		t.Errorf("v2 record err = %v, want ErrVersion", err)
	}
	if err := Quarantine(es[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bad", "1-1.json")); err != nil {
		t.Error("quarantined file is not in bad/")
	}
	if err := Remove(es[1]); err != nil {
		t.Fatal(err)
	}
	if es, _ := List(dir); len(es) != 0 {
		t.Errorf("spool still lists %v", es)
	}
}

// failing simulates a full disk: every write fails with ENOSPC.
type failing struct{ *os.File }

func (failing) Write([]byte) (int, error) { return 0, syscall.ENOSPC }

func TestWriteFullDiskLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	orig := create
	t.Cleanup(func() { create = orig })
	create = func(name string) (file, error) {
		f, err := orig(name)
		if err != nil {
			return nil, err
		}
		return failing{f.(*os.File)}, nil
	}
	if _, err := Write(dir, record(time.Unix(5, 0)), 1); !errors.Is(err, syscall.ENOSPC) {
		t.Errorf("err = %v, want ENOSPC", err)
	}
	if des, _ := os.ReadDir(dir); len(des) != 0 {
		t.Errorf("full disk left %v behind", des)
	}
}

func TestWriteUnwritableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	ro := t.TempDir()
	os.Chmod(ro, 0o500)
	t.Cleanup(func() { os.Chmod(ro, 0o700) })
	for _, dir := range []string{ro, filepath.Join(ro, "spool")} {
		if _, err := Write(dir, record(time.Unix(5, 0)), 1); err == nil {
			t.Errorf("Write(%s) succeeded in a read-only dir", dir)
		}
	}
}

func TestSweepTemps(t *testing.T) {
	dir := t.TempDir()
	old, fresh := filepath.Join(dir, ".1-1.json.tmp"), filepath.Join(dir, ".2-1.json.tmp")
	event := filepath.Join(dir, "3-1.json")
	for _, p := range []string{old, fresh, event} {
		os.WriteFile(p, nil, 0o600)
	}
	past := time.Now().Add(-time.Hour)
	os.Chtimes(old, past, past)
	os.Chtimes(event, past, past)
	n, err := SweepTemps(dir, time.Now().Add(-time.Minute))
	if err != nil || n != 1 {
		t.Errorf("SweepTemps = %d, %v; want 1", n, err)
	}
	for p, want := range map[string]bool{old: false, fresh: true, event: true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s exists = %v, want %v", filepath.Base(p), err == nil, want)
		}
	}
}

// spying lists the spool while a write is in progress.
type spying struct {
	*os.File
	dir  string
	seen *int
}

func (s spying) Write(b []byte) (int, error) {
	es, _ := List(s.dir)
	*s.seen += len(es)
	return s.File.Write(b)
}

// REQ-A-25: a reader never sees an event until it is complete.
func TestWriteIsInvisibleUntilRenamed(t *testing.T) {
	dir := t.TempDir()
	orig := create
	t.Cleanup(func() { create = orig })
	seen := 0
	create = func(name string) (file, error) {
		f, err := orig(name)
		if err != nil {
			return nil, err
		}
		return spying{f.(*os.File), dir, &seen}, nil
	}
	if _, err := Write(dir, record(time.Unix(6, 0)), 1); err != nil {
		t.Fatal(err)
	}
	if es, _ := List(dir); seen != 0 || len(es) != 1 {
		t.Errorf("listed %d events mid-write, %d after; want 0 then 1", seen, len(es))
	}
}

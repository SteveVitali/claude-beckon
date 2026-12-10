package spool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// REQ-AR-11: the command file's name and schema, and its order among the
// events.
func TestCommandRoundTripAndOrder(t *testing.T) {
	dir := t.TempDir()
	at := time.Unix(0, 2000)
	until := time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)
	path, err := WriteCommand(dir, Command{Cmd: CmdMute, Banner: "beckon.0123456789ab", Until: &until}, at, 42)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "cmd-2000-42.json" {
		t.Errorf("name %s", filepath.Base(path))
	}
	b, _ := os.ReadFile(path)
	if string(b) != `{"v":1,"cmd":"mute","banner":"beckon.0123456789ab","until":"2026-12-09T14:00:00Z"}` {
		t.Errorf("file %s", b)
	}
	if _, err := WriteCommand(dir, Command{Cmd: CmdSeen, Banner: "beckon.0123456789ab"}, at, 7); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "cmd-2000-7.json")); !strings.HasSuffix(string(b), `"until":null}`) {
		t.Errorf("no expiry must be null: %s", b)
	}
	for _, n := range []string{"1000-1.json", "3000-1.json"} {
		os.WriteFile(filepath.Join(dir, n), []byte("{}"), 0o600)
	}
	os.WriteFile(filepath.Join(dir, ".cmd-5-5.json.tmp"), nil, 0o600)
	os.WriteFile(filepath.Join(dir, "cmd-x-1.json"), nil, 0o600)
	es, err := ListAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name)
	}
	if got := strings.Join(names, " "); got != "1000-1.json cmd-2000-7.json cmd-2000-42.json 3000-1.json" {
		t.Errorf("order %s", got)
	}
	if ev, _ := List(dir); len(ev) != 2 {
		t.Errorf("List must skip commands: %d", len(ev))
	}
	c, err := ReadCommand(es[2])
	if err != nil || c.Cmd != CmdMute || !c.Until.Equal(until) || !es[2].IsCommand() || es[0].IsCommand() {
		t.Errorf("read %+v %v", c, err)
	}
	if e, ok := EntryOf(dir, "cmd-2000-42.json"); !ok || e.Path != path || e.PID != 42 {
		t.Errorf("EntryOf %+v %v", e, ok)
	}
	for _, bad := range []string{"../x/1-1.json", "nope", "cmd-1.json"} {
		if _, ok := EntryOf(dir, bad); ok {
			t.Errorf("EntryOf(%q) accepted", bad)
		}
	}
}

func TestCommandValidation(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []Command{{Cmd: "reboot", Banner: "beckon.0123456789ab"}, {Cmd: CmdSeen, Banner: "beckon.digest"},
		{Cmd: CmdSeen, Banner: "beckon.0123456789AB"}, {Cmd: CmdSeen, Banner: "x; rm -rf /"}} {
		if _, err := WriteCommand(dir, c, time.Now(), 1); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
	for name, body := range map[string]string{"cmd-1-1.json": `{"v":2,"cmd":"seen","banner":"beckon.0123456789ab"}`,
		"cmd-2-1.json": `not json`, "cmd-3-1.json": `{"v":1,"cmd":"seen-all","banner":"beckon.0123456789ab"}`} {
		os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600)
	}
	es, _ := ListCommands(dir)
	for _, e := range es {
		if _, err := ReadCommand(e); err == nil {
			t.Errorf("%s accepted", e.Name)
		}
	}
	if !ValidBanner("beckon.0123456789ab") || ValidBanner("beckon.0123456789a") {
		t.Error("ValidBanner")
	}
	// a digest click clears the digest through the daemon (REQ-PO-8); only
	// clear-banner may name it
	if _, err := WriteCommand(dir, Command{Cmd: CmdClearBanner, Banner: "beckon.digest"}, time.Now(), 1); err != nil {
		t.Errorf("clear-banner beckon.digest refused: %v", err)
	}
	if _, err := WriteCommand(dir, Command{Cmd: CmdMute, Banner: "beckon.digest"}, time.Now(), 1); err == nil {
		t.Error("mute beckon.digest accepted")
	}
}

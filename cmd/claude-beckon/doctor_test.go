package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/store"
)

// doctor --json validates against its schema; --fix registers an
// unregistered bundle and posts the test banner (T7 AC4, REQ-C-5, REQ-CL-8).
func TestDoctorJSONSchemaAndFix(t *testing.T) {
	r := newMacRig(t)
	raw, err := os.ReadFile("../../internal/doctor/doctor.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	r.lsr.Answer("-dump", "path: /Applications/Other.app (0x2)\n", 0)
	res := r.run("doctor", "--json")
	var doc any
	if err := json.Unmarshal([]byte(res.stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, res.stdout)
	}
	if errs := validate(schema, doc, "$"); len(errs) > 0 {
		t.Errorf("doctor --json does not match its schema: %v", errs)
	}
	if res.code != exitFailure {
		t.Errorf("a FAIL exits 1: %d", res.code)
	}
	var d doctorJSON
	json.Unmarshal([]byte(res.stdout), &d)
	if s := statusOf(d, "notifier registration"); s != "FAIL" || len(r.lsr.CallsOf("-f")) != 0 {
		t.Errorf("unregistered: %s", s)
	}
	if s := statusOf(d, "claude code versions"); s != "info" {
		t.Errorf("versions %s", s)
	}
	res = r.run("doctor", "--json", "--fix")
	json.Unmarshal([]byte(res.stdout), &d)
	if errs := validate(schema, mustDecode(t, res.stdout), "$"); len(errs) > 0 {
		t.Errorf("--fix output: %v", errs)
	}
	if f := r.lsr.CallsOf("-f"); len(f) != 1 || f[0][1] != tnBundle || len(r.tn.CallsOf("-title")) != 1 {
		t.Errorf("--fix: lsregister %q, posts %d", r.lsr.Argvs(), len(r.tn.CallsOf("-title")))
	}
	if !slices.ContainsFunc(d.Fixed, func(f fixedJSON) bool { return f.Step == "notifier" }) {
		t.Errorf("fixed %+v", d.Fixed)
	}
	// The schema rejects what it should.
	for _, bad := range []string{`{"schema":1,"checks":[{"check":"x","status":"meh","evidence":""}],"fixed":[]}`,
		`{"schema":2,"checks":[],"fixed":[]}`, `{"schema":1,"checks":[],"fixed":[],"extra":1}`, `{"schema":1,"checks":[{}],"fixed":[]}`} {
		if len(validate(schema, mustDecode(t, bad), "$")) == 0 {
			t.Errorf("schema accepts %s", bad)
		}
	}
	txt := r.run("doctor")
	for _, want := range []string{"ok    notifier: terminal-notifier 3.1.0 at " + r.tn.Path, "ok    notifier authorization: authorized",
		"spool backlog: 0 files waiting"} {
		if !strings.Contains(txt.stdout, want) {
			t.Errorf("doctor lacks %q:\n%s", want, txt.stdout)
		}
	}
}

func statusOf(d doctorJSON, check string) string {
	for _, c := range d.Checks {
		if c.Check == check {
			return string(c.Status)
		}
	}
	return ""
}

func mustDecode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// validate checks v against the JSON Schema subset doctor.schema.json uses:
// type, const, enum, required, properties, additionalProperties, items,
// minLength.
func validate(s map[string]any, v any, at string) []string {
	var errs []string
	fail := func(f string, a ...any) { errs = append(errs, at+": "+fmt.Sprintf(f, a...)) }
	if c, ok := s["const"]; ok && !jsonEqual(c, v) {
		fail("want %v", c)
	}
	if e, ok := s["enum"].([]any); ok && !slices.ContainsFunc(e, func(x any) bool { return jsonEqual(x, v) }) {
		fail("%v not in %v", v, e)
	}
	switch s["type"] {
	case "object":
		o, ok := v.(map[string]any)
		if !ok {
			fail("not an object")
			return errs
		}
		props, _ := s["properties"].(map[string]any)
		for _, r := range s["required"].([]any) {
			if _, ok := o[r.(string)]; !ok {
				fail("missing %s", r)
			}
		}
		for k, x := range o {
			ps, ok := props[k].(map[string]any)
			if !ok {
				if s["additionalProperties"] == false {
					fail("unexpected %s", k)
				}
				continue
			}
			errs = append(errs, validate(ps, x, at+"."+k)...)
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			fail("not an array")
			return errs
		}
		for i, x := range a {
			errs = append(errs, validate(s["items"].(map[string]any), x, fmt.Sprintf("%s[%d]", at, i))...)
		}
	case "string":
		str, ok := v.(string)
		if n, has := s["minLength"].(float64); !ok || (has && len(str) < int(n)) {
			fail("not a string of length ≥ %v", s["minLength"])
		}
	}
	return errs
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// --fix applies the safe remedies (REQ-CL-8): it reinstalls missing hook
// handlers and restarts the daemon, and a refused notifier permission is
// left to the operator.
func TestDoctorFixRepairsHooksAndDaemon(t *testing.T) {
	c := newCLIBox(t)
	settings := filepath.Join(c.home, ".claude", "settings.json")
	os.MkdirAll(filepath.Dir(settings), 0o700)
	os.WriteFile(settings, []byte(`{"model": "opus"}`), 0o600)
	var d doctorJSON
	res := c.run("doctor", "--json")
	json.Unmarshal([]byte(res.stdout), &d)
	if res.code != exitFailure || !strings.HasPrefix(statusOf(d, "hooks ~/.claude/settings.json"), "FAIL") {
		t.Fatalf("before: exit %d\n%s", res.code, res.stdout)
	}
	res = c.run("doctor", "--json", "--fix")
	d = doctorJSON{}
	json.Unmarshal([]byte(res.stdout), &d)
	b, _ := os.ReadFile(settings)
	if !strings.Contains(string(b), `"model": "opus"`) || !strings.Contains(string(b), `"command":"/opt/homebrew/bin/claude-beckon","args":["hook"]`) {
		t.Errorf("handlers not reinstalled:\n%s", b)
	}
	if statusOf(d, "hooks ~/.claude/settings.json") != "ok" {
		t.Errorf("after --fix:\n%s", res.stdout)
	}
	if !slices.ContainsFunc(c.ld.calls, func(s string) bool { return strings.HasPrefix(s, "bootstrap ") }) {
		t.Errorf("daemon not (re)started: %q", c.ld.calls)
	}
	// A daemon that holds the lock but stopped touching its heartbeat is
	// restarted (REQ-CL-8).
	dmn := c.holdLock(4242, daemon.Label)
	defer dmn.Close()
	c.ld.loaded[daemon.Label] = 4242
	old := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(c.stateDir(), store.HeartbeatName), old, old)
	c.ld.calls = nil
	if res = c.run("doctor", "--fix"); !slices.Contains(c.ld.calls, "kickstart -k gui/501/"+daemon.Label) ||
		!strings.Contains(res.stdout, "restarted "+daemon.Label) {
		t.Errorf("stale heartbeat: %q\n%s%s", c.ld.calls, res.stdout, res.stderr)
	}
	for _, f := range []struct {
		check  string
		status doctor.Status
		want   bool
	}{
		{"notifier registration", doctor.Fail, true}, {"notifier registration", doctor.Warn, false},
		{"notifier authorization", doctor.Warn, true}, {"notifier authorization", doctor.Fail, false},
		{"notifier previews", doctor.Warn, false}, {"spool backlog", doctor.Warn, false},
		{"daemon", doctor.Fail, true}, {"daemon service", doctor.Warn, true}, {"daemon", doctor.OK, false},
		{"hooks /h/.claude/settings.json", doctor.Fail, true}, {"managed settings", doctor.Fail, false},
	} {
		if got := fixable(doctor.Finding{Check: f.check, Status: f.status}); got != f.want {
			t.Errorf("fixable(%s %s) = %v", f.check, f.status, got)
		}
	}
}

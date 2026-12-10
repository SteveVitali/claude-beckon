package presence

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ioreg's text: HIDIdleTime in nanoseconds; IOConsoleLocked on the root,
// CGSSessionScreenIsLocked in the console user while locked.
func TestParseIORegReadings(t *testing.T) {
	if d, err := parseIdle(`    "HIDIdleTime" = 1708631852625`, nil); err != nil || d != 1708631852625*time.Nanosecond {
		t.Errorf("idle %v %v", d, err)
	}
	for _, out := range []string{"", `"HIDIdleTime" = x`} {
		if _, err := parseIdle(out, nil); err == nil {
			t.Errorf("idle from %q", out)
		}
	}
	if _, err := parseIdle("", errors.New("timeout")); err == nil {
		t.Error("an ioreg failure read as a value")
	}
	for out, want := range map[string]bool{
		`"IOConsoleLocked" = No` + "\n" + `"IOConsoleUsers" = ({"kCGSSessionOnConsoleKey"=Yes})`: false,
		`"IOConsoleLocked" = Yes`: true,
		`"IOConsoleLocked" = No` + "\n" + `"IOConsoleUsers" = ({"CGSSessionScreenIsLocked"=Yes,"kCGSSessionOnConsoleKey"=Yes})`: true,
	} {
		if got, err := parseLocked(out, nil); err != nil || got != want {
			t.Errorf("locked %q: %v %v", out, got, err)
		}
	}
	if _, err := parseLocked(`"IOConsoleUsers" = ()`, nil); err == nil {
		t.Error("no lock key read as unlocked")
	}
}

// The real ioreg answers both reads on this Mac (read-only).
func TestIORegOnThisMac(t *testing.T) {
	if _, err := os.Stat(IORegPath); err != nil {
		t.Skip("no ioreg")
	}
	if _, err := Idle(IORegPath); err != nil {
		t.Errorf("idle: %v", err)
	}
	if _, err := Locked(IORegPath); err != nil {
		t.Errorf("locked: %v", err)
	}
}

// The idle read takes the shallow walk, and falls back to the registry
// search when the walk does not reach IOHIDSystem.
func TestIdleShallowThenSearch(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "argv")
	for name, c := range map[string]struct {
		script string
		want   time.Duration
		calls  int
	}{
		"shallow": {`echo '    | |     "HIDIdleTime" = 5000000000'`, 5 * time.Second, 1},
		"search":  {`case "$*" in *-r*) echo '      "HIDIdleTime" = 7000000000';; esac`, 7 * time.Second, 2},
	} {
		os.Remove(log)
		ioreg := filepath.Join(dir, name)
		os.WriteFile(ioreg, []byte("#!/bin/sh\necho \"$*\" >> "+log+"\n"+c.script+"\n"), 0o755)
		d, err := Idle(ioreg)
		b, _ := os.ReadFile(log)
		calls := strings.Split(strings.TrimSpace(string(b)), "\n")
		if err != nil || d != c.want || len(calls) != c.calls || calls[0] != strings.Join(idleShallow, " ") {
			t.Errorf("%s: %v %v, calls %q", name, d, err, calls)
		}
	}
}

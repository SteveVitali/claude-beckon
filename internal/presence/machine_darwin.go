package presence

import (
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/osa"
)

// IORegPath is macOS's I/O Registry reader. The HID idle time and the
// console session's lock state are read through it: claude-beckon is built
// without cgo, so IOKit and CoreGraphics are not called directly (ADR-021).
const IORegPath = "/usr/sbin/ioreg"

// ioregTimeout bounds one read (each takes ~15–60 ms, note 11).
const ioregTimeout = 2 * time.Second

var (
	hidIdle = regexp.MustCompile(`"HIDIdleTime" = (\d+)`)
	// The console's lock: the root's IOConsoleLocked, or the console
	// user's CGSSessionScreenIsLocked (present only while locked, note 11).
	consoleLocked = regexp.MustCompile(`"IOConsoleLocked" = (Yes|No)`)
	screenLocked  = regexp.MustCompile(`"CGSSessionScreenIsLocked"\s*=\s*Yes`)
)

// Idle reads the HID idle time (REQ-D-18). IOHIDSystem sits under
// IOResources, three levels below the root, where a depth-limited walk
// finds it at about a quarter of the CPU of a class search of the whole
// registry (3.7 ms against 13 ms a read on an Apple-silicon Mac; it runs at
// every post and seen poll, REQ-PR-6). A registry laid out otherwise falls
// back to the search.
func Idle(ioreg string) (time.Duration, error) {
	d, err := parseIdle(osa.Exec(ioreg, ioregTimeout, idleShallow...))
	if err == nil {
		return d, nil
	}
	return parseIdle(osa.Exec(ioreg, ioregTimeout, idleSearch...))
}

var (
	idleShallow = []string{"-c", "IOHIDSystem", "-k", "HIDIdleTime", "-d", "4"}
	idleSearch  = []string{"-c", "IOHIDSystem", "-r", "-d", "1", "-k", "HIDIdleTime"}
)

func parseIdle(out string, err error) (time.Duration, error) {
	if err != nil {
		return 0, err
	}
	m := hidIdle.FindStringSubmatch(out)
	if m == nil {
		return 0, errors.New("ioreg: no HIDIdleTime")
	}
	ns, err := strconv.ParseInt(m[1], 10, 64)
	return time.Duration(ns), err
}

// Locked reads whether the screen is locked (REQ-D-18).
func Locked(ioreg string) (bool, error) {
	out, err := osa.Exec(ioreg, ioregTimeout, "-n", "Root", "-d", "1", "-k", "IOConsoleLocked")
	return parseLocked(out, err)
}

func parseLocked(out string, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	m := consoleLocked.FindStringSubmatch(out)
	if m == nil {
		return false, errors.New("ioreg: no IOConsoleLocked")
	}
	return m[1] == "Yes" || screenLocked.MatchString(out), nil
}

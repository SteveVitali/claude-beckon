// Package proc reads process facts without starting a subprocess: pid
// liveness, start time, controlling tty and ancestry (spec §2.1 REQ-A-16,
// §3.3 REQ-AR-13, §4.2 REQ-CL-3). macOS reads them with sysctl and Linux from
// /proc; elsewhere every lookup returns platform.ErrUnsupported.
//
// The hook calls this on every event, so each lookup is one or two system
// calls. The API is shared with the state engine (T4), focus (T8) and
// presence (T9).
package proc

import (
	"errors"
	"time"
)

// ErrNoProcess is returned for a pid that does not exist.
var ErrNoProcess = errors.New("no such process")

// Info is one process.
type Info struct {
	PID  int
	PPID int
	// Start is when the process started; the pair (PID, Start) identifies it
	// across pid reuse (REQ-A-16). Linux resolves it to the second.
	Start time.Time
	// TTY is the controlling terminal's device path, e.g. /dev/ttys025, or ""
	// when the process has none.
	TTY string
	// Name is the kernel's short command name (at most 16 bytes on macOS).
	Name string
}

// Lookup returns the process with this pid.
func Lookup(pid int) (Info, error) {
	if pid <= 0 {
		return Info{}, ErrNoProcess
	}
	return lookup(pid)
}

// Alive reports whether pid is running and, when start is non-zero, is still
// the process that started then (REQ-AR-13). Start times are compared to the
// second, the precision every source shares.
func Alive(pid int, start time.Time) bool {
	p, err := Lookup(pid)
	if err != nil {
		return false
	}
	return start.IsZero() || p.Start.Unix() == start.Unix()
}

// MaxAncestry bounds an ancestry walk.
const MaxAncestry = 32

// Ancestry returns the processes above pid, nearest first, ending below
// pid 1 (launchd or init is not included). It stops at the first lookup that
// fails, so a short answer is still a correct prefix.
func Ancestry(pid int) []Info {
	var out []Info
	p, err := Lookup(pid)
	for err == nil && p.PPID > 1 && len(out) < MaxAncestry {
		if p, err = Lookup(p.PPID); err == nil {
			out = append(out, p)
		}
	}
	return out
}

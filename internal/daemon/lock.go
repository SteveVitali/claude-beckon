package daemon

import (
	"errors"
	"fmt"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"os"
	"strconv"
	"strings"
)

// LockName is the single-instance lock in the state dir (§3.2).
const LockName = "daemon.lock"

// Holder is the daemon holding the lock, as its lock file records it.
type Holder struct {
	PID int
	// Service is the launchd label that started it; empty when run by hand.
	Service string
}

func (h Holder) String() string {
	s := "pid " + strconv.Itoa(h.PID)
	if h.Service != "" {
		s += ", service " + h.Service
	}
	return s
}

// HeldError is Acquire's error while another daemon holds the lock: two
// daemons never run, whichever service manager started them (REQ-F-9).
type HeldError struct{ Holder Holder }

func (e *HeldError) Error() string {
	return fmt.Sprintf("another claude-beckon daemon is running (%s)", e.Holder)
}

// ErrHeld matches a *HeldError with errors.Is.
var ErrHeld = errors.New("the daemon lock is held")

func (e *HeldError) Is(target error) bool { return target == ErrHeld }

func (h Holder) encode() []byte {
	return []byte(strconv.Itoa(h.PID) + "\n" + h.Service + "\n")
}

func readHolder(path string) Holder {
	b, _ := os.ReadFile(path)
	lines := strings.Split(string(b), "\n")
	h := Holder{}
	h.PID, _ = strconv.Atoi(strings.TrimSpace(lines[0]))
	if len(lines) > 1 {
		h.Service = strings.TrimSpace(lines[1])
	}
	return h
}

func listCommands(stateDir string) (int, error) {
	cs, err := spool.ListCommands(spool.Dir(stateDir))
	return len(cs), err
}

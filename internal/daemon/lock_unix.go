//go:build darwin || linux

package daemon

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Lock is the held single-instance lock: an flock(2) on daemon.lock, which
// the kernel drops when the process dies, kill -9 included.
type Lock struct{ f *os.File }

// Acquire takes the lock without waiting, and records h in the file.
func Acquire(path string, h Holder) (*Lock, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, &HeldError{readHolder(path)}
		}
		return nil, err
	}
	// The holder record is informational: a failure to write it leaves the
	// lock held all the same.
	_ = f.Truncate(0)
	_, _ = f.WriteAt(h.encode(), 0)
	return &Lock{f}, nil
}

// Release drops the lock. The file stays: removing it would race a daemon
// that has just opened it.
func (l *Lock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	err := l.f.Close() // closing the last descriptor drops the flock
	l.f = nil
	return err
}

// Held reports the daemon holding the lock at path, without taking it for
// longer than a probe, and without creating the file.
func Held(path string) (Holder, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Holder{}, false
	}
	defer f.Close()
	if err := unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB); err == nil {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		return Holder{}, false
	}
	return readHolder(path), true
}

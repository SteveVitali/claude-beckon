package proc

import (
	"os"
	"syscall"
	"testing"
)

func TestTTYName(t *testing.T) {
	if got := ttyName(-1); got != "" {
		t.Errorf("ttyName(NODEV) = %q", got)
	}
	fi, err := os.Stat("/dev/ttys000")
	if err != nil {
		t.Skip("no /dev/ttys000")
	}
	dev := fi.Sys().(*syscall.Stat_t).Rdev
	if got := ttyName(dev); got != "/dev/ttys000" {
		t.Errorf("ttyName(%d) = %q, want /dev/ttys000", dev, got)
	}
	// A device number that is not a pty slave never maps to one.
	if got := ttyName(dev ^ 0x7f000000); got != "" {
		t.Errorf("ttyName(other major) = %q", got)
	}
}

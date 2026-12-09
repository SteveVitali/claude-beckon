package proc

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestTTYName(t *testing.T) {
	if got := ttyName(0); got != "" {
		t.Errorf("ttyName(0) = %q", got)
	}
	if got := ttyName(1<<8 | 3); got != "" { // /dev/null's major: not a terminal
		t.Errorf("ttyName(1:3) = %q", got)
	}
	pts, _ := filepath.Glob("/dev/pts/[0-9]*")
	if len(pts) == 0 {
		t.Skip("no /dev/pts slave")
	}
	fi, err := os.Stat(pts[0])
	if err != nil {
		t.Skip(err)
	}
	if got := ttyName(fi.Sys().(*syscall.Stat_t).Rdev); got != pts[0] {
		t.Errorf("ttyName(%s) = %q", pts[0], got)
	}
}

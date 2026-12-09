//go:build darwin || linux

package proc

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestLookupSelf(t *testing.T) {
	p, err := Lookup(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if p.PID != os.Getpid() || p.PPID != os.Getppid() {
		t.Errorf("pid/ppid = %d/%d, want %d/%d", p.PID, p.PPID, os.Getpid(), os.Getppid())
	}
	if p.Name == "" {
		t.Error("empty name")
	}
	if age := time.Since(p.Start); age < -2*time.Second || age > time.Hour {
		t.Errorf("start %v is not this test process's start (age %v)", p.Start, age)
	}
	if !Alive(p.PID, p.Start) || !Alive(p.PID, time.Time{}) {
		t.Error("Alive(self) = false")
	}
	if Alive(p.PID, p.Start.Add(-time.Hour)) {
		t.Error("Alive with another start time = true; pid reuse would go unnoticed")
	}
}

func TestLookupGone(t *testing.T) {
	c := exec.Command("true")
	if err := c.Run(); err != nil {
		t.Skip("cannot run true:", err)
	}
	if _, err := Lookup(c.Process.Pid); !errors.Is(err, ErrNoProcess) {
		t.Errorf("Lookup(exited child) err = %v, want ErrNoProcess", err)
	}
	if Alive(c.Process.Pid, time.Time{}) {
		t.Error("Alive(exited child) = true")
	}
	for _, pid := range []int{0, -1} {
		if _, err := Lookup(pid); !errors.Is(err, ErrNoProcess) {
			t.Errorf("Lookup(%d) err = %v", pid, err)
		}
	}
}

func TestAncestry(t *testing.T) {
	a := Ancestry(os.Getpid())
	if len(a) == 0 || a[0].PID != os.Getppid() {
		t.Fatalf("ancestry %+v does not start at the parent %d", a, os.Getppid())
	}
	for i := 1; i < len(a); i++ {
		if a[i].PID != a[i-1].PPID {
			t.Errorf("ancestry breaks at %d: %+v", i, a)
		}
	}
	for _, p := range a {
		if p.PID <= 1 {
			t.Errorf("ancestry includes pid %d", p.PID)
		}
	}
	if Ancestry(-1) != nil {
		t.Error("Ancestry of a missing pid is not empty")
	}
}

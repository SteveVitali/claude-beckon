//go:build unix

package main

import (
	"os/exec"
	"runtime"
	"syscall"
)

// spawnDetached starts exe with args in a session of its own, with no
// streams, and does not wait for it: the hook exits under it.
func spawnDetached(exe string, args ...string) {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

// osUsage reads this process's resource use and its finished children's.
func osUsage() Usage {
	var self, kids syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &self)
	_ = syscall.Getrusage(syscall.RUSAGE_CHILDREN, &kids)
	rss := int64(self.Maxrss) // bytes on macOS, KiB elsewhere
	if runtime.GOOS != "darwin" {
		rss *= 1024
	}
	cpu := func(r syscall.Rusage) float64 { return float64(r.Utime.Nano()+r.Stime.Nano()) / 1e9 }
	return Usage{CPU: cpu(self), ChildrenCPU: cpu(kids), MaxRSS: rss}
}

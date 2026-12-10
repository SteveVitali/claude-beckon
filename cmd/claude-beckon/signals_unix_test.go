//go:build unix

package main

import (
	"os"
	"syscall"
)

// sigStop and sigCont pause and resume a daemon under test
// (TestDaemonProcessKillAndRestart).
var sigStop, sigCont os.Signal = syscall.SIGSTOP, syscall.SIGCONT

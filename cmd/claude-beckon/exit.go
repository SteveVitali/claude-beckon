package main

import (
	"errors"
	"fmt"
)

// The family's exit codes (REQ-CL-6).
const (
	exitOK      = 0 // success, including "nothing to do"
	exitFailure = 1 // operational failure
	exitUsage   = 2 // usage error or refused operation
)

// exitError carries the exit code a command chose.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

// usageErrorf is a usage error or a refused operation: exit 2.
func usageErrorf(format string, args ...any) error {
	return &exitError{exitUsage, fmt.Errorf(format, args...)}
}

// refused wraps err as a refused operation: exit 2.
func refused(err error) error { return &exitError{exitUsage, err} }

// exitCode maps a command's result to the process exit code. Errors cobra
// raises before a command runs — an unknown command, a bad flag, wrong
// arguments — are usage errors; any other untyped error is an operational
// failure.
func exitCode(err error, ran bool) int {
	var e *exitError
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &e):
		return e.code
	case !ran:
		return exitUsage
	}
	return exitFailure
}

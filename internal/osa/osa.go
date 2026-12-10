package osa

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Path is macOS's osascript.
const Path = "/usr/bin/osascript"

// MaxTimeout caps every AppleScript call (REQ-D-11, REQ-D-12).
const MaxTimeout = 5 * time.Second

// The AppleScript errors doctor reports (REQ-D-12).
const (
	// ErrTimeout is -1712, "AppleEvent timed out": the application did not
	// answer, typically because macOS is showing its Automation prompt.
	ErrTimeout = -1712
	// ErrNotAuthorized is -1743: the operator refused Automation for the
	// application in System Settings.
	ErrNotAuthorized = -1743
)

// ErrRelative refuses a program named by a relative path: a click runs with a
// minimal PATH, so every program is run by absolute path (REQ-C-7).
var ErrRelative = errors.New("not an absolute path")

// Error is an AppleScript or program failure. Code is the AppleScript error
// number when osascript reported one (or ErrTimeout when the call ran out of
// time), else 0.
type Error struct {
	Code int
	Msg  string
}

func (e *Error) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("%s (%d)", e.Msg, e.Code)
	}
	return e.Msg
}

// Code is err's AppleScript error number, 0 when it has none.
func Code(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

// Runner runs osascript.
type Runner struct {
	// Path is osascript's absolute path; "" is Path.
	Path string
	// Timeout bounds one call; zero, or more than MaxTimeout, is MaxTimeout.
	Timeout time.Duration
}

// Limit is the timeout every call gets.
func (r Runner) Limit() time.Duration {
	if r.Timeout <= 0 || r.Timeout > MaxTimeout {
		return MaxTimeout
	}
	return r.Timeout
}

// Argv is osascript's argv for a program: each source line as its own -e,
// then the data. Data is only ever an argument the program reads through
// `on run argv`, never part of its source (REQ-AR-12).
func Argv(src []string, args ...string) []string {
	out := make([]string, 0, 2*len(src)+1+len(args))
	for _, l := range src {
		out = append(out, "-e", l)
	}
	return append(append(out, "--"), args...)
}

// Run runs the static program src with args as its argv and returns what it
// printed, trimmed. A program still running at the timeout is killed and
// reported as ErrTimeout.
func (r Runner) Run(src []string, args ...string) (string, error) {
	p := r.Path
	if p == "" {
		p = Path
	}
	out, err := Exec(p, r.Limit(), Argv(src, args...)...)
	var e *Error
	if errors.As(err, &e) && e.Code == 0 {
		e.Code = scriptCode(e.Msg)
	}
	return out, err
}

// Exec runs the program at path with args — separate argv elements, never a
// shell — for at most timeout. A program that exits non-zero, or runs out of
// time, returns an *Error; the timeout's Code is ErrTimeout.
func Exec(path string, timeout time.Duration, args ...string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%q: %w", path, ErrRelative)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 500 * time.Millisecond
	err := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	name := filepath.Base(path)
	switch {
	case err == nil:
		return out, nil
	case ctx.Err() != nil:
		return out, &Error{Code: ErrTimeout, Msg: fmt.Sprintf("%s did not answer within %s", name, timeout)}
	case err != nil:
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return out, &Error{Msg: name + ": " + msg}
	}
	return out, nil
}

// scriptErr is the error number osascript prints at the end of a failure:
// "…: execution error: Not authorized to send Apple events to iTerm. (-1743)".
var scriptErr = regexp.MustCompile(`\((-\d+)\)\s*$`)

func scriptCode(msg string) int {
	m := scriptErr.FindStringSubmatch(msg)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// CommandLine is argv as one line for a shell that a new terminal tab runs
// (REQ-D-9): every word single-quoted, so no word is ever read as shell
// syntax (REQ-AR-12). It refuses what no shell's single quotes carry
// literally — control characters, backslashes (fish) and "!" (csh history)
// — and a program not named by absolute path (REQ-C-7). sh, bash, zsh and
// fish read the line alike.
func CommandLine(argv []string) (string, error) {
	if len(argv) == 0 || !filepath.IsAbs(argv[0]) {
		return "", fmt.Errorf("command %q: %w", argv, ErrRelative)
	}
	words := make([]string, len(argv))
	for i, a := range argv {
		if a == "" || strings.ContainsFunc(a, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '\\' || r == '!' }) {
			return "", fmt.Errorf("argument %q cannot be passed to a shell safely", a)
		}
		words[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(words, " "), nil
}

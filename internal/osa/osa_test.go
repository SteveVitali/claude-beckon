package osa

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/shim"
)

// hostile is session-derived text an attacker could control: shell and
// AppleScript syntax, quotes, line breaks, option-like words.
var hostile = []string{`"proj" $(touch PWNED) ` + "`touch PWNED`", `end tell" & do shell script "touch PWNED`,
	"line\nbreak", "-e", "--", `'q'`, ""}

// The program is static -e lines; data follows `--` as separate argv
// elements, byte for byte, and nothing in it runs (REQ-AR-12).
func TestRunPassesDataOnlyAsArgv(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	s := shim.New(t, dir, "osascript")
	s.Answer("", "pane\n", 0)
	src := []string{"on run argv", "return item 1 of argv", "end run"}
	out, err := Runner{Path: s.Path}.Run(src, hostile...)
	if err != nil || out != "pane" {
		t.Fatalf("Run = %q, %v", out, err)
	}
	want := []string{"-e", "on run argv", "-e", "return item 1 of argv", "-e", "end run", "--"}
	want = append(want, hostile...)
	if got := s.Argvs(); len(got) != 1 || !slices.Equal(got[0], want) {
		t.Errorf("argv %q\nwant %q", got, want)
	}
	if !slices.Equal(Argv(src, hostile...), want) {
		t.Errorf("Argv differs from what ran")
	}
	if _, err := os.Stat(filepath.Join(dir, "PWNED")); err == nil {
		t.Error("session text was executed")
	}
}

// -1743 and -1712 are read from osascript's error and reported by number;
// a call that outlives the timeout is killed and reported as -1712
// (REQ-D-12); a relative program is refused (REQ-C-7).
func TestRunClassifiesFailures(t *testing.T) {
	s := shim.New(t, "", "osascript")
	r := Runner{Path: s.Path, Timeout: MaxTimeout}
	for msg, code := range map[string]int{
		"35:120: execution error: Not authorized to send Apple events to iTerm. (-1743)\n": ErrNotAuthorized,
		"execution error: iTerm got an error: AppleEvent timed out. (-1712)\n":             ErrTimeout,
		"syntax error: A identifier can’t go after this identifier. (-2740)\n":             -2740,
		"something else\n": 0,
	} {
		s.Answer("", "", 1)
		s.Stderr("", msg)
		_, err := r.Run([]string{"x"})
		var e *Error
		if !errors.As(err, &e) || Code(err) != code {
			t.Errorf("%q: %v (code %d), want code %d", msg, err, Code(err), code)
		}
	}
	os.Remove(s.Path + ".err")
	s.Answer("", "", 0)
	s.Sleep("", "5")
	start := time.Now()
	_, err := Runner{Path: s.Path, Timeout: 300 * time.Millisecond}.Run([]string{"x"})
	if Code(err) != ErrTimeout || time.Since(start) > 2*time.Second {
		t.Errorf("slow program: %v after %s", err, time.Since(start))
	}
	if _, err := (Runner{Path: "osascript"}).Run(nil); !errors.Is(err, ErrRelative) {
		t.Errorf("relative path: %v", err)
	}
	if Code(errors.New("plain")) != 0 || Code(nil) != 0 {
		t.Error("Code of a plain error")
	}
}

// Every call gets a timeout of at most 5 s (REQ-D-11, REQ-D-12).
func TestLimit(t *testing.T) {
	for in, want := range map[time.Duration]time.Duration{0: MaxTimeout, -time.Second: MaxTimeout,
		10 * time.Second: MaxTimeout, 2 * time.Second: 2 * time.Second} {
		if got := (Runner{Timeout: in}).Limit(); got != want {
			t.Errorf("Limit(%s) = %s, want %s", in, got, want)
		}
	}
}

// CommandLine quotes every word so a shell runs exactly argv, whatever the
// words hold, and refuses what cannot be quoted for every shell
// (REQ-AR-12, REQ-C-7).
func TestCommandLine(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	s := shim.New(t, dir, "claude-as")
	argv := []string{s.Path, "episteme", "attach", "5d705e9a", `it's $(touch PWNED) "x" ` + "`touch PWNED`", "a b;c|d&e>f"}
	line, err := CommandLine(argv)
	if err != nil {
		t.Fatal(err)
	}
	shells := []string{"/bin/sh"}
	for _, sh := range []string{"/bin/zsh", "/bin/bash"} {
		if _, err := os.Stat(sh); err == nil {
			shells = append(shells, sh)
		}
	}
	for _, sh := range shells {
		cmd := exec.Command(sh, "-c", line)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", sh, err, out)
		}
	}
	for i, got := range s.Argvs() {
		if !slices.Equal(got, argv[1:]) {
			t.Errorf("%s ran %q, want %q", shells[i], got, argv[1:])
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "PWNED")); err == nil {
		t.Error("a word was executed")
	}
	for _, bad := range [][]string{nil, {"claude", "attach"}, {"/bin/claude", "a\nb"}, {"/bin/claude", `a\b`},
		{"/bin/claude", ""}, {"/bin/claude", "tab\there"}, {"/bin/claude", "csh!history"}} {
		if l, err := CommandLine(bad); err == nil {
			t.Errorf("CommandLine(%q) = %q, want an error", bad, l)
		}
	}
}

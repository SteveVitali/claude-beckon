// Package shim is the adapter shim harness (REQ-TS-3, claude-hibernate's
// tests/shims pattern): a stand-in for an external program that records the
// exact argv of every run, and the environment variables a test names, and
// answers from files beside it. Tests of the terminal-notifier, osascript,
// lsregister, claude and claude-as paths — and the focus adapters after
// them — put shims where those programs would be and assert what was run.
// Only tests import it.
package shim

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// The record separators the shim writes: unit between fields, group between
// the argv and the environment, record between runs.
const (
	us = "\037"
	gs = "\035"
	rs = "\036"
)

// script records argv (and the named variables), then answers from
// <shim>.<first arg>.{out,err,exit,sleep}, else <shim>.{out,err,exit,sleep}.
// The delay holds no output open, so a caller that kills a slow shim gets
// its exit at once.
const script = `#!/bin/sh
{ for a in "$@"; do printf '%s\037' "$a"; done
  printf '\035'
  for v in __ENV__; do eval "printf '%s=%s\037' \"\$v\" \"\${$v-}\""; done
  printf '\036'; } > "$0.rec.$$"
cat "$0.rec.$$" >> "$0.argv"; rm -f "$0.rec.$$"
f="$0.$1"; [ -e "$f.out" ] || [ -e "$f.err" ] || [ -e "$f.exit" ] || [ -e "$f.sleep" ] || f="$0"
[ -e "$f.sleep" ] && sleep "$(cat "$f.sleep")" </dev/null >/dev/null 2>&1
[ -e "$f.out" ] && cat "$f.out"
[ -e "$f.err" ] && cat "$f.err" >&2
exit "$(cat "$f.exit" 2>/dev/null || echo 0)"
`

// Shim is one stand-in program.
type Shim struct {
	t testing.TB
	// Path is the shim's absolute path: what the code under test runs.
	Path string
}

// Call is one run of a shim.
type Call struct {
	Args []string
	// Env holds the recorded variables; a variable that was unset is "".
	Env map[string]string
}

// New writes an executable shim called name into dir ("" for a fresh temp
// dir, its symlinks resolved), recording the variables env names. A test
// that needs a POSIX shell is skipped on Windows.
func New(t testing.TB, dir, name string, env ...string) *Shim {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shims are shell scripts")
	}
	if dir == "" {
		d, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		dir = d
	}
	for _, v := range env {
		if v == "" || strings.Trim(v, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_") != "" {
			t.Fatalf("shim: %q is not a variable name", v)
		}
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(strings.Replace(script, "__ENV__", strings.Join(env, " "), 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Shim{t, p}
}

// file is the answer file for runs whose first argument is arg ("" for
// every other run).
func (s *Shim) file(arg, ext string) string {
	if arg != "" {
		return s.Path + "." + arg + "." + ext
	}
	return s.Path + "." + ext
}

func (s *Shim) write(arg, ext, body string) {
	s.t.Helper()
	if err := os.WriteFile(s.file(arg, ext), []byte(body), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// Answer makes runs whose first argument is arg ("" for any other) print
// stdout and exit with code.
func (s *Shim) Answer(arg, stdout string, code int) {
	s.write(arg, "out", stdout)
	s.write(arg, "exit", strconv.Itoa(code))
}

// Stderr makes those runs print text on stderr too.
func (s *Shim) Stderr(arg, text string) { s.write(arg, "err", text) }

// Sleep makes those runs take secs seconds before answering.
func (s *Shim) Sleep(arg, secs string) { s.write(arg, "sleep", secs) }

// Calls are the shim's runs, oldest first.
func (s *Shim) Calls() []Call {
	b, err := os.ReadFile(s.Path + ".argv")
	if err != nil && !os.IsNotExist(err) {
		s.t.Fatal(err)
	}
	var out []Call
	for _, rec := range strings.Split(string(b), rs) {
		if rec == "" {
			continue
		}
		args, env, _ := strings.Cut(rec, gs)
		c := Call{Args: fields(args), Env: map[string]string{}}
		for _, kv := range fields(env) {
			k, v, _ := strings.Cut(kv, "=")
			c.Env[k] = v
		}
		out = append(out, c)
	}
	return out
}

// Argvs are the argvs of the shim's runs, oldest first.
func (s *Shim) Argvs() [][]string {
	var out [][]string
	for _, c := range s.Calls() {
		out = append(out, c.Args)
	}
	return out
}

// CallsOf are the argvs whose first argument is first.
func (s *Shim) CallsOf(first string) [][]string {
	var out [][]string
	for _, a := range s.Argvs() {
		if len(a) > 0 && a[0] == first {
			out = append(out, a)
		}
	}
	return out
}

func fields(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(strings.TrimSuffix(s, us), us)
}

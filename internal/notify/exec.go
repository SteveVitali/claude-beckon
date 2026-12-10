package notify

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrRelative refuses a program named by a relative path: a click action and
// the daemon run with a minimal PATH, so every program is run by absolute
// path (REQ-C-7).
var ErrRelative = errors.New("not an absolute path")

// result is one run of an external program.
type result struct {
	stdout, stderr string
	code           int
	// done is false when the program was still running at the wait's end.
	done bool
}

// msg is what the program said about a failure, for errors and doctor.
func (r result) msg() string {
	if s := strings.TrimSpace(r.stderr); s != "" {
		return s
	}
	return strings.TrimSpace(r.stdout)
}

// lockedBuffer is an output buffer a program may still write to after run
// has returned.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// run runs path with args — separate argv elements, never a shell
// (REQ-AR-12) — and waits at most wait for it. A program still running then
// is left to finish (done false) and reaped in the background; limit, when
// positive, kills it once it has run that long (REQ-D-12). A post through
// terminal-notifier has no limit: macOS asking the operator for permission
// holds it until they answer (fire-and-forget, REQ-C-11).
func run(path string, wait, limit time.Duration, args ...string) (result, error) {
	if !filepath.IsAbs(path) {
		return result{}, fmt.Errorf("%q: %w", path, ErrRelative)
	}
	stdout, stderr := &lockedBuffer{}, &lockedBuffer{}
	cmd := exec.Command(path, args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	// A killed program's children may hold its output open; Wait gives up
	// on them after this.
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return result{}, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	stop := func() {}
	if limit > 0 {
		k := time.AfterFunc(limit, func() { _ = cmd.Process.Kill() })
		stop = func() { k.Stop() }
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case err := <-exited:
		stop()
		r := result{stdout: stdout.String(), stderr: stderr.String(), done: true}
		var ee *exec.ExitError
		switch {
		case errors.As(err, &ee) && ee.Exited():
			r.code = ee.ExitCode()
		case err != nil:
			return r, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		return r, nil
	case <-t.C:
		if limit > 0 && limit <= wait {
			<-exited // killed at limit
			return result{}, fmt.Errorf("%s did not answer within %s", filepath.Base(path), wait)
		}
		return result{}, nil
	}
}

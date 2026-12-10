package notify

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// LsregisterPath is LaunchServices' lsregister.
const LsregisterPath = "/System/Library/Frameworks/CoreServices.framework/Versions/A/Frameworks/" +
	"LaunchServices.framework/Versions/A/Support/lsregister"

// lsregisterTimeout bounds a dump of the database (3–22 s on the operator's
// Mac, by load) or one registration.
const lsregisterTimeout = 60 * time.Second

// LaunchServices registers terminal-notifier's app bundle: an unregistered
// Homebrew bundle cannot post at all (note 14 F1). Registration is all
// beckon does to it; the bundle is never modified (Q-18).
type LaunchServices struct {
	// Path is lsregister's absolute path; "" is LsregisterPath.
	Path string
}

func (l LaunchServices) path() string {
	if l.Path == "" {
		return LsregisterPath
	}
	return l.Path
}

// Registered reports whether bundle is in the LaunchServices database: a
// `path:` line of `lsregister -dump Bundle` names it. The dump (7.5 MB here)
// takes seconds, so it is read as it comes and stopped at the bundle.
func (l LaunchServices) Registered(bundle string) (bool, error) {
	if !filepath.IsAbs(l.path()) {
		return false, fmt.Errorf("%q: %w", l.path(), ErrRelative)
	}
	ctx, cancel := context.WithTimeout(context.Background(), lsregisterTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, l.path(), "-dump", "Bundle")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// A killed dump's children must not hold Wait on its stderr.
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return false, err
	}
	found, want := false, filepath.Clean(bundle)
	sc := bufio.NewScanner(stdout)
	sc.Buffer(nil, 1<<20)
	for !found && sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "path:"); ok {
			p := strings.TrimSpace(rest)
			if i := strings.LastIndex(p, " (0x"); i > 0 {
				p = p[:i]
			}
			found = p == want
		}
	}
	if found {
		cmd.Process.Kill()
		cmd.Wait()
		return true, nil
	}
	if serr := sc.Err(); serr != nil {
		// Stopped reading: kill it rather than wait on a full pipe.
		cmd.Process.Kill()
		cmd.Wait()
		return false, fmt.Errorf("lsregister -dump: %w", serr)
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return false, fmt.Errorf("lsregister -dump did not finish within %s", lsregisterTimeout)
		}
		return false, fmt.Errorf("lsregister -dump: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return false, nil
}

// Register registers bundle (`lsregister -f <bundle>`).
func (l LaunchServices) Register(bundle string) error {
	r, err := run(l.path(), lsregisterTimeout, lsregisterTimeout, "-f", bundle)
	if err == nil && r.code != 0 {
		err = fmt.Errorf("lsregister -f exited %d: %s", r.code, r.msg())
	}
	return err
}

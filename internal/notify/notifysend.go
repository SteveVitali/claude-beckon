package notify

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

// NotifySendSearch are where notify-send (libnotify) is looked for.
var NotifySendSearch = []string{"/usr/bin/notify-send", "/usr/local/bin/notify-send", "/bin/notify-send"}

// NotifySendActions is the first libnotify whose notify-send has --action and
// --wait (REQ-C-10, note 19 F1).
var NotifySendActions = []int{0, 7, 10}

// NotifySendReplace is the first libnotify whose notify-send has
// --replace-id.
var NotifySendReplace = []int{0, 8}

// NotifySendWait bounds how long a posted banner's notify-send is kept to
// hear its click: it holds a process per banner, which is why it is only the
// fallback (note 19 F1).
var NotifySendWait = 30 * time.Minute

// noActionsShown is what notify-send (libnotify ≥ 0.7.10) prints when the
// server has no actions: it has shown the banner without one and exits 1.
const noActionsShown = "Displaying non-interactively"

// earlyExit is how long a post waits for notify-send failing at once (no
// server, a bad option) before leaving it to wait for the click.
const earlyExit = 300 * time.Millisecond

// NotifySend is Linux's fallback adapter (REQ-C-9, REQ-C-10): degraded mode
// (REQ-AR-10), and notifier.linux = "notify-send". With OnClick set and
// libnotify ≥ 0.7.10, a banner carries the default action and notify-send
// waits (--wait) to print it when clicked; older, it is a plain banner. Its
// banners cannot be replaced, removed or listed. Safe for concurrent use.
type NotifySend struct {
	// Path is notify-send's absolute path.
	Path string
	// OnClick receives the key of a clicked banner; nil posts plain banners.
	OnClick func(key string)
	// IDFile is the daemon's banner ids (DBus.IDFile), read only, and Bus
	// the session bus: a post replaces the daemon's banner for its key in
	// place (--replace-id, libnotify ≥ 0.8.0), as degraded mode's
	// per-session replace (REQ-AR-10), when the ids are the running
	// server's (LiveIDs). notify-send prints its own id only when it exits,
	// so its banners are not added to it.
	IDFile, Bus string
	// AppArmor is the root under which an AppArmor profile confining
	// notify-send is looked for ("/" in production; "" does not look).
	AppArmor string

	once    sync.Once
	version string
	wg      sync.WaitGroup
}

var notifySendVersion = regexp.MustCompile(`\b([0-9]+\.[0-9]+(?:\.[0-9]+)?)\b`)

// Version is notify-send's version (--version), "" when it cannot be read.
func (n *NotifySend) Version() string {
	n.once.Do(func() {
		r, err := run(n.Path, QueryTimeout, QueryTimeout, "--version")
		if err == nil && r.code == 0 {
			if m := notifySendVersion.FindStringSubmatch(r.stdout); m != nil {
				n.version = m[1]
			}
		}
	})
	return n.version
}

// Actions reports whether this notify-send has actions (REQ-C-10): libnotify
// 0.7.10 or later, and not confined away from them (Confined).
func (n *NotifySend) Actions() bool {
	return doctor.VersionAtLeast(n.Version(), NotifySendActions) && !n.Confined()
}

// Confined reports an enforced AppArmor profile for this notify-send that does
// not let it call GetCapabilities: AppArmor's own profile (shipped enforcing
// by Ubuntu 26.04) allows only GetServerInformation and Notify, so
// notify-send sees no actions, shows the banner plainly and exits 1. A local
// override (/etc/apparmor.d/local/notify-send) that allows GetCapabilities
// counts as not confined.
func (n *NotifySend) Confined() bool {
	if n.AppArmor == "" || n.Path == "" {
		return false
	}
	if on, err := os.ReadFile(filepath.Join(n.AppArmor, "sys/module/apparmor/parameters/enabled")); err != nil ||
		strings.TrimSpace(string(on)) != "Y" {
		return false
	}
	profile, err := os.ReadFile(filepath.Join(n.AppArmor, "etc/apparmor.d/notify-send"))
	if err != nil || !strings.Contains(string(profile), " "+n.Path+" ") {
		return false // no profile, or it attaches to another path
	}
	local, _ := os.ReadFile(filepath.Join(n.AppArmor, "etc/apparmor.d/local/notify-send"))
	return !strings.Contains(string(profile)+string(local), "GetCapabilities")
}

// Args is the argv of a post: options, then `--` and the summary and body
// as data (REQ-AR-12). Markup is escaped: most servers read body markup.
// replace, when not 0, is the server id of the banner to replace.
func (n *NotifySend) Args(b Banner, click bool, replace uint32) []string {
	args := []string{"--app-name=" + AppName, "--urgency=normal"}
	if replace != 0 {
		args = append(args, "--replace-id="+strconv.FormatUint(uint64(replace), 10))
	}
	if b.Sound != "" {
		args = append(args, "--hint=string:sound-name:"+SoundName(b.Sound))
	} else {
		args = append(args, "--hint=boolean:suppress-sound:true")
	}
	if click {
		args = append(args, "--action="+ClickAction+"="+ClickLabel, "--wait")
	}
	body := b.Subtitle
	if b.Body != "" {
		body = strings.TrimPrefix(body+"\n"+b.Body, "\n")
	}
	return append(args, "--", b.Title, escapeMarkup(body))
}

// Post shows b. With a click it returns once notify-send is up, and a
// goroutine waits (at most NotifySendWait) for the click; Wait waits for it.
func (n *NotifySend) Post(b Banner) error {
	if !ValidKey(b.Key) {
		return fmt.Errorf("banner key %q", b.Key)
	}
	switch {
	case n.Path == "":
		return errors.New("notify-send is not installed (libnotify-bin or libnotify)")
	case !filepath.IsAbs(n.Path):
		return fmt.Errorf("%q: %w", n.Path, ErrRelative)
	}
	click := n.OnClick != nil && n.Actions()
	replace := uint32(0)
	if doctor.VersionAtLeast(n.Version(), NotifySendReplace) {
		ids, _ := LiveIDs(n.Bus, n.IDFile) // none when they cannot be checked
		replace = ids[b.Key]
	}
	if !click {
		r, err := run(n.Path, PostWait, QueryTimeout, n.Args(b, false, replace)...)
		if err == nil && r.done && r.code != 0 {
			err = fmt.Errorf("notify-send exited %d: %s", r.code, r.msg())
		}
		return err
	}
	cmd := exec.Command(n.Path, n.Args(b, true, replace)...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr lockedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	kill := time.AfterFunc(NotifySendWait, func() { _ = cmd.Process.Kill() })
	exited := make(chan error, 1)
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		clicked := false
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			clicked = clicked || strings.TrimSpace(sc.Text()) == ClickAction
		}
		err := cmd.Wait()
		kill.Stop()
		exited <- err
		if clicked {
			n.OnClick(b.Key)
		}
	}()
	select {
	case err := <-exited:
		var ee *exec.ExitError
		if errors.As(err, &ee) && strings.Contains(stderr.String(), noActionsShown) {
			return nil // shown, without the click (doctor: "notifier actions")
		}
		if errors.As(err, &ee) {
			return fmt.Errorf("notify-send exited %d: %s", ee.ExitCode(), strings.TrimSpace(stderr.String()))
		}
		return err
	case <-time.After(earlyExit):
		return nil
	}
}

// Wait waits for every posted banner's notify-send to end: clicked, closed,
// or NotifySendWait passed.
func (n *NotifySend) Wait() { n.wg.Wait() }

// Remove does nothing: notify-send cannot close a banner.
func (n *NotifySend) Remove(string) error { return nil }

// List reports nothing: notify-send cannot list.
func (n *NotifySend) List() ([]Listed, error) { return nil, nil }

// Check reports a notify-send without actions when a click is wanted.
func (n *NotifySend) Check() string {
	switch {
	case n.OnClick == nil:
	case n.Confined():
		return ProblemConfinedNotifySend
	case !n.Actions():
		return ProblemOldNotifySend
	}
	return ""
}

// DiscoverNotifySend is the first executable notify-send in search.
func DiscoverNotifySend(search []string) string { return Discover("", search) }

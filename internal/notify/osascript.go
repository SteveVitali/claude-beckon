package notify

import (
	"fmt"
	"time"
)

// OsascriptPath is macOS's osascript.
const OsascriptPath = "/usr/bin/osascript"

// OsascriptTimeout ends an osascript still running after this long: every
// AppleScript call has a timeout (REQ-D-12). A post returns to the daemon
// after PostWait either way.
const OsascriptTimeout = 10 * time.Second

// osaSource is the fallback's whole program: static AppleScript that takes
// every piece of text through `on run argv` (REQ-AR-12).
var osaSource = []string{
	"on run argv",
	"set {theBody, theTitle, theSubtitle, theSound} to argv",
	`if theSound is "" then`,
	"display notification theBody with title theTitle subtitle theSubtitle",
	"else",
	"display notification theBody with title theTitle subtitle theSubtitle sound name theSound",
	"end if",
	"end run",
}

// Osascript is the fallback adapter (REQ-C-12): `display notification`,
// used only when terminal-notifier is missing or not authorised, or chosen
// with notifier.macos = "osascript". Its banners have no click action, can
// not be replaced, removed or listed.
type Osascript struct {
	// Path is osascript's absolute path; "" is OsascriptPath.
	Path string
}

func (o Osascript) path() string {
	if o.Path == "" {
		return OsascriptPath
	}
	return o.Path
}

// Args is the argv of a post: the static source, then `--` and the text.
func (o Osascript) Args(b Banner) []string {
	var args []string
	for _, l := range osaSource {
		args = append(args, "-e", l)
	}
	body := b.Body
	if body == "" {
		body = b.Subtitle
	}
	return append(args, "--", body, b.Title, b.Subtitle, b.Sound)
}

// Post shows b, waiting at most PostWait (fire-and-forget); an osascript
// still running at OsascriptTimeout is killed.
func (o Osascript) Post(b Banner) error {
	r, err := run(o.path(), PostWait, OsascriptTimeout, o.Args(b)...)
	if err == nil && r.done && r.code != 0 {
		err = fmt.Errorf("osascript exited %d: %s", r.code, r.msg())
	}
	return err
}

// Remove is a no-op: osascript's banners cannot be taken back.
func (Osascript) Remove(string) error { return nil }

// List reports nothing: osascript cannot list.
func (Osascript) List() ([]Listed, error) { return nil, nil }

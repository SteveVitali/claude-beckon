package spool

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The command channel (REQ-AR-11): a CLI process asks the daemon for a change
// by spooling one command file, cmd-<unixnano>-<pid>.json, beside the events.
// The daemon applies commands in name order in the same loop as events; while
// it is down they wait here and apply at its next start (REQ-AR-7). The schema
// is owned by T6 (ADR-013).

// Command verbs.
const (
	CmdSeen        = "seen"
	CmdMute        = "mute"
	CmdUnmute      = "unmute"
	CmdSnooze      = "snooze"
	CmdClearBanner = "clear-banner"
)

// Verbs is the closed set of command verbs.
var Verbs = []string{CmdSeen, CmdMute, CmdUnmute, CmdSnooze, CmdClearBanner}

// commandPrefix starts every command file name.
const commandPrefix = "cmd-"

// Command is one command file.
type Command struct {
	V   int    `json:"v"`
	Cmd string `json:"cmd"`
	// Banner is the session's banner key (S-4), the only way a command names
	// a session.
	Banner string `json:"banner"`
	// Until is when a mute or snooze ends; nil is no expiry.
	Until *time.Time `json:"until"`
}

// bannerKey is a session's banner key: "beckon." and 12 hex digits
// (REQ-AR-12's charset).
var bannerKey = regexp.MustCompile(`^beckon\.[0-9a-f]{12}$`)

// ValidBanner reports whether key is a session's banner key.
func ValidBanner(key string) bool { return bannerKey.MatchString(key) }

// digestKey is the storm guard's digest (notify.DigestKey, Appendix D): a
// digest click clears it through the daemon (REQ-PO-8).
const digestKey = "beckon.digest"

// Validate checks a command against the schema.
func (c *Command) Validate() error {
	switch {
	case c.V != Version:
		return fmt.Errorf("%w %d", ErrVersion, c.V)
	case !slices.Contains(Verbs, c.Cmd):
		return fmt.Errorf("unknown command %q", c.Cmd)
	case !ValidBanner(c.Banner) && !(c.Cmd == CmdClearBanner && c.Banner == digestKey):
		return fmt.Errorf("%q is not a banner key", c.Banner)
	}
	return nil
}

// WriteCommand spools one command as cmd-<now unixnano>-<pid>.json, through a
// temp file and a rename like an event.
func WriteCommand(dir string, c Command, now time.Time, pid int) (string, error) {
	c.V = Version
	if err := c.Validate(); err != nil {
		return "", err
	}
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s%d-%d.json", commandPrefix, now.UnixNano(), pid)
	tmp := filepath.Join(dir, "."+name+tempSuffix)
	f, err := create(tmp)
	if err != nil {
		return "", err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	final := filepath.Join(dir, name)
	if err == nil {
		err = os.Rename(tmp, final)
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return final, nil
}

// IsCommand reports whether an entry is a command file.
func (e Entry) IsCommand() bool { return strings.HasPrefix(e.Name, commandPrefix) }

// ListAll returns the events and the commands in apply order: unixnano, then
// pid, so a command applies after every event spooled before it (REQ-AR-6,
// REQ-AR-11).
func ListAll(dir string) ([]Entry, error) {
	es, err := List(dir)
	if err != nil {
		return nil, err
	}
	cs, err := ListCommands(dir)
	if err != nil {
		return nil, err
	}
	es = append(es, cs...)
	sortEntries(es)
	return es, nil
}

// ListCommands returns the spooled commands in name order. A missing spool
// directory holds none.
func ListCommands(dir string) ([]Entry, error) {
	des, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, de := range des {
		rest, ok := strings.CutPrefix(de.Name(), commandPrefix)
		if !ok || !de.Type().IsRegular() {
			continue
		}
		if n, p, ok := parseName(rest); ok {
			out = append(out, Entry{de.Name(), filepath.Join(dir, de.Name()), n, p})
		}
	}
	sortEntries(out)
	return out, nil
}

// ReadCommand parses and validates one command file; an error means the
// caller moves it aside with Quarantine.
func ReadCommand(e Entry) (*Command, error) {
	b, err := os.ReadFile(e.Path)
	if err != nil {
		return nil, err
	}
	var c Command
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", e.Name, err)
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", e.Name, err)
	}
	return &c, nil
}

// EntryOf rebuilds the entry for a file name in dir, for a caller that kept
// only names (the daemon's applied list); ok is false for a name that is not
// a spool file.
func EntryOf(dir, name string) (Entry, bool) {
	rest := strings.TrimPrefix(name, commandPrefix)
	n, p, ok := parseName(rest)
	if !ok || strings.ContainsRune(name, filepath.Separator) {
		return Entry{}, false
	}
	return Entry{name, filepath.Join(dir, name), n, p}, true
}

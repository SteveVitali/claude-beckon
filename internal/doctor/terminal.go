package doctor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// PlutilPath is macOS's plutil, which reads iTerm2's property lists.
const PlutilPath = "/usr/bin/plutil"

// ITerm2 locates what doctor reads about iTerm2 (REQ-B-2).
type ITerm2 struct {
	// App is iTerm2's Info.plist, Prefs its preferences plist, Plutil the
	// plutil to read them with.
	App, Prefs, Plutil string
}

// NativeStatusSince is the first iTerm2 that shows a program's status in
// its tabs (OSC 7501, note 02 F1).
var NativeStatusSince = []int{3, 7, 5}

// Check reports iTerm2's version and native status capability, and whether
// its profiles post terminal alerts as notifications — another source of
// Claude Code banners. All of it is information (S-5).
func (t ITerm2) Check() []Finding {
	f := func(ev string) Finding { return Finding{Check: "terminal iterm2", Status: Note, Evidence: ev} }
	if _, err := os.Stat(t.App); err != nil {
		return []Finding{f("iTerm2 is not installed")}
	}
	v, err := t.extract(t.App, "CFBundleShortVersionString")
	if err != nil {
		return []Finding{f("cannot read iTerm2's version: " + err.Error())}
	}
	out := []Finding{f(fmt.Sprintf("iTerm2 %s: no native session status (iTerm2 3.7.5 adds it, OSC 7501)", v))}
	if versionAtLeast(v, NativeStatusSince) {
		out[0] = f(fmt.Sprintf("iTerm2 %s shows Claude Code's own session status in its tabs (OSC 7501); beckon does not rely on it", v))
	}
	n, err := t.extract(t.Prefs, "New Bookmarks")
	count, _ := strconv.Atoi(n)
	if err != nil {
		return out
	}
	var alerting []string
	for i := 0; i < count; i++ {
		if on, _ := t.extract(t.Prefs, fmt.Sprintf("New Bookmarks.%d.BM Growl", i)); on == "true" {
			name, _ := t.extract(t.Prefs, fmt.Sprintf("New Bookmarks.%d.Name", i))
			alerting = append(alerting, strconv.Quote(name))
		}
	}
	if len(alerting) > 0 {
		out = append(out, f("iTerm2 posts terminal alerts as notifications in profile "+strings.Join(alerting, ", ")+
			", so Claude Code's own alerts (a permission prompt, waiting for input) can appear beside beckon's"))
	}
	return out
}

// extract is one value of a plist (plutil -extract <keypath> raw).
func (t ITerm2) extract(plist, keypath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, t.Plutil, "-extract", keypath, "raw", "-o", "-", plist).Output()
	return strings.TrimSpace(string(out)), err
}

// versionAtLeast compares a dotted version with min, number by number.
func versionAtLeast(v string, min []int) bool {
	parts := strings.Split(v, ".")
	for i, m := range min {
		n := 0
		if i < len(parts) {
			n, _ = strconv.Atoi(parts[i])
		}
		if n != m {
			return n > m
		}
	}
	return true
}

// VersionAtLeast reports whether the dotted version v is at least min; an
// unreadable version is not.
func VersionAtLeast(v string, min []int) bool { return v != "" && versionAtLeast(v, min) }

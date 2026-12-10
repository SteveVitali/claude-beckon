package doctor

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// REQ-B-2, S-5: iTerm2's version, its native status from 3.7.5, and its
// profiles that post terminal alerts, all as information.
func TestITerm2(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell shim")
	}
	dir := t.TempDir()
	app, prefs := filepath.Join(dir, "Info.plist"), filepath.Join(dir, "prefs.plist")
	plutil := filepath.Join(dir, "plutil")
	// A plutil shim answering -extract <keypath> raw from a table.
	os.WriteFile(plutil, []byte(`#!/bin/sh
case "$2|$6" in
"CFBundleShortVersionString|`+app+`") cat "$0.version";;
"New Bookmarks|`+prefs+`") echo 2;;
"New Bookmarks.0.BM Growl|`+prefs+`") echo true;;
"New Bookmarks.0.Name|`+prefs+`") echo Default;;
"New Bookmarks.1.BM Growl|`+prefs+`") echo false;;
*) exit 1;;
esac
`), 0o755)
	it := ITerm2{App: app, Prefs: prefs, Plutil: plutil}
	if f := it.Check(); len(f) != 1 || f[0].Evidence != "iTerm2 is not installed" || f[0].Status != Note {
		t.Errorf("absent %+v", f)
	}
	os.WriteFile(app, nil, 0o600)
	os.WriteFile(plutil+".version", []byte("3.6.5\n"), 0o600)
	f := it.Check()
	if len(f) != 2 || !strings.HasPrefix(f[0].Evidence, "iTerm2 3.6.5: no native session status") ||
		!strings.Contains(f[1].Evidence, `profile "Default",`) || f[1].Status != Note {
		t.Errorf("3.6.5 %+v", f)
	}
	os.WriteFile(plutil+".version", []byte("3.7.10\n"), 0o600)
	if f := it.Check(); !strings.Contains(f[0].Evidence, "3.7.10 shows Claude Code's own session status") {
		t.Errorf("3.7.10 %+v", f)
	}
	for v, want := range map[string]bool{"3.7.5": true, "3.7.4": false, "3.8": true, "4": true, "3.6.9": false, "": false} {
		if versionAtLeast(v, NativeStatusSince) != want {
			t.Errorf("%q ≥ 3.7.5: want %v", v, want)
		}
	}
}

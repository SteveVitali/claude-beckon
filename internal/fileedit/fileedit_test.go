package fileedit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const suffix = ".claude-beckon-backup"

// tmp is a temp dir with its symlinks resolved (macOS's /var is a link), so
// paths compare equal to what Resolve returns.
func tmp(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func write(t *testing.T, path, data string, perm fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), perm); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// snapshot is every file under dir: path → mode + contents (or link target).
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		v := fi.Mode().String() + " " + fi.ModTime().String()
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			l, _ := os.Readlink(p)
			v += " -> " + l
		case fi.Mode().IsRegular():
			v += " " + readFile(t, p)
		}
		out[p] = v
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func appendX(src []byte, _ bool) ([]byte, bool, error) { return append(src, 'x'), true, nil }

func TestResolve(t *testing.T) {
	d := tmp(t)
	real := filepath.Join(d, "a", "settings.json")
	write(t, real, "{}", 0o644)
	link := filepath.Join(d, "b", "settings.json")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../a/settings.json", link); err != nil {
		t.Fatal(err)
	}
	chain := filepath.Join(d, "c-settings.json")
	if err := os.Symlink(link, chain); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(d, "dirlink")
	if err := os.Symlink(filepath.Join(d, "a"), dirLink); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, path, real string
		link, exists     bool
	}{
		{"regular", real, real, false, true},
		{"relative symlink", link, real, true, true},
		{"chain of symlinks", chain, real, true, true},
		{"symlinked directory", filepath.Join(dirLink, "settings.json"), real, false, true},
		{"missing file", filepath.Join(d, "a", "new.json"), filepath.Join(d, "a", "new.json"), false, false},
		{"missing file in a symlinked dir", filepath.Join(dirLink, "new.json"), filepath.Join(d, "a", "new.json"), false, false},
		{"missing dir", filepath.Join(d, "nope", "settings.json"), filepath.Join(d, "nope", "settings.json"), false, false},
	} {
		got, err := Resolve(c.path)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got.Real != c.real || got.Link != c.link || got.Exists != c.exists || got.Path != c.path {
			t.Errorf("%s: %+v, want real %s link %v exists %v", c.name, got, c.real, c.link, c.exists)
		}
	}

	dangling := filepath.Join(d, "dangling.json")
	if err := os.Symlink(filepath.Join(d, "gone.json"), dangling); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(dangling); !errors.Is(err, ErrRefused) {
		t.Errorf("dangling symlink: err %v, want ErrRefused", err)
	}
	if _, err := Resolve(filepath.Join(d, "a")); !errors.Is(err, ErrRefused) {
		t.Errorf("a directory: err %v, want ErrRefused", err)
	}
}

// REQ-A-8: the write goes to the real file; the symlink stays a symlink.
func TestEditKeepsSymlinks(t *testing.T) {
	d := tmp(t)
	real := filepath.Join(d, "real.json")
	write(t, real, "{}", 0o644)
	link := filepath.Join(d, "link.json")
	if err := os.Symlink("real.json", link); err != nil {
		t.Fatal(err)
	}
	tg, err := Resolve(link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Edit(tg, Options{BackupSuffix: suffix}, appendX); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(link)
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("link is no longer a symlink: %v %v", fi, err)
	}
	if got := readFile(t, real); got != "{}x" {
		t.Errorf("real file = %q", got)
	}
	if got := readFile(t, link); got != "{}x" {
		t.Errorf("through the link = %q", got)
	}
	if _, err := os.Lstat(link + suffix); err == nil {
		t.Error("backup written beside the link; it belongs beside the real file")
	}
	if got := readFile(t, real+suffix); got != "{}" {
		t.Errorf("backup = %q, want the original", got)
	}
}

// REQ-F-2 / REQ-CL-7 step 2: the backup is written once, holding the file as
// it was before beckon first touched it.
func TestEditBacksUpOnce(t *testing.T) {
	d := tmp(t)
	p := filepath.Join(d, "settings.json")
	write(t, p, "v1", 0o640)
	tg, _ := Resolve(p)
	r, err := Edit(tg, Options{BackupSuffix: suffix}, appendX)
	if err != nil || !r.Changed || !r.BackupWritten || r.Backup != p+suffix {
		t.Fatalf("first edit: %+v %v", r, err)
	}
	r, err = Edit(tg, Options{BackupSuffix: suffix}, appendX)
	if err != nil || !r.Changed || r.BackupWritten || r.Backup != p+suffix {
		t.Fatalf("second edit: %+v %v", r, err)
	}
	if got := readFile(t, p+suffix); got != "v1" {
		t.Errorf("backup = %q, want the pre-install v1", got)
	}
	if got := readFile(t, p); got != "v1xx" {
		t.Errorf("file = %q", got)
	}
	for _, f := range []string{p, p + suffix} {
		if fi, _ := os.Stat(f); fi.Mode().Perm() != 0o640 {
			t.Errorf("%s mode %v, want the original 0640", f, fi.Mode().Perm())
		}
	}
}

func TestEditUnchangedWritesNothing(t *testing.T) {
	d := tmp(t)
	p := filepath.Join(d, "settings.json")
	write(t, p, "{}", 0o644)
	before := snapshot(t, d)
	tg, _ := Resolve(p)
	r, err := Edit(tg, Options{BackupSuffix: suffix}, func(src []byte, _ bool) ([]byte, bool, error) {
		return src, false, nil
	})
	if err != nil || r.Changed {
		t.Fatalf("%+v %v", r, err)
	}
	assertSame(t, before, snapshot(t, d))
}

// --dry-run writes nothing: no file, no backup, no directory, no temp file.
func TestEditDryRunWritesNothing(t *testing.T) {
	d := tmp(t)
	p := filepath.Join(d, "settings.json")
	write(t, p, "{}", 0o644)
	missing := filepath.Join(d, "new", "settings.json")
	before := snapshot(t, d)
	for _, path := range []string{p, missing} {
		tg, err := Resolve(path)
		if err != nil {
			t.Fatal(err)
		}
		r, err := Edit(tg, Options{DryRun: true, BackupSuffix: suffix}, appendX)
		if err != nil || !r.Changed {
			t.Fatalf("%s: %+v %v", path, r, err)
		}
		if path == p && (!r.BackupWritten || r.Created) {
			t.Errorf("dry run of an existing file reports %+v; want a backup it would write", r)
		}
		if path == missing && !r.Created {
			t.Errorf("dry run of a missing file reports %+v; want Created", r)
		}
	}
	assertSame(t, before, snapshot(t, d))
}

func TestEditCreatesMissingFile(t *testing.T) {
	d := tmp(t)
	p := filepath.Join(d, "cfg", "settings.json")
	tg, _ := Resolve(p)
	r, err := Edit(tg, Options{BackupSuffix: suffix}, func(src []byte, existed bool) ([]byte, bool, error) {
		if existed || len(src) != 0 {
			t.Errorf("missing file seen as existed=%v src=%q", existed, src)
		}
		return []byte("{}"), true, nil
	})
	if err != nil || !r.Created || r.Backup != "" {
		t.Fatalf("%+v %v", r, err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != NewFilePerm {
		t.Errorf("new file mode %v, want %v", fi.Mode().Perm(), NewFilePerm)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(filepath.Dir(p)); fi.Mode().Perm() != 0o700 {
			t.Errorf("new dir mode %v, want 0700", fi.Mode().Perm())
		}
	}
	if _, err := os.Stat(p + suffix); err == nil {
		t.Error("a backup of a file that did not exist")
	}
}

func TestEditRefusals(t *testing.T) {
	d := tmp(t)
	p := filepath.Join(d, "settings.json")
	write(t, p, "{}", 0o644)
	before := snapshot(t, d)
	tg, _ := Resolve(p)
	_, err := Edit(tg, Options{BackupSuffix: suffix}, func([]byte, bool) ([]byte, bool, error) {
		return nil, false, errors.New("not valid JSON")
	})
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "not valid JSON") {
		t.Errorf("edit error: %v, want ErrRefused carrying the reason", err)
	}
	assertSame(t, before, snapshot(t, d))

	if runtime.GOOS == "windows" {
		return
	}
	ro := filepath.Join(d, "ro.json")
	write(t, ro, "{}", 0o444)
	before = snapshot(t, d)
	tg, _ = Resolve(ro)
	if _, err := Edit(tg, Options{BackupSuffix: suffix}, appendX); !errors.Is(err, ErrRefused) {
		t.Errorf("read-only file: %v, want ErrRefused", err)
	}
	assertSame(t, before, snapshot(t, d))
}

// A file that changes between read and replace (Claude Code writing it at the
// same moment) is re-read and the edit recomputed, never overwritten.
func TestEditRecomputesWhenTheFileChanges(t *testing.T) {
	d := tmp(t)
	p := filepath.Join(d, "settings.json")
	write(t, p, "a", 0o644)
	tg, _ := Resolve(p)
	calls := 0
	r, err := Edit(tg, Options{BackupSuffix: suffix}, func(src []byte, _ bool) ([]byte, bool, error) {
		calls++
		if calls == 1 {
			write(t, p, "b", 0o644) // the concurrent writer
		}
		return append(src, '+'), true, nil
	})
	if err != nil || !r.Changed || !r.BackupWritten {
		t.Fatalf("%+v %v (want the backup reported as written by this edit)", r, err)
	}
	if calls != 2 {
		t.Errorf("edit computed %d times, want 2", calls)
	}
	if got := readFile(t, p); got != "b+" {
		t.Errorf("file = %q, want the concurrent write kept and edited (b+)", got)
	}
	if got := readFile(t, p+suffix); got != "a" {
		t.Errorf("backup = %q, want the original a", got)
	}

	// A file that never stops changing is given up on, unchanged by us.
	_, err = Edit(tg, Options{}, func(src []byte, _ bool) ([]byte, bool, error) {
		write(t, p, string(src)+"!", 0o644)
		return []byte("mine"), true, nil
	})
	if err == nil || errors.Is(err, ErrRefused) || readFile(t, p) == "mine" {
		t.Errorf("ever-changing file: err %v, file %q", err, readFile(t, p))
	}
	assertNoTemps(t, d)
}

func TestBackupOnce(t *testing.T) {
	d := tmp(t)
	p := filepath.Join(d, "x"+suffix)
	if w, err := BackupOnce(p, []byte("one"), 0o600); err != nil || !w {
		t.Fatalf("first: %v %v", w, err)
	}
	if w, err := BackupOnce(p, []byte("two"), 0o600); err != nil || w {
		t.Fatalf("second: %v %v", w, err)
	}
	if got := readFile(t, p); got != "one" {
		t.Errorf("backup = %q", got)
	}
}

func assertSame(t *testing.T, before, after map[string]string) {
	t.Helper()
	for p, v := range after {
		if before[p] != v {
			t.Errorf("%s changed or appeared: %q", p, v)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			t.Errorf("%s disappeared", p)
		}
	}
}

func assertNoTemps(t *testing.T, dir string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".beckon-") {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

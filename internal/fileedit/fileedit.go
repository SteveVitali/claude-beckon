// Package fileedit edits files that belong to another program: Claude Code's
// settings.json above all (spec §4.1, §11; REQ-A-8, REQ-F-2). It is the
// family's editor (claude-readout's internal/fileedit), made symlink-aware:
//
//   - a file is resolved to its real path before it is read, and the write is
//     an atomic replace of that real file, so a symlink — claude-as links every
//     profile's settings.json to one file — is never replaced by a file;
//   - an edit is a splice (json.go): every byte outside the edited value comes
//     out exactly as it went in;
//   - the file's original contents are backed up once, beside the real file,
//     and a later edit never overwrites that copy;
//   - a dry run computes the edit and writes nothing at all.
//
// Nothing here knows which program owns the file; the caller supplies the
// edit.
package fileedit

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrRefused marks an edit this package, or the caller's edit function, will
// not make: the file is not one it understands or may write. Nothing was
// written. Every other error is an operational failure.
var ErrRefused = errors.New("refused")

// NewFilePerm is the mode of a file this package creates. A settings file can
// hold credentials (an env block), so it is readable only by its owner.
const NewFilePerm fs.FileMode = 0o600

// newDirPerm is the mode of a directory this package creates.
const newDirPerm fs.FileMode = 0o700

// maxAttempts bounds the retries when the file changes between being read and
// being replaced (Claude Code may be writing it at the same moment).
const maxAttempts = 3

// Target is a file to edit, as named and as resolved.
type Target struct {
	// Path is the file as it was named, e.g. <config dir>/settings.json.
	Path string
	// Real is the file every read and write goes to: Path with every
	// symlink, in the file and in its directories, resolved.
	Real string
	// Link reports that Path itself is a symlink.
	Link bool
	// Exists reports that Real exists.
	Exists bool
}

// Resolve finds the real file behind path. A missing file resolves through
// its directory (the file will be created there); a symlink whose target is
// missing, or a path that is not a regular file, is refused.
func Resolve(path string) (Target, error) {
	t := Target{Path: path}
	abs, err := filepath.Abs(path)
	if err != nil {
		return t, err
	}
	fi, err := os.Lstat(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			t.Real = abs
		case err != nil:
			return t, err
		default:
			t.Real = filepath.Join(dir, filepath.Base(abs))
		}
		return t, nil
	case err != nil:
		return t, err
	}
	t.Link = fi.Mode()&fs.ModeSymlink != 0
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return t, fmt.Errorf("%w: %s is a symlink to a file that does not exist; it is left alone", ErrRefused, path)
		}
		return t, err
	}
	st, err := os.Stat(real)
	if err != nil {
		return t, err
	}
	if !st.Mode().IsRegular() {
		return t, fmt.Errorf("%w: %s is not a regular file", ErrRefused, real)
	}
	t.Real, t.Exists = real, true
	return t, nil
}

// EditFunc computes a file's new contents from its current ones. existed is
// false for a file that is not there yet (src is then empty). changed false
// means the file already says what it should, and nothing is written. An
// error refuses the edit: nothing is written and Edit reports it as
// ErrRefused.
type EditFunc func(src []byte, existed bool) (out []byte, changed bool, err error)

// Options are how Edit writes.
type Options struct {
	// DryRun computes the edit and writes nothing: no file, no backup, no
	// directory, no temporary file.
	DryRun bool
	// BackupSuffix names the copy of the original kept beside the real
	// file, e.g. ".claude-beckon-backup". Empty means no backup.
	BackupSuffix string
}

// Result is what Edit did, or with DryRun what it would do.
type Result struct {
	// Changed reports that the file was (or would be) rewritten.
	Changed bool
	// Created reports that the file did not exist before.
	Created bool
	// Backup is the backup's path when there is one, and BackupWritten
	// reports that this edit wrote (or would write) it; false means an
	// earlier one is kept.
	Backup        string
	BackupWritten bool
}

// Edit applies edit to the target's real file: back up the original once,
// then replace the real file atomically. When the file changes between being
// read and being replaced, the edit is recomputed from the new contents.
func Edit(t Target, o Options, edit EditFunc) (Result, error) {
	if t.Real == "" {
		return Result{}, fmt.Errorf("%w: %s was not resolved", ErrRefused, t.Path)
	}
	wroteBackup := false // by an earlier attempt of this edit
	for attempt := 0; attempt < maxAttempts; attempt++ {
		src, existed, perm, err := read(t.Real)
		if err != nil {
			return Result{}, err
		}
		out, changed, err := edit(src, existed)
		if err != nil {
			return Result{}, fmt.Errorf("%w: %w", ErrRefused, err)
		}
		if !changed {
			return Result{}, nil
		}
		res := Result{Changed: true, Created: !existed}
		if existed && o.BackupSuffix != "" {
			res.Backup = t.Real + o.BackupSuffix
			res.BackupWritten = wroteBackup || !exists(res.Backup)
		}
		if existed && perm&0o200 == 0 {
			return Result{}, fmt.Errorf("%w: %s is read-only; it is left alone", ErrRefused, t.Real)
		}
		if o.DryRun {
			return res, nil
		}
		if !existed {
			if err := os.MkdirAll(filepath.Dir(t.Real), newDirPerm); err != nil {
				return Result{}, err
			}
		}
		if res.BackupWritten && !wroteBackup {
			if _, err := BackupOnce(res.Backup, src, perm); err != nil {
				return Result{}, fmt.Errorf("backing up %s: %w", t.Real, err)
			}
			wroteBackup = true
		}
		done, err := replace(t.Real, out, perm, func() bool {
			now, nowExisted, _, err := read(t.Real)
			return err == nil && nowExisted == existed && bytes.Equal(now, src)
		})
		if err != nil {
			return Result{}, err
		}
		if done {
			return res, nil
		}
	}
	return Result{}, fmt.Errorf("%s kept changing while it was being edited; try again", t.Real)
}

// BackupOnce writes data to path unless path already exists: the copy worth
// keeping is the one from before this program first touched the file, so a
// later edit — or an uninstall — never overwrites it.
func BackupOnce(path string, data []byte, perm fs.FileMode) (written bool, err error) {
	if exists(path) {
		return false, nil
	}
	if _, err := replace(path, data, perm, nil); err != nil {
		return false, err
	}
	return true, nil
}

// read returns a file's contents and permission bits; a missing file is
// reported as not existing, with the mode a new file gets.
func read(path string) (data []byte, existed bool, perm fs.FileMode, err error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, NewFilePerm, nil
	}
	if err != nil {
		return nil, false, 0, err
	}
	if !fi.Mode().IsRegular() {
		// Resolve returned a regular file; a symlink here appeared since,
		// and renaming over it would replace the link with a file.
		return nil, false, 0, fmt.Errorf("%w: %s is no longer a regular file", ErrRefused, path)
	}
	data, err = os.ReadFile(path)
	return data, true, fi.Mode().Perm(), err
}

// replace writes data to a temporary file beside path and renames it over
// path, so an interrupted write leaves the old file rather than half a new
// one. unchanged, when given, is asked just before the rename; false aborts
// the write (done false) because the file changed since it was read.
func replace(path string, data []byte, perm fs.FileMode, unchanged func() bool) (done bool, err error) {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".beckon-*")
	if err != nil {
		return false, err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return false, err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return false, err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return false, err
	}
	if err := f.Close(); err != nil {
		return false, err
	}
	if unchanged != nil && !unchanged() {
		return false, nil
	}
	if err := os.Rename(tmp, path); err != nil {
		return false, err
	}
	return true, nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

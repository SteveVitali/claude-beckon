# ADR-009: Editing settings.json and discovering config dirs

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T3
- **Requirement ids:** REQ-A-8, REQ-A-9, REQ-CL-1, REQ-F-2, REQ-F-3, REQ-CL-9, REQ-C-7
- **Spec:** §4.1, §11, §2.1, Appendix D; research note 07 F2–F3; invariants 4, 7, 10

## Context
Every claude-as profile on the operator's machine links its `settings.json` to `~/.claude/settings.json` (note 07
F2). A rename onto the link path, which is how claude-readout's `fileedit.Atomic` and claude-hibernate's
`os.replace` write, would turn that shared link into a separate file. The file also holds other tools' hooks
(claude-hibernate's), a status line, permissions and env. REQ-CL-9 requires uninstall to leave every other key
"byte-identical in meaning", and the AC asks for other keys "byte-for-byte unchanged". REQ-F-3 asks for
claude-hibernate's discovery, claude-as aware.

## Decision
- **A new package, `internal/fileedit`** (outside ADR-001's list, recorded here as ADR-005 recorded
  `internal/hook`). It is the family's splice editor, made symlink-aware:
  - `Resolve` evaluates every symlink, and the write is an atomic replace (temp file, fsync, rename) of the
    real file, so a link is never replaced by a file. A dangling link or a non-regular file is refused.
  - `Edit` backs the original up once, beside the real file, as `<file>.claude-beckon-backup`
    (`paths.BackupSuffix`, Appendix D), with the original's mode, and a later edit never overwrites it. It keeps
    the file's mode, and creates a new file 0600 in a 0700 dir. It refuses a read-only file. When the file
    changes between being read and being replaced (Claude Code writing it), it recomputes the edit, up to 3
    times. A dry run computes everything and writes nothing.
  - JSON edits are splices (object `Get/Set/Delete`, array `Append/Remove/ReplaceElement`). A new member or
    element is appended last, laid out in the file's own indentation, so removing it restores the bytes.
- **Handler identity (REQ-A-9, Appendix D):** a handler is beckon's iff `command` == this executable and `args`
  == `["hook"]` exactly. Anything else is left alone: another path, other args, the shell form. A handler that
  runs another copy of `claude-beckon hook` is reported, never removed.
- **The edit (`claudecode.EditHooks`):** for each REQ-CL-1 event, remove beckon's handlers (a group left empty
  goes, a mixed group keeps its other handlers byte for byte), then on install append one group that is exactly
  `{"matcher"?, "hooks": [{"type": "command", "command": <exe>, "args": ["hook"], "timeout": 5}]}`, with no
  `async` (REQ-A-23). An event already holding exactly that is left alone, so a second `init` writes nothing.
  Beckon handlers found in events outside the set are removed. The result is read back before it is written:
  valid JSON, every other top-level key byte-identical, every foreign handler present, and beckon's handlers all
  in place (or all gone). Otherwise nothing is written. Unparseable JSON, a non-object document or `hooks`
  value, a non-array value for an event beckon must write, and duplicated keys are all refused. On uninstall, an
  event array or `hooks` object that beckon's removal left empty is removed. Uninstall cannot tell that from an
  empty one that was there before, and both mean the same to Claude Code. Otherwise init followed by uninstall
  restores the file byte for byte.
- **The executable (REQ-C-7):** `os.Executable()`, symlinks not resolved, because a Homebrew `bin/` link must not
  become a versioned Cellar path that the next upgrade deletes. Where the OS reports the resolved path (Linux),
  the `PATH` entry for `claude-beckon` that resolves to the same file is preferred. `EditHooks` refuses a
  relative path.
- **Discovery (REQ-F-3):** the primary dir is `$CLAUDE_CONFIG_DIR`, else `~/.claude`, and init creates it (0700)
  when it is missing. `~/.claude` is also included whenever it exists. Sibling `<dir>-<name>` dirs of either are
  included when they hold claude-as's `.claude-as` marker, `sessions/` or `projects/` (claude-hibernate's rule
  plus the marker). Then come the configured extra dirs, `sources.config_dirs`, which `CLAUDE_BECKON_CONFIG_DIRS`
  replaces (REQ-CF-2, T1). `~` is expanded. A non-absolute path, or a configured dir that is absent, is reported
  and skipped, never created. Siblings are found by listing the parent dir, not by globbing, so a home path
  holding glob characters cannot change what matches. `ConfigDir.Profile` is set only for REQ-ST-2's two name
  patterns.

## Consequences
One install covers every linked profile, and the link survives. Foreign hooks, the status line and permissions
come out byte for byte. The backup is the file as it was before beckon first touched it, whatever runs after.
An event array beckon appends to is not reformatted. The read-back guard costs a second parse per edit, which is
negligible. A user who wraps beckon in a shell-form command, or moves the binary, has to re-run `init` from the
new path; the old handler is reported, and uninstall from the old binary removes it.

## Alternatives considered
- Parse into a map and re-serialise: sorts keys, re-escapes strings and reformats other tools' entries.
  Shorter, and it breaks REQ-CL-9's byte-identity.
- Recognise any `claude-beckon` handler as beckon's: would remove a second install's handlers (another prefix,
  a dev build). REQ-A-9 says exact path.
- Re-render a touched event array (the first implementation): kept meaning, but uninstall did not restore the
  bytes of foreign groups in that array. Replaced by element splices.
- Resolve the executable's symlinks: pins a Homebrew Cellar version.

## Revisit trigger
Claude Code adds a settings format beckon cannot splice (comments, JSON5), starts rewriting settings.json in a
way that drops unknown handlers (note 07 open question 1), or a second agent adapter needs a different hook-file
shape.

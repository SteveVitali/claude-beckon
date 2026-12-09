# ADR-006: The internal/proc API and the golang.org/x/sys dependency

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T2
- **Requirement ids:** REQ-CL-3, REQ-A-6, REQ-A-16, REQ-AR-13, REQ-PL-3
- **Spec:** §2.1, §3.3, §4.2, §12; ADR-001 (dependency policy)

## Context
T2 owns the `internal/proc` API (pid, start time, tty, ancestry) that T4, T8 and T9 use. REQ-CL-3 requires the
claude pid's start time and tty "via sysctl, no subprocess". The Go standard library exposes no binary sysctl on
macOS (`syscall.Sysctl` returns strings and `syscall.Syscall` goes through libc's variadic `syscall()`, which is
unsafe on arm64). ADR-001 names a new dependency as its revisit trigger.

## Decision
- API: `Lookup(pid) → Info{PID, PPID, Start, TTY, Name}`, `Alive(pid, start)` (start compared to the second,
  REQ-AR-13), `Ancestry(pid) → []Info` (parents, nearest first, stopping below pid 1, at most 32), `ErrNoProcess`.
- macOS: `unix.SysctlKinfoProc("kern.proc.pid", pid)`; a missing pid (empty reply, reported as `EIO`) is
  `ErrNoProcess`. tty: the pty slave `/dev/ttys%03d` for the device's minor, accepted only when `stat`'s rdev
  matches (one stat; the device is never opened).
- Linux: `/proc/<pid>/stat` (name split at the last `)`), start = `btime` + starttime / USER_HZ (100); tty from
  `tty_nr` (pts majors 136–143, consoles major 4), confirmed by rdev.
- Other OSes: `platform.ErrUnsupported`.
- Dependency: `golang.org/x/sys v0.35.0`, the newest release whose `go.mod` still allows `go 1.23` (v0.36.0 needs
  1.24, v0.50.0 needs 1.26), so ADR-001's Go floor holds. `go mod tidy` writes the directive as `go 1.23.0` (same
  meaning). x/sys is the Go project's own module and imports nothing network-capable (the deps test passes).

## Consequences
Every lookup is one system call (macOS) or two small reads (Linux). Ancestry is about six lookups. Linux start
times have one-second precision, the same as the live-session key (REQ-A-16). x/sys stays pinned below the current
release until the Go floor moves.

## Alternatives considered
- `ps`/`pgrep` subprocesses: forbidden on the hot path (REQ-CL-3), and about 70 ms each.
- Linkname into `syscall`'s unexported `sysctl`: blocked by Go 1.23's linkname restrictions, and brittle.
- Raising the module to `go 1.26` for the newest x/sys: changes a T1 decision for no functional gain.

## Revisit trigger
The module's Go floor is raised (then move x/sys to a current release), or a security advisory affects x/sys
v0.35.0.

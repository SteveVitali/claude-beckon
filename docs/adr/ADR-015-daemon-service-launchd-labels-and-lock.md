# ADR-015: The daemon service — launchd labels, the LaunchAgent, and the single-instance lock

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T6
- **Requirement ids:** REQ-F-9, REQ-AR-7, REQ-CL-7 (step 4), REQ-CL-9 (service part), REQ-PL-2
- **Spec:** §3.2 (`daemon.lock`), §11.1 step 4, §14 REQ-F-9, Appendix D

## Context
REQ-F-9 names two labels: `com.claude-beckon.daemon` from `init`, Homebrew's `homebrew.mxcl.claude-beckon` from
`brew services`. Only one daemon may run, `init` must decline while Homebrew's is loaded, and doctor (T7) must see
both. The spec leaves open how the daemon starts under launchd, how the labels are detected, and what the lock is.

## Decision
- **The lock** is an `flock(2)` on `daemon.lock` (`LOCK_EX|LOCK_NB`), which the kernel drops when the process
  dies, `kill -9` included. The file records the holder's pid and the launchd label that started it (from
  `XPC_SERVICE_NAME` when it is one of the two). A second `daemon run` exits 2 naming the holder
  (`another claude-beckon daemon is running (pid N, service L)`), whichever manager started either. Readers probe
  it with a momentary shared lock and never create it.
- **The LaunchAgent** (`~/Library/LaunchAgents/com.claude-beckon.daemon.plist`) runs `<abs exe> daemon run` at load
  (`RunAtLoad`), restarts it after a failure (`KeepAlive.SuccessfulExit = false`), sends stdout/stderr to
  `<state dir>/daemon.log`, and sets `PATH` (`~/.local/bin`, `/opt/homebrew/bin`, `/usr/local/bin`, the system
  dirs) plus whichever of `CLAUDE_BECKON_CONFIG`, `_STATE_DIR`, `_CONFIG_DIRS`, `_NOTIFIER`, `XDG_CONFIG_HOME`,
  `XDG_STATE_HOME` are set at `init`, so the daemon reads the state the hooks write. Every value is XML-escaped.
- **The init step** (`daemon.Service`, a `doctor.Step` after the hooks): skipped when `launchctl print
  gui/<uid>/homebrew.mxcl.claude-beckon` succeeds; otherwise writes the plist when it differs (or `--force`) and
  `launchctl bootstrap`s it (`bootout` first when loaded), unchanged when identical and loaded. Uninstall
  `bootout`s it and removes the plist, and notes a still-loaded Homebrew service. `Check` is ok with one label
  loaded, warns with none, fails with both, and reports the lock holder and heartbeat.
- **`daemon start|stop|status`.** `start`: already running → says so; Homebrew's loaded → defers to it; our plist
  loaded → `kickstart`, else `bootstrap`; not installed → exit 1 with `run claude-beckon init`. `stop`: Homebrew's
  loaded → exit 2 (`brew services stop claude-beckon`); ours loaded → `bootout`; a daemon run by hand → SIGTERM
  to the lock holder. `status [--json]` prints the daemon (pid, label, heartbeat age, a refused config reload,
  waiting commands) and both labels (installed / loaded / pid), the shape doctor consumes.
- **Safety.** Only `osGlobals` (the real process) gets a `launchctl` (`/bin/launchctl`) and a signaller; any other
  caller — every test — has none, so service operations refuse instead of touching launchd.
- **Linux** has no service yet: the step is skipped with a pointer to `claude-beckon daemon run` until T12's
  systemd unit.

## Consequences
With both labels loaded, the loser exits 2 and launchd retries it every 10 s (its throttle); doctor reports the
state as a failure and `init` never creates it. Real launchd behaviour is exercised only through a fake
`launchctl` here (Live stage offline-only); D-T6-1 owns the operator-machine check.

## Alternatives considered
- One label for both (REQ-F-7): superseded by REQ-F-9, Homebrew names its own.
- A pid file instead of `flock`: stale after `kill -9`, and pid reuse makes it lie.
- `KeepAlive = true`: a deliberate `stop` would be undone at once; `bootout` is the stop path anyway.
- Detecting Homebrew's service by its plist file alone: a file says the service is installed, not that launchd
  has it loaded; `launchctl print` answers that (both are reported by `daemon status`).

## Revisit trigger
The operator-machine check (D-T6-1) finds launchd refusing the plist or `bootstrap` semantics differing on macOS 14;
Homebrew changes its label; T12 adds systemd and the two managers need a shared abstraction.

# ADR-017: `notify --test`'s banner key and direct post; the `doctor` report shape

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T7
- **Requirement ids:** REQ-CL-5, REQ-CL-7 (steps 5–6), REQ-CL-8, REQ-C-4, REQ-C-5, REQ-C-6, REQ-B-2, REQ-AR-2, REQ-AR-12
- **Spec:** §9, §11.1, §11.2; S-5; manifest invariant 2

## Context
`notify --test` must post "a sample banner whose click runs the real focus path on the current terminal session"
(§9), and `init` / `doctor --fix` run it so macOS's permission prompt appears while the operator watches
(REQ-C-5). The click command may carry only the binary path and a banner key (REQ-AR-12). Invariant 2 says only
the daemon posts banners. `doctor` must report `ok` / `warn` / `FAIL` with evidence and `--json` for CI (REQ-CL-8),
and other notification sources only as information (S-5); the spec gives no JSON shape.

## Decision
- **The test key** is `state.TestBannerKey(<session key>)` = the banner key of `"test:" + key` for the live
  session this process runs under (an ancestor pid), else the one on this tty (`"test:tty:<tty>"`), else
  `"test:pid:<ppid>"`. It is in the banner-key charset, so the click is the real
  `'<abs>/claude-beckon' focus --banner <key>`, and it is its own group, so a test never replaces or clears the
  session's real banner. The daemon's start-up reconciliation removes it as stale.
- **The test posts directly**, not through the daemon: it must work before the service exists (`init` step 5
  runs before anything is running) and must wait, in the operator's presence, for the permission prompt (up to
  60 s). It never posts a session's banner, only the test group. This is the one CLI post besides degraded mode
  and `focus` removing its own banner, and is recorded here as the reading of invariant 2.
- **Exit codes:** posted through terminal-notifier → 0; posted only through osascript (no click action) → 1 with
  the reason and the fix; posting switched off or no notifier on this platform → 2 (refused).
- **`doctor --json`** is `{"schema":1,"checks":[{"check","status","evidence"}],"fixed":[{"step","actions":[{
  "outcome","text"}]}]}`, specified by `internal/doctor/doctor.schema.json`; `status` adds `info` to
  `ok`/`warn`/`FAIL` for S-5 sources and REQ-B-2's terminal facts, which never fail a run. Exit 1 when any check
  is `FAIL`.
- **`--fix`** runs a step's idempotent install only for findings it can remedy: hook handlers (reinstall), the
  daemon or its service (install, then start when not running), terminal-notifier unregistered (register, then
  the test post) or never asked for permission (the test post). A refused permission is left to the operator.
- **Agent checks** come through an optional `agent.Doctor` seam; Claude Code's reports managed-settings overrides
  (read only when the process names the file — `osGlobals` does, tests do not), each config dir's registry, its
  own notification channel and iTerm2's integration hook, reading files only (REQ-PO-14).

## Consequences
- T8's `focus --banner` must resolve a test key: match `TestBannerKey` over the live sessions' keys and the
  terminals' ttys (DEFERRALS D-T7-2).
- `info` is an extension of REQ-CL-8's three verdicts; scripts that only know three must treat unknown as
  non-failing.

## Alternatives considered
- Posting under the session's own banner key: the click resolves trivially, but a test would replace and then lose
  the session's real banner, and a terminal with no session has no key.
- Asking the daemon to post via the command channel: impossible before the service exists, and the CLI could not
  wait on the permission prompt.
- `warn` for S-5 sources: S-5 rules them information, never a warning.

## Revisit trigger
T8 finding the test key cannot be resolved reliably; a second CLI path that needs to post; or a CI consumer that
needs `doctor --json` fields beyond check/status/evidence (bump `schema`).

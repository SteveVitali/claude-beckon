# ADR-016: The terminal-notifier adapter — literal values, the osascript fallback, registration and the shim harness

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T7
- **Requirement ids:** REQ-C-1, REQ-C-3, REQ-C-5, REQ-C-7, REQ-C-8, REQ-C-11, REQ-C-12, REQ-F-8, REQ-PO-6, REQ-AR-12, REQ-D-12, REQ-TS-3
- **Spec:** §6, §11.1 (REQ-C-5), §13 (REQ-TS-3); notes 03 and 14

## Context
REQ-C-11 fixes terminal-notifier's argv but not how session text survives it. terminal-notifier 3.1 reads its
options through `NSUserDefaults`, which parses an argument value as a property list: a value opening with a quote,
`(`, `{` or `<` loses its shape or is dropped, and one opening with `-` is taken for the next option. Its source
(`AppDelegate.m`, tag 3.1.0) strips one leading backslash from every string option it reads, as its own help text
recommends. The spec also leaves open when the osascript fallback takes over (REQ-C-12), how the daemon learns
that terminal-notifier lost its permission (REQ-PO-6's third health case, D-T6-2), how "registered with
LaunchServices" is read (REQ-C-5, REQ-C-6), how long a fallback osascript may run (REQ-D-12), and where the
REQ-TS-3 shims live.

## Decision
- **Literal values.** Every text value (`-title`, `-subtitle`, `-message`, `-sound`, `-execute`) is passed with
  one leading backslash, so it arrives exactly as given whatever it starts with; `-group` / `-remove` carry the
  banner key, whose charset needs none. Verified on the operator's Mac: a title holding `$(…)`, back-ticks and
  quotes, a subtitle opening with `-execute`, and a multi-line body with AppleScript came back intact from `-list`,
  and nothing ran.
- **Message.** terminal-notifier posts nothing without `-message`, so a banner with no body sends its subtitle as
  the message (and no `-subtitle`); `-list` parsing mirrors it so the daemon's reconciliation compares like with
  like.
- **Mac delivery** (`notify.Mac`) is terminal-notifier while it is installed and allowed, else osascript. A post
  terminal-notifier refuses for permission (exit 3) goes through osascript, and so does every post after it until
  the health check (`-diagnose`, at daemon start and every health pass) finds it authorised again; "not requested
  yet" keeps terminal-notifier, since posting is what asks. The check runs off the daemon's loop and its answer is
  applied on a later step (the loop scans every second), so a slow `-diagnose` never delays a banner. A
  terminal-notifier that gives no report is checked for 2.x (`-version`) and named as too old. `Mac` implements `notify.Checker`; the daemon posts
  its problem as the once-a-day `beckon.health` banner (closes D-T6-2).
- **Waits.** A post waits at most 2 s and is never killed (the permission prompt holds it until the operator
  answers); queries (`-list ALL`, `-remove`, `-diagnose`, `-version`) are killed at 10 s; a fallback osascript
  returns after 2 s and is killed at 10 s (REQ-D-12). Its text goes as argv after `--`, which osascript takes as the
  end of its own options (checked on the operator's Mac with a script that echoes `argv` and posts nothing).
- **Discovery** (REQ-F-8): `notifier.terminal_notifier_path` when set, else `$HOMEBREW_PREFIX/bin`,
  `/opt/homebrew/bin`, `/usr/local/bin`, then the app bundle in `~/Applications` and `/Applications`; only an
  absolute, executable file counts. The daemon discovers once at start.
- **Registration** is read from `lsregister -dump Bundle` (a `path:` line naming the bundle, streamed and stopped
  at the match: 3.5 s on the operator's Mac) and made with `lsregister -f <bundle>`, nothing else; the bundle is
  the one `-diagnose` names, else the one behind the binary. Uninstall leaves the registration (it is
  terminal-notifier's) and removes beckon's banners.
- **Shims** live in `internal/shim`, a test-only package: a named shell shim records each run's exact argv and
  the environment variables a test names, and answers per first argument (stdout, stderr, exit, a delay that
  holds no output open). notify, daemon, cmd and claudecode tests use it; T8 and T10 add their programs to it.

## Consequences
- Session text never changes terminal-notifier's behaviour and is shown verbatim; the price is a dependency on
  terminal-notifier's backslash rule, which 2.x and 3.x share and which the live check above re-verifies.
- While permission is refused, banners still appear (without click actions); the operator is told once a day,
  and `doctor` names the System Settings path.
- A terminal-notifier installed after the daemon started is used only after a daemon restart (`doctor` shows it).
- `internal/shim` is a new package beside T1's layout (ADR-001); it is imported only by tests.

## Alternatives considered
- Quoting or escaping per leading character: fragile against NSUserDefaults' parser; the one-backslash rule is
  terminal-notifier's own.
- Falling back to osascript on any post error: it would hide a broken terminal-notifier behind banners without
  click actions; only the permission refusal switches.
- `mdfind`/Spotlight or `lsappinfo` for registration: they do not read the LaunchServices database that
  `usernoted` validates against (note 14 F1).
- Per-package shim copies (attempt 1 had three): they drift; REQ-TS-3 names one harness.

## Revisit trigger
A terminal-notifier release that changes option parsing or the backslash rule, `-list`/`-diagnose` output, or exit
codes; macOS changing how notification permission is validated; or a fourth delivery adapter (T12, terminal-osc).

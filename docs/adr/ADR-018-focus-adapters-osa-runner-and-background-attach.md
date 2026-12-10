# ADR-018: Focus adapters, the AppleScript runner and injection-safety helper, and background attach

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T8
- **Requirement ids:** REQ-AR-12, REQ-B-3, REQ-CL-4, REQ-D-1, REQ-D-2, REQ-D-4, REQ-D-5, REQ-D-9, REQ-D-11, REQ-D-12, REQ-D-17, REQ-PR-3
- **Spec:** §7, §3.1 (REQ-AR-12), §3.5; manifest § Phase gates (T8 owns the AppleScript runner + injection-safety helper), invariants 2, 3, 7

## Context
T8 owns the AppleScript runner and the injection-safety helper that T9 (presence) and T10 (more terminals) build on,
and brings the operator to a session from a banner click. The spec fixes the adapters' targets and the degrade
ladder but not: how AppleScript gets its data and its timeout, how a background session's attach client is found,
how the attach command reaches the new tab's shell, where adapter failures are kept for `doctor`, or how
`notify --test`'s key (ADR-017) is resolved for a terminal with no session.

## Decision
- **`internal/osa`.** `Runner.Run(src, args…)` runs `/usr/bin/osascript -e <line>… -- <args>`: the program is
  static source; every session-derived value is an argument read through `on run argv` (REQ-AR-12). Every call is
  killed at `focus.applescript_timeout`, capped at 5 s (`MaxTimeout`, REQ-D-11/12); a kill is reported as -1712,
  and osascript's own "(-NNNN)" is parsed, so -1712 and -1743 reach `doctor`. `osa.Exec` is the same bounded,
  argv-only, absolute-path-only runner for the other programs focus calls (`open`, `ps`, `it2`, `plutil`).
- **The one shell line.** A new attach tab must type a command into the terminal's shell. `osa.CommandLine(argv)`
  single-quotes every word (POSIX `'\''` escaping, which sh, bash, zsh and fish all read literally), refuses a
  relative program (REQ-C-7), an empty word, control characters, backslashes (fish treats `\\` inside quotes
  specially) and `!` (csh history expands it inside quotes). The line itself reaches AppleScript as argv. The words are the agent's absolute program paths, the
  config dir and the job id, which the agent validates as `[A-Za-z0-9][A-Za-z0-9_-]{0,63}` — the same shape as
  REQ-AR-12's own click-command rule (quoted absolute path + a charset-checked token).
- **Adapters and the ladder (REQ-D-1).** `focus.Focuser.Focus` never fails: iTerm2 by the `ITERM_SESSION_ID` UUID,
  then by tty, via `it2 session focus <uuid>` when iTerm2 ≥ 3.7 ships `it2` (REQ-B-3), else one static AppleScript
  that reads each window's ids (or ttys) in one Apple event and selects window, tab and session; Terminal.app by
  tty (select the tab, raise the window, activate). Both address windows by `window id`, never by `item k of
  windows`, which selecting a window reorders; iTerm2 selects the window first (a session selected in a window
  behind does not raise it — both orders were run live). `TERM_PROGRAM` decides before an inherited
  `ITERM_SESSION_ID` (an editor or Terminal.app started from an iTerm2 shell is not that pane), and the id reaches
  argv only with a UUID's shape. A miss, a timeout or a refusal degrades to activating the
  application with `/usr/bin/open -b <bundle id>` (no AppleScript, so no Automation prompt; bounded by the 5 s cap,
  not `focus.applescript_timeout`), then to nothing.
  Unknown terminals (and tmux, Ghostty, WezTerm, kitty, editors until T10) activate the first application bundle
  above the session's process (the GUI ancestor, from `ps`), else nothing. Headless sessions have no target.
- **Background attach (REQ-D-4, REQ-D-9, REQ-D-8).** The hook env of a background session is ignored. The reuse
  check finds a running `claude [options] attach <job>` (or `claude-as <profile> attach <job>`, either possibly
  under an interpreter) process on a tty in the process table and focuses that tty with the adapter of the application hosting it. This is the evidence the
  registry's `unwatched` flip reflects (note 13 F2), read directly: a watched flag without a client (agent view's
  peek) has no tab to focus, and the flag can lag the client. Otherwise the agent's
  `AttachCommand(SessionRef)` argv — `claude-as <profile> attach <job>` for a `~/.claude-<name>` profile when
  claude-as is installed, else `/usr/bin/env CLAUDE_CONFIG_DIR=<dir> <claude> attach <job>` (for the default
  `~/.claude`, `/usr/bin/env -u CLAUDE_CONFIG_DIR …`, as the session itself ran) — opens in a new tab of
  the main terminal: iTerm2's current window (a new window when it has none), or a new Terminal.app window
  (Terminal opens tabs only through System Events keystrokes, which need an Accessibility grant). `SessionRef`
  gains an optional `job` field so the T1 seam carries the job id (additive, `omitempty`).
- **Main terminal (REQ-D-17).** `auto` counts the live interactive sessions per terminal (iTerm2, Terminal.app),
  else iTerm2 when installed, else Terminal.app; a configured terminal T8 cannot open tabs in (T10's) is activated.
- **The command (REQ-CL-4, REQ-D-5).** `focus` resolves `--banner` by the session's banner key, then by
  `TestBannerKey(<session key>)`, then — for a terminal with no session — by `test:tty:<tty>` / `test:pid:<pid>`
  over the process table (closes D-T7-2). A resolved session (a test banner's included: the operator is now
  there) is marked `seen` through the command channel — for an exited one that clears its banner in the daemon —
  and the clicked banner and the session's own are removed directly, so they go while the daemon is down too
  (invariant 2's focus exception). An exited or unknown session activates the main terminal. Exit 0 always.
- **`focus.json`.** Focus records the last focus and each terminal's last AppleScript result in
  `<state dir>/focus.json` (temp + rename). It is focus's own file, not daemon state; `doctor` reads it
  (`focus adapters`, `focus it2`, `focus automation <terminal>` with the System Settings path, `focus last`).

## Consequences
- A session the operator watches in agent view (registry watched, no `attach` client) gets an attach tab of its
  own on click; a second client is harmless.
- A click on iTerm2 3.6.5 costs one osascript call (live: 0.31–0.33 s end to end); the ladder means a refused
  Automation still brings the terminal forward, and `doctor` says why.
- The attach tab's shell runs the user's rc before the command; a shell whose rc never returns delays attach.
- `ps` is read only for background attach, tty-only test keys and the GUI-ancestor fallback, never for a
  session whose terminal identity names iTerm2 or Terminal.app.
- T9's presence queries and T10's adapters reuse `osa.Runner`, `osa.Exec` and `osa.CommandLine`.

## Alternatives considered
- Reading the registry's `unwatched` flag before searching for the client: an extra file read that cannot find
  the tab, and wrong when agent view, not a terminal, is the watcher.
- `create tab … command "<cmd>"` (iTerm2 runs the profile command itself): the tab closes when attach exits and the
  quoting rules are iTerm2's, not a shell's; `write text` into the default profile's shell was verified (note 13).
- Interpolating values into AppleScript source with escaping: forbidden by REQ-AR-12.
- System Events for Terminal.app tabs or for reading the frontmost process: needs Accessibility/Automation grants.

## Revisit trigger
iTerm2 3.7 on the operator's Mac (exercise the `it2` path live); Claude Code changing `claude attach`, the attach
client's command line or the background-session model; a terminal T10 adds that can open tabs; a report of a
shell that cannot run the quoted attach line.

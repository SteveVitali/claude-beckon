# 16_tmux-focus — Focusing a pane inside tmux

**Stream:** D
**Researched:** 2026-12-09
**Author:** devin (Phase 0, docs only: tmux isn't installed on the operator's machine)
**Ledger rows covered:** D4
**Confidence overall:** medium (manual page; not exercised)

### F1 — `switch-client -t <pane>` changes session, window and pane in one command

**Claim:** The tmux manual says `switch-client [-c target-client] [-t target-session]` "Switch[es] the current
session for client". "As a special case, -t may refer to a pane (a target that contains `:`, `.` or `%`), to
change session, window and pane." Formats expose `client_tty` ("Pseudo terminal of client"), `client_session`,
`client_activity`, `pane_id` (`#D`, "Unique pane ID") and `session_attached` / `session_attached_list`.
**Status:** VERIFIED (documentation); UNVERIFIED (not run)
**Evidence:** https://raw.githubusercontent.com/tmux/tmux/master/tmux.1 (`$OpenBSD: tmux.1,v 1.1215 2026/12/07`),
`switch-client` entry (line ~1737) and the formats table (lines ~7664–7878).
**Retrieved:** 2026-12-09T06:51Z (fetched between 06:47Z and 06:51:50Z; per-fetch stamps not captured)
**Implication for the spec:** The tmux adapter, given `$TMUX` (socket path, first field) and `$TMUX_PANE` (`%N`):
1. Run `tmux -S <socket> list-clients -F '#{client_tty} #{client_activity}'`.
2. Pick the most recently active client.
3. Run `switch-client -c <client_tty> -t %N`.
4. Hand `client_tty` to the outer terminal adapter (iTerm2, Terminal.app, Ghostty…) to focus the tab showing that
   client.

With no attached client there's nothing to focus, so fall back to the bg-style "attach": open a tab running
`tmux attach -t <session>` and then select the pane. The hook captures `TMUX`/`TMUX_PANE`; the claude tty is the
pane's pty, not the outer terminal's.
**Outline delta:** CONFIRMS plan §6.2 tmux row (mechanism named precisely).

### F2 — Inside tmux, Claude Code's OSC-based features need passthrough, and beckon's don't

**Claim:** Claude Code's docs say desktop notifications from inside tmux need `allow-passthrough`, and that its
OSC 7501 status reporting doesn't work inside tmux.
**Status:** VERIFIED (documentation)
**Evidence:** https://code.claude.com/docs/en/terminal-config ("Configure tmux", "See session status in your
terminal").
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** beckon's out-of-band notifier needs no tmux configuration, which is an advantage
for tmux users. `doctor` doesn't nag about passthrough.
**Outline delta:** EXTENDS plan §2.

## Open questions
1. Manual verification once tmux is available (build phase, capability matrix).

## Spec requirements emitted
- REQ-D-13 tmux adapter: `switch-client -c <most-recent client_tty> -t <TMUX_PANE>` on the session's socket, then
  focus the outer terminal by `client_tty`; with no client, open an attach tab.

# Capability matrix — terminals, focus and presence

REQ-TS-7: each terminal × {identity captured, focus granularity, timing}, plus iTerm2 3.6.5 and 3.7.x, background
attach, a claude-as profile and a notification click after sleep; and the spec §15.2 items. Every row says whether it
was **verified** on a real Mac (with its layer and evidence) or is **documented-only** (the mechanism comes from the
terminal's documentation; a `docs/tickets/DEFERRALS.md` row names what is owed). REQ-PR-9: an adapter still
unverified at release is shipped and listed as such here and in the README.

- Started by T10, 2026-12-10T11:37:09Z (`date -u`). Rows are added or re-stated by later tickets with a dated note;
  a row's status changes only with evidence.
- Verified on: macOS 14.4 (Darwin 23.4.0), Apple silicon, claude-beckon built from the T8–T10 branches.
- "Timing" is the click's or `focus` command's wall time until the target was in front, as measured.
- `claude-beckon doctor` shows the rows for the terminals installed on your Mac (`focus adapters`, `focus <terminal>`).

## Terminals and editors

| Terminal | Identity captured (hook env, REQ-CL-3) | Focus (adapter) | Granularity | Timing | Presence input (REQ-D-18) | Status |
|---|---|---|---|---|---|---|
| iTerm2 3.6.5 | `ITERM_SESSION_ID` (UUID), tty | AppleScript by session UUID, else tty (REQ-D-2), then app activate (`open -b`, v1.0.2) | pane | 0.31 s (`focus`); 0.24 s (banner click) | AppleScript current session (id, tty) | **verified**, live-executed: T8 run ledger E3; GATE-G1 evidence §3 (banner pressed by AXPress, not a human finger) |
| iTerm2 ≥ 3.7 | same | `it2 session focus <uuid>`, then app activate (REQ-B-3) | pane | — | same | documented-only: D-V110-1 (the operator's iTerm2 is 3.6.5) |
| Terminal.app | tty | AppleScript tab by tty, raise window (REQ-D-11), then app activate (`open -b`, v1.0.2) | tab | 0.33 s (`focus`); 0.34–0.51 s (banner click) | AppleScript selected tab's tty | **verified**, live-executed: T8 E3; GATE-G1 re-test 08:14–08:15Z by banner press (D-T8-1) |
| Ghostty ≥ 1.4 | `TERM_PROGRAM=ghostty`, tty | AppleScript `focus` on the terminal whose tty matches (REQ-D-3), then app activate (`open -b`, v1.0.2); < 1.4 (1.3's preview dictionary has no terminal tty, ADR-022), or a refused script: app activate | pane | — | AppleScript focused terminal of the front window (1.4+) | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-3 (not installed) |
| tmux (any outer terminal) | `TMUX` (socket), `TMUX_PANE` | the pane's tty must be the session's (an inherited `TMUX` routes to the session's own terminal instead); `switch-client -c <most recent client> -t %N` + `select-window`/`select-pane`, then the outer terminal by the client's tty (a `tmux -CC` control client: iTerm2 activated); no client: attach tab in the main terminal; any failure: the application above the session, else the main terminal (REQ-D-13, ADR-022) | pane (outer tab via iTerm2, Terminal.app, Ghostty; other outer terminals: app) | — | frontmost terminal's current tab tty = a client's tty, and that client's pane is the session's (by tty; by `TMUX_PANE` when the tty is unknown) | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-4 (not installed) |
| WezTerm | `TERM_PROGRAM=WezTerm`, `WEZTERM_PANE` | `wezterm cli --no-auto-start activate-pane --pane-id N`, then app activate (REQ-D-14); one WezTerm instance (beckon does not capture `WEZTERM_UNIX_SOCKET`, so a second instance's panes are not reached) | pane | — | frontmost (Launch Services) + `wezterm cli list-clients` focused pane | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-5 (not installed) |
| kitty | `KITTY_WINDOW_ID`, `KITTY_LISTEN_ON` | `kitten @ --to <unix socket> focus-window --match id:N`, then app activate; no socket: app activate, `doctor` gives the kitty.conf lines (REQ-D-15) | pane | — | frontmost (Launch Services) + `kitten @ ls` focused window | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-6 (not installed) |
| Zed | `TERM_PROGRAM=zed`, `ZED_TERM`, `__CFBundleIdentifier=dev.zed.Zed`, cwd | `zed <git work tree of cwd>` (REQ-D-16, ADR-022) | window (+ project) | 0.31–0.78 s (`focus`) | none: a Zed session is never taken as present (REQ-D-20) | **verified**, live-executed 2026-12-10: identity from a live session's hook capture; focus in T10 run ledger E4 |
| VS Code | `TERM_PROGRAM=vscode`, `__CFBundleIdentifier=com.microsoft.VSCode`, cwd | `code <git work tree of cwd>`, else app activate (REQ-D-16) | window | — | none | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-7 (not installed) |
| Cursor | `TERM_PROGRAM=vscode`, `__CFBundleIdentifier` = Cursor's | `cursor <git work tree of cwd>`, else app activate (REQ-D-16) | window | — | none | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-8 (not installed) |
| Warp | `TERM_PROGRAM=WarpTerminal` | app activate (no CLI that selects a tab) | app | — | none | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-9 (not installed) |
| any other terminal | tty, pid | the GUI ancestor application (PPID walk), else nothing (REQ-D-1) | app | — | none | engineered (`TestDegradeLadder`); the fallback, not an adapter: no other terminal was at hand |

## Sessions, profiles and clicks

| Item | Status |
|---|---|
| Background session attach (REQ-D-4, REQ-D-9): first click opens `claude attach <job>` in a new tab of the main terminal, the next reuses it | **verified**, live-executed: T8 E4 (Terminal.app: 0.91 s open, 0.27 s reuse); GATE-G1 §4 by banner press (iTerm2: 0.85 s, 0.40 s) |
| A claude-as profile: titles carry `[profile]`, and its interactive sessions focus like any other | **verified**, live-executed: GATE-G1 §1 and §3 (sessions on a claude-as profile) |
| A claude-as profile's background session: attach runs `claude-as <profile> attach <job>` | engineered (shim tests, T8); **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-11 |
| An attach tab when the main terminal is Ghostty, WezTerm or kitty | not supported: the main terminal is activated instead (engineered, `TestGhostty`); waived for v1 (ADR-032; D-T10-10 WONTFIX) |
| Notification click after sleep, and after reboot | documented-only: D-V110-3 (needs the operator's Mac to sleep and reboot) |
| Automation prompt, terminal-notifier → iTerm2 and → Terminal | **verified**, live-executed: GATE-G1 §3 (the first Terminal press met the prompt) and the 08:14–08:15Z re-test after it was allowed (D-T8-1) |
| Automation prompt, terminal-notifier → Ghostty | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-3 |
| Zed, WezTerm, kitty, VS Code, Cursor | their focus runs a CLI, not AppleScript: no Automation prompt |
| tmux | tmux itself is a CLI, but the outer terminal is focused by AppleScript: the prompt is that terminal's (iTerm2, Terminal, Ghostty rows) |

## Spec §15.2 items

| Item | Status |
|---|---|
| Ghostty 1.3 focus | 1.3 cannot be tty-keyed (its terminals have no `tty`; added in 1.4.0): gated at 1.4 (ADR-022); **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-3 |
| tmux `switch-client` with an outer terminal | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-4 |
| tmux: whether `switch-client -t %N` alone selects the pane | open: beckon runs `select-window` and `select-pane` after it in the same tmux call either way (ADR-022); D-V101-4 records the answer |
| WezTerm window raising | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-5 (beckon activates WezTerm after `activate-pane` either way) |
| kitty with a socket | **verified**, live-executed: `docs/build/reports/V110-live-checks.md` §D-V101-6 |
| `zed <dir>` focusing (rather than duplicating) an existing window | **verified**, live-executed 2026-12-10 (T10 E4): Zed 1.32 switches the window that has the project open to it, no new window. A subdirectory of an open project opens as a new project, so beckon opens the git work tree holding the session's cwd (ADR-022) |
| Terminal.app multi-tab selection | **verified**, live-executed: T8 E3, GATE-G1 re-test (D-T8-1) |
| A notification click after sleep and after reboot | documented-only: D-V110-3 |
| The Automation prompt for terminal-notifier → each terminal | iTerm2, Terminal: verified (GATE-G1 §3, D-T8-1); Ghostty: D-V101-3; the others use no AppleScript |
| Screen-lock detection | read-only probe verified on this Mac (T9: `TestIORegOnThisMac`, run ledger T9); suppression and seen with the operator at the screen: D-V101-2 |
| Terminal.app and Ghostty current-session queries (REQ-D-20) | Terminal.app: read-only probe verified (T9); Ghostty: D-V101-3 |

## Linux (tier-2, REQ-PL-2)

Added by T12, 2026-12-10T13:18:57Z (`date -u`). Linux focuses a pane through the terminal's own CLI and never raises
or activates a window (X11/Wayland window raising is a non-goal); every other case reaches nothing and says why in
`claude-beckon doctor` (`focus last`). Clicks arrive over D-Bus (`ActionInvoked` to the daemon) or through
`notify-send --action … --wait` in degraded mode (libnotify ≥ 0.7.10, and not confined by AppArmor's
`notify-send` profile, which Ubuntu 26.04 enforces: there degraded-mode banners are plain unless the local override
`doctor` prints is added). No presence input on Linux.

| Terminal | Identity captured | Focus (adapter) | Granularity | Status |
|---|---|---|---|---|
| tmux | `TMUX`, `TMUX_PANE` | as on macOS up to `switch-client -c <most recent client> -t %N` + selects; the client's terminal window is not raised; no client attached: nothing (`tmux attach` shows it) | pane (inside the client) | engineered: `TestFocusLinuxAdapters`, `TestFocusOnLinux`; GNOME check owed (D-V101-14) |
| WezTerm | `WEZTERM_PANE` | `wezterm cli --no-auto-start activate-pane --pane-id N` | pane | engineered: `TestFocusLinuxAdapters` |
| kitty | `KITTY_WINDOW_ID`, `KITTY_LISTEN_ON` (unix socket) | `kitten @ --to <socket> focus-window --match id:N` (kitty itself may raise its OS window) | window | engineered: `TestFocusLinuxAdapters` |
| any other terminal, a background or exited session | — | nothing | none | engineered: `TestFocusLinuxNone` |
| D-Bus notification server (GNOME Shell and others) | — | `Notify` with `replaces_id` per session, `default` action → `focus --banner <key>` | — | engineered against dbus-daemon + a stand-in server on Linux CI (`TestDBusSessionBus`, `TestNotifySendSessionBus` with the real libnotify); GNOME Shell itself: D-V101-14 |

## v1.0.0 scope check (REQ-PR-9)

Added by T13, 2026-12-10T17:14:25Z (`date -u`). REQ-PR-9 asks for the matrix filled for the operator's terminals: iTerm2 (3.6.5),
Terminal.app, Zed and background sessions are **verified** above, live-executed. Every other adapter ships as
built and stays documented-only here and in the README's "Platforms and terminals" table until its row in
`docs/tickets/DEFERRALS.md` is done: D-GA-1 (iTerm2 ≥ 3.7), D-GA-3…D-GA-9 (Ghostty, tmux, WezTerm, kitty,
VS Code, Cursor, Warp), D-GA-10 (a click after sleep or a restart), D-GA-11 (a claude-as profile's background
session), D-GA-12 (the menubar inside SwiftBar or xbar), D-GA-13 (`watch` over SSH),
D-GA-2 (presence with the operator at the screen) and, on Linux, D-GA-14 (the GNOME check; CAP.3 updated the rows above to name the current rows). Not supported in v1.0.0 (the application is activated
instead): an attach tab when the main terminal is Ghostty, WezTerm or kitty (D-T10-10).

Re-stated by DOC, 2026-12-10T21:30:19Z (`date -u`): at GATE-ACCEPT the operator kept every owed live leg owed,
due before the v1.0.1 tag, and the rows above now name the rows that carry them: D-T8-3 → D-GA-1, D-T9-4 → D-GA-2,
D-T10-1…D-T10-7 → D-GA-3…D-GA-9, D-T10-8 → D-GA-10, D-T10-9 → D-GA-11, D-T11-1 → D-GA-12, D-T11-2 → D-GA-13,
D-T12-3 → D-GA-14 (D-GA-15 carries their composed legs: REQ-PR-3's click timings, REQ-D-2, REQ-D-4 and REQ-TS-7). The attach tab for Ghostty, WezTerm or kitty
is waived for v1 (ADR-032; D-T10-10 WONTFIX). No row's status changed: no new evidence.

Re-stated at the v1.0.1 release, 2026-12-11T21:19:13Z (`date -u`): the operator released v1.0.1 without the owed live checks and kept
them owed, due before the v1.1.0 tag ("Keep owed, before v1.1.0 (Recommended)"). The rows above now name the rows that carry them:
D-GA-1…D-GA-15 → D-V101-1…D-V101-15, same order. No row's status changed: no new evidence.

Re-stated at the v1.0.2 release, 2026-12-14T19:17:47Z (`date -u`): a banner click for a session whose window sat on another Space
(another desktop, or a native full-screen window) selected the pane but left the operator on their Space, because
AppleScript's `activate` does not switch Spaces. After the script selects the pane, the iTerm2 (AppleScript),
Terminal.app and Ghostty adapters now also activate the application through LaunchServices (`open -b`), which
switches to the window's Space, as the `it2` path already did (PR #24; engineered: `TestITerm2ByUUID`,
`TestTerminalByTTY`, `TestGhostty`, `TestRaiseFailureKeepsLevel`). The verified rows' statuses and timings above are
from before this extra step. The owed live checks stay owed, D-V101-1…D-V101-15, due before the v1.1.0 tag.

## Agents (spec v1.2, A-10)

Added by AG.3, 2026-12-15T19:48:14Z (`date -u`). Verified on macOS 14.4 with a dev build of AG.3 and a sandbox daemon (its own
state dir, notifications off), driving sandboxed interactive sessions (Codex 0.171.0, GPT-5.6-Luna; Devin
3000.12.57, SWE-2.1 Medium). The decisions were read from the sandbox `events.log`. Evidence: `docs/build/runs/AG.3.md`.

| Agent · scenario | What beckon did | Status |
|---|---|---|
| Codex · background shell (`sleep 40`) outliving the turn | `background` (1 shell running) for 38 s, then "Finished · 44s · all background work done" | **verified**, live-executed |
| Codex · background subagent (`sleep 30`) | `background` until the subagent's work ended, then "Finished · 41s · all background work done" | **verified**, live-executed |
| Codex · approval prompt, denied | "Needs your permission · Bash" after the 2 s grace; the denial (`Interrupt`) went idle and removed the banner | **verified**, live-executed |
| Devin · background subagent | the turn stayed open until the continuation `Stop`, then "Finished · 15s · all background work done" | **verified**, live-executed |
| Devin · approval, then a background shell (`sleep 30`) | "Needs your permission · exec", removed on approval; `background` (1 shell running), then "Finished · 41s · all background work done" | **verified**, live-executed |
| Devin · `ask_user_question` | "Asked you a question · Pick a colour", removed on the answer; "Finished" with the reply | **verified**, live-executed |
| Devin running Claude Code's hooks (REQ-AG-6) | refused by the Claude Code adapter, nothing spooled | engineered (`TestClaudeCodeRefusesDevinsRun`) |
| Codex's `/hooks` trust step | `init` prints it; `doctor` warns until a Codex event has reached beckon | engineered (`TestHooksStepAgentNote`, `TestDoctorTrust`) |
| A click on a Codex or Devin banner | the same focus path as a Claude Code session in that terminal (the hook records the terminal identity) | engineered; the terminal rows above apply |

Re-stated at the v1.1.0 release, 2026-12-16T02:32:29Z (`date -u`): live checks of the owed rows ran on the operator's Mac with a
release-candidate build (`docs/build/reports/V110-live-checks.md`). Ghostty (focus, and presence after PR #32), tmux
(including the no-client attach; `switch-client -t %N` alone selects the pane on tmux 3.8a), WezTerm, kitty, VS Code,
Cursor (now installed as Grok Build.app), Warp, a claude-as profile's background attach and the SwiftBar menubar are
**verified** above, with clicks between 143 ms and 1.3 s. Presence in iTerm2 is verified: a session at the operator's
pane is marked seen with no banner, and a done banner is removed within 10 s of looking. Still owed, by the operator's
choice: iTerm2 ≥ 3.7's `it2` path (D-V110-1), the screen-lock leg (D-V110-2), a click after sleep and after reboot
(D-V110-3), `watch` over SSH (D-V110-4), the GNOME check (D-V110-5) and the composed it2 leg (D-V110-6).

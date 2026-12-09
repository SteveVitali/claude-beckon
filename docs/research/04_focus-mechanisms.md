# 04_focus-mechanisms — Bringing the user to the originating tab/pane

**Stream:** D
**Researched:** 2026-12-09
**Author:** devin (opening planning session)
**Ledger rows covered:** D1, D3; D2/D4–D8 seeded as open
**Confidence overall:** high for iTerm2 and Ghostty; the rest is open research

### F1 — iTerm2: select-by-identity via AppleScript works on 3.6.5 (slowly when iterating by tty)

**Claim:** AppleScript `select` on the window, tab and session whose `tty` matches the claude process's tty
focuses the exact pane on iTerm2 3.6.5. Iterating ~14 sessions by tty took 1.24 s end to end. The session's
`id` equals the UUID part of `$ITERM_SESSION_ID` (`w1t0p13:E3C0CE82-…` → `E3C0CE82-…`), which allows a direct
lookup instead of a scan.
**Status:** VERIFIED (local)
**Evidence:** Local `osascript` run ~05:18Z: matched `/dev/ttys023`, selected it, returned
`selected E3C0CE82-A799-49EF-977F-E3DE5CF6A9F7`, elapsed 1.244 s. A separate AppleScript listing of all sessions'
`tty`/`name` succeeded without any Automation prompt (claude-hibernate had used iTerm2 AppleScript on this
machine before).
**Retrieved:** 2026-12-09T05:18Z
**Implication for the spec:** The iTerm2 adapter keys on the `ITERM_SESSION_ID` UUID, with tty as fallback. It
uses `it2 session focus <uuid>` on ≥ 3.7, otherwise AppleScript, then `activate`. Time budget: < 1.5 s from click
to focus.
**Outline delta:** CONFIRMS brief Q2 for iTerm2.

### F2 — Ghostty ≥ 1.3 has AppleScript with `focus` and per-terminal `tty`/`pid`

**Claim:** Ghostty 1.3.0 (2026-03-09) added a preview AppleScript dictionary: application → windows → tabs →
terminals. A `terminal` has `id`, `name`, `working directory`, `pid` and `tty`, and there are `focus` (focus a
terminal, bring its window to the front), `activate window` and `select tab` commands. The dictionary is marked
"preview" and may change in 1.4. It can be disabled with `macos-applescript = false`.
**Status:** VERIFIED
**Evidence:** https://ghostty.org/docs/features/applescript; https://ghostty.org/docs/install/release-notes/1-3-0;
`gh api repos/ghostty-org/ghostty/contents/macos/Ghostty.sdef` (properties `tty` "TTY device path for this
terminal", `pid`; command `focus` "Focus a terminal, bringing its window to the front"); commit 1742aed.
**Retrieved:** 2026-12-09T05:15Z (approx.)
**Implication for the spec:** The Ghostty adapter does `focus (first terminal whose tty is "<tty>")` and
version-gates on ≥ 1.3, falling back to app activate. Because of the preview status, `doctor` must probe it at
runtime.
**Outline delta:** CORRECTS older prior art that says "Ghostty has no scriptable tab focus" (e.g.
syymza/claude-terminal-focus).

### F3 — Other terminals and contexts (to be researched; design assumptions only)

**Claim:** The candidate mechanisms below are design assumptions, not yet read or tested:
Terminal.app via AppleScript tab `tty` + `selected` + window `index`; tmux via `select-window`/`select-pane` on
`$TMUX_PANE` plus `switch-client`, then focusing the outer terminal that hosts the client tty; WezTerm via
`wezterm cli activate-pane --pane-id $WEZTERM_PANE`; kitty via `kitty @ focus-window --match id:$KITTY_WINDOW_ID`
(needs remote control); Zed/VS Code/Cursor at app/window level only (open the project window by cwd); Warp at app
level only; background sessions via a new tab running `claude attach <id>` under the right config dir.
**Status:** UNVERIFIED
**Evidence:** none fetched yet; listed so the ledger rows (D2, D4–D7) have concrete targets.
**Retrieved:** n/a
**Implication for the spec:** Every adapter degrades: exact pane → tab → window → app activate → no-op. Focus
never fails loudly from a notification click.
**Outline delta:** EXTENDS brief Q2 ("terminal-app-agnostic").

### F4 — The operator's live sessions are mostly iTerm2, with one in Zed and one headless

**Claim:** Of 13 live interactive claude processes, 11 descend from `iTermServer-3.6.5 → iTerm2`, one from
`zed` (pid 93286, `/dev/ttys018`) and one has no tty (pid 87970, `entrypoint: sdk-cli`, spawned by a bash build
driver). Several background sessions run under the Claude Code supervisor (`claude daemon run`,
`bg-pty-host`). No tmux is installed.
**Status:** VERIFIED (local)
**Evidence:** parent-chain walk with `ps -o ppid=,comm=` for each pid in the registries, ~05:12Z; `which tmux` → not
found.
**Retrieved:** 2026-12-09T05:12Z
**Implication for the spec:** Priority order for adapters: iTerm2 (must be excellent) → background-session attach →
Zed (app/window) → Terminal.app → Ghostty → tmux/WezTerm/kitty/VS Code. Headless sessions are excluded from
notifications by default (Q-12).
**Outline delta:** CONFIRMS brief ("possibly specifically for iTerm on Mac").

## Open questions
1. Terminal.app tab focus by tty (D2). 2. tmux, including focusing the outer terminal (D4). 3. WezTerm / kitty
   remote control availability (D5). 4. Zed: can a specific terminal pane be focused, e.g. via `zed` CLI or an
   extension? (D6). 5. Background sessions: what is the best "focus" — new iTerm2 tab with `claude attach`, agent
   view, or `claude-as <profile> attach`? (D7, Q-16). 6. "Is the user looking at this session right now?":
   frontmost app + selected session tty + HID idle time, and what TCC/Automation prompts each needs (D8).

## Spec requirements emitted
- REQ-D-1 A focus adapter interface resolves a captured terminal identity to the most precise reachable target,
  degrading in steps; it never errors from a click.
- REQ-D-2 The iTerm2 adapter is first-class: UUID-keyed, `it2` on ≥ 3.7, AppleScript otherwise, < 1.5 s.
- REQ-D-3 The Ghostty adapter is version-gated (≥ 1.3) and tty-keyed.
- REQ-D-4 For background (supervisor) sessions, focus means "attach": open `claude attach <id>` under the
  session's config dir in the preferred terminal.
- REQ-D-5 Focus also marks the session "seen" and removes its pending notification.

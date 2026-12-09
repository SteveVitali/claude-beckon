# 02_native-terminal-status — Native per-tab status and notifications in terminals (OSC 7501, iTerm2 3.7)

**Stream:** B
**Researched:** 2026-12-09
**Author:** devin (opening planning session)
**Ledger rows covered:** B1, B2
**Confidence overall:** high

### F1 — OSC 7501 (Program Status Protocol) is a new cross-terminal standard, and Claude Code emits it

**Claim:** OSC 7501 lets a program report `state` ∈ {idle, working, blocked, done, error, clear}, with optional
`kind` (permission/question/auth), `progress`, `app`, `id` (per task) and base64 `msg`/`title`. Mitchell Hashimoto
wrote it (rev 0.4, 2026-10-10). Claude Code ≥ 2.1.295 emits it in interactive sessions (not inside tmux).
`CLAUDE_CODE_DISABLE_TERMINAL_TITLE=1` turns it off.
**Status:** VERIFIED
**Evidence:** https://control-codes.page/osc/program-status/ (spec summary, rev 0.4, author);
https://www.superlogical.com/rex/docs/build/program-status (spec); https://areweosc7501yet.com/ (adoption tracker:
iTerm2 shipped 3.7.5 on Oct 15); https://code.claude.com/docs/en/terminal-config ("See session status in your
terminal" — requires v2.1.295+, not inside tmux); https://code.claude.com/docs/en/env-vars
(`CLAUDE_CODE_DISABLE_TERMINAL_TITLE`). An issue on isontheline/pro.webssh.net #1786 lists Claude Code, Codex CLI,
OpenCode, etc. as emitters and iTerm2 ≥ 3.7.5, SwiftTerm, kitty (merged), zellij, Contour as terminals.
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** On supporting terminals, Claude Code's own reports already drive tab status. beckon's
semantics differ (F6 of note 01), so any in-tab status beckon writes would fight Claude Code's reports
("whichever wrote last" wins — F3). Treat in-tab status as an open design question (Q-11), not a v1 default.
**Outline delta:** EXTENDS brief Q3.

### F2 — iTerm2 3.7.x has first-party Claude Code status, a Cockpit and click-to-reveal notifications

**Claim:** iTerm2 3.7 adds Session Status (tab dot + subtitle; statuses waiting/done/error/working/background/
idle), a Session Status toolbelt tool (one window), a Cockpit (all windows), per-status-pattern "Notify" toggles,
an optional Claude Code Integration that installs `it2 handle-agent-hook` hooks (adding the `background` status and
last-message detail), and an `it2` CLI (`it2 session focus <id>`, `set-status`, `get-status`, `list --json`). As of
3.7, clicking a session's notification reveals that session.
**Status:** VERIFIED (documentation); behaviour not yet tested on this machine
**Evidence:** iTerm2 website source via GitHub API: `gnachman/iterm2-website`
`source/_includes/3.7/documentation-session-status.md`, `documentation-claude-code.md`, `documentation-utilities.md`
(iterm2.com itself returned HTTP 429/525 during this session). Release notes from search results:
`gnachman/iTerm2 docs/notes-3.7.txt` ("Clicking a notification from a session … now reveals that session").
`brew info --cask iterm2` → current 3.7.9.
**Retrieved:** 2026-12-09T05:00Z (approx.)
**Implication for the spec:** The operator runs 3.6.5 (`defaults read /Applications/iTerm.app/Contents/Info.plist
CFBundleShortVersionString`), so none of this is active today. The operator judged the native semantics
insufficient (see note 01 F6, and the Q-1 answer). beckon must still coexist with iTerm2's integration if the
operator upgrades: no duplicate notifications, no fighting over tab status. On 3.7+, `it2 session focus` is a
fast, supported focus path.
**Outline delta:** CORRECTS the assumption that "tailoring to iTerm" means building tab status from scratch; much
of it exists natively, but with semantics the operator rejects.

### F3 — In iTerm2, all status writers share one slot; last writer wins

**Claim:** "There are several ways to set a session's status. They all write the same status, so whichever wrote
last is what the tab shows." Pressing a key turns `done`/`error` into `idle`.
**Status:** VERIFIED
**Evidence:** `documentation-session-status.md` (as F2).
**Retrieved:** 2026-12-09T05:00Z (approx.)
**Implication for the spec:** If beckon writes tab status (`it2 set-status` from the daemon), Claude Code's own
OSC 7501 reports will overwrite it on each state change unless the operator disables them with
`CLAUDE_CODE_DISABLE_TERMINAL_TITLE=1`, which also disables auto titles. This is a real trade-off for the operator
(Q-11).
**Outline delta:** EXTENDS brief Q3.

## Open questions
1. Does iTerm2 3.7's per-pattern Notify fire for a session in a background tab of the frontmost window? (only
   matters if the operator upgrades and keeps it on)
2. Does Ghostty implement OSC 7501 display yet (its parser exists in `src/terminal/osc/parsers/program_status.zig`)?
   Which Ghostty version? (ledger B2 follow-up)

## Spec requirements emitted
- REQ-B-1 beckon does not rely on any terminal's native status display for correctness; native status is an
  optional, additive surface.
- REQ-B-2 `doctor` reports terminal version and native-status capability (iTerm2 ≥ 3.7.5 / OSC 7501 / iTerm2
  integration hook present) and warns about duplicate notification sources.
- REQ-B-3 On iTerm2 ≥ 3.7, the focus adapter prefers `it2 session focus <uuid>` when `it2` is present.

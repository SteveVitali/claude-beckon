# 05_prior-art — Existing Claude Code notifier / focus tools

**Stream:** E
**Researched:** 2026-12-09
**Author:** devin (opening planning session)
**Ledger rows covered:** E1
**Confidence overall:** medium (READMEs from search results; none installed or tested)

### F1 — The "notify + click-to-focus" niche is crowded with small hook scripts

**Claim:** At least ten public projects wire `Stop`/`Notification` hooks to a macOS banner with click-to-focus:
pramirez140/claude-code-mac-notifications (Haiku-summarised banners; tty-matched focus for Terminal/iTerm2),
himanshusaleria/claude-code-cli-notify (osascript; iTerm tab focus), syymza/claude-terminal-focus
(terminal-notifier; iTerm2/Terminal by tty; VS Code/Cursor via a companion extension; says Ghostty has no
scriptable focus), filiphric/claude-code-notify (terminal-notifier; app-level focus), prabhavagrawal7/claude-ping
(cross-platform; PPID walk to the GUI app), timon-strauss/notification-plugin (suppresses when the exact tab is
frontmost; Terminal.app tab ids), roymacdonald/iterm-attention (blinks the pane background), harnguyen/
claude-code-notify, thejustinwalsh/claude-ghostty-notify, alielzei/recall. The cmux terminal ships its own
`claude-hook` integration.
**Status:** PARTIALLY VERIFIED (search-result README excerpts only)
**Evidence:** web search "claude code notification hook macOS click to focus terminal tab github" (10 results),
2026-12-09.
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** beckon must justify itself on what none of them do together: (a) a real state model
(shell/subagent/background-aware: note 01 F6); (b) many-session scale — per-session replace, coalescing,
escalation, mute/snooze; (c) all session kinds: interactive, background/supervisor, claude-as profiles; (d) a
cross-terminal status view; (e) family-grade install/doctor/uninstall. One-off hook scripts don't attempt (a)–(c).
**Outline delta:** EXTENDS brief.

### F2 — Prior art confirms three techniques worth reusing

**Claim:** (1) Capture the claude tty at hook time and match it via AppleScript on click (several projects).
(2) Walk the PPID chain to find the GUI terminal app, which works without hard-coding terminal names
(claude-ping). (3) Skip the notification when the exact tab is frontmost (notification-plugin).
**Status:** PARTIALLY VERIFIED (README claims; untested)
**Evidence:** as F1.
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** Fold all three into the focus and suppression design (REQ-D-1, D8). Avoid
LLM-summarised banners: they add a network/model call per turn and break the family's "no network at runtime"
promise (claude-readout README).
**Outline delta:** CONFIRMS.

## Open questions
1. Is any existing tool close enough to contribute to instead of building? (Unlikely given F1; record the
   decision in the plan.)

## Spec requirements emitted
- REQ-E-1 The README has an honest "Alternatives" section (as claude-as and claude-readout do), naming iTerm2
  3.7's native status and the leading hook scripts.
- REQ-E-2 No network access at runtime: no LLM summaries; banner text comes from local data
  (`last_assistant_message` snippet, session name, cwd/branch, durations).

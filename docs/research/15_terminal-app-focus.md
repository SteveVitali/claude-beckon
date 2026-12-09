# 15_terminal-app-focus — Focusing a Terminal.app tab by tty

**Stream:** D
**Researched:** 2026-12-09
**Author:** devin (Phase 0 spike; operator approved the Automation prompt)
**Ledger rows covered:** D2
**Confidence overall:** high

### F1 — AppleScript can find a Terminal tab by tty, select it, raise its window and activate, in about 0.74 s

**Claim:** `do script "…"` opened a Terminal window whose tab reported `tty /dev/ttys031`. With iTerm2 frontmost,
an AppleScript loop over `windows`/`tabs` matching `tty of t is "/dev/ttys031"`, then `set selected of t to true`,
`set index of w to 1`, `activate`, made Terminal frontmost with that tab selected (`tty of selected tab of front
window` → `/dev/ttys031`). It took 0.741 s with 3 windows. The first AppleScript to Terminal from iTerm2 raised the
Automation prompt, and the call timed out (-1712) until the operator allowed it.
**Status:** VERIFIED (local, macOS 14.4)
**Evidence:** command outputs ~06:33–06:35Z; operator answer "Allowed it".
**Retrieved:** 2026-12-09T06:35Z
**Implication for the spec:** The Terminal.app adapter is tty-keyed (Terminal exposes no per-tab env id like
iTerm2's). Its first use from each controlling app (terminal-notifier for clicks, the daemon for "seen" checks)
raises an Automation prompt, and an unanswered prompt blocks the AppleScript until timeout. So `focus` runs
AppleScript with a short timeout, and `notify --test` / `doctor` pre-flight the prompts.
**Outline delta:** CONFIRMS plan §6.2 (Terminal.app row → verified).

## Open questions
1. Several tabs in one Terminal window (tabs require `⌘T` via System Events, which wasn't exercised): confirm
   `selected` switches tabs within a window.

## Spec requirements emitted
- REQ-D-11 The Terminal.app adapter matches tabs by tty, selects the tab, raises the window and activates, with an
  AppleScript timeout ≤ 5 s.
- REQ-D-12 Every AppleScript-based adapter runs with a timeout. A -1712 timeout or -1743 not-authorised result is
  reported to `doctor`'s next run and degrades to app-activate.

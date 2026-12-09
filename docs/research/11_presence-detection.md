# 11_presence-detection — Is the operator looking at this session right now?

**Stream:** D
**Researched:** 2026-12-09
**Author:** devin (Phase 0 spike)
**Ledger rows covered:** D8
**Confidence overall:** medium

### F1 — iTerm2 can answer "frontmost?" and "current session" over AppleScript, slowly

**Claim:** `tell application "iTerm2" to frontmost` answered in about 97 ms. `id of current session of current
window` and `tty of current session of current window` took about 600–640 ms each, with no new permission prompt
(this process already controls iTerm2).
**Status:** VERIFIED (local, 3.6.5)
**Evidence:** timing harness ~06:16Z: `frontmost` → `false` (97 ms); current session id
`3CE33816-…` (638 ms); tty `/dev/ttys004` (599 ms).
**Retrieved:** 2026-12-09T06:16Z
**Implication for the spec:** Suppression checks run once, at the moment a banner would post, not as a
continuous poll. They're cheap if iTerm2 isn't frontmost (one ~100 ms query); otherwise one current-session query.
"Seen" tracking runs only for sessions in `done`/`blocked`, every ~5 s while iTerm2 is frontmost. A later
optimisation is iTerm2's Python API focus monitor: the operator already has a venv with the `iterm2` module from
claude-hibernate (`~/.local/share/claude-hibernate/venv`).
**Outline delta:** EXTENDS plan §4 ("Seen").

### F2 — HID idle time is cheap and permission-free; `lsappinfo` returned nothing from this context

**Claim:** `ioreg -c IOHIDSystem` gave `HIDIdleTime` (e.g. 115.7 s) in about 57 ms. `lsappinfo info -only bundleid
$(lsappinfo front)` returned empty output from this non-GUI-attached process, so it isn't a reliable frontmost
source.
**Status:** VERIFIED (local)
**Evidence:** timing harness ~06:16Z.
**Retrieved:** 2026-12-09T06:16Z
**Implication for the spec:** "Operator active" = HID idle < 60 s, read natively in Go via IOKit (no subprocess),
with ioreg as fallback. Frontmost app comes from each terminal adapter's own AppleScript `frontmost`, or natively
from NSWorkspace through the Objective-C runtime (purego, no cgo) as a later optimisation.
**Outline delta:** EXTENDS plan §4.

## Open questions
1. Screen-lock detection: `CGSSessionScreenIsLocked` was absent while unlocked. Confirm it appears when locked;
   a locked screen means "away", so never suppress.
2. Terminal.app / Ghostty equivalents of "current session" (D2, D3 follow-up).

## Spec requirements emitted
- REQ-D-6 Suppression is evaluated once at post time: skip only if the host terminal is frontmost, its current
  session is this session, the operator is active (HID idle < 60 s) and the screen is unlocked.
- REQ-D-7 "Seen" tracking polls only for sessions in `done`/`blocked`, only while their terminal is frontmost,
  at ≥ 5 s intervals.

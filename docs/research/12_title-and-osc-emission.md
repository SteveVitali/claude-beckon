# 12_title-and-osc-emission — What Claude Code writes to the terminal

**Stream:** A
**Researched:** 2026-12-09
**Author:** devin (Phase 0 spike)
**Ledger rows covered:** A8
**Confidence overall:** high for 2.1.340 in a non-OSC-7501 pty

### F1 — Claude Code probes for OSC 7501, then falls back to glyph-prefixed titles

**Claim:** The raw tty stream of the interactive run (`script -q`) contained one `OSC 7501 ; ?` support query and
one `OSC 11 ; ?` background query. With no reply it emitted no 7501 reports, and set the title (OSC 0) 79 times,
cycling `◐`/`◑` while working and `✳` when the turn ended, e.g. `◐ Exact word reply` → `✳ Exact word reply`. The
title text is the generated session title.
**Status:** VERIFIED
**Evidence:** `/private/tmp/beckon-spike/runs/I1-interactive/tty.raw` (not committed), parsed ~06:11Z: OSC counts
`{'0': 79, '9': 3, '8': 8, '11': 1, '7501': 1}`.
**Retrieved:** 2026-12-09T06:11Z
**Implication for the spec:** Title glyphs carry only two states, working and not-working. `✳` covers idle, done,
waiting and background-shell alike. beckon never derives state from titles.
**Outline delta:** CONFIRMS note 01 F6 and explains it.

### F2 — The built-in channel emitted OSC 9 notifications in the pty

**Claim:** With `TERM_PROGRAM=iTerm.app` inherited, the default `auto` channel emitted OSC 9 "Claude needs your
permission" twice (permission + AskUserQuestion) and "Claude is waiting for your input" (idle_prompt). Those are
the alerts that, per Q-10, stay on.
**Status:** VERIFIED
**Evidence:** same tty.raw parse (`('9', 'Claude needs your permission')` ×2, `('9', 'Claude is waiting for your input')`).
**Retrieved:** 2026-12-09T06:11Z
**Implication for the spec:** The overlap described in plan §5 is real but bounded. These alerts arrive about 6 s
or 60 s after the events, and only when iTerm2 has escape-sequence alerts on. `doctor` can read that iTerm2 profile
setting to tell the operator whether they'll see duplicates.
**Outline delta:** CONFIRMS plan §5 (Q-10 handling).

## Spec requirements emitted
- REQ-A-26 Title strings and glyphs are never a state source; they're only displayed (as the session name hint).

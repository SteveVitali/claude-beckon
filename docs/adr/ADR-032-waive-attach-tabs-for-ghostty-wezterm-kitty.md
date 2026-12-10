# ADR-032: Waive REQ-D-17's attach tabs for Ghostty, WezTerm and kitty in v1 (R-1)

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** GATE-ACCEPT (orchestrator records the operator's waiver); obligation D-T10-10
- **Requirement ids:** REQ-D-17
- **Spec:** §7 (REQ-D-17)

## Context
REQ-D-17 lets `attach_terminal` name the terminal that opens attach tabs for background sessions, and `auto` pick
the terminal that hosts most live sessions. As built (T10, ADR-022), `attach_terminal` accepts ghostty, wezterm and
kitty, but no attach-tab mechanism exists for them: focus activates the app instead. `auto` counts only iTerm2 and
Terminal.app sessions. CAP.1 judged REQ-D-17 PARTIAL. CAP.3 carried it as waiver request R-1
(`docs/build/CAPSTONE_CLOSURE.md` §3(c)), and D-T10-10 owed it.

## Decision
Waived for v1 by the operator at GATE-ACCEPT: "Waive for v1 (Recommended)" (CLI question tool, GATE DECISIONS
2026-12-10T21:17:22Z). The question read: "when the attach terminal is set to Ghostty, WezTerm or kitty, beckon can't open an attach
tab, so it just brings that app to the front. And `auto` only considers iTerm2 and Terminal.app sessions. Should
these be waived for v1?" REQ-D-17's verdict becomes WAIVED(ADR-032), never MET. D-T10-10 is closed WONTFIX (waived).

## Consequences
- A user with `attach_terminal = "ghostty" | "wezterm" | "kitty"` gets that app activated on a background session's
  click, not a tab running `claude attach`. `docs/CAPABILITIES.md` and doctor already say so.
- `auto` may choose iTerm2 or Terminal.app even where most sessions run in Ghostty, WezTerm or kitty.

## Alternatives considered
- Schedule it for a later release as owed work: not chosen.
- Remove the three values from `attach_terminal`: rejected, because activating the app is still the better fallback.

## Revisit trigger
A user request for attach tabs in Ghostty, WezTerm or kitty, or one of them gaining a scriptable "new tab running a
command" interface (Ghostty AppleScript, `wezterm cli spawn`, kitty remote control without listen-on setup).

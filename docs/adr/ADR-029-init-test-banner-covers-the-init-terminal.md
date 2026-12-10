# ADR-029: init's step-6 test banner targets the terminal running init; per-terminal Automation is doctor's

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** CAP.3
- **Requirement ids:** REQ-CL-7 (step 6), REQ-D-12
- **Spec:** §11.1, §7

## Context
REQ-CL-7 step 6 asks init to post a test banner as a pre-flight of the terminals hosting live sessions, so that
macOS asks for each terminal's Automation permission before a real banner needs it. init posts one
`notify --test` banner for the session or terminal that runs init (`cmd/claude-beckon/notify.go`, `testBanner`).
It does not post one per terminal. CAP.1 graded REQ-CL-7 PARTIAL and routed it to "accept as deviation (CAP.3
writes the ADR)".

## Decision
Accept the deviation. REQ-CL-7 is MET-DIFFERENTLY. The step-6 banner covers the terminal running init. Every
other terminal is covered by doctor's per-terminal `focus automation <terminal>` rows (REQ-D-12,
`internal/focus/doctor.go`). Each row reports one of:
- no AppleScript call recorded yet;
- refused (-1743), with the System Settings path;
- waiting for an answer to the prompt.

The first click on a banner from another terminal raises macOS's own prompt, and doctor shows any refusal.

## Consequences
- An operator with sessions in two terminals sees one test banner at init. The second terminal's Automation
  prompt appears at the first click on that terminal's banner, not at init.
- The spec text needs amending to match (D-CAP.1-1; the draft is in `docs/build/CAPSTONE_CLOSURE.md`).

## Alternatives considered
- **One banner per live terminal at init.** One click per terminal at install time is noisy. Sessions also come
  and go, so the set is stale by the next day. Automation is granted per app pair (terminal-notifier → terminal),
  not per session.
- **Ask for Automation with a scripted `tell application` at init.** This raises a prompt without a banner, but
  init runs non-interactively under `--yes` and in CI, where a prompt would block.

## Revisit trigger
- macOS starts granting Automation per process rather than per app pair.
- Operators report missing first-click focus in a terminal that init did not cover.

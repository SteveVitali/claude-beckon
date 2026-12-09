# GATE-G1 — MVP dogfood (M1–M3 done; before any M4 ticket)

- **Kind:** gate · **Phase:** M3
- **Readout:** `docs/build/readouts/GATE-G1.md` (from `templates/READOUT.md`)

> **Milestone gate — NOT an `implement-spec` input.** The chain STOPS here until the operator
> dispositions the readout. Never guessed past. An operator or authorized human record supplies
> the decision; an agent must not sign or assume silence is approval.

## Criterion (verbatim from the spec)
§16 REQ-PR-8: "**MVP (operator dogfood)** = milestones M1–M3. It must run on the operator's machine before any further milestone starts. It isn't tagged publicly." M3 exit criterion (§16 table): "**MVP**: on the operator's machine, a banner within 3 s of `Stop` / `PermissionRequest`, and a click lands on the exact tab".

## Pre-registered thresholds
- needs-input banner ≤ 3 s after `PermissionRequest` (REQ-PR-1), measured on the operator's machine
- finished banner ≤ 3 s after a qualifying `Stop` (REQ-PR-2)
- a click lands on the exact iTerm2 pane and Terminal.app tab within 1.5 s (REQ-PR-3)
- a drive-build-style background wait is shown as in progress, never waiting (REQ-PR-4)
- the operator has run beckon on their real sessions for at least one working day and says to continue

## DEFERRALS rule
This gate does not pass while any `OPEN` row in `DEFERRALS.md` scoped to M1–M3 remains (DEFERRALS rule 4).

## Disposition
Recorded only from the operator's own words, never ticked or signed by an agent: the readout appends a Signature block with the decision verbatim and flips its `Status:` line to PASSED | SKIPPED-BY-OPERATOR | NOT-PASSABLE (+ what would pass it); the same words, verbatim, go in `docs/build/LEDGER.md` GATE DECISIONS (`kind: decision`).

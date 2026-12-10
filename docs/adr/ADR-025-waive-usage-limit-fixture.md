# ADR-025: Waive the interactive usage-limit fixture (D-T9-3)

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** HUMAN-H1 boundary (orchestrator); obligation from T4 (D-T4-6) and T9 (D-T9-3)
- **Requirement ids:** §15.1 #10 (interactive usage-limit rejection fixture)
- **Spec:** §15.1

## Context
D-T4-6, deferred again as D-T9-3, owes a recorded fixture of an interactive turn that the server rejects at the
usage limit, plus the `quota_auto_resume_*` notifications. The only account at its limit (until 2026-12-15) is the
operator's own profile. Recording there would fire the operator's live hooks and write to the operator's session
history. A local stub's imitation of the limit response would be invented server behaviour, not a recording.
DEFERRALS rule 5 stops the chain for the operator's choice: a new trigger, a spec amendment, or a waiver by ADR.

## Decision
Waived by the operator: "Waive it (Recommended)" (CLI question tool, GATE DECISIONS 2026-12-10T16:58:18Z). D-T9-3 is closed
WONTFIX with this ADR as the reason. No session is run on the operator's limited profile.

## Consequences
- §15.1 #10 stands at the headless layer only: the S0/S0b headless rejection fixtures, TestRegistryIdleClosesOpenTurn
  (a rejected turn closed by the registry as ended-without-stop, no finished banner) and TestNotificationRows (quota
  notifications are info only).
- An interactive-only difference in how Claude Code reports the rejection would go unseen until a user meets it.
- The capstone counts this item as WAIVED, never as MET.

## Alternatives considered
- One sandbox session on the limited profile before 2026-12-15, then cleaned out of history: rejected by the operator.
  It touches live hooks and history.
- A new trigger (the next time any account hits its limit): not chosen.

## Revisit trigger
A user report of a missed or wrong notification at a usage limit, or a Claude Code release that changes how limit
rejections reach hooks or the session registry.

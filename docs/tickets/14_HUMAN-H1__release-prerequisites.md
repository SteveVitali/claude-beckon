# HUMAN-H1 — release prerequisites

- **Kind:** human · **Phase:** M7
- **Blocks:** T13
- **Owner:** operator (Steve Vitali)   **Scheduled:** trigger: T12 done
- **Withheld until done:** no public release, no tap formula, no public repo
- **Deferrals so far:** 0
- **Readout:** `docs/build/readouts/HUMAN-H1.md` (from `templates/READOUT.md`)

> **Operator work — NOT an `implement-spec` input.** These are actions only the operator can
> take. An operator or authorized human record supplies the decision; an agent must not sign or
> assume silence is approval. Code tickets may proceed past this row only by opening D-rows that
> cite it and name the claims they withhold.

## Checklist
- [ ] add the `HOMEBREW_TAP_TOKEN` secret to SteveVitali/claude-beckon (provided: yes/no recorded, never the value)
- [ ] decide whether the repo goes public at v1.0.0; if so, approve the scrub of planning docs that name other projects/sessions
- [ ] authorise tagging v1.0.0 (words recorded verbatim in GATE DECISIONS)

## Exit criterion
All three items are ticked with `date -u +%F` and an evidence pointer; the tag authorisation is quoted verbatim in GATE DECISIONS.

## DEFERRALS rule for tickets that run before this completes
A ticket that depends on this row but runs before it is ticked opens a `D-<TICKET>-<n>` row (kind `P`) in `DEFERRALS.md` — why deferred = "H1 pending · withholds: public release", unblocked by = "H1 · owner: operator · trigger: T12 done" — and reports "gate pending": never a failure, never a fabricated pass.

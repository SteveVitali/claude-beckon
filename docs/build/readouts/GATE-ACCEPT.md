# GATE-ACCEPT readout
Status: PASSED

> An operator or authorized human record supplies the decision; an agent must not sign or assume silence is
> approval.

## Criterion (verbatim)
The operator has reviewed the list for signature in `docs/build/CAPSTONE_CLOSURE.md` (from
CAP.3) — (a) accepted deviations, (b) scoped-out owed legs, (c) waivers requested — and signed
each row as accepted, or sent a row back to closure. A build of 13 tickets against
`docs/claude-beckon-spec.md` is not DONE while any proposed row is unsigned. A scoped acceptance authorizes
action; it never raises a verdict (`accepted_scope` set ⇒ verdict ≤ MET-ENGINEERED).

Pre-registered thresholds: Every row in the CAP.3 list for signature is signed (accepted) or returned to closure; no
proposed row is left unsigned; every waiver names an ADR quoting the operator.

## Evidence (per item: source, `date -u` of the read, layer reached)
- list for signature — docs/build/CAPSTONE_CLOSURE.md @4baf794 (sha256 5fbff058…) — read 2026-12-10T20:40:44Z — layer: public (build); fixture-verified (CAP.3 fixes, unreleased)
- coverage matrix — docs/build/COVERAGE_MATRIX.csv @4baf794 (sha256 d3b4d337…) — read 2026-12-10T20:40:44Z — layer: public
- CI stack — ci-boundary.sh --stack --no-wait — read 2026-12-10T20:40:44Z — not-applicable (no open chain PR)

<!-- agent-drafted:begin sha256=bd394dc8b687d7bca611affa282ac1e9b0d304d398e2df44aca6c5d795acbc2b -->
Orchestrator presentation of the list for signature (read 2026-12-10T20:40:44Z). This is context, not the decision; the operator's
per-row dispositions are recorded verbatim below at signing.

- **Source:** `docs/build/CAPSTONE_CLOSURE.md` sha256 5fbff058941a22371f2adb236d4ad3a806c64d8fc4a0d756e8c9a9194751eefc
  and `docs/build/COVERAGE_MATRIX.csv` sha256 d3b4d3372ab35de1a2aa56e1279afdfaad775fccc5f3f494342911319f342b9c
  (CAP.3, PR #19, merged into main as 4baf794 at 2026-12-10T20:40:06Z).
- **Sums:**
  - engineering closed = MET 123 + MET-DIFFERENTLY 8 + MET-ENGINEERED 17 = 148/150;
  - requirement satisfied = MET 123 + MET-DIFFERENTLY 8 = 131/150;
  - PARTIAL 1 (REQ-D-17), WAIVED 1 (REQ-TS-1, ADR-025), N/A 3.
- **Highest layer reached:** public (v1.0.0 release, tap formula, smoke run 48623638920). CAP.3's fixes are on main
  and unreleased (CHANGELOG [Unreleased]).
- **(a) Accepted deviations proposed (8):**
  - REQ-AR-2 (ADR-017);
  - REQ-PO-8 (ADR-021);
  - REQ-C-10 (ADR-024);
  - REQ-D-9 (ADR-018);
  - REQ-UI-2 (ADR-012);
  - REQ-CL-7 (ADR-029);
  - REQ-CL-10 (ADR-026);
  - REQ-F-9 (ADR-026 + ADR-027).
- **(b) Scoped-out owed legs (17 MET-ENGINEERED ids):**
  - D-T8-3, D-T9-4, D-T10-1…9, D-T11-1, D-T11-2, D-T12-3;
  - D-CAP.1-2, the composed legs over those rows;
  - each is owned by the operator and triggered at GATE-ACCEPT: do the leg, or accept it documented-only (REQ-PR-9).
- **(c) Waivers:** ADR-025, already granted. Requested: R-1, REQ-D-17 (D-T10-10): no attach tab for Ghostty, WezTerm
  or kitty, and `auto` counts only iTerm2 and Terminal.app.
- **D-CAP.1-1:** spec amendments A-1…A-8 drafted in CAPSTONE_CLOSURE §4, plus the optional A-9.
- **Also for the operator (ADR-030):** the hook timing gates keep their numbers, but now take the best of 3 runs (1 s
  ceiling) and the median of 3 rounds' p99. A borderline regression fails less often, and no test now measures the
  hook's drop rate under load.
- **Live reads:**
  - ci-boundary --stack --no-wait at 2026-12-10T20:40:44Z: "ci: not-applicable (chainTip: no open PR at chainTip
    stevenvitali/claude-beckon-capstone)". PR #19 merged; main CI at 4baf794 was in progress at this read.
  - Production probes P-REL, P-TAP, P-SMOKE and P-TAG at 2026-12-10T20:10:15–17Z, with sha256s, in
    CAPSTONE_CLOSURE §6 (under 24 h old).
- **Gate rule:** it cannot pass while D-CAP.1-1 and D-CAP.1-2 (capstone-scoped) stay OPEN (DEFERRALS rule 4).
<!-- agent-drafted:end -->

## Signature
Operator dispositions (verbatim, received 2026-12-10T21:17:22Z via the CLI question tool; one question per list, each naming the rows):
- (a) the 8 accepted deviations, REQ-AR-2, PO-8, C-10, D-9, UI-2, CL-7, CL-10 and F-9: "Accept all 8 (Recommended)". ACCEPTED.
- (b) the 17 MET-ENGINEERED owed legs: "Keep owed, due at v1.0.1 (Recommended)". ACCEPTED as scoped-out owed legs, carried by D-GA-1…15 (trigger: before the v1.0.1 tag). The verdicts stay MET-ENGINEERED.
- (c) waiver request R-1 (REQ-D-17): "Waive for v1 (Recommended)". WAIVED by ADR-032, which quotes these words.
- D-CAP.1-1 spec amendments: "Approve A-1…A-8 (Recommended)". Applied as spec v1.1 (2b4e437); D-CAP.1-1 DONE (df86719); A-9 not adopted.
- ADR-030 timing-gate statistic: "Accept (Recommended)". ACCEPTED.

GATE DECISIONS rows: 2026-12-10T21:17:22Z | GATE-ACCEPT (five rows)
Operator confirmation of agent-drafted text (verbatim, 2026-12-10T21:17:22Z): "Accept all 8 (Recommended)", given to a question that named this readout's sha256 prefix bd394dc8b687. It covers sha256:bd394dc8b687.
Pre-registered thresholds at 2026-12-10T21:23:33Z: every row in the list for signature is signed or returned (none returned); every waiver names an ADR quoting the operator (ADR-025, ADR-032); no OPEN capstone-scoped DEFERRALS row (D-CAP.1-1 DONE, D-CAP.1-2 superseded by D-GA-15).
Signed by: the operator. Recorded by claude-code/claude-opus-5-5[1m]/subagent (orchestrator), which does not sign.

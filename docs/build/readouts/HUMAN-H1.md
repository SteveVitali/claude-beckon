# HUMAN-H1 readout
Status: SIGNED

> An operator or authorized human record supplies the decision; an agent must not sign or assume silence is
> approval.

## Criterion (verbatim)
From `docs/tickets/14_HUMAN-H1__release-prerequisites.md`:
- [ ] add the `HOMEBREW_TAP_TOKEN` secret to SteveVitali/claude-beckon (provided: yes/no recorded, never the value)
- [ ] decide whether the repo goes public at v1.0.0; if so, approve the scrub of planning docs that name other projects/sessions
- [ ] authorise tagging v1.0.0 (words recorded verbatim in GATE DECISIONS)

Exit criterion: All three items are ticked with `date -u +%F` and an evidence pointer; the tag authorisation is quoted verbatim in GATE DECISIONS.

## Evidence (per item: source, `date -u` of the read, layer reached)
- item 1 (tap token) — LEDGER.md GATE DECISIONS 2026-12-10T08:53:15Z (decision; provided: yes) — read 2026-12-10T14:27:33Z — layer: human-completed (decision recorded)
- item 2 (visibility + scrub) — GATE DECISIONS 2026-12-10T08:34:53Z, 08:35:54Z; T8b PR #11 merged f332216; GitHub visibility=public — read 2026-12-10T14:27:33Z — layer: public
- item 3 (tag) — GATE DECISIONS 2026-12-10T08:34:53Z (pre-authorization, expires T13) — read 2026-12-10T14:27:33Z — layer: human-completed (conditional words recorded)

<!-- agent-drafted:begin sha256=da3025ec313a0f0f7e91a660995b13e8ff2ab2ae184e24ba3fa36e35ae3875cb -->
Orchestrator reading of where the three checklist items stand (read 2026-12-10T14:27:33Z). This is context, not the decision; the operator's verbatim words are in LEDGER.md GATE DECISIONS.

1. Item 1, the tap token: answered by the decision row 2026-12-10T08:53:15Z. Provided: yes, the machine's `gh` keyring credential, used in process memory only. No `HOMEBREW_TAP_TOKEN` repository secret is set, by design: a token with repo-wide scopes stays out of a public repo's Actions secrets. The checklist's literal action ("add the secret") is replaced by that decision, not done.
2. Item 2, visibility and scrub: answered by the rows 2026-12-10T08:34:53Z (the repo is already public) and 08:35:54Z ("Forward scrub + guard"). The scrub landed as T8b (PR #11, f332216). GitHub reads visibility=public at 2026-12-10T14:27:33Z.
3. Item 3, the tag: the pre-authorization row 2026-12-10T08:34:53Z, "Authorise, if all green". It expires at T13. Its voiding conditions as of 2026-12-10T14:27:33Z:
   - T9–T12 all landed CI-green: #12@a8d82f4, #13@73c724f, #14@0a187fc, #15@2be5c08, merged ac680ed, 0b5d553, 8167b80, 1ce76a8.
   - The token clause was superseded by the 08:53:15Z row.
   - No revocation has been received.
   - New facts since the pre-authorization that the operator has not yet seen (BM-GATE-09):
     - (a) T12's GNOME check is owed as D-T12-1, whose trigger is "T13 (before the first release that ships the Linux build)", and no Linux desktop is at hand;
     - (b) Ubuntu 26.04's AppArmor profile makes degraded-mode notify-send banners unclickable unless an override is set (OPEN FINDING, ADR-024).
<!-- agent-drafted:end -->

## Signature
Operator decision (verbatim, received 2026-12-10T16:58:18Z via the CLI question tool): "Yes, release (Recommended)" — the option read: "H1 is recorded as confirmed by you (covers sha256 da3025ec313a). T13 builds, tags v1.0.0, publishes the GitHub release and pushes the tap formula with your gh login, in memory only."; the question stated the two new facts (no GNOME desktop check yet; AppArmor blocks degraded-mode notify-send clicks on Ubuntu 26.04).
GATE DECISIONS row: 2026-12-10T16:58:18Z | HUMAN-H1 (with the 2026-12-10T08:34:53Z, 08:35:54Z and 08:53:15Z rows for items 1–3)
Operator confirmation of agent-drafted text (verbatim, 2026-12-10T16:58:18Z): "Yes, release (Recommended)" — covers sha256:da3025ec313a
Signed by: the operator. Recorded by claude-code/claude-opus-5-5[1m]/subagent (orchestrator), which does not sign.

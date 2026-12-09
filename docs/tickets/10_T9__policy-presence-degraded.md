# T9 — Full notification policy, presence and seen, degraded mode, sleep/wake

- **Sequence:** 10 of 19 · **Phase:** M4 · **Kind:** ticket
- **Tag:** v1.0
- **base_branch:** current checkout
- **Depends on:** GATE-G1
- **Run:** `implement-spec spec=docs/tickets/10_T9__policy-presence-degraded.md`
- **Gate status:** none
- **Live stage:** operator-gated: sandbox Claude Code sessions on the operator machine (claude --settings, /private/tmp), banners and focus actions announced first
- **Production mutations:** none
- **Size budget:** 1800 changed lines excl. generated/fixtures

## Goal
Complete the policy: banners at a turn end with background work, escalation, the storm guard, headless silence, mute and snooze, sounds, presence-based suppression and seen, degraded-mode posting from the hook, wake reconciliation, and the daemon resource budget.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §5 in full
- `docs/claude-beckon-spec.md` §7 REQ-D-6, D-7, D-18…D-20
- `docs/claude-beckon-spec.md` §3.3 REQ-AR-8, §3.5 REQ-AR-10
- `docs/claude-beckon-spec.md` §1.4 REQ-PR-5, REQ-PR-6
- `docs/research/11_presence-detection.md`
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. `background_stop` modes, escalation ladder, storm guard, headless silence, mute/snooze commands, sounds (REQ-PO-3, REQ-PO-4, REQ-PO-8, REQ-PO-9, REQ-PO-10, REQ-PO-12)
2. presence inputs (iTerm2 + Terminal.app current session, HID idle via IOKit, screen lock), suppression at post time, seen polling for done/blocked/error, conservative unknowns (REQ-D-6, REQ-D-7, REQ-D-18, REQ-D-19, REQ-D-20)
3. degraded mode in the hook (heartbeat check, direct post, adapter fallbacks) (REQ-AR-10, REQ-PR-5)
4. sleep/wake reconciliation through the storm guard (REQ-AR-8)
5. policy test suite with fake clock and notifier (REQ-TS-2)
6. resource budget measured with 30 synthetic sessions (REQ-PR-6)

## Out of scope
- presence for terminals other than iTerm2/Terminal.app (T10 implements this ticket's presence interface for its adapters)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] policy tests cover every bullet of REQ-TS-2 *(deterministic · layer: engineered)*
- [ ] with the daemon stopped, a sandbox `PermissionRequest` still posts a banner via the hook *(agentic · layer: live-executed)*
- [ ] 30 synthetic sessions: daemon averages < 1 % CPU and < 50 MB RSS over 10 min *(deterministic · layer: engineered)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-AR-8, REQ-AR-10, REQ-D-6, REQ-D-7, REQ-D-18, REQ-D-19, REQ-D-20, REQ-PO-3, REQ-PO-4, REQ-PO-8, REQ-PO-9, REQ-PO-10, REQ-PO-12, REQ-PR-5, REQ-PR-6, REQ-TS-2

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- Owns the presence-input interface (frontmost, current session, HID idle, lock); T10 adds implementations for its adapters.

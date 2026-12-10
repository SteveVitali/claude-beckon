# T10 — Ghostty, tmux, WezTerm, kitty and editor focus adapters; the capability matrix

- **Sequence:** 11 of 19 · **Phase:** M4 · **Kind:** ticket
- **Tag:** v1.0
- **base_branch:** current checkout
- **Depends on:** T9
- **Run:** `implement-spec spec=docs/tickets/11_T10__terminal-adapters-breadth.md`
- **Gate status:** none
- **Live stage:** operator-gated: sandbox Claude Code sessions on the operator machine (claude --settings, /private/tmp), banners and focus actions announced first
- **Production mutations:** none
- **Size budget:** 1300 changed lines excl. generated/fixtures

## Goal
Extend focus and presence to the rest of the terminal landscape, add their capability rows to `doctor`, and start `docs/CAPABILITIES.md` with every row's verification status.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §7 (table rows for Ghostty, tmux, WezTerm, kitty, editors)
- `docs/claude-beckon-spec.md` §15.2
- `docs/research/16_tmux-focus.md`, `17_wezterm-kitty-focus.md`, `18_editor-terminals.md`, `04_focus-mechanisms.md` F2
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. Ghostty adapter (≥ 1.3, tty-keyed) (REQ-D-3)
2. tmux adapter (`switch-client` + outer terminal; `select-pane` fallback if needed) (REQ-D-13)
3. WezTerm adapter (REQ-D-14)
4. kitty adapter + doctor guidance (REQ-D-15)
5. editor terminals at window level (REQ-D-16)
6. presence current-session queries for each new adapter, implementing T9's presence interface; doctor capability rows for each adapter
7. `docs/CAPABILITIES.md` matrix with verified / documented-only status per row (REQ-TS-7)

## Out of scope
- Linux-specific focus (T12)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] shim tests per adapter *(deterministic · layer: engineered)*
- [ ] each adapter available on the operator's machine is verified live and marked so in CAPABILITIES; the rest are marked documented-only with a DEFERRALS row *(agentic · layer: live-executed)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-D-3, REQ-D-13, REQ-D-14, REQ-D-15, REQ-D-16, REQ-TS-7

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- tmux and Ghostty may need installing on the operator's machine for live rows (operator consent first).

> Amended 2026-12-10: A-1, spec v1.1 (manifest § Spec amendments applied; operator approval, LEDGER GATE DECISIONS 2026-12-10T21:17:22Z): REQ-D-3 now gates Ghostty at ≥ 1.4 (terminals expose their tty from 1.4.0), not 1.3; §15.2 reads "Ghostty 1.4 focus" (ADR-022 §3). Item 1's "≥ 1.3" reads as ≥ 1.4.

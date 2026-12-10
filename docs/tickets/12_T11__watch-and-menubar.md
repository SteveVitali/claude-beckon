# T11 — `watch` TUI and the SwiftBar/xbar menubar plugin

- **Sequence:** 12 of 19 · **Phase:** M5 · **Kind:** ticket
- **Tag:** v1.0
- **base_branch:** current checkout
- **Depends on:** T10
- **Run:** `implement-spec spec=docs/tickets/12_T11__watch-and-menubar.md`
- **Gate status:** none
- **Live stage:** operator-gated: sandbox Claude Code sessions on the operator machine (claude --settings, /private/tmp), banners and focus actions announced first
- **Production mutations:** none
- **Size budget:** 1200 changed lines excl. generated/fixtures

## Goal
Add the live `watch` view and the `menubar install|uninstall` plugin generator, both reading `state.json` and writing only through the command channel.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §8.2, §8.4
- `docs/claude-beckon-spec.md` §8.1 (rows, legend)
- `docs/claude-beckon-spec.md` §3.1 REQ-AR-11
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. `watch` (keys per REQ-UI-4; refresh on state change; works over SSH) (REQ-UI-4)
2. `menubar install|uninstall` for SwiftBar/xbar, registered in init/uninstall and doctor (REQ-UI-6)

## Out of scope
- claude-readout segment docs (T13)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] TUI model tests for keys and rendering *(deterministic · layer: engineered)*
- [ ] the plugin renders counts and menu items from a fixture state and its items run `focus --banner` *(deterministic · layer: engineered)*
- [ ] on the operator's Mac, both usable (SwiftBar installed with operator consent) *(agentic · layer: live-executed)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-UI-4, REQ-UI-6

## Cross-cutting invariants
- `background` renders as in progress on both surfaces (spec REQ-PR-4, owned by T5).
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- A TUI library is a new dependency, so an ADR is required (T1 dependency policy).

> Amended 2026-12-10: A-2, spec v1.1 (manifest § Spec amendments applied; operator approval, LEDGER GATE DECISIONS 2026-12-10T21:17:22Z): REQ-UI-6's menubar items now run `claude-beckon focus --banner <banner key>`, not `focus --key`, and the §3.1 diagram matches; the CLI keeps `--key` (REQ-CL-4) (ADR-023 §6).

# T5 — `status`, `--json`, `--all`, `--line`, `--ascii`

- **Sequence:** 5 of 19 · **Phase:** M2 · **Kind:** ticket
- **Tag:** mvp
- **base_branch:** current checkout
- **Depends on:** T4
- **Run:** `implement-spec spec=docs/tickets/05_T5__status-cli.md live_verification=false`
- **Gate status:** none
- **Live stage:** offline-only
- **Production mutations:** none
- **Size budget:** 800 changed lines excl. generated/fixtures

## Goal
Render the state for humans and scripts: the status table, JSON, the one-line claude-readout segment, the shared legend and ordering, and a daemon-down fallback that computes state from the spool and registry.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §8.1, §8.3, §8.5
- `docs/claude-beckon-spec.md` §2.3 (states, presentation)
- `docs/claude-beckon-spec.md` §1.4 REQ-PR-4
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. legend, order and glyphs incl. ASCII fallbacks and `exited` (REQ-UI-1)
2. `status` table and `--all` (headless rows under attributed parents) and `--json` (schema 1) (REQ-UI-2)
3. daemon-down fallback with footer (REQ-UI-3)
4. `status --line` ≤ 10 ms from `state.json`, `line_when_idle` (REQ-UI-5)
5. `background` always worded as in progress on every surface (REQ-PR-4)
6. no reliance on native terminal status (REQ-B-1)

## Out of scope
- `watch` and menubar (T11)
- README text for the readout segment (T13)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] golden render tests for every state × ASCII/UTF-8 *(deterministic · layer: engineered)*
- [ ] the drive-build fixture renders `◐ … 1 shell` and never "waiting" *(deterministic · layer: fixture-verified)*
- [ ] `status --line` p99 ≤ 10 ms on a 30-session state file *(deterministic · layer: engineered)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-B-1, REQ-PR-4, REQ-UI-1, REQ-UI-2, REQ-UI-3, REQ-UI-5

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- (none)

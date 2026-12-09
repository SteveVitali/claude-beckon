# T4 — Session state engine, registry and agents reconciliation, state.json

- **Sequence:** 4 of 19 · **Phase:** M2 · **Kind:** ticket
- **Tag:** mvp
- **base_branch:** current checkout
- **Depends on:** T3
- **Run:** `implement-spec spec=docs/tickets/04_T4__state-engine.md live_verification=false`
- **Gate status:** none
- **Live stage:** offline-only
- **Production mutations:** none
- **Size budget:** 2600 changed lines excl. generated/fixtures

## Goal
Implement the §2 state model end to end: kind and profile classification, turns and episodes, every transition in REQ-ST-4 with the v0.2 refinements, the registry and `claude agents --json` pollers, liveness, the fold loop, and the `state.json` store, all proven against the Phase 0 golden traces.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §2 in full
- `docs/claude-beckon-spec.md` §3.2 (state.json), §3.3 REQ-AR-6, REQ-AR-13
- `docs/research/08_hook-event-traces.md`, `09_quiescence-signal.md`, `21_headless-attribution.md`
- `testdata/traces/` (all scenarios)
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. live-session key, kind and profile classification (REQ-A-16, REQ-ST-1, REQ-ST-2)
2. turns, episodes and the transition table, including blocked kinds, unblock matching, quiescence confirmation, registry-derived entry times and unknown `waitingFor` (REQ-ST-3, REQ-ST-4, REQ-ST-8, REQ-ST-9, REQ-ST-10, REQ-ST-11, REQ-A-3, REQ-A-13, REQ-A-14, REQ-A-15, REQ-A-19, REQ-A-20, REQ-A-21, REQ-A-22)
3. sources and precedence: hooks primary, registry poller by mtime with `statusUpdatedAt` precedence and liveness (`procStart`), `claude agents --json` per config dir, seeding before hooks, hook-less fallback, tolerant parsing, titles never a source (REQ-A-1, REQ-A-4, REQ-A-5, REQ-A-10, REQ-A-12, REQ-A-26, REQ-ST-5, REQ-ST-6, REQ-AR-13)
4. subagent accounting and best-effort headless attribution (REQ-A-11, REQ-A-17, REQ-A-27)
5. seen (engine side: prompt, click/focus command, presence command input) (REQ-ST-7)
6. fold loop over spool files in name order, bad files to `spool/bad/`; `internal/store` atomic `state.json` schema 1 with the secrets rule (REQ-AR-6, REQ-AR-3)
7. golden-trace tests over every `testdata/traces/` scenario, plus fixtures recorded with `tools/trace-capture` for at most 6 of the §15.1 scenarios, prioritised plan mode, `/resume`, compaction, background subagents, parallel tool calls, `/loop` (every scenario not recorded is a DEFERRALS row) (REQ-TS-1, REQ-A-18)

## Out of scope
- notifications and policy (T6, T9)
- presence polling (T9)
- rendering (T5)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] each golden trace yields the asserted state sequence, including I1 step I5 (`background` while the shell runs, `done` only after the `<task-notification>` turn) and I7 (interrupt closed by the registry with no finished event) *(deterministic · layer: fixture-verified)*
- [ ] a synthetic parallel-tool trace never clears a block on an unrelated completion (REQ-ST-9) *(deterministic · layer: fixture-verified)*
- [ ] a registry dir that is missing or holds unknown fields degrades to hooks-only and counts the degradation *(deterministic · layer: engineered)*
- [ ] `/clear` keeps the live-session key and rotates `session_id` *(deterministic · layer: fixture-verified)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-A-1, REQ-A-3, REQ-A-4, REQ-A-5, REQ-A-10, REQ-A-11, REQ-A-12, REQ-A-13, REQ-A-14, REQ-A-15, REQ-A-16, REQ-A-17, REQ-A-18, REQ-A-19, REQ-A-20, REQ-A-21, REQ-A-22, REQ-A-26, REQ-A-27, REQ-AR-3, REQ-AR-6, REQ-AR-13, REQ-ST-1, REQ-ST-2, REQ-ST-3, REQ-ST-4, REQ-ST-5, REQ-ST-6, REQ-ST-7, REQ-ST-8, REQ-ST-9, REQ-ST-10, REQ-ST-11, REQ-TS-1

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- Owns the canonical state vocabulary and the `state.json` schema (shared with T5, T6, T9, T11). Changing either later needs an ADR.
- The engine is pure (`internal/state`, with injected clock and sources); pollers live in `internal/agent/claudecode`.

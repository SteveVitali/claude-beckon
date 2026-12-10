# T2 — The hook hot path, the spool and the trace-capture tool

- **Sequence:** 2 of 19 · **Phase:** M1 · **Kind:** ticket
- **Tag:** mvp
- **base_branch:** current checkout
- **Depends on:** T1
- **Run:** `implement-spec spec=docs/tickets/02_T2__hook-and-spool.md live_verification=false`
- **Gate status:** none
- **Live stage:** offline-only
- **Production mutations:** none
- **Size budget:** 1400 changed lines excl. generated/fixtures

## Goal
Implement `claude-beckon hook`: it reads a Claude Code hook payload, enriches it with process and terminal identity from an env allowlist, writes one spool file atomically, and always exits 0 well inside its deadline. Also commit the Phase 0 trace-capture tool so fixtures can be recorded the same way later.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §3.2 (state dir, spool), §3.4
- `docs/claude-beckon-spec.md` §4.2 (hook behaviour)
- `docs/claude-beckon-spec.md` §2.1 REQ-ST-1 kind markers (recorded here, classified in T4)
- Appendix D
- `docs/research/10_hook-overhead-and-delivery.md`
- `testdata/traces/*/events.jsonl` (payload shapes)
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. `hook` subcommand: stdin ≤ 4 MiB, 50 ms internal deadline, no stdout/stderr, never touches `/dev/tty`, exit 0 on every path (REQ-A-2, REQ-A-23, REQ-CL-2)
2. enrichment: claude pid (`CLAUDE_PID`, else PPID), its start time and tty via sysctl (`internal/proc`), config dir, profile markers, the allowlisted terminal env, `cwd`; `last_assistant_message` truncated to 1 KB (REQ-CL-3, REQ-A-6, REQ-AR-4)
3. background sessions (`CLAUDE_JOB_DIR` set): terminal identity discarded (REQ-D-8)
4. `internal/spool`: one file per event `<unixnano>-<pid>.json`, temp + rename; reader API used by T4/T6 (REQ-A-25)
5. hook gate in CI: in-process work p99 ≤ 10 ms over a fixture corpus; never-fail matrix (malformed JSON, missing / read-only state dir, full disk simulated, 4 MiB payload) (REQ-A-24, REQ-TS-4)
6. `tools/trace-capture/`: capture hook (Go), registry sampler, `--settings` runner, sanitiser (env allowlist, home path rewrite, token scan); never edits a live `settings.json` (REQ-TS-6)

## Out of scope
- installing the hook into settings.json (T3)
- interpreting events (T4)
- degraded-mode posting from the hook (T9, REQ-AR-10)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] replaying every `testdata/traces/*/events.jsonl` payload through `hook` yields one well-formed spool file each, with the enrichment fields present and no env key outside the allowlist *(deterministic · layer: fixture-verified)*
- [ ] the never-fail matrix: every case exits 0 within 50 ms and prints nothing *(deterministic · layer: engineered)*
- [ ] hook gate p99 ≤ 10 ms in CI on macOS and Linux *(deterministic · layer: engineered)*
- [ ] the sanitiser rejects a fixture containing a token-shaped string *(deterministic · layer: engineered)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-A-2, REQ-A-6, REQ-A-23, REQ-A-24, REQ-A-25, REQ-AR-4, REQ-CL-2, REQ-CL-3, REQ-D-8, REQ-TS-4, REQ-TS-6

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- Owns the `internal/proc` API (pid, start time, tty, ancestry via sysctl), used by T4, T8 and T9.
- Owns the spool file schema (`{v:1, ts, agent, payload, enrich:{…}}`), which T4 and T6 consume; changing it later needs an ADR.
- Spike sources to port: `/private/tmp/beckon-spike/{capture.py,sampler.py,run.sh,hookstub/main.go}` on the operator's machine (scratch; re-confirm presence, otherwise rebuild from `docs/research/08_hook-event-traces.md` § Method and `docs/research/10_hook-overhead-and-delivery.md`).

> Amended 2026-12-10: A-8, spec v1.1 (manifest § Spec amendments applied; operator approval, LEDGER GATE DECISIONS 2026-12-10T21:17:22Z): the §3.2 state-dir table this ticket loads now names the degraded-mode child as an appender of `events.log` (appends only) and adds `focus.json` (writer `focus`). The ticket's own spool scope is unchanged.

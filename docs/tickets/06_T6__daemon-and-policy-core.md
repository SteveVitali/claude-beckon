# T6 — Daemon, command channel, service install and the policy core

- **Sequence:** 6 of 19 · **Phase:** M3 · **Kind:** ticket
- **Tag:** mvp
- **base_branch:** current checkout
- **Depends on:** T5
- **Run:** `implement-spec spec=docs/tickets/06_T6__daemon-and-policy-core.md live_verification=false`
- **Gate status:** none
- **Live stage:** offline-only
- **Production mutations:** none
- **Size budget:** 2400 changed lines excl. generated/fixtures

## Goal
Run the single-writer daemon under launchd: lock, heartbeat, seeding and spool replay, the command channel, config hot-reload and hook-health checks. Implement the core notification policy against a notifier interface, with an integration harness that drives the real hook into the real daemon.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §3 in full
- `docs/claude-beckon-spec.md` §5.1 (PO-1, PO-2, PO-5, PO-6), §5.2 (REQ-C-2, PO-7), §5.3
- `docs/claude-beckon-spec.md` §6 REQ-C-1 (interface only)
- `docs/claude-beckon-spec.md` §11.1 step 4
- `docs/claude-beckon-spec.md` §14 REQ-F-9
- `docs/claude-beckon-spec.md` §13 REQ-TS-5
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. `daemon run|start|stop|status`; single-writer rule; lock + heartbeat; start sequence (seed, replay, reconcile hook); spool inputs; command channel (REQ-AR-2, REQ-AR-5, REQ-AR-7, REQ-AR-11)
2. hook-health check every 10 min with a `beckon.health` banner (REQ-AR-9)
3. config hot-reload, last-good on invalid (REQ-CF-3)
4. LaunchAgent `com.claude-beckon.daemon` install/uninstall as an init step; detection of `homebrew.mxcl.claude-beckon`; refuse two daemons (REQ-F-9)
5. notifier interface + fake notifier; one replaceable banner per session keyed by banner key (REQ-C-1, REQ-C-2)
6. policy core: needs-input with grace, finished on confirmed quiescence and min-turn, turn error, unexpected exit / health, suppression bookkeeping, content and bg `needs` text, built-ins untouched (REQ-PO-1, REQ-PO-2, REQ-PO-5, REQ-PO-6, REQ-PO-7, REQ-PO-13, REQ-PO-14, REQ-D-10)
7. integration harness: a fake `claude` replays fixtures through the real hook into a real daemon in a throwaway HOME, asserting posts on the fake notifier (REQ-TS-5)

## Out of scope
- terminal-notifier adapter (T7)
- focus (T8)
- background-stop banners, escalation, storm, mute/snooze, presence, degraded mode, sleep/wake (T9)
- systemd unit (T12)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] integration: the I1 fixture produces exactly the expected banners (permission after grace; finished for qualifying episodes; none for the interrupted turn) on the fake notifier *(deterministic · layer: fixture-verified)*
- [ ] kill -9 of the daemon mid-episode, then restart: no event is lost and no duplicate banner posts *(deterministic · layer: engineered)*
- [ ] a second daemon refuses to start while one holds the lock, and `daemon status` reports both service labels (consumed by `doctor` in T7) *(deterministic · layer: engineered)*
- [ ] a command file (`seen`, `mute`) written while the daemon is down applies at restart *(deterministic · layer: engineered)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-AR-2, REQ-AR-5, REQ-AR-7, REQ-AR-9, REQ-AR-11, REQ-C-1, REQ-C-2, REQ-CF-3, REQ-D-10, REQ-F-9, REQ-PO-1, REQ-PO-2, REQ-PO-5, REQ-PO-6, REQ-PO-7, REQ-PO-13, REQ-PO-14, REQ-TS-5

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- Owns the timer/clock abstraction and the policy engine structure that T9 extends.
- Owns the command-file schema (REQ-AR-11), the notifier interface, and the banner key + click-command schema (`focus --banner <banner key>`, REQ-C-2/REQ-C-11/REQ-AR-12) that T7 emits and T8 parses.

> Amended 2026-12-10: A-4, spec v1.1 (manifest § Spec amendments applied; operator approval, LEDGER GATE DECISIONS 2026-12-10T21:17:22Z): REQ-F-9 now says the formula pins `homebrew.mxcl.claude-beckon` (macOS) and `homebrew.claude-beckon` (Linux, `homebrew.claude-beckon.service`) with the service `name` DSL, and on Linux init and doctor recognise any `*.claude-beckon.service` unit holding the daemon lock or that ran the last daemon (ADR-026, ADR-027). Step 4's "detection of `homebrew.mxcl.claude-beckon`" reads against that text.

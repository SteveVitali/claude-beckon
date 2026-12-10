# T7 — terminal-notifier delivery, notifier bootstrap, `notify --test` and `doctor`

- **Sequence:** 7 of 19 · **Phase:** M3 · **Kind:** ticket
- **Tag:** mvp
- **base_branch:** current checkout
- **Depends on:** T6
- **Run:** `implement-spec spec=docs/tickets/07_T7__terminal-notifier-and-doctor.md`
- **Gate status:** none
- **Live stage:** operator-gated: sandbox Claude Code sessions on the operator machine (claude --settings, /private/tmp), banners and focus actions announced first
- **Production mutations:** none
- **Size budget:** 1600 changed lines excl. generated/fixtures

## Goal
Deliver real macOS banners: the terminal-notifier adapter with injection-safe argv, the osascript fallback, LaunchServices registration and the permission bootstrap, `notify --test`, pending-banner reconciliation, and the `doctor` command with its core checks. Close the end-to-end latency acceptance criteria.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §6 in full
- `docs/claude-beckon-spec.md` §11.1 (REQ-C-5), §11.2
- `docs/claude-beckon-spec.md` §1.4 REQ-PR-1, REQ-PR-2
- `docs/research/14_terminal-notifier-spike.md`, `03_notification-delivery.md`
- `docs/claude-beckon-spec.md` §13 REQ-TS-3
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. terminal-notifier adapter: argv per REQ-C-11, click via absolute path, minimal-PATH safe, `-remove`, `-list` reconciliation on start, path auto-discovery (REQ-C-3, REQ-C-7, REQ-C-8, REQ-C-11, REQ-F-8)
2. osascript fallback (no click), stated by doctor (REQ-C-12)
3. bootstrap: LaunchServices registration when unregistered, then `notify --test`; registered as an init step (REQ-C-5)
4. `doctor [--json] [--fix]` with the core checks of REQ-CL-8 (versions, hooks per dir incl. overrides, daemon, notifier incl. `-diagnose`, other notification sources as information, spool health) (REQ-CL-8, REQ-C-4, REQ-C-6, REQ-B-2)
5. adapter shims harness (`terminal-notifier`, `osascript`, `lsregister`, `claude`, `claude-as`) asserting exact argv (REQ-TS-3)
6. end-to-end latency measured on macOS: needs-input and finished banners (REQ-PR-1, REQ-PR-2)

## Out of scope
- focus adapters (T8)
- Linux delivery (T12)
- the terminal capability rows in doctor (T10)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] shim test: a session name containing quotes, `$()`, newlines and AppleScript syntax produces argv with the text intact and nothing executed *(deterministic · layer: engineered)*
- [ ] on the operator's Mac, `notify --test` posts, and clicking it invokes the `focus --banner` argv (a stub that exits 0 at this point; end-to-end click → pane is verified in T8) *(agentic · layer: live-executed)*
- [ ] measured: needs-input ≤ 3 s after `PermissionRequest` and finished ≤ 3 s after a qualifying `Stop` in a sandbox session *(agentic · layer: live-executed)*
- [ ] `doctor --json` validates against a schema and `--fix` re-registers an unregistered bundle *(deterministic · layer: engineered)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-B-2, REQ-C-3, REQ-C-4, REQ-C-5, REQ-C-6, REQ-C-7, REQ-C-8, REQ-C-11, REQ-C-12, REQ-CL-8, REQ-F-8, REQ-PR-1, REQ-PR-2, REQ-TS-3

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- The live ACs use the operator's machine. Sandbox sessions only (`claude --settings`, `/private/tmp`); never the live `settings.json`.

> Amended 2026-12-10: A-7, spec v1.1 (manifest § Spec amendments applied; operator approval, LEDGER GATE DECISIONS 2026-12-10T21:17:22Z): REQ-CL-7 step 6 in §11.1 is now "Post one `notify --test` banner for the terminal running `init`. doctor reports each other terminal's Automation state (REQ-D-12)." (ADR-029). The REQ-C-5 bootstrap this ticket built is that step.

# T12 — Linux tier-2: D-Bus notifier, notify-send fallback, systemd unit

- **Sequence:** 13 of 19 · **Phase:** M6 · **Kind:** ticket
- **Tag:** v1.0
- **base_branch:** current checkout
- **Depends on:** T11
- **Run:** `implement-spec spec=docs/tickets/13_T12__linux-tier2.md`
- **Gate status:** none
- **Live stage:** none: Linux CI (`dbus-run-session`); the GNOME check is a deferred operator row
- **Production mutations:** none
- **Size budget:** 1300 changed lines excl. generated/fixtures

## Goal
Make beckon work on Linux at tier-2: native D-Bus notifications from the daemon with click-to-focus, a notify-send fallback, a systemd user service, and focus via tmux, kitty or WezTerm.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §12 REQ-PL-2
- `docs/claude-beckon-spec.md` §6 REQ-C-9, REQ-C-10
- `docs/research/19_linux-notifications.md`
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. D-Bus `Notify` with `replaces_id` per session, `ActionInvoked` → focus, `NotificationClosed` handling (REQ-C-9)
2. `notify-send` fallback (actions with libnotify ≥ 0.7.10) (REQ-C-10)
3. systemd `--user` unit as init/uninstall step; Linux focus via tmux/kitty/WezTerm (REQ-PL-2)
4. init/uninstall completeness audit: every artifact from T3/T6/T7/T11/T12 is installed by `init`, removed by `uninstall`, and checked by `doctor`; a throwaway-HOME round-trip test covers all of them (REQ-CL-7, REQ-CL-9)

## Out of scope
- X11/Wayland window raising (non-goal)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] Linux CI: D-Bus adapter tested against a session bus in CI (dbus-run-session) *(deterministic · layer: engineered)*
- [ ] one manual GNOME check by the operator, recorded *(agentic · layer: human-completed)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-C-10, REQ-C-9, REQ-CL-7, REQ-CL-9, REQ-PL-2

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- The GNOME check may run after merge as a DEFERRALS row owned by the operator.

> Amended 2026-12-10: A-3, A-4, A-7, spec v1.1 (manifest § Spec amendments applied; operator approval, LEDGER GATE DECISIONS 2026-12-10T21:17:22Z): REQ-C-10 and REQ-PL-2 add that an AppArmor-confined `notify-send` (Ubuntu ≥ 26.04) posts without actions while doctor prints the local override and the daemon's D-Bus client keeps actions (ADR-024 §4), so item 2 reads with that exception. REQ-F-9 adds Linux recognition of any `*.claude-beckon.service` unit that holds the daemon lock or ran the last daemon, and Appendix D gains `homebrew.claude-beckon.service` (ADR-026, ADR-027), for item 3's systemd step. REQ-CL-7 step 6 is now one `notify --test` banner for the terminal running `init`, with doctor reporting each other terminal's Automation state (ADR-029), for item 4's audit.

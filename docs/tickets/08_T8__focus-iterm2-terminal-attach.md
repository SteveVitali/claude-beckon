# T8 — `focus`: iTerm2, Terminal.app, background attach, and the AppleScript runner

- **Sequence:** 8 of 19 · **Phase:** M3 · **Kind:** ticket
- **Tag:** mvp
- **base_branch:** current checkout
- **Depends on:** T7
- **Run:** `implement-spec spec=docs/tickets/08_T8__focus-iterm2-terminal-attach.md`
- **Gate status:** none
- **Live stage:** operator-gated: sandbox Claude Code sessions on the operator machine (claude --settings, /private/tmp), banners and focus actions announced first
- **Production mutations:** none
- **Size budget:** 1500 changed lines excl. generated/fixtures

## Goal
Bring the operator to the session: the `focus` command, the degrade ladder, an AppleScript runner that has timeouts and passes data only as argv, the iTerm2 and Terminal.app adapters, background-session attach (reuse an attached tab, else open a new one), and the GUI-ancestor fallback. This ticket completes the MVP.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §7 in full
- `docs/claude-beckon-spec.md` §3.5 / REQ-AR-12
- `docs/claude-beckon-spec.md` §16 REQ-PR-8
- `docs/research/04_focus-mechanisms.md`, `13_background-session-attach.md`, `15_terminal-app-focus.md`
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. `focus (--banner|--key|--pid|NAME)` per REQ-CL-4: seen via command channel, banner removal, dropped-session fallback, exit 0 always (REQ-CL-4, REQ-D-1, REQ-D-5)
2. `internal/osa`: static AppleScript + `on run argv`, timeout ≤ 5 s, -1712 / -1743 recorded for doctor; injection-safety rule across all external calls (REQ-D-12, REQ-AR-12)
3. iTerm2 adapter (UUID-keyed; `it2 session focus` on ≥ 3.7 when present; AppleScript otherwise) (REQ-D-2, REQ-B-3)
4. Terminal.app adapter (tab by tty) (REQ-D-11)
5. background sessions: existing attach tab via registry `unwatched` + `claude attach <jobId>` process tty; else new tab in `focus.attach_terminal` running attach (via `claude-as <profile>` when applicable) (REQ-D-4, REQ-D-9, REQ-D-17)
6. `doctor` focus-adapter checks (adapters available, last -1712 / -1743 result, `it2` presence)
7. click → exact pane timing on the operator's terminals; MVP readiness (REQ-PR-3, REQ-PR-8: stamped here as engineered, satisfied at GATE-G1)

## Out of scope
- Ghostty, tmux, WezTerm, kitty, editors (T10)
- presence-based seen (T9)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] shim tests for each adapter's argv and the degrade ladder (no target → app activate → no-op), all exit 0 *(deterministic · layer: engineered)*
- [ ] on the operator's Mac: a banner click lands on the exact iTerm2 pane within 1.5 s, and on a Terminal.app tab *(agentic · layer: live-executed)*
- [ ] on the operator's Mac: a background sandbox session's banner opens an attach tab, and a second click focuses that same tab instead of opening another *(agentic · layer: live-executed)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-AR-12, REQ-B-3, REQ-CL-4, REQ-D-1, REQ-D-2, REQ-D-4, REQ-D-5, REQ-D-9, REQ-D-11, REQ-D-12, REQ-D-17, REQ-PR-3, REQ-PR-8

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- After this ticket the chain stops at GATE-G1 (MVP dogfood).

> Amended 2026-12-10: A-6, spec v1.1 (manifest § Spec amendments applied; operator approval, LEDGER GATE DECISIONS 2026-12-10T21:17:22Z): REQ-D-4's attach now opens "in a new tab (iTerm2) or window (Terminal.app, which cannot script a new tab without Accessibility)" (ADR-018). Item 5's "new tab" reads as that.

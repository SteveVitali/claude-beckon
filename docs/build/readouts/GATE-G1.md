# GATE-G1 readout
Status: PASSED   <!-- the ONLY line that may change: → SIGNED | PASSED | SKIPPED-BY-OPERATOR | NOT-PASSABLE -->

> An operator or authorized human record supplies the decision; an agent must not sign or assume silence is
> approval.

## Criterion (verbatim)
§16 REQ-PR-8: "**MVP (operator dogfood)** = milestones M1–M3. It must run on the operator's machine before any further milestone starts. It isn't tagged publicly." M3 exit criterion (§16 table): "**MVP**: on the operator's machine, a banner within 3 s of `Stop` / `PermissionRequest`, and a click lands on the exact tab".

Pre-registered thresholds (from `docs/tickets/09_GATE-G1__mvp-dogfood.md`):
- needs-input banner ≤ 3 s after `PermissionRequest` (REQ-PR-1), measured on the operator's machine
- finished banner ≤ 3 s after a qualifying `Stop` (REQ-PR-2)
- a click lands on the exact iTerm2 pane and Terminal.app tab within 1.5 s (REQ-PR-3)
- a drive-build-style background wait is shown as in progress, never waiting (REQ-PR-4)
- the operator has run beckon on their real sessions for at least one working day and says to continue

## Evidence (per item: source, `date -u` of the read, layer reached)
- REQ-PR-1/2 latency — `docs/build/runs/T7.md` (E-latency, sandbox) — read 2026-12-10T04:55:41Z — layer: live-executed (sandbox session, stub model)
- REQ-PR-3 click → pane/tab — `docs/build/runs/T8.md` E3–E5 — read 2026-12-10T04:55:41Z — layer: engineered (stored click argv; no human click)
- REQ-PR-4 background wait — `docs/build/runs/T5.md` (drive-build fixture) — read 2026-12-10T04:55:41Z — layer: fixture-verified
- launchd service — D-T6-1 — read 2026-12-10T04:55:41Z — layer: engineered (fake launchctl)
- one working day on real sessions — none — read 2026-12-10T04:55:41Z — layer: not started
- CI — `ci: pass #9@6838b1a` (48475230826) — read 2026-12-10T04:55:41Z — layer: engineered

<!-- agent-drafted:begin sha256=ca66fc66bc07f752d5b29d44a06774c25c16967f1d1d7624c928ad7bb355b5af -->
**Where the build stands (drafted by claude-code/claude-opus-5-5[1m], orchestrator, 2026-12-10T04:55:41Z).** M1–M3 (T1–T8) have all
landed on main (PRs #1, #3–#9; last merge #9 → ab95353). Every gate threshold has been reached by an engineered
or sandbox live run; none has been reached on the operator's real sessions yet. That is this gate's job.

| threshold | best evidence so far | layer | still owed by the operator |
|---|---|---|---|
| needs-input ≤ 3 s (REQ-PR-1) | T7 run ledger: 2.02–2.04 s after PermissionRequest (2 s grace incl.), sandbox session, stub model | live-executed (sandbox) | see it on real sessions |
| finished ≤ 3 s (REQ-PR-2) | T7 run ledger: 0.09–1.18 s after a qualifying Stop, sandbox session | live-executed (sandbox) | see it on real sessions |
| click → exact pane/tab ≤ 1.5 s (REQ-PR-3) | T8 run ledger: stored click command run as terminal-notifier runs it → iTerm2 pane 0.307/0.314 s, Terminal.app 0.326 s; attach window 0.912 s, reuse 0.274 s | engineered (no human click) | D-T7-1, D-T8-1: click real banners |
| background wait shown in progress, never waiting (REQ-PR-4) | T5: drive-build fixture renders "◐ … 1 shell running" | fixture-verified | watch a real drive-build/background session |
| ≥ 1 working day on real sessions + "continue" | not started | — | install (`claude-beckon init`), use it a day, then say so |

**Deferral rows that block this gate (DEFERRALS rule 4):**
- D-T6-1: daemon under real launchd (init bootstraps the agent, start at load and after a crash, stop/start).
- D-T7-1: click a `notify --test` banner; terminal-notifier runs `focus --banner`.
- D-T8-1: click real banners for an iTerm2 session, a Terminal.app session, and a background session twice (opens an attach tab in the current iTerm2 window, then reuses it); a minimized window comes back.
- D-T8-2: `claude-beckon doctor`'s `focus it2` row. iTerm2 here is 3.6.5 (< 3.7), so record a new trigger unless you upgrade.

**Known caveats to weigh:** latency was measured with a local stub model, because the sandbox account was at its
weekly limit. T7 and T8 ran 2.1× and 1.7× their size budgets (recorded deviations; budgets not relaxed). An
OPEN FINDING (T8): T2's hook capture goroutine can write to the spool after the hook's deadline (a CI-visible
TempDir race). It predates T8 and is unfixed. Three tooling/flake findings from T1/T4/T6 are also open.
Workers switched from Devin to Claude Code sub-agents at T7 (GATE DECISIONS 2026-12-10T02:49:33Z).

**Dispositions available:** PASSED (all thresholds seen on real sessions and the rows above closed) ·
SKIPPED-BY-OPERATOR (proceed to T9 without passing; the rows stay owed) · NOT-PASSABLE + what would pass it.
<!-- agent-drafted:end -->

## Signature   <!-- appended at signing; nothing above is edited or deleted -->
Operator decision (verbatim, received 2026-12-10T07:03:35Z via CLI chat + CLI question tool): "you can do the gate-G1 tests yourself. I mark \"PASSED\" if you have no objections. please finish the build" · after the objections: "Fix first, then PASSED (Recommended)" · "I'll allow it; re-test (Recommended)"; D-T8-2: "New trigger: iTerm2 ≥ 3.7 (Recommended)" (received 2026-12-10T08:30:16Z)
GATE DECISIONS row: 2026-12-10T08:30:16Z | GATE-G1 (disposition PASSED; pre-authorization and waiver rows 2026-12-10T07:03:35Z)
Operator confirmation of agent-drafted text: none received — the agent-drafted block above (sha256:ca66fc66bc07) is NOT operator-confirmed; it is context, not the decision.
Conditions met (recorded by the orchestrator): T8a merged CI-green; fixed binary live with no false crash over 35.8 min; Terminal.app click → exact tab 0.34–0.51 s (AXPress, 3 clean runs). Live evidence: docs/build/reports/GATE-G1-live-evidence.md.
Signed by: the operator. Recorded by claude-code/claude-opus-5-5[1m]/subagent, which does not sign.

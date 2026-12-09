<!--
  Template: docs/tickets/DEFERRALS.md (BM-DEFER-01). Seeded by build-memory init; rows
  appended by implement-spec (and closed by later runs). Append-only companion — NOT a
  chain ticket, never overwritten or deleted. The rules below are stated verbatim (rule 5
  since build-memory 0.3.0; an existing file adopts it by appending it).
-->
# Deferred obligations ledger

> **Maintained companion — NOT a generated ticket.** Committed and hand-maintained; preserved
> across any ticket regeneration; never overwritten or deleted. It has no `NN_` sequence prefix
> so it is not mistaken for a chain ticket.

The rules:
1. **Every run, first:** read this file. If the ticket you are about to implement — or a
   prerequisite it depends on — unblocks any `OPEN` row, **closing that row is part of your
   run**: verify it for real, then flip it to `DONE` with the `date -u +%F` date and evidence.
2. **Never delete a row.** Flip `OPEN` → `DONE` (verified) or `WONTFIX` (with a reason).
   History stays.
3. **When you defer something new,** append a row here in the same run that defers it. A
   deferral that is not in this file did not happen.
4. **Gates refuse to pass** while any `OPEN` row scoped to that phase remains. Treat an open
   row as gate-blocking.
5. **Human work is scheduled, not deferred by default.** A `P` (human-prerequisite) row, or any
   row whose `unblocked by` names a person, carries:
   - `owner: <who>` and `trigger: <date -u +%F | ticket id>` in `unblocked by`;
   - `withholds: <claim>` in `why deferred`.
   The same obligation deferred a second time (an appended `DEFERRED-AGAIN <date -u +%F>` note)
   stops the chain for the operator's explicit choice: keep with a plan (a new trigger), amend
   the spec, or waive by ADR. (`H` is a handoff seam, not human work.)

Status values: `OPEN` (owed) · `PARTIAL` · `DONE` (verified — add `date -u +%F` + evidence) ·
`WONTFIX` (add reason) · `ACCEPTED-SKELETON` (intentionally minimal for now; revisit at the
named ticket). Optional `kind`: V (verification) | F (functionality) | D (deviation) |
H (handoff seam) | P (human prerequisite) | X (other).

Pre-existing normalized debt is tracked in `docs/build/BACKLOG.csv`; a row here cites its
`BL-` id where one exists (no duplication).

| id | item | why deferred | unblocked by | how to verify | proxy now | status |
|---|---|---|---|---|---|---|
| D-T2-1 (H) | `tools/trace-capture run` + `sample` against a real Claude Code session (REQ-TS-6) | T2 is offline-only (Live stage); the runner was driven end to end with a stand-in `claude` that fires hooks from the generated settings file, never a real session | T4 (deliverable 7 records §15.1 fixtures with the tool) | T4 records one headless scenario with `trace-capture run` + `sample` in the sandbox, sanitises it, and the fixture passes `TestCommittedFixturesAreClean` and replays through `TestHookReplaysEveryTrace` | stand-in run (run ledger T2 E5); unit tests for settings shape, sandbox guard, sampler change log, capture env allowlist, sanitiser | DONE 2026-12-09 (T4: five headless scenarios recorded with `trace-capture run` + `sample` in /private/tmp/beckon-trace against Claude Code 2.1.340 — P1-parallel-tools, P2-resume-compact, P3-background-subagent, P4-failed-background-task, P5-headless-child; sanitised with `sanitise` after a per-pid filter of the sampler output (run ledger T4 E6); all pass TestCommittedFixturesAreClean and TestHookReplaysEveryTrace and replay through TestGoldenTraces) — was: OPEN |
| D-T4-1 (V) | §15.1 #1 plan mode / `ExitPlanMode` approval fixture | T4's 6-fixture cap went to the headless-recordable scenarios; plan approval needs an interactive TUI session | T9 (first live-stage ticket after GATE-G1; record in an interactive sandbox session with `claude --settings <capture file>`) | fixture replays through TestGoldenTraces with `blocked:plan` then `working` at the approval's PostToolUse | TestPermissionKindsAndMatchingClose (plan kind), TestParseHookEventRows (ExitPlanMode → plan) | OPEN |
| D-T4-2 (V) | §15.1 #2 MCP elicitation fixture | needs an MCP server that elicits, driven interactively | T9 | fixture shows `blocked:elicitation` from `elicitation_dialog` and its clear at `elicitation_complete`/`elicitation_response` | TestNotificationRows, TestParseHookEventRows (notification types) | OPEN |
| D-T4-3 (V) | §15.1 #5 `/loop` crons fixture | `/loop` is an interactive command; not recorded in T4 | T9 | fixture's Stop carries non-empty `session_crons`; the state is `done` with `scheduled` (REQ-A-19) | TestStopRows (crons-only Stop), TestParseHookEventRows (session_crons → Scheduled) | OPEN |
| D-T4-4 (V) | §15.1 #6 monitors fixture | not recorded in T4 (cap of 6; the monitor tool's task type is unobserved) | T9 | fixture's Stop lists a monitor task → `background`; its end follows the task-notification flow | TestPromptsAndEpisodes (any Stop task → background); P3/P4 fixtures for subagent and failed-shell tasks | OPEN |
| D-T4-5 (V) | §15.1 #9 `StopFailure` from a real API error fixture | INACCESSIBLE in T4: the org's model restriction substitutes a fallback model instead of failing (note 08 F5, re-seen in every T4 recording's stderr) | T9 (or the first live session that meets a real rate_limit / overloaded error) | fixture's StopFailure payload yields `error(<type>)` with the real `error` field shape | TestStopRows, TestParseHookEventRows (error as string, object or error_type), TestDefensiveAndStaleFields | OPEN |
| D-T4-6 (V) | §15.1 #10 interactive usage-limit rejection and `quota_auto_resume_*` fixture | needs an account at its usage limit driven interactively | T9 | fixture shows the rejected turn closed by the registry (ended-without-stop, no finished) and the quota notifications as info only | S0/S0b fixtures (headless rejection), TestRegistryIdleClosesOpenTurn, TestNotificationRows (info) | OPEN |
| D-T4-7 (H) | REQ-TS-1's second half: each golden fixture also asserts the banners the policy would post | the policy does not exist until T6; T4 asserts the state sequences and the `quiescent`/`blocked`/`failure` causes the policy keys on | T6 (policy core: extend TestGoldenTraces with the banners per fixture) | TestGoldenTraces asserts a banner list per fixture from the T6 policy with a fake clock and notifier | state sequences incl. `finished` (CauseQuiescent) per fixture; TestGoldenI5…/I7… causes | DONE 2026-12-09 (T6: `TestGoldenTraceBanners` in internal/state replays every fixture through the golden harness (`ReplaySteps`, export_test.go) with the T6 policy, the default config, the replay's clock and `notify.Fake`, and asserts each fixture's banner list from a table that must hold a row per fixture; `TestGoldenI1Banners` asserts I1's titles, bodies and removals and min_turn 0; run ledger T6 E1) — was: OPEN |
| D-T6-1 (V) | The daemon service on a real launchd: `init` writes and `launchctl bootstrap`s `com.claude-beckon.daemon`, the daemon starts at load and after a crash, `daemon stop`/`start` work, `init` declines beside a loaded `homebrew.mxcl.claude-beckon`, and a second daemon under the other label exits 2 (REQ-F-9, REQ-CL-7 step 4) | T6's Live stage is offline-only, and installing a LaunchAgent on the operator's Mac is an installing action that needs the operator's consent (project rule); every launchd call was made against a fake `launchctl`; withholds: REQ-F-9 and REQ-CL-7 step 4 at live-executed (they stand at engineered) | owner: operator (Steve Vitali); trigger: GATE-G1 (the MVP dogfood, where `claude-beckon init` runs on the Mac) | on the operator's Mac: `claude-beckon init`, then `launchctl print gui/$UID/com.claude-beckon.daemon` shows it running and `claude-beckon daemon status` names it; `kill -9` the daemon and see launchd restart it with no event lost; `daemon stop` / `daemon start`; `uninstall` removes the plist | `TestServiceInstallUninstall`, `TestServiceDefersToHomebrew`, `TestServiceStartStop`, `TestPlistEscapes` (fake launchctl, exact argv and plist content); `TestDaemonProcessKillAndRestart` (real `daemon run` processes, SIGKILL, lock refusal, restart) | OPEN |
| D-T6-2 (H) | REQ-PO-6's third health case: a notifier that is not authorised posts one `beckon.health` banner a day | the authorisation is read from terminal-notifier's `-diagnose`, which is T7's adapter; T6 ships the once-a-day health path (`Policy.Health`) the check calls | T7 (terminal-notifier adapter and `doctor`) | T7's adapter, finding the notifier unauthorised, calls `Policy.Health("notifier", …)` from the daemon; a shim test shows one banner per day (or, unauthorised, the osascript fallback carrying it) | `TestHealthOncePerDay` (once per id per local day, group `beckon.health`); `TestHookHealth` (the hooks case through the daemon) | OPEN |

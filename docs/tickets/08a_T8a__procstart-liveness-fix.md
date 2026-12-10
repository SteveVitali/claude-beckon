# T8a — Fix the process-start reading so live background sessions are never declared crashed

- **Sequence:** 8a of 20 · **Phase:** M3 · **Kind:** ticket
- **Tag:** mvp · inserted (GATE-G1 finding)
- **base_branch:** current checkout
- **Depends on:** T8 (code from T4 and T6)
- **Run:** `implement-spec spec=docs/tickets/08a_T8a__procstart-liveness-fix.md`
- **Gate status:** none. The ticket is a precondition of GATE-G1's pre-authorized PASS (LEDGER GATE DECISIONS 2026-12-10T07:03:35Z).
- **Live stage:** operator-gated. One reinstall of the live binary (below), then read-only observation of the operator's own sessions for 30 to 40 min. No sandbox sessions, no banners posted by hand, no clicks, no kills.
- **Production mutations:** one, the operator's live install, pre-authorized by the GATE-G1 pre-authorization row (2026-12-10T07:03:35Z: "the fixed binary is reinstalled at ~/.local/bin"). What: replace `~/.local/bin/claude-beckon` with this ticket's build, then restart the LaunchAgent `com.claude-beckon.daemon`. Scripted path: `mkdir -p ~/.local/state/claude-beckon/backup && cp -p ~/.local/bin/claude-beckon ~/.local/state/claude-beckon/backup/claude-beckon.g1-dogfood-ae25ad2` · `go build -ldflags "-X main.version=t8a-<short sha>" -o ~/.local/bin/claude-beckon.new ./cmd/claude-beckon && mv -f ~/.local/bin/claude-beckon.new ~/.local/bin/claude-beckon` (build to a temp file then `mv`, never `cp` over the binary in place: that can leave macOS's code-signature cache stale and get the next launch SIGKILLed) · `launchctl kickstart -k gui/$(id -u)/com.claude-beckon.daemon`. Pre-state capture, before any change: the old binary's `version` line and sha256, plus the backup copy above; a copy of `state.json` beside it; the tail of `events.log`; `terminal-notifier -list ALL`. Rollback: `cp -p ~/.local/state/claude-beckon/backup/claude-beckon.g1-dogfood-ae25ad2 ~/.local/bin/claude-beckon.new && mv -f ~/.local/bin/claude-beckon.new ~/.local/bin/claude-beckon`, then kickstart again. `state.json` is not rolled back, because the base build ignores the new field (plain `json.Unmarshal`). No other file is touched. That includes `settings.json`, the plist and the hooks.
- **Size budget:** 400 changed lines of Go (code + tests), excluding generated files, fixtures, the ADR and build records.

## Goal
A live session whose process is still running is never reported as "Exited unexpectedly", however long ago the process started before its session. Two bugs cause the false banner (GATE-G1 live evidence §9(b)), and a correct consumer turns them into one:
- `procStart()` reads the registry's start time as UTC, but falls back to a local-time reading whenever the UTC reading is more than 1 h from `startedAt`. A pre-started `bg-spare` that is claimed hours later therefore gets a start that is off by the UTC offset.
- The engine re-keys an `agents --json`-seeded session (key ending `:0`, start unknown) to the registry reading's start without checking that start against the live pid.
- `CheckLiveness` then correctly fails the mismatched start and declares a crash (REQ-PO-6, behaving as specified). The `:0` re-post is the same bug after a click: once the banner is clicked (`Seen` moves `Error` → `Exited`) and ExitedTTL passes, the session is dropped, re-seeded under `:0` by `agents --json`, and re-keyed to the wrong start again.

## Load (read these — do not re-read others)
- `docs/build/reports/GATE-G1-live-evidence.md` §9(b) only (the live case and its numbers)
- `docs/claude-beckon-spec.md` §2.1 REQ-A-16 (session key), §2.5 REQ-ST-6 (tolerant parsing), §3.3 REQ-AR-5 and REQ-AR-13 (liveness), §5.1 REQ-PO-6 (unexpected exit)
- `docs/adr/ADR-011-session-sources-registry-and-agents.md` (its "procStart is UTC" bullet is the decision being amended) and `ADR-010` (key and `state.json` schema ownership)
- `docs/research/13_background-session-attach.md` (what a `bg-spare` is: pre-forked, claimed later)
- Code anchors (re-confirm at build time):
  - `internal/agent/claudecode/registry.go`: `procStartLayout`/`procStartSlack` lines 38–45, `parseRegistry` line 147, `procStart` lines 187–205
  - `internal/agent/claudecode/registry_test.go` `TestProcStart` lines 135–155 (func at 137)
  - `internal/state/engine.go`: `lookup` lines 128–165 (start adoption), `Observe` lines 536–541, `Reconcile` lines 701–708, `CheckLiveness` lines 740–770
  - `internal/state/session.go`: `Health` lines 220–229 and `Key` line 233
  - `internal/proc/proc.go` `Alive` lines 41–50
  - `internal/state/sources.go` `Seed`/`PollRegistry`
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants and § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. **The `procStart` reading** (REQ-AR-13), in `internal/agent/claudecode/registry.go`:
   - Return the UTC reading.
   - Re-read in local time only when the UTC reading is impossible: later than `startedAt + procStartSlack`, since a process cannot start after its own session. Then return the local reading only if it is not later than `startedAt + procStartSlack`. Otherwise return zero (unknown start: the engine matches the record by pid, as for an unreadable value).
   - Never choose a reading because it is closer to `startedAt`.
   - Update the doc comments on `procStartLayout`, `procStartSlack` and `procStart` to say this.
2. **Start adoption guarded by liveness** (REQ-AR-13, REQ-A-16), in `internal/state/engine.go`. "Contradicts" below means the pid is alive with a different start: `alive(pid, zero) && !alive(pid, start)`.
   - A session whose start is unknown never adopts, and is never re-keyed to, a start that contradicts its live pid.
   - When the pid is dead, adoption works as it does on the base, so that a spool replay (REQ-AR-7) of a hook event, whose start comes from sysctl, still joins a restored `:0` session. That keeps a dead-while-down session out of a duplicate key and out of a false crash.
   - A registry reading whose start contradicts its live pid is not applied (`Observe`), as the base already drops it when no session matches. There is one exception: when the reading's `sessionId` is non-empty and equals the matched session's `SessionID`, its status applies without adopting the start.
   - A stale record from a reused pid (note 08 F6: the registry keeps a killed process's file) has a different `sessionId`, so it never moves a session's state or overwrites `Job`/`Name`/`Version`/`Needs`/`SessionID` through `refresh`.
   - The rule covers every path that sets or changes a session's start: `lookup`, plus any other path the worker finds when re-confirming the anchors.
3. **A visible count of the degradation** (REQ-ST-6): a new, additive `Health` field `registry_start_mismatch` in `state.json`, documented in ADR-019 as either `omitempty` or always written.
   - It counts each distinct (config dir, pid, contradicting start) once per daemon run, using an in-memory set that is not persisted. It does not count each 2 s re-read of a cached record.
   - Both increment sites count: the `Observe` path with no matching session (`s == nil`), and the refused adoption.
   - Doctor rendering of the count is not in scope.
4. **Tests.** (a), (b) and (c) fail on the base commit (1479da2) and pass after the fix. (d) and (e) are regression guards for the new rule: they may already pass on base and must keep passing. All five are small; the replay (b) is the largest.
   - **(a) the live case**, as a table-driven `procStart` test. Inputs: procStart `"Wed Dec  9 20:36:10 2026"`, `startedAt` 2026-12-10T02:12:12Z (5.6 h later). Expected: exactly 2026-12-09T20:36:10Z. It runs with `time.Local` set in turn to UTC−5 (the operator's zone), UTC−8, UTC−12, UTC, UTC+5:30, UTC+9 and UTC+14. The table also covers:
     - gaps of 0 s, 59 min, 61 min, 4 h, 6 h and 9.67 h, all in UTC−5;
     - a UTC reading later than `startedAt + slack` with a local reading that fits (east zone, local rendering): returns the local reading;
     - both readings impossible: returns zero;
     - `startedAt` 0 and garbage input: unchanged;
     - one row in `America/New_York` (loaded with `time.LoadLocation`) across a DST change, for the local fallback.
   - **(b) the engine replay**, in `internal/state`. Setup: a fake `Alive` keyed to the real start, and `time.Local` = UTC−5. Feed it an `agents --json` observation (start unknown), then registry observations parsed by `claudecode` from a sanitised record shaped like the live one (kind `bg`, status `shell`). Then run `PollRegistry`/`CheckLiveness` and periodic `agents --json` re-listings across at least two `ExitedTTL` cycles. Whenever the session reaches `Error`, the test calls `Seen` on it, as the live click did, so that the base reproduces the full cycle: crash → seen → `Exited` → drop → `:0` re-seed → re-crash. Expected:
     - zero `CauseCrash` changes;
     - one session, keyed by the real start;
     - no second session under a `:0` key;
     - the policy core posts no "Exited unexpectedly" banner when the changes go through it, using the golden-banner harness T6 added in `internal/state/banners_test.go`.
   - **(c) the guard on its own.** Preconditions, one variant each: an `agents --json`-seeded `:0` session, and a hook-created session with the real start. Feed an `Observation` whose start is skewed by every non-zero offset in ±14 h, in half hours plus +5:45 and +12:45, for a pid that is alive with its real start. Expected: never `CauseCrash`, never a re-key to the skewed start, and `registry_start_mismatch` incremented once per distinct skewed start. Inject the skewed start directly instead of going through `procStart`, so the test fails if deliverable 2 is removed even with deliverable 1 in place.
   - **(d) pid reuse.** A stale registry record keeps a dead process's correct start and a different `sessionId`, while a new live process holds the same pid. It never moves the live session's state or overwrites its `Job`, `Name` or `SessionID`.
   - **(e) dead-pid replay.** A restored `:0` session whose pid is now dead joins the replayed hook event's real start: no duplicate key and no false crash.
   - `TestProcStart`'s current "local rendering" case pins the old behaviour: UTC−5 with a reading 5 h before `startedAt` is read as local. Convert it to the new rule in its own commit, with the reason (BM-TEST-01). Do not delete or relax it.
5. **ADR-019**, which amends ADR-011's "procStart is UTC" bullet:
   - the impossible-only local fallback;
   - start adoption guarded by liveness;
   - the new health counter (additive to ADR-010's `state.json` schema 1).
   - Revisit trigger: a Claude Code version renders `procStart` in local time, or `registry_start_mismatch` is non-zero on a real install.
   - Do not edit ADR-011's text. A line may be appended to it only in the form the layout allows (`Superseded by …` applies only if the whole ADR is superseded, which it isn't).
6. **The live re-check** on the operator's install (see Live stage and Production mutations): reinstall, restart, observe, and record the outcome in the run ledger and the PR.

## Out of scope
- The startup burst of stale needs-input banners and REQ-PO-8's storm guard: T9 (LEDGER OPEN FINDINGS 2026-12-10, "product question").
- Mixed local/UTC timestamps in `events.log`: T9 (OPEN FINDINGS, "product nit").
- Focus taking the attach adapter for an `error` background session instead of REQ-CL-4's exited fallback (evidence §9(b)). It is not a cause of the false banner. Raise it as an OPEN FINDINGS line for T9 if the worker judges it needs a decision; do not change `focus`.
- The Terminal.app click re-test (D-T8-1 Terminal leg) and the GATE-G1 disposition itself: these are the orchestrator's gate re-checks, not this ticket.
- The hook-test timing flakes in OPEN FINDINGS (TestRunEndsByTheDeadline, TestHookGate, TestHookNeverFails cleanup). If one fires on this PR's CI, re-run once and record it; do not fix it here.
- Doctor output for the new counter; any change to `internal/proc`, the hook, the policy, notifiers or `state.json` beyond the one additive field.
- Any spec change. This is a conformance fix to REQ-AR-13 and REQ-PO-6 as written, so no amendment is needed. If the worker finds the spec must change, stop and ask.

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] With `time.Local` set to each of UTC−12, −8, −5, 0, +5:30, +9 and +14, `procStart` returns the UTC reading for every process that started before `startedAt`, including the live case: 20:36:10Z for a session claimed 5.6 h later. It returns the local reading only when the UTC reading is impossible, and zero when both are. The UTC−5 live-case row fails on base 1479da2. *(deterministic · layer: engineered)*
- [ ] The engine replay of the live case (UTC−5; agents seed → registry readings → liveness and re-listings over at least two ExitedTTL cycles, calling `Seen` on any `Error`) produces:
  - no `CauseCrash`;
  - no "Exited unexpectedly" banner through the policy core (`internal/state/banners_test.go` harness);
  - exactly one session, keyed by the real start;
  - no `:0` duplicate.

  It fails on base 1479da2 by reproducing the crash → drop → re-seed → re-crash cycle. *(deterministic · layer: fixture-verified)*
- [ ] Guard checks:
  - For a pid alive with its real start, a reading skewed by any non-zero offset in ±14 h (both preconditions) never produces `CauseCrash`, never re-keys the session, and counts once per distinct start in `registry_start_mismatch`. This test fails if the adoption guard is removed while the `procStart` fix stays.
  - A stale record from a reused pid never moves a live session or overwrites its fields.
  - A dead-pid replay joins the restored `:0` session.

  *(deterministic · layer: engineered)*
- [ ] Unit tests check `state.json` compatibility both ways: JSON with the new field decodes into a copy of the schema-1 `Health` struct, and an old schema-1 fixture decodes with the new code. Existing golden, crash-matrix and `TestProcStart` tests stay green, and the converted pin is in its own commit. *(deterministic · layer: engineered)*
- [ ] Live re-check on the operator's Mac, after the scripted reinstall and restart:
  - (i) For every live, non-ended session with a registry record, the start beckon records (`status --json` or `state.json`) equals `TZ=UTC ps -o lstart=` for that pid. This includes every `bg-spare`-claimed background session, and pid 6659 if it is still alive.
    - Ended `Error` sessions restored from the base build's `state.json` under a wrong key are reported separately, with their banners. `CheckLiveness` skips ended sessions, so they are not a failure of (i).
  - (ii) For 30 min or more after the restart (three ExitedTTL lengths, enough for a re-key to recur), `events.log` has no new `cause:crash` decision for a pid that is alive at the end of the window. No new "Exited unexpectedly" banner is posted for a live pid (`terminal-notifier -list ALL` before and after; the daemon's post log).
  - (iii) `registry_start_mismatch` is read and reported; a non-zero value is a finding, not a pass.
  - Banners left over from before the fix (e.g. `beckon.97a4d4a6fdff`) are reported with what the restart did to them and are not removed by hand.
  - If no live session has a start ≥ 1 h before its `startedAt`, (i) and (ii) still run. Note that a pre-started session was not present, and report the deterministic replay as the evidence for that case.
  - *(agentic · layer: live-executed)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-AR-13, REQ-A-16, REQ-PO-6, REQ-ST-6. These are corrective stamps (`fixes`) for ids owned by T4 (REQ-AR-13, REQ-A-16, REQ-ST-6) and T6 (REQ-PO-6). The manifest's index keeps one owner per id and is not changed.

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants`; every one applies and the gap table has one row per invariant. Invariant 6 (tolerant parsing: degrade, never crash) is the one this ticket most directly serves. Invariant 2 (single writer) holds: only the daemon's engine writes the counter.

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.
- BM-PROD-01 binds the reinstall exactly as the Production mutations header scripts it.
- The project rules bind the live stage: never touch `settings.json`, never kill a session the worker did not start, and announce before any visible action. A daemon restart may remove stale banners; announce it in the run ledger first.

## Notes
- Branch and PR:
  - Branch `stevenvitali/claude-beckon-t8a-procstart`, forked from the chainTip `stevenvitali/claude-beckon-t8-focus` (HEAD 1479da2).
  - PR #9 (T8) is merged, so the PR base is `main`.
  - When T8a closes it becomes the chainTip; the next row is GATE-G1, whose pre-authorized PASS waits on this PR merged CI-green plus the orchestrator's re-checks.
- The disambiguation is decided here. `claudecode` stays a pure parser and does not import `internal/proc`: the adapter decides what the text says, and the engine (with its injected `Alive`) decides whether that matches the process.
  - A sysctl cross-check inside the poller was weighed and rejected. It would make the parser do a process lookup for every record on every 2 s poll, and it would split the liveness decision across two packages. The engine guard already gives the same safety where liveness is decided.
  - Record this choice in ADR-019.
- Facts checked at planning (2026-12-10, read-only, on the operator's machine):
  - The registry writes `procStart` in UTC, as ps's `lstart` format. All 22 live records on the operator's machine equal `TZ=UTC ps -o lstart= -p <pid>`, including the two `bg-spare` records:
    - pid 6659: `startedAt − procStart` = 5.60 h
    - pid 5649: `startedAt − procStart` = 9.67 h
  - No record has ever been seen rendered in local time. The local-time branch exists only for a rendering that has never been observed (ADR-011, "should a version render it in local time").
  - A process starts before its session, so `startedAt − procStart` is ≥ 0 up to clock and rounding noise, and it can be many hours.
  - The 1 h window in `procStart` cannot tell a local rendering apart from a pre-started process. In UTC−5 the window picks the wrong reading for any spare claimed 4–6 h after it spawned.
- Precision: the registry's `lstart` has 1 s resolution, and `proc.Alive` compares Unix seconds, so equal readings match exactly. Keep it that way.
- The plan is revisable. If the guard turns out to need more than `lookup`/`Observe` and the count overruns 400 lines, stop and ask for a split. Do not relax the budget.

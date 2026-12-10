# Run ledger — CAP.3 · Capstone closure

- **Spec:** docs/tickets/17_CAP.3__capstone-closure.md (inputs: docs/build/CAPSTONE_GAP_ANALYSIS.md, docs/build/COVERAGE_MATRIX.csv from CAP.1, PR #18)
- **Base:** stevenvitali/claude-beckon-cap1 @ 6ce7c7d (merged into main as ffed40f). PR base `main`.
- **Branch:** stevenvitali/claude-beckon-capstone
- **Config:** implement-spec, all phases on; autonomous=true; worktree /Users/stevenvitali/claude-beckon-build; Live stage offline-only (no live install touched, no banners, no software installed); Production mutations: none
- **Harness:** claude-code/claude-opus-5-5[1m]/subagent
- **Skills:** agent-skills 7b8089f (/Users/stevenvitali/agent-skills-extstate-fix)
- **Started:** 2026-12-10T19:47:19Z
- **Closed:** 2026-12-10T20:35:28Z
- **ci:** pass #19@5399d3a (brew-rehearsal (macOS) 48641058251; brew-rehearsal (Linux, brew services) 48641058251; brew-rehearsal (Linux, init first) 48641058251; test (macos-latest) 48641058251; test (ubuntu-latest) 48641058251; windows-build 48641058251; lint 48641058251; privacy 48641058251; release-rehearsal 48641058251)

## Deferrals read
I read `docs/tickets/DEFERRALS.md` in full before planning. These rows are OPEN: D-T8-3, D-T9-4, D-T10-1…D-T10-10,
D-T11-1, D-T11-2, D-T12-3, D-CAP.1-1 and D-CAP.1-2. All of them belong to the operator, with trigger GATE-ACCEPT.

CAP.3 cannot verify any owed leg offline, so it closes none of them:
- every leg is live or human, and the run is offline-only;
- D-CAP.1-1 needs the operator's approval of the amendments.

D-CAP.1-1's note says "CAP.3 drafts the amendment text". That draft is in `CAPSTONE_CLOSURE.md` §4, and the row
stays OPEN for GATE-ACCEPT. CAP.3 opens no row: every owed item already has one (list (b)), and the unreleased
v1.0.1 is an operator decision recorded in `CAPSTONE_CLOSURE.md` §5, not a deferral.

## Requirements
1. Close each gap CAP.1 routed to CAP.3: CODE gaps are fixed and tested; VERIFICATION gaps are run. Otherwise
   accept the gap, or move it to a DEFERRALS row, with a reason. The routed gaps are:
   - REQ-PL-2/S4, REQ-CL-8/S5 (including the restart loop), REQ-CF-3/S3, REQ-CL-7/S12;
   - S2, S11, S13, S10 (the five load-sensitive tests), S1 (optional), S6 (accept), S9 (defer).
2. Write an ADR for every MET-DIFFERENTLY verdict and every SHOULD-level deviation.
3. `docs/build/CAPSTONE_CLOSURE.md` holds the two sums recomputed from the matrix, the highest layer, and the
   three-part list for signature.
4. Update the matrix verdicts as rows close.
5. Draft D-CAP.1-1's amendment text.
6. Add an Unreleased CHANGELOG section. Do not tag, release, or touch the tap.

## Acceptance criteria
- AC1 Every routed gap is closed, or moved to an ACCEPTED/DEFERRALS row with its reason *(deterministic)*.
- AC2 CAPSTONE_CLOSURE.md has the three-part list, and its sums and layer recompute from the matrix
  *(deterministic)*.
- AC3 No MET-ENGINEERED row is counted as MET *(deterministic)*.
- AC4 An ADR exists for every MET-DIFFERENTLY and every SHOULD deviation *(deterministic)*.
- AC5 *(live-read)* The closure cites `ci-boundary.sh --stack --no-wait` with its read_at, plus production probes
  (id, `date -u`, result, sha256) no older than 24 h.
- AC6 The universal phase-gate AC, including the operating clauses.

## Plan
1. Linux service recognition: `IsUnit`, foreign holder, `serviceState`, `ErrForeignUnit`, the cgroup unit name.
   Decide the restart loop (ADR-027).
2. REQ-CF-3: `Options.Rewire`, `Wiring`, `rewire` and `closeRetired`, policy setters, and the CLI's `wiring()`
   (ADR-028).
3. Harden the tests, keeping every budget (ADR-030). Reproduce each failure first.
4. S2: the composed catch-up test. Fix whatever it finds.
5. S11: release notes from the CHANGELOG, privacy-checked (ADR-031). S13: the CAPABILITIES pointers.
6. ADR-029 for REQ-CL-7. Update the matrix, then write CAPSTONE_CLOSURE.md, the CHANGELOG, the live reads, the
   review, the PR, CI and the closeout.

## Test matrix
| AC / gap | Test | Old code |
|---|---|---|
| PL-2/S4 | TestLinuxDaemonStatus | fails (mutation: the linux case removed) |
| CL-8/S5 | TestSystemdForeignUnit, TestIsUnit, TestServiceUnitFromCgroup, TestLinuxDaemonStopUnderHomebrew; service_test both-loaded remedy | each fails under its mutation (E12) |
| S5 restart loop | brew-smoke.sh Linux init-first `NRestarts` check (CI) | n/a (CI leg) |
| CF-3/S3 | TestConfigReloadRewires (internal), TestDaemonRunRewiresOnReload (cmd) | fails without `rewire`, without `Rewire:` wiring, and without the deferred close (E12) |
| S2 | TestDegradedBannerAdoptedByReturningDaemon, TestReconcileAdoptsASecondPrecisionListing | both fail without `Precision` (E9) |
| S11 | TestReleaseNotesArePrivacyChecked; CI release-rehearsal "release notes" step | n/a (new) |
| S10 | the five tests, hardened | old tests fail under the injected fault; new ones pass; a regression in every attempt still fails (E4–E8) |

## Progress
- 19:47Z: branch created from 6ce7c7d.
- Phases 0–2: gaps implemented in plan order.
- 20:04Z: the S2 composed test found a duplicate post (second-precision listing); fixed.
- 20:10Z: live reads taken.
- Then: matrix, ADRs 027–031, CHANGELOG, closure, mutation checks; the independent review (see Gap table, review
  row); PR, CI and closeout.

## Gap table
| item | required layer | achieved layer | status | evidence |
|---|---|---|---|---|
| AC1 REQ-PL-2/S4 | engineered (gap); PL-2 itself is human-completed | fixture-verified | met (PL-2 → MET-ENGINEERED(D-T12-3)) | `serviceState`; TestLinuxDaemonStatus; E12 |
| AC1 REQ-CL-8/S5 | engineered | fixture-verified | met | ADR-027; TestSystemdForeignUnit et al.; CI brew Linux `--init-after` |
| AC1 S5 restart loop | engineered | fixture-verified (local refusal timing) + CI leg | met (decided, ADR-027) | E10: a refused daemon exits 2 in 0.01 s; brew-smoke `NRestarts` check (CI result in E15) |
| AC1 REQ-CF-3/S3 | engineered | fixture-verified | met | ADR-028; TestConfigReloadRewires; TestDaemonRunRewiresOnReload |
| AC1 REQ-CL-7/S12 | engineered | engineered | met (accepted: MET-DIFFERENTLY(ADR-029)) | ADR-029; matrix |
| AC1 S2 | fixture-verified | fixture-verified | met | E9 |
| AC1 S11 | engineered | fixture-verified | met | ADR-031; TestReleaseNotesArePrivacyChecked |
| AC1 S13 | engineered | engineered | met | docs/CAPABILITIES.md |
| AC1 S10 (5 tests) | fixture-verified | fixture-verified | met | E4–E8 |
| AC1 S1 (optional) | — | — | not done (optional; covered side by side and live at GATE-G1) | CAPSTONE_CLOSURE §2 |
| AC1 S6, S9 | — | — | S6 accepted (amendment A-8); S9 deferred (D-T10-10, request R-1) | CAPSTONE_CLOSURE §2–§4 |
| AC2 | engineered | engineered | met | CAPSTONE_CLOSURE §1 and §3; counts from the CSV (E13) |
| AC3 | engineered | engineered | met | §1: satisfied = MET + MET-DIFFERENTLY only |
| AC4 | engineered | engineered | met | 8 MET-DIFFERENTLY rows all cite ADRs (ADR-012/017/018/021/024/026/027/029). The SHOULD-level deviations are the PARTIAL→decided rows, covered by ADR-027/028/029/030/031 |
| AC5 | live-read | live-read | met | E11 (CI-STACK read_at 20:10:05Z; P-REL/P-TAP/P-SMOKE/P-TAG at 20:10:15–17Z) |
| AC6 verification green | engineered | locally-green → CI | see E14/E15 | `go test ./...`, `-race`, vet, gofmt, shellcheck, cross-builds |
| AC6 test fails if removed | engineered | engineered | met | E9, E12 mutations |
| AC6 ids stamped | engineered | engineered | met | pr/CAP.3.md |
| AC6 not auto-verifiable → DEFERRALS | engineered | engineered | met | no new owed leg; existing rows cited in list (b) |
| AC6 ADRs | engineered | engineered | met | ADR-027…031; README index regenerated |
| AC6 BUILD_INDEX + LEDGER | engineered | engineered | closeout commit | — |
| Clause: clock | — | — | met | every stamp from `date -u` |
| Clause: CI | — | — | E15 | ci-boundary on the PR |
| Clause: status layers | — | — | met | each row names its layer |
| Clause: gate records | — | — | met | no operator words written; waiver R-1 is a REQUEST |
| Clause: production | — | — | met | read-only probes only; no tag, release or tap change |
| Clause: tests BM-TEST-01 | — | — | met | no living-record pin. The CHANGELOG test uses a synthetic file; the workflow test pins frozen workflow structure, not living records |
| Clause: harness | — | — | met | header |
| Clause: records BM-HIST-01 | — | — | met | DEFERRALS untouched; PHASE LOG appended at the end; `--staged` check |
| Clause: reporting | — | — | met | layer named in the report |
| Clause: live config untouched | — | — | met | throwaway HOMEs; the E10 timing ran in a scratch state dir with NO_NOTIFY |
| Clause: consent before visible actions | — | — | met | no banners, no installs, no windows |
| Clause: spec first | — | — | met | fixes bring behaviour to the spec's text (CF-3, CL-8, PL-2, AR-10). The one deviation (CL-7) goes through the drafted amendment A-7 |
| Clause: privacy | — | — | met | placeholders only; privacy-check on the staged set (E14) |

## Evidence log
- **E1 (19:47Z):** baseline. `go test -count=8 -run 'TestIntegrationFakeClaudeThroughHookIntoDaemon|TestDaemonProcessKillAndRestart' ./cmd/claude-beckon/` at load ~39 → 16/16 PASS. The flakes do not reproduce naturally.
- **E2:** 300 runs of `claude-beckon hook` with no daemon, at load ~37 → 300 spooled, 0 temp files, 0 drops. The
  T12 flakes coincided with the full-disk window (runs/T12 E8).
- **E3:** a hypothesis, then its test. Dropping one event reproduces both T12 symptoms exactly:
  - the integration test is missing its first "done";
  - kill-and-restart shows `applied=4`.
- **E4:** `TestStatusLineGate`, with an injected 70 ms stall per iteration:
  - old test: FAIL `run 416: exit 0, ""` (30.27 s);
  - new test: ok (36.1 s).
- **E5:** `TestDaemonProcessKillAndRestart`, with event 3 dropped:
  - old test: FAIL `after the restart: … applied=4`;
  - new test: PASS, logging "event 3: the hook dropped it (attempt 1); running it again". The new test keeps this
    injection permanently, through a read-only spool on the first attempt.
- **E6:** `TestIntegrationFakeClaudeThroughHookIntoDaemon`, with the first Stop dropped:
  - old test: FAIL, the first "done" missing;
  - new test (read-only staging spool on one attempt): PASS (9.09 s).
- **E7:** `TestRunEndsByTheDeadline`, with a 20 ms stall after `write blocks`:
  - old test, stall once: FAIL `write blocks: Run took 63.75ms; the budget is 50ms`;
  - new test, stall once: PASS `[63.41ms 42.13ms]; within the budget 50ms on run 2`;
  - new test, stall every time: FAIL `[62.13ms 61.13ms 62.52ms]`.
- **E8:** `TestHookGate`, with 15 ms stalls on every 80th run:
  - old test: FAIL `p99 15.96ms > 10 ms`;
  - new test, stalls in round 1 only: ok;
  - new test, stalls in every round: FAIL `p99 [16.32ms 15.85ms 16.31ms] > 10 ms in every round`.
- **E9 (20:04Z):** the S2 composed test found a product bug.
  - Before the fix: "2 posts for beckon.…: the returning daemon posted the degraded banner again". events.log
    shows `op: remove reason: new` (a replayed change cleared the adopted record), then a re-post after the grace.
  - The fix is `Listed.Precision` plus trigger `At + Precision`. After it, PASS (1.23 s).
  - With the fix reverted, both TestDegradedBannerAdoptedByReturningDaemon and
    TestReconcileAdoptsASecondPrecisionListing FAIL.
- **E10:** the refusal is fast, so systemd's start limit applies (ADR-027). In a scratch state dir with NO_NOTIFY
  and a held lock, a second `claude-beckon daemon run` printed "another claude-beckon daemon is running" and exited
  2 in `real 0.01` s. With systemd's default `RestartSec` of 100 ms, 5 starts take well under its 10 s window.
- **E11 (20:10:05Z–20:10:17Z):** live reads, recorded in CAPSTONE_CLOSURE §6.
  - `ci-boundary.sh --ledger docs/build/LEDGER.md --stack --no-wait` → `ci: not-applicable (chainTip: no open PR
    at chainTip stevenvitali/claude-beckon-cap1)` (read_at 2026-12-10T20:10:05Z).
  - P-REL e0d9c091…: v1.0.0 published 19:02:35Z, 5 assets.
  - P-TAP: blob 1baba02. Body b2245fa9…, whose 4 sha256s equal the asset digests.
  - P-SMOKE c87134f6…: run 48623638920 success on 6d96121.
  - P-TAG f0071165…: tag object 61fbfbc.
  - Nothing was mutated.
- **E12:** mutation checks. Each one breaks one piece of code, and a named test fails:

  | Mutation | Test that fails |
  |---|---|
  | `rewire` call removed | TestConfigReloadRewires |
  | `Rewire:` wiring removed | TestDaemonRunRewiresOnReload |
  | deferred `closeRetired` removed | TestConfigReloadRewires "after the check" |
  | `checking` guard removed | TestConfigReloadRewires "check in flight" |
  | foreign-unit init guard | TestSystemdForeignUnit |
  | foreign-unit doctor case | TestSystemdForeignUnit |
  | cgroup pattern → literal | TestServiceUnitFromCgroup |
  | linux `serviceState` case | TestLinuxDaemonStatus |
  | `ErrForeignUnit` → exit 2 | TestLinuxDaemonStopUnderHomebrew |

  Two mutations first survived: the cmd exit-2 mapping and the deferred close. The two tests were added for them.
- **E13:** the matrix recount (python csv over `verdict`): MET 123, MET-DIFFERENTLY 8, MET-ENGINEERED 17,
  PARTIAL 1, WAIVED 1, N/A-RATIONALE 3, 153 in all. 11 rows were changed: CF-3, CL-8, PL-2, CL-7, F-9, AR-10,
  A-23, A-24, TS-4, TS-5, UI-5. The header is unchanged. After the review fixes, the `tests` column's
  `Name (file_test.go:N)` anchors were re-pointed by script to each `func Name(` line in the final tree. That
  changed 44 rows, and only line numbers; the verdict counts were unchanged on the recount.
- **E14:** the green gate, on the tree before the post-review fixes.
  - `go test -race -count=1 ./...` → 22 ok, exit 0.
  - `go test -count=1 ./...` → 22 ok.
  - `go vet ./...`, `GOOS=linux go vet ./...`, `GOOS=windows go build ./...` and `GOOS=linux go test -c
    ./cmd/claude-beckon` → clean.
  - gofmt is clean. `shellcheck scripts/release-notes.sh scripts/brew-smoke.sh` → clean.
  - `check-build-memory.sh .` → no violations.

- **E15: independent review.** A fresh-context subagent (general-purpose, given the spec, the diff and this
  ledger) reviewed the change. It verified 8 claims, including the closure counts against the CSV, the rewire
  concurrency (`-race`), the foreign-unit edge cases, the release workflow and the privacy of the diff. The
  dispositions:

  | # | Finding | Severity | Disposition | Evidence |
  |---|---|---|---|---|
  | R1 | `doctor --fix` and doctor's Restart could still set up or advise a second Linux service | should-fix | **Fixed.** `installUnit` declines while `lastUnit` is installed; `fix()` starts nothing after a Linux Skipped step; `Restart` returns `ErrForeignUnit` | TestSystemdForeignUnit (Restart, the last-unit init skip), TestLinuxDaemonStopUnderHomebrew (doctor --fix); each mutation fails |
  | R2 | `lastUnit` advice outlived `brew services stop` | should-fix | **Fixed.** It needs the unit file to be installed | TestSystemdForeignUnit "after … was removed" |
  | R3 | `brew-smoke.sh` would fail a smoke of the published v1.0.0 (no unit name recorded) | should-fix | **Fixed.** The unit name is checked only for versions after 1.0.0 | shellcheck; CAPSTONE_CLOSURE §5 |
  | R4a | `TestRunEndsByTheDeadline` best-of-3 hides an intermittent wait | should-fix | **Fixed.** A 20× budget ceiling (1 s strict) on every run | E16 |
  | R4b | `TestHookGate` any-of-3 weakens the statistic | should-fix | **Changed** to the median of 3 rounds. The weaker-than-before statistic is disclosed for the operator (ADR-030, CAPSTONE_CLOSURE §2) | E16 |
  | R4c | ADR-030 claimed the hook gate measures drops | should-fix | **Corrected.** No test measures the drop rate at the real deadline; the retries are logged | ADR-030 |
  | N1 | Linux clicks are dead until the new D-Bus adapter connects | nit | **Fixed.** The new adapter is checked (connected) at the swap | TestConfigReloadRewires; mutation fails |
  | N2 | Docs disagreed about old banners after a swap | nit | **Fixed.** The `rewire` comment, ADR-028 and README now say the same thing | — |
  | N3 | The old adapter's check result could post a health banner via the new one | nit | **Fixed.** `checkStale` drops it and checks the new adapter | TestConfigReloadRewires; mutation fails |
  | N4 | Prereleases need their own CHANGELOG section | nit | **Documented** in RELEASING.md; an rc section extracts (checked) | — |
  | N5 | `daemon stop` should name `brew services stop` first | nit | **Fixed** | — |
  | N6 | Linux status shows "active" for activating/reloading, and does not name the foreign unit | nit | **Declined.** Cosmetic; `daemon status` line 1 names the running unit | — |
  | N7 | `checkUnit` order: "differs" came before two-services | nit | **Fixed.** Two-services is checked first | TestSystemdForeignUnit |
  | N8 | Catch-up test: the list time was nondeterministic; two waits did not fail on timeout | nit | **Fixed.** The list time is the degraded decision's time; the waits fail. Without the fix it now fails 4/4 | E16 |
  | N9 | The degraded child could fall back to the real osascript if the shim failed | nit | **Accepted.** The shim exits 0 by default, so the fallback needs a shim failure. TestDegradedModeEndToEnd has the same exposure. No config key moves osascript | — |
- **E16: after the review fixes.**
  - `TestHookGate`, median of 3:
    - stalls in round 1 only → ok;
    - stalls in rounds 1–2 → FAIL `p99 [16.14ms 16.10ms]: the median of 3 rounds is > 10 ms`;
    - stalls every round → FAIL.
  - `TestRunEndsByTheDeadline`: a `Run` that waits 1.5 s once, then is fast → FAIL `past the ceiling 1s: it waited
    for its work`.
  - Catch-up test with `Precision` reverted → FAIL 4/4.
  - Mutations that each made their test fail: the `doctor --fix` Linux guard, the last-unit install guard, the
    unit-file existence check, the Restart refusal, `checkStale`, and the eager check at the swap.
  - Green gate on the final tree: `go test -count=1 ./...` (22 ok); `go vet` on darwin and linux;
    `GOOS=windows go build`; gofmt; `shellcheck scripts/*.sh`.
  - `go test -race -count=1 ./...`: see E17.
- **E17:** `go test -race -count=1 ./...` on the final code tree (started after the last code edit) → 22 packages
  ok, exit 0. `check-build-memory.sh .` → no violations.

- **E18: CI on cbf2d59** (PR #19, run 48640343974).
  - **Failed:**
    - `lint` and `windows-build`: `vet: cmd/claude-beckon/integration_test.go:336:35: undefined: syscall.SIGSTOP`
      when vetting for Windows. CAP.3 caused this.
  - **Passed:**
    - test on macOS and Ubuntu, privacy and release-rehearsal;
    - brew-rehearsal (macOS);
    - brew-rehearsal (Linux, brew services `--init-after`): init printed "homebrew.claude-beckon.service runs the
      daemon (pid 2897), so claude-beckon.service is not installed", and `daemon status` showed "running (…,
      service homebrew.claude-beckon.service …)";
    - brew-rehearsal (Linux, init first): Homebrew's unit is `ActiveState=failed Result=exit-code NRestarts=5`,
      "Homebrew's unit restarts: 5, then 5 15 s later". So systemd's start limit stopped the loop, which ADR-027
      claimed and is now observed on a clean runner.
  - **Fix:** `sigStop`/`sigCont` move into `signals_unix_test.go`, with a `!unix` stub. `go vet ./...` is clean for
    darwin/arm64, linux/amd64, windows/amd64 and windows/arm64.

- **E19:** CI on 5399d3a, read with `ci-boundary.sh --pr 19 --json docs/build/logs/ci-CAP.3.json` (the
  `--ledger … --ticket CAP.3 --stack` form found no PR before the closeout names it) → `ci: pass #19@5399d3a (brew-rehearsal (macOS) 48641058251; brew-rehearsal (Linux, brew services) 48641058251; brew-rehearsal (Linux, init first) 48641058251; test (macos-latest) 48641058251; test (ubuntu-latest) 48641058251; windows-build 48641058251; lint 48641058251; privacy 48641058251; release-rehearsal 48641058251)`.

## Evidence report
The PR body `docs/build/pr/CAP.3.md` is the report.
- **AC outcomes:**
  - AC1–AC5 are met, at the layers in the gap table.
  - AC6 is met at close: CI passes on #19@5399d3a, and BUILD_INDEX and LEDGER are advanced in the closeout commit.
- **Not run:**
  - S1 (optional);
  - any live leg (offline-only run; the owed legs are list (b)).
- **Layer:** CAP.3's fixes reach `fixture-verified`. The Linux restart-loop bound is observed on a clean CI
  runner. The build's highest layer is still `public` (v1.0.0), and the fixes are unreleased.

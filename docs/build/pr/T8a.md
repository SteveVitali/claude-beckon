# T8a — Fix the process-start reading so live background sessions are never declared crashed

## Summary
An inserted ticket (GATE-G1 finding; contract `docs/tickets/08a_T8a__procstart-liveness-fix.md`). At GATE-G1 the live
install posted "Exited unexpectedly" for a background session that was still running, and posted it again after
each click (`docs/build/reports/GATE-G1-live-evidence.md` §9(b)). Two bugs combined:
- `procStart()` re-read the registry's UTC start as local time whenever that landed within 1 h of `startedAt`. A
  `bg-spare` claimed 5.6 h after it started (UTC−5) therefore got a start 5 h off.
- The engine re-keyed the `agents --json`-seeded `…:0` session to that start without checking it against the live
  pid.

`CheckLiveness` then failed the start, as specified. This PR fixes both:
- **The procStart reading:** the UTC reading, unless it is impossible.
- **A liveness guard:** a start the live process contradicts is never adopted.
- **A new count:** `registry_start_mismatch`, so the degradation is visible.

**Requirement ids (corrective, `fixes`):** REQ-AR-13, REQ-A-16, REQ-ST-6 (owned by T4), REQ-PO-6 (owned by T6).

## What changed
- `internal/agent/claudecode/registry.go` `procStart`:
  - It returns the UTC reading.
  - Only a UTC reading later than `startedAt + 1 h` is impossible. Only then is the text re-read in local time, and
    the local reading is kept only if it is possible itself. Otherwise the result is zero (unknown start).
  - Nearness to `startedAt` never chooses a reading.
- `internal/state/engine.go`:
  - `contradicts(pid, start)` = `alive(pid, 0) && !alive(pid, start)`.
  - `lookup` refuses to let an unknown-start session adopt such a start.
  - `Observe` handles a contradicting registry reading in three ways:
    - It counts the reading.
    - If the reading's sessionId names the pid's session, it applies the status and does not adopt the start.
    - Otherwise it drops the reading before `refresh`, so a stale record of a reused pid moves nothing.
  - A dead pid adopts as before, so a spool replay still joins its restored `:0` session.
- `internal/state/session.go`: `Health.RegistryStartMismatch` (`registry_start_mismatch`).
  - Always written, and additive to `state.json` schema 1.
  - Counted once per distinct (dir, pid, start) per daemon run, through an in-memory set.
- `docs/adr/ADR-019` amends ADR-011's "procStart is UTC" bullet. It records the parser/engine split, and that a
  sysctl cross-check in the poller was rejected.

## Design decisions
- `claudecode` stays a pure parser and does not import `internal/proc`. The adapter decides what the text says; the
  engine, with its injected `Alive`, decides whether that matches the process.
- A hook event whose start contradicts comes from a process that is gone and whose pid is now reused. It keys its
  own session (REQ-A-16), as the base did, and is never folded into the live session (review finding #2, pinned in
  the skew test).
- The engine replay builds the policy core the way `banners_test.go`'s harness does (`policy.New` + `notify.Fake` +
  default config). `replayBanners` replays trace directories only.

## Verification
- `gofmt` clean.
- `go vet ./...` on darwin and linux, and `GOOS=windows go build ./...`.
- `go test -race ./...` green (Go 1.27.4).
- Size: **400** changed Go lines (+380 −20), equal to the budget.
- Base checks: the code was reverted to e60b721 and the new tests kept.
  - **(a)** fails: the live UTC−5 row, the 4 h gap, both impossible rows, and both New York rows.
  - **(b)** fails with 4 `CauseCrash`, 4 "Exited unexpectedly" banners, and the session keyed `…:6659:1796866570`.
  - **(c)** fails.
  - **(d)** fails in its `:0` variant.
  - **(e)** passes. It is a regression guard, which the contract allows.
  - With the guard and the base reading, (b) has no crash but stays keyed `…:0`.
- Mutations 8/8 caught. Each mutation removes one of these: the lookup guard, the Observe pre-emption, the
  dead-pid exception, the de-duplication, the sessionId check, the reading fix, the impossible-local check, or the
  hook-site count.
- Independent fresh-context review: no blockers. Its findings and dispositions are in `runs/T8a.md`.
- **Live re-check** on the operator's install, by the header's scripted path. The base binary was backed up (sha256
  01fdeab8…), the new build `t8a-c3517d1` was built to a temp file and moved into place, and the LaunchAgent was
  restarted with kickstart at 07:32:13Z. Then 36 read-only checks ran over **35.8 min** (07:32:48Z–08:07:59Z,
  ≥ 3 ExitedTTL):
  - At every check, **21/21** live sessions had a recorded start equal to `TZ=UTC ps -o lstart=`. That includes
    pid 6659, the bg-spare claimed 5.6 h after it started, now keyed `…:6659:1796848570` (20:36:10Z).
  - **0** new `cause: crash` decisions and **0** new posts. The false "Exited unexpectedly" banner **did not
    recur**.
  - `registry_start_mismatch` stayed **0**.
  - The base build's leftover `error` session under the wrong key, and its banner beckon.97a4d4a6fdff, are still
    there. The restart kept them because that ended session is restored from `state.json`. They were not removed by
    hand. Details are in `runs/T8a.md` E-live.

## Acceptance criteria → evidence
| AC | layer | status | evidence |
|---|---|---|---|
| AC1 procStart table, 7 zones + edges | engineered | met | `TestProcStartReadings`; the live UTC−5 row fails on base |
| AC2 engine replay, ≥ 2 ExitedTTL with Seen | fixture-verified | met | `TestLiveCase6659Replay` (3.5 TTL, sanitised live record through `claudecode.PollSessions`, policy core) |
| AC3 skew ±14 h, pid reuse, dead-pid replay | engineered | met | `TestSkewedStartNeverCrashesALivePid`, `TestStaleRecordOfAReusedPid`, `TestDeadPidReplayJoinsRestoredSession` |
| AC4 state.json both ways; existing tests; pin commit | engineered | met | `TestHealthCompatibility`; golden / crash-matrix green; c3517d1 |
| AC5 live re-check | live-executed | met | 35.8 min live: 21/21 starts match at every check, 0 crash, 0 new banner, counter 0 (`runs/T8a.md` E-live) |
| AC6 phase-gate | agentic | met | run ledger, ADR-019, BUILD_INDEX, LEDGER, CI read |

Deviations: none from the spec. Deferrals: none opened, none closed. A finding was raised for T9: focus uses
attach for an ended `error` background session, where REQ-CL-4 calls for the exited fallback (LEDGER OPEN FINDINGS).

CI: attempt 1 of `test (macos-latest)` hit the known `TestHookGate` load flake (p99 14.62 ms; internal/hook is
untouched; LEDGER OPEN FINDINGS). The one allowed re-run passed.

Spec: `docs/tickets/08a_T8a__procstart-liveness-fix.md` · run ledger `docs/build/runs/T8a.md` · ADR-019.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

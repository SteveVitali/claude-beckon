# Run ledger — T8a · Fix the process-start reading so live background sessions are never declared crashed

- **Spec:** docs/tickets/08a_T8a__procstart-liveness-fix.md (cites docs/claude-beckon-spec.md v1.0)
- **Base:** stevenvitali/claude-beckon-t8-focus @ e60b721be5dc4539a73e6fce3bfbafa10439b77c (the contract names 1479da2 as the "fails on base" commit; e60b721 = 1479da2 + the T8a insert docs commit, no Go change). PR base `main` (PR #9 merged as ab95353).
- **Branch:** stevenvitali/claude-beckon-t8a-procstart
- **Config:** implement-spec full rigor; autonomous=true; worktree /Users/stevenvitali/claude-beckon-build; Live stage operator-gated (one pre-authorized reinstall of the live binary + LaunchAgent restart, then read-only observation)
- **Harness:** claude-code/claude-opus-5-5[1m]/subagent
- **Skills:** agent-skills 7b8089f (/Users/stevenvitali/agent-skills-extstate-fix)
- **Started:** 2026-12-10T07:13:31Z

## Deferrals read
`docs/tickets/DEFERRALS.md` read 2026-12-10T07:13:31Z. No OPEN row is unblocked by T8a: D-T4-1…D-T4-6 and D-T7-4
are T9's; D-T6-1 (passed live at GATE-G1 per the evidence report, closed by the orchestrator's gate record),
D-T7-1, D-T8-1 and D-T8-2 are GATE-G1's operator/orchestrator re-checks (the ticket's out-of-scope list names the
Terminal.app click re-test). Nothing to close here.

## Boundary reads
- LEDGER head read (CURRENT STATE: nextTicket T8a, chainTip stevenvitali/claude-beckon-t8-focus, harness
  claude-code/claude-opus-5-5[1m]/subagent = this session; no switch). OPEN FINDINGS "product bug" row 2026-12-10
  is this ticket. GATE DECISIONS 2026-12-10T07:03:35Z: pre-authorization (fix lands CI-pass + merged; fixed binary
  reinstalled at ~/.local/bin; false crash stops live) and waiver rows.
- Evidence §9(b) read: pid 6659 bg-spare, procStart `Wed Dec  9 20:36:10 2026` (UTC), startedAt 02:12:12Z; local
  reading 01:36:10Z picked; key `…:6659:1796866570`; crash at 06:22:17Z, re-crash after drop + `:0` re-seed at
  06:32:51Z (beckon.97a4d4a6fdff re-posted 06:32:52.9Z).
- Read-only now (2026-12-10T07:15:02Z): pids 6659 and 5649 alive (`TZ=UTC ps -o lstart=` 6659 = Wed Dec  9
  20:36:10 2026); live binary `claude-beckon g1-dogfood-ae25ad2`.
- Baseline at e60b721 (2026-12-10T07:14Z): `go build ./...` green; `go test ./internal/state/... ./internal/agent/...
  ./internal/store/...` green (Go 1.27.4).

## Requirements
- R1 `procStart` (REQ-AR-13): return the UTC reading; re-read local only when the UTC reading is later than
  `startedAt + procStartSlack`; return the local reading only if it is not later than `startedAt + slack`; else
  zero. Never "closer to startedAt". Doc comments on `procStartLayout`, `procStartSlack`, `procStart`.
- R2 start adoption guarded by liveness (REQ-AR-13, REQ-A-16), "contradicts" = `alive(pid, zero) && !alive(pid,
  start)`: an unknown-start session never adopts / is never re-keyed to a contradicting start; dead pid → base
  adoption (spool replay joins restored `:0`); a contradicting registry reading is not applied in `Observe` unless
  its non-empty sessionId equals the matched session's SessionID (status applies, start not adopted); a stale record
  of a reused pid never moves state nor overwrites Job/Name/Version/Needs/SessionID via `refresh`; covers every
  path that sets/changes a start.
- R3 `Health.registry_start_mismatch` (REQ-ST-6), additive, documented in ADR-019 (always written vs omitempty);
  once per distinct (dir, pid, start) per daemon run (in-memory set, not persisted); counted at the `Observe`
  no-session path and at the refused adoption. No doctor rendering.
- R4 tests (a)–(e) + the converted `TestProcStart` pin in its own commit.
- R5 ADR-019 amending ADR-011's "procStart is UTC" bullet (ADR-011 text untouched); records the parser/engine split.
- R6 live re-check on the operator's install (scripted reinstall, restart, ≥ 30 min observation).
- Invariants 1–10 (manifest) and operating clauses (manifest § Operating rules): one gap row each.
- Out of scope: startup stale-block burst / REQ-PO-8 (T9); events.log mixed TZ (T9); focus attach for `error` bg
  sessions (raise as OPEN FINDING if needed; no focus change); Terminal.app click re-test and GATE-G1 disposition;
  hook-test flakes; doctor output for the counter; any change to internal/proc, hook, policy, notifiers, state.json
  beyond the one field; any spec change.

## Acceptance criteria
- AC1 procStart table across 7 zones + gap rows + impossible/local/zero/garbage/DST rows; live-case UTC−5 row fails
  on base. *(engineered)*
- AC2 engine replay (UTC−5; agents seed → registry readings via claudecode → liveness + re-listings ≥ 2 ExitedTTL,
  Seen on Error): no CauseCrash, no "Exited unexpectedly" banner through the policy core, one session keyed by the
  real start, no `:0` duplicate; fails on base. *(fixture-verified)*
- AC3 guard checks: skew ±14 h (both preconditions) → no crash, no re-key, counted once per distinct start; fails
  without the guard even with the procStart fix; pid reuse never moves/overwrites; dead-pid replay joins `:0`.
  *(engineered)*
- AC4 state.json compatibility both ways; existing golden / crash-matrix / TestProcStart green; converted pin in its
  own commit. *(engineered)*
- AC5 live re-check: (i) recorded starts == `TZ=UTC ps -o lstart=`; (ii) ≥ 30 min, no new `cause:crash` for a pid
  alive at the end, no new false banner; (iii) `registry_start_mismatch` read; leftover banners reported.
  *(live-executed)*
- AC6 universal phase-gate AC. *(agentic)*

## Plan
- **Scope:** internal/agent/claudecode/registry.go (+ registry_test.go), internal/state/engine.go, session.go
  (Health field), new tests internal/state/startguard_test.go (package state: (c) (d) (e)) and
  internal/state/replay6659_test.go (package state_test: (b) with claudecode + policy), internal/store/store_test.go
  (state.json compatibility both ways), docs/adr/ADR-019 + regenerated README. No ask-first boundary beyond the one
  additive state.json field (ADR-010 schema 1 allows additive fields). Verification targets: `go build ./... && go
  vet ./... && go test -race ./...` + gofmt; cross-build vet on the CI's 6 targets is unaffected (pure Go).
- **Approach:**
  1. `procStart`: UTC unless impossible (> startedAt + 1 h); then local only if that is possible; else zero.
  2. `Engine.contradicts(pid, start)` = `!start.IsZero() && alive(pid, 0) && !alive(pid, start)`;
     `Engine.mismatch(dir, pid, start)` counts once per `Key(dir, pid, start)` in an unexported per-engine set.
     `lookup`'s adoption branch refuses (counts, skips) a contradicting start. `Observe` pre-empts a registry reading
     whose exact key is unknown and whose start contradicts: counts it, matches the pid's live session with start
     unknown, and applies the reading (with its start blanked, so nothing is adopted) only when its non-empty
     sessionId equals that session's SessionID; else drops it before `refresh`. `Reconcile` already skips a
     contradicting reading (`!alive(pid, start)`), `create` only keys new sessions, `Restore` replays recorded keys:
     no other path sets a start.
  3. `Health.RegistryStartMismatch` `json:"registry_start_mismatch"`, always written (like its siblings).
- **PR shape:** commit 1 converts the TestProcStart pin (BM-TEST-01, its own commit, together with nothing else);
  commit 2 the fix + tests + ADR + run ledger; commit 3 the closeout.

## Test matrix
| AC | test | kind | fails on base? |
|---|---|---|---|
| AC1 | claudecode `TestProcStartReadings` (table: live case × 7 zones; gaps 0 s/59 m/61 m/4 h/6 h/9.67 h in UTC−5; east-zone local rendering; both impossible → zero; startedAt 0; garbage; America/New_York across the 2026-11-01 DST change ×2) | unit | yes (UTC−5 live row, 4 h/6 h gaps, NY row) |
| AC1/AC4 | claudecode `TestProcStart` (converted pin: UTC−5 reading 5 h before startedAt is a pre-started process → UTC) | unit | yes (by design) |
| AC2 | state_test `TestLiveCase6659Replay` (UTC−5; sanitised bg/shell record via claudecode.PollSessions; agents seed `:0`; PollRegistry every 2 s, Tick, re-listing every 30 s, Seen on any Error, 35 min ≥ 3 ExitedTTL; policy core with notify.Fake) | fixture replay | yes (crash → seen → exited → drop → `:0` → re-crash) |
| AC3 | state `TestSkewedStartNeverCrashesALivePid` (`:0` and hook-created preconditions × 58 skews, injected directly; counter == 58 after feeding each twice; sessionId-matching reading's status applies) | unit | yes |
| AC3 | state `TestStaleRecordOfAReusedPid` (hook-created and `:0` live sessions; stale record with the dead process's start + other sessionId/job/name) | unit | `:0` variant yes |
| AC3 | state `TestDeadPidReplayJoinsRestoredSession` (Restore a `:0` session; pid dead; replayed hook event with the real start joins it; no duplicate, no crash) | unit | no (regression guard) |
| AC4 | store `TestHealthCompatibility` (new JSON → schema-1 Health copy; old schema-1 state.json → Read with new code) | unit | no (guard) |
| AC4 | existing TestGoldenTraces / TestGoldenTraceBanners / crash matrix (daemon) / TestProcStart | regression | n/a |
| AC5 | live: reinstall, kickstart, ≥ 30 min loop: starts vs `TZ=UTC ps -o lstart=`, events.log `cause:crash`, `terminal-notifier -list ALL`, `registry_start_mismatch` | live | n/a |

## Progress
- 2026-12-10T07:13:31Z — Phase 0: branch created from e60b721; spec, LEDGER head, DEFERRALS, evidence §9(b),
  anchors read. Anchors confirmed unchanged: registry.go 38–45 / 147 / 187–205; engine.go lookup 129–165, Observe
  528–542, Reconcile 693–708, CheckLiveness 740–770; session.go Health 220–229, Key 233; proc.Alive 41–50.
- 2026-12-10T07:19Z — commit b2247cb: TestProcStart's local-rendering pin converted on its own (BM-TEST-01; red at
  that commit by design, green with the fix).
- 2026-12-10T07:22Z — Phase 2: procStart rule, `contradicts`/`mismatch`, lookup guard, Observe pre-emption,
  `Health.RegistryStartMismatch`; tests (a)–(e) + compatibility; ADR-019 + adr-index. `go vet ./...` and
  `go test -race ./...` green except REQ-AG-2's neutrality test, which caught Claude Code field names in the
  replay test's inline record → moved the sanitised record to internal/state/testdata/registry-bg-spare-6659.json
  (testdata is exempt), green.
- Base checks (code reverted to e60b721, new tests kept): TestProcStart + TestProcStartReadings fail (live UTC−5
  row, 4 h gap, both-impossible ×2, both New York rows); TestLiveCase6659Replay fails with 4 CauseCrash, 4
  "Exited unexpectedly" posts and the session keyed `…:6659:1796866570`; TestSkewedStartNeverCrashesALivePid and
  TestStaleRecordOfAReusedPid (`:0` variant) fail; TestDeadPidReplayJoinsRestoredSession passes (regression guard,
  as the contract allows). Guard only (base procStart): the replay has no crash but stays keyed `…:6659:0` → fails.
- Mutations (scratch run.py, each reverted): M1 no lookup guard, M2 no Observe pre-emption, M3 contradicts ignores a
  dead pid, M4 no de-dup, M5 no sessionId check, M6 the old nearness window, M7 an impossible local reading kept,
  M8 no count at the lookup refusal → 8/8 caught.
- Size: 469 changed Go lines (+450 −19; non-test 68 + 14 deleted; tests 386) vs the 400 budget (1.17×). The guard
  needed only lookup/Observe (no split trigger); the overrun is test lines; budget not relaxed, recorded as a
  deviation.

- 2026-12-10T07:32:05Z — Phase 3: fresh-context review (sub-agent: spec + diff + files only): verdict "approve after fixing 1 and
  3, deciding 2". Triage below. Re-verified after the fixes: gofmt clean, `go vet ./...` (darwin, linux),
  `GOOS=windows go build ./...`, `go test -race ./...` green; mutations M1–M8 re-run 8/8 caught. Size now **400**
  changed Go lines (+380 −20) = the budget. Commits reordered: 5664437 fix (TestProcStart's old pin red there, its
  only failure) → c3517d1 pin conversion on its own (BM-TEST-01); tree identical to the pre-reorder commit.
- 2026-12-10T07:32:05Z — **Announcement before the visible action (project rule):** the live stage now restarts the operator's
  `com.claude-beckon.daemon` with the T8a binary (pre-authorized, GATE DECISIONS 2026-12-10T07:03:35Z). The
  daemon's start-up reconciliation may remove stale banners (policy.Reconcile, ADR-017); nothing is removed by hand,
  no banner is clicked, no window is focused, no session is killed, no settings.json / plist / hook is touched.

- 2026-12-10T07:32:13Z — reinstall + kickstart done (Evidence log E-live). Pushed; PR #10 opened (base `main`).
- 2026-12-10T07:37:25Z — CI #10 @c3517d1 attempt 1: `test (macos-latest)` red in the Hook gate step:
  `TestHookGate` in-process p99 14.62 ms > 10 ms (run 48496719893), the known load flake (LEDGER OPEN FINDINGS
  2026-12-09, T6). internal/hook and the hook command are untouched, and the hook path never calls procStart or the
  engine. The one allowed re-run was started (`gh run rerun 48496719893 --failed`); budget not relaxed.

## Review triage (fresh-context reviewer, diff e60b721..working tree)
| # | sev | finding | disposition |
|---|---|---|---|
| 1 | major | 469 changed Go lines > 400 budget | fixed: tests compacted (helpers folded, assertions merged, compat test shortened, replay calls `Engine.Reconcile` directly instead of a lister wrapper) → 400, budget not relaxed |
| 2 | minor | a hook event with a contradicted start creates its own session, which liveness then ends | decided + pinned: kept (that process is gone; REQ-A-16 gives it its own key, as base did for any gone process's event); the skew test asserts its own session exists and the live `:0` is not re-keyed; ADR-019 states it |
| 3 | minor | pin commit red at its own commit | fixed: reordered (fix → conversion); the fix commit's only failure is the old pin, as BM-TEST-01 expects |
| 4 | minor | revisit trigger fires on stale-file + pid-reuse too | fixed: ADR-019 consequence names both causes and the triage |
| 5 | nit | counter cumulative across restarts | fixed: ADR-019 says so |
| 6 | nit | "costs nothing" only when healthy | fixed: qualified |
| 7 | nit | second NY row does not cross DST | fixed: renamed "New York local fallback, after the DST change" (the first NY row crosses it) |
| 8 | nit | Observe repeats the lookup | fixed: reuses the matched session |
| 9 | nit | replay builds its own banner harness | accepted: same components as banners_test.go's (policy.New + notify.Fake + config defaults); `replayBanners` only replays trace dirs; noted in the PR |
| 10 | nit | MkdirAll error ignored | fixed |

## Gap table
Spec re-read in full from disk (unchanged since e60b721) and the list rebuilt; it matches the Phase 0 extraction (no
drift). Evidence is the code at c3517d1.

| item (spec §) | required layer | achieved layer | status | evidence | note |
|---|---|---|---|---|---|
| D1 procStart: UTC; local only if UTC impossible (> startedAt+slack) and local possible; else zero; no nearness | engineered | engineered | met | registry.go:198 `procStart`; TestProcStartReadings; M6/M7 caught | doc comments on procStartLayout (42), procStartSlack (48), procStart updated |
| D2 guard: unknown-start session never adopts / re-keyed to a contradicting start | engineered | engineered | met | engine.go:136 `contradicts`, :175 lookup refusal; TestSkewedStartNeverCrashesALivePid; M1 caught | |
| D2 dead pid adopts as base (spool replay joins `:0`) | engineered | engineered | met | `contradicts` requires `alive(pid, 0)`; TestDeadPidReplayJoinsRestoredSession; M3 caught | |
| D2 contradicting reading not applied unless sessionId matches (status applies, start not adopted) | engineered | engineered | met | engine.go:566 Observe pre-emption; skew test asserts Background from the reading, key unchanged; M2/M5 caught | |
| D2 stale record of a reused pid never moves state / overwrites Job/Name/Version/Needs/SessionID | engineered | engineered | met | returns before `refresh`; TestStaleRecordOfAReusedPid (both preconditions) | |
| D2 every path that sets/changes a start | engineered | engineered | met | lookup (only re-key site); create keys new sessions; Restore replays keys; Reconcile skips `!alive(pid,start)`; Apply → lookup (hook path pinned in the skew test) | hook event of a gone process keys its own session (review #2, ADR-019) |
| D3 `registry_start_mismatch`, additive, ADR-019 says always written | engineered | engineered | met | session.go:232; engine.go:142 `mismatch`; TestHealthCompatibility | |
| D3 once per distinct (dir,pid,start) per run, in-memory set, both sites | engineered | engineered | met | engine.go:45 `mismatched` (New); counted in Observe and lookup; skew test count == 58 after two passes (+1 for the hook event); M4/M8 caught | |
| D4 tests (a)–(e); (a)(b)(c) fail on base, (d)(e) guards | engineered | engineered | met | Progress "Base checks": (a)(b)(c) fail on base; (d) `:0` variant fails on base; (e) passes on base (allowed) | (b) builds the policy core like banners_test.go's harness (review #9) |
| D4 converted TestProcStart pin in its own commit, not relaxed | engineered | engineered | met | c3517d1 (only that test's lines); 5664437's only failure is the old pin | |
| D5 ADR-019 (fallback, guard, counter, revisit trigger); ADR-011 text untouched | engineered | engineered | met | docs/adr/ADR-019-…md; `git diff e60b721 -- docs/adr/ADR-011*` empty; README regenerated by adr-index.sh | |
| D6 live re-check | live-executed | live-executed | met | Evidence log E-live | reinstall exactly as scripted; rollback not needed |
| AC1 procStart table (7 zones, gaps, east local, both impossible, startedAt 0, garbage, NY DST) | engineered | engineered | met | TestProcStartReadings; live UTC−5 row fails on base | |
| AC2 engine replay over ≥ 2 ExitedTTL with Seen: no crash, no banner, one session at the real key, no `:0` | fixture-verified | fixture-verified | met | TestLiveCase6659Replay (35 min = 3.5 TTL, sanitised live record through claudecode.PollSessions); base: 4 crashes + 4 banners | |
| AC3 skew ±14 h both preconditions; pid reuse; dead-pid replay | engineered | engineered | met | startguard_test.go:49/92/114; fails with the guard removed and procStart fixed (M1/M2) | |
| AC4 state.json both ways; existing golden/crash-matrix/TestProcStart green; pin own commit | engineered | engineered | met | TestHealthCompatibility; `go test -race ./...` green (TestGoldenTraces, TestGoldenTraceBanners, daemon crash matrix) | |
| AC5 live (i)(ii)(iii) | live-executed | live-executed | met | E-live: 36 checks over 35.8 min, 21/21 starts == `TZ=UTC ps -o lstart=` each time incl. pid 6659 (pre-started 5.6 h); 0 new crash, 0 new posts; counter 0 | leftover banner reported |
| AC6 universal phase-gate | agentic | — | (closeout) | this ledger, PR body, BUILD_INDEX, LEDGER | |
| Out of scope respected | — | — | met | diff touches only claudecode/registry*, state/{engine,session}.go + tests, store_test, ADR-019; no proc/hook/policy/notify/focus/doctor change; no spec change | |
| Size budget 400 changed Go lines | — | — | met | `git diff e60b721 --numstat -- '*.go'`: +380 −20 = 400 | |
| Inv 1 hook never harms | — | — | met (n/a) | hook untouched |
| Inv 2 single writer | — | — | met | only the engine increments the counter; the daemon writes state.json |
| Inv 3 injection safety | — | — | met (n/a) | no shell/AppleScript change |
| Inv 4 settings.json safety | — | — | met | not touched (live stage included) |
| Inv 5 no network | — | — | met | no new import; deps test green |
| Inv 6 tolerant parsing | — | — | met | an impossible reading degrades to zero / pid match, a contradicted one to a count, never a crash |
| Inv 7 absolute paths / AppleScript timeouts | — | — | met (n/a) | unchanged |
| Inv 8 installed artifact has uninstall + doctor | — | — | met (n/a) | nothing installed by the product change |
| Inv 9 no secrets | — | — | met | fixture sanitised (cwd /Users/u/work, ids zeroed, name shortened) |
| Inv 10 reserved strings / ids | — | — | met | no reserved id stamped |
| Op Clock | — | — | met | every stamp from `date -u` |
| Op CI | — | — | (closeout) | ci-boundary.sh read |
| Op Status layers | — | — | met | layers stated per row |
| Op Gate records | — | — | met (n/a) | no gate words recorded by this run |
| Op Production (BM-PROD-01) | — | — | met | the scripted reinstall exactly as the header: backup, temp build + mv, kickstart; pre-state captured; rollback script ready |
| Op Tests (BM-TEST-01) | — | — | met | no living-record pin; the pin converted in its own commit |
| Op Harness | — | — | met | header line |
| Op Records (BM-HIST-01) | — | — | (closeout) | `--staged` |
| Op Reporting | — | — | met | layer named in every progress line |
| Op never touch live config | — | — | met | no settings.json/plist/hook edit; no session killed |
| Op consent before visible actions | — | — | met | announced in Progress 07:32:05Z before the restart; pre-authorized |
| Op spec first | — | — | met | conformance fix; no behaviour beyond REQ-AR-13/PO-6 as written |

## Evidence log
- **E-unit** — `go test -race ./...` green at c3517d1 (2026-12-10T07:31:39Z); gofmt clean; `go vet` darwin + linux;
  `GOOS=windows go build ./...`. New tests: TestProcStartReadings (25 rows), TestProcStart (converted),
  TestLiveCase6659Replay, TestSkewedStartNeverCrashesALivePid (2 × 58 skews × 2 passes), TestStaleRecordOfAReusedPid,
  TestDeadPidReplayJoinsRestoredSession, TestHealthCompatibility.
- **E-base** — see Progress "Base checks" (base replay: 4 CauseCrash + 4 "Exited unexpectedly", key
  `…:6659:1796866570`).
- **E-mut** — M1–M8 8/8 caught (scratch run.py; engine.go/registry.go restored and diffed after each run).
- **E-live** (BM-PROD-01, the header's scripted path):
  - Pre-state 2026-12-10T07:32:08Z: binary `claude-beckon g1-dogfood-ae25ad2 (none) built unknown darwin/arm64`,
    sha256 01fdeab843a07cf3e709350387c098a7652064a142dece81b5e4f89a1e912c1f; backup
    `~/.local/state/claude-beckon/backup/claude-beckon.g1-dogfood-ae25ad2` (same sha256); `state.json` copied to
    `backup/state.json.g1-dogfood-ae25ad2`; events.log tail (50 lines) and `terminal-notifier -list ALL` kept in the
    run's scratch; launchd `state = running`, pid 88912. Banners listed: 4 "Asked you a question" (06:22:17Z
    burst), beckon.97a4d4a6fdff "Exited unexpectedly" (06:32:52Z, pid 6659), beckon.85b63d333d78 (needs input).
  - Rollback ready (not used): `cp -p …/backup/claude-beckon.g1-dogfood-ae25ad2 ~/.local/bin/claude-beckon.new && mv -f
    ~/.local/bin/claude-beckon.new ~/.local/bin/claude-beckon && launchctl kickstart -k gui/$(id -u)/com.claude-beckon.daemon`.
  - Reinstall 2026-12-10T07:32:13Z: `go build -ldflags "-X main.version=t8a-c3517d1" -o ~/.local/bin/claude-beckon.new
    ./cmd/claude-beckon && mv -f …new …/claude-beckon && launchctl kickstart -k gui/$(id -u)/com.claude-beckon.daemon`.
    New binary sha256 827771346af2c234028e5c2a7fb72e48ebfe4d1d5fff090b7376b98a6f5f2036, `version` → `t8a-c3517d1`;
    launchd pid 99089 started 07:32:13Z (after the mv: the running process is this build); state.json
    `daemon.version` = `t8a-c3517d1` at every check. daemon.log 0 bytes. No settings.json, plist or hook touched.
  - At restart (07:32:13.6Z) the engine seeded pid 6659 from its registry record at the **real** key
    `~/.claude-episteme:6659:1796848570` (20:36:10Z), state background (`cause: new`), no post.
  - Observation 07:32:48Z → 08:07:59Z (**35.8 min**, 36 read-only checks, one a minute; ≥ 3 ExitedTTL):
    - (i) every check: **21/21** live non-ended sessions with a registry record have recorded start ==
      `TZ=UTC ps -o lstart=` (to the second), including pid 6659 (a bg-spare claimed 5.6 h after it started: the
      pre-started case was present live). No non-ended session with a gone pid.
    - (ii) events.log after the restart: **0** `cause: crash` changes, **0** posts (one `remove`: beckon.85b63d333d78
      at 07:39:56Z, its session unblocked); 47 turn / 24 stop / 1 unblocked changes. `terminal-notifier -list ALL`
      held exactly one "Exited unexpectedly" banner at every check (the leftover below), no new one. The false
      banner for `[episteme] operator-session-A (5)` **did not recur**; on the base it re-posted after
      each drop + re-seed (06:22:17Z, 06:32:52Z).
    - (iii) `registry_start_mismatch` = **0** at every check (written in state.json `sources`).
  - Leftovers from before the fix, not removed by hand: two ended `error` sessions restored from the base build's
    state.json — `~/.claude-episteme:6659:1796866570` (the wrong key, banner beckon.97a4d4a6fdff still listed:
    the restart kept it because its session still exists, ended and unseen) and `~/.claude:5649:1796848570`
    (correct key; pid 5649 really exited at 07:17:12Z under the base build, no SessionEnd, so REQ-PO-6 posted
    beckon.8548668c74a0; that banner was already gone from the list at the pre-state capture). `CheckLiveness`
    skips ended sessions, so neither affects (i). They clear when the operator clicks/dismisses them.
  - Other: `agents_failed` = 1 (one `claude agents --json` failure in the window, counted, harmless).

## Evidence report
**PR:** #10 (https://github.com/SteveVitali/claude-beckon/pull/10), base `main`.

| AC | required | achieved | status | evidence |
|---|---|---|---|---|
| AC1 procStart table | engineered | engineered | met | TestProcStartReadings; live UTC−5 row fails on base |
| AC2 engine replay | fixture-verified | fixture-verified | met | TestLiveCase6659Replay; base: 4 crashes, 4 banners |
| AC3 guard checks | engineered | engineered | met | startguard_test.go (skew ×58 both preconditions, pid reuse, dead-pid replay) |
| AC4 state.json compat; existing tests; pin commit | engineered | engineered | met | TestHealthCompatibility; suite green; c3517d1 |
| AC5 live re-check | live-executed | live-executed | met | E-live: 35.8 min, 21/21 starts match ×36, 0 crash, 0 new banner, counter 0 |
| AC6 phase-gate | agentic | agentic | met (at close) | this ledger, ADR-019, BUILD_INDEX, LEDGER, CI |

- **Gap analysis:** first implementation complete against D1–D5; the review closed a budget overrun (469 → 400),
  pinned the hook-path decision, reordered the pin commit, and sharpened ADR-019 (gap table above).
- **Deviations:** none from the spec. Size exactly at the 400 budget.
- **Deferrals:** none opened, none closed (no OPEN row is T8a's).
- **Finding raised (→ T9):** focus picks the attach adapter for an ended `error` background session instead of
  REQ-CL-4's exited fallback (evidence §9(b)); after this fix such a session's process is really gone → LEDGER OPEN
  FINDINGS.
- **CI:** see the `ci:` line at close.

## Evidence report
(Phase 6)
- **External:** PR #10 was merged into `main` by SteveVitali at 2026-12-10T07:44:17Z (GitHub merge time), merge commit
  4b783d0, at the CI-green code head c3517d1, during the live observation (pr-chain-merge loop; ext:merge-in-order).
  051e034 (this ledger, the PR body) and the closeout commit reach `main` through the next PR on this chain.
- **Closed:** 2026-12-10T08:12:00Z — PR #10 (base main), code head c3517d1
- **ci: pass #10@c3517d1 (test (macos-latest) 48496719893; windows-build 48496719893; test (ubuntu-latest) 48496719893; lint 48496719893)** — attempt 1 failed (test (macos-latest): TestHookGate p99 14.62 ms > 10 ms, the known load flake, LEDGER
  OPEN FINDINGS; internal/hook untouched); passed on the one re-run.

> Redacted 2026-12-10T09:08:58Z: 1 item(s) replaced by placeholders under ADR-020 (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z); earlier commits keep the original text.

# Run ledger — CAP.1 · Capstone gap analysis (coverage matrix, seam hunt)

- **Spec:** docs/tickets/16_CAP.1__capstone-gap-analysis.md
- **Base:** stevenvitali/claude-beckon-t13-release @ 1e2882fbce94c0536e4dd4d5853c81596c59bb65 (chainTip; fully merged into main: PR #17 → f254f4f; v1.0.0 from 6d96121). PR base `main`. pinnedBaseSha d6c4fed.
- **Branch:** stevenvitali/claude-beckon-cap1
- **Config:** implement-spec `gap_analysis=true live_verification=false`; autonomous=true; worktree /Users/stevenvitali/claude-beckon-build; independence rule: verdicts committed before any `docs/build/runs/*`, `pr/*`, `BUILD_INDEX.md` read
- **Harness:** claude-code/claude-opus-5-5[1m]/subagent
- **Skills:** agent-skills 7b8089f (/Users/stevenvitali/agent-skills-extstate-fix)
- **Started:** 2026-12-10T19:15:11Z
- **Closed:** 2026-12-10T19:37:38Z
- **ci:** pass #18@3e6c879 (brew-rehearsal (macOS) 48629651257; brew-rehearsal (Linux, brew services) 48629651257; brew-rehearsal (Linux, init first) 48629651257; test (macos-latest) 48629651257; test (ubuntu-latest) 48629651257; windows-build 48629651257; privacy 48629651257; lint 48629651257; release-rehearsal 48629651257)

## Deferrals read
`docs/tickets/DEFERRALS.md` read in full at 2026-12-10T19:16Z, before any verdict. Its OPEN rows are D-T8-3,
D-T9-4, D-T10-1…D-T10-10, D-T11-1, D-T11-2 and D-T12-3; all of them belong to the operator, with trigger
GATE-ACCEPT. CAP.1 closes no row: closure is CAP.3's, and the live legs are the operator's. It cites the OPEN rows
as owed legs and opens D-CAP.1-1 and D-CAP.1-2.

## Requirements
1. `docs/build/COVERAGE_MATRIX.csv`: one row per `REQ-[A-Z]+-[0-9]+` id, with exactly the ticket's 15 columns
   (the last four appended), BM-VERDICT-01 verdicts and BM-STATUS-01 domains.
2. `docs/build/CAPSTONE_GAP_ANALYSIS.md`: method and commands; roll-ups by verdict and by family; the seam hunt;
   the top gaps with routing (CAP.3 / accept / DEFERRALS).
3. Independence: verdicts committed before any run ledger is read.
4. The live-read citations (BM-TAIL-04).
5. Out of scope: closing gaps (CAP.3); there is no CAP.2 or REC in the minimal tail.

## Acceptance criteria
AC1 one row per id · AC2 evidence for MET/MET-DIFFERENTLY · AC3 MET-DIFFERENTLY ADR names the id · AC4
MET-ENGINEERED owed legs are OPEN/PARTIAL rows naming the id · AC5 no MET on an open row, achieved ≥ required · AC6
WAIVED ADR quotes the operator, has a revisit trigger · AC7 verdicts before any run ledger read · AC8 live-read
citations · AC9 the universal phase-gate AC.

## Plan
1. Read the spec in full, the manifest, DEFERRALS, the ADRs, the LEDGER head and its OPEN FINDINGS (as leads).
2. Index the tree: every REQ occurrence in code, workflows and docs; every test with its `file:line`.
3. Run `go test ./...`, the load-sensitive tests under `-race`, and the 10-minute budget.
4. Probe production read-only, and read the stack's CI.
5. Judge each id, check the leads at their source, and run the seam hunt.
6. Write the matrix with a generator plus a deterministic AC checker (outside the tree). Commit and push the
   matrix, the analysis and the D-rows.
7. Read the run ledgers, cross-check them, and record any post-read re-verdicts separately (§9).
8. Open the PR, read CI, close out.

## Test matrix
AC1–AC6 are checked by `check_matrix.py` (scratchpad; it reads the CSV, the spec, DEFERRALS.md and docs/adr).
Negative runs: a MET-ENGINEERED leg pointing at a row that does not name the id, and a MET-DIFFERENTLY ADR that
does not name the id; both are caught. AC7 is checked by the commit/read timestamps. AC8 by the §3 records. No
product code changes, so no product test is added (living-record pins are never written: BM-TEST-01).

## Progress
- 19:15:11Z: branch created from 1e2882f; spec, manifest, DEFERRALS, ADR headers, LEDGER head read.
- 19:15–19:17Z: `go test -count=1 ./...` → 22 ok.
- 19:17–19:19Z: `-race -count=2` of the three load-sensitive cmd tests → ok.
- 19:19Z: production probes P1–P6 and the CI stack read.
- 19:20–19:30Z: the 10-minute budget run → PASS.
- 19:16–19:30Z: verdicts, the seam hunt, the D-rows; matrix generated and checked.
- 19:30:29Z: matrix commit `cf4dda4`, pushed 19:30:34Z.
- 19:30:38Z: first read of `BUILD_INDEX.md` / `runs/` / `pr/`.
- 19:31–19:33Z: cross-check, 4 re-verdicts (§9 of the analysis).
- 19:33:59Z: PR #18 opened; 19:37:17Z: CI read `pass #18@3e6c879` (9 checks, run 48629651257).

## Gap table
| item | required layer | achieved layer | status | evidence |
|---|---|---|---|---|
| AC1 one row per id | engineered | engineered | met | checker: 153 rows = 153 spec ids, no duplicates |
| AC2 evidence | engineered | engineered | met | checker: every `path:line` resolves in the tree |
| AC3 MET-DIFFERENTLY ADRs | engineered | engineered | met | ADR-012/017/018/021/024/026: Accepted, name their ids |
| AC4 MET-ENGINEERED legs | engineered | engineered | met | checker; D-CAP.1-2 names PR-3/D-2/D-4/TS-7 |
| AC5 no MET on open rows; domains | engineered | engineered | met | checker |
| AC6 WAIVED | engineered | engineered | met | ADR-025 quotes "Waive it (Recommended)", has `## Revisit trigger` |
| AC7 independence order | engineered | engineered | met | cf4dda4 committed 19:30:29Z, pushed 19:30:34Z; first read 19:30:38Z |
| AC8 live-read | live-executed (read-only) | live-executed (read-only) | met | CI stack read 19:19:51Z; probes P1–P6 19:19–19:20Z with sha256 |
| AC9 verification green | engineered | engineered | met | go test ok; checker ok; validator ok; CI read at close |
| AC9 new behaviour tested | — | — | n-a | no product behaviour changed |
| AC9 ids stamped | — | — | met | PR states all 153 judged, none implemented |
| AC9 non-automatable → DEFERRALS | — | — | met | D-CAP.1-1 (P), D-CAP.1-2 (H) |
| AC9 ADRs for deviations / owned decisions | — | — | met | the ticket owns the matrix column set and vocabulary (no new decision beyond the template); deviations found are routed to CAP.3's ADRs (GATE-ACCEPT list) |
| AC9 BUILD_INDEX + LEDGER advanced | — | — | met at close | closeout commit |
| Op: clock | — | — | met | every stamp from `date -u` or git/GitHub event times (named) |
| Op: CI | — | — | met at close | `ci-boundary.sh --ticket CAP.1 --stack` → logs/ci-CAP.1.json |
| Op: status layers | — | — | met | matrix domains; the AC layers above |
| Op: gate records | — | — | n-a | no gate in this ticket; no operator words recorded |
| Op: production | — | — | met | read-only probes only; production touched: none |
| Op: tests (BM-TEST-01) | — | — | met | no living-record pin added (the checker lives outside the tree) |
| Op: harness | — | — | met | header + LEDGER `harness:` unchanged |
| Op: records (BM-HIST-01) | — | — | met | DEFERRALS rows appended at the end; `check-build-memory.sh --staged` clean |
| Op: reporting | — | — | met | final report line names the layer |
| Project: never touch live Claude Code config | — | — | met | sandbox HOMEs only; the LaunchAgent, `~/.claude*/settings.json`, `~/.local/bin` untouched |
| Project: consent before visible actions | — | — | met | no banner posted, no window opened, nothing installed |
| Project: spec first | — | — | met | no behaviour change; spec text gaps → D-CAP.1-1 |
| Project: privacy | — | — | met | `tools/privacy-check.sh --staged` clean at each commit; P6 clean |
| Invariants 1–10 | — | — | re-checked | `CAPSTONE_GAP_ANALYSIS.md` §6 |

## Evidence log
- **E1 (2026-12-10T19:15–19:17Z).** `go test -count=1 ./...`: 22 packages `ok`, exit 0. Load average ≈ 36.
- **E2 (19:17–19:19Z).** `go test -race -count=2 -run 'TestStatusLineGate|TestIntegrationFakeClaudeThroughHookIntoDaemon|TestDaemonProcessKillAndRestart' ./cmd/claude-beckon/`:
  `ok` in 74.885 s, exit 0, load average 36.6.
- **E3 (19:20:06Z–19:30:07Z).** `BECKON_BUDGET_DURATION=10m … TestDaemonResourceBudget`: "30 sessions, 400 events
  over 10m0s: CPU 0.664% steady, 0.670% whole run (daemon 1.906s + children 2.113s), peak RSS 16.0 MB, 187 banner
  posts", PASS (600.54 s).
- **E4 (19:19:46Z).** `ci-boundary.sh --ledger docs/build/LEDGER.md --stack --no-wait` → `ci: not-applicable
  (chainTip: no open PR at chainTip …)`, read_at 19:19:51Z, record sha256 `3271c463…fc41f7932`.
- **E5 (19:19:04Z–19:20:02Z).** Probes P1–P6; ids, results and sha256 in `CAPSTONE_GAP_ANALYSIS.md` §3. All were
  read-only. The privacy check used the operator's local denylist and printed nothing (exit 0).
- **E6 (19:30Z).** `check_matrix.py` → "OK: all deterministic matrix ACs hold" (pre- and post-read matrices).
  `check-build-memory.sh .` → no violations; `--staged` → no violations; `tools/privacy-check.sh --staged` → 0.
- **E7 (19:30:29Z).** Commit `cf4dda480f005de57da1737ba8cffebd4856ba0b` (matrix sha256 `57e3e5be…7324147`),
  pushed 19:30:34Z. First run-ledger read at 19:30:38Z.

## Evidence report
The PR body, `docs/build/pr/CAP.1.md`, is this run's evidence report.

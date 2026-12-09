# Build ledger — the machine-state file
<!-- archive pointer slot (fill only when head text is archived): Archived <what> → docs/build/reports/ledger-archive/<file>, sha256 <64 hex> -->

> **OPERATING MODE.** Fresh session: read this ledger, then `docs/tickets/00_MANIFEST.md`,
> then `docs/tickets/DEFERRALS.md`. Run the row named by `nextTicket` via `implement-spec`;
> a gate is a pause, not a block. Resume line:
> `implement-spec spec=docs/tickets/<nextTicket file> worktree=<buildWorktree> base_branch=<chainTip>`
> - **Orient (BM-ORIENT-01):** read `sed -n '1,/^## OPEN FINDINGS/p'` of this file, the RETURN PASS table, its last three PHASE LOG entries, and the next row's manifest line + contract header — never this file, DEFERRALS or BUILD_INDEX whole.
> - **Clock (BM-CLOCK-01):** every date you write is `date -u` at that moment.
> - **CI (BM-CI-01):** read the PR checks at every ticket boundary (`ci-boundary.sh --ledger <this file> --ticket <lastCompleted> --stack`); red, pending or unreadable → `blockedOn`; never stack on red.
> - **Records (BM-HIST-01):** protected regions only gain lines, at their ends; run `check-build-memory.sh . --staged` before every closeout commit.
> - **Harness (BM-HARNESS-01):** record `<harness>/<model-id>/<tier>` in `harness:` and every run-ledger header; a different harness or model is a switch — only at a boundary, on the operator's words.
> - **Digest (BM-DIGEST-01):** `digest.sh --write` at every pause, session end and usage-limit event (+ the project's cadence); stop and ask on red CI, a date not from the clock, tentative words, an unlisted production change, a second human deferral, a harness change or a usage limit — silence is never consent.

## CURRENT STATE

```
projectStatus:   IN_PROGRESS   # NOT_STARTED | IN_PROGRESS | BLOCKED | PAUSED | DONE
nextTicket:      T6
lastCompleted:   T5
blockedOn:       (nothing)
pauseRequested:  false
returnPass:      (none)             # comma-separated ticket ids only
manifest:        docs/tickets/00_MANIFEST.md
canonicalSpec:   docs/claude-beckon-spec.md
memoryRoot:      docs/build
dispatchTarget:  headless · worker=devin/claude-opus-5-5[1m]/high · window=1M · confirmed
buildWorktree:   /Users/stevenvitali/claude-beckon-build
buildBranchBase: stevenvitali/claude-beckon
pinnedBaseSha:   d6c4fed9045ee281d5e7567c479b91ef1f73368d
chainTip:        stevenvitali/claude-beckon-t5-status-cli
benchmarkSet:    N/A
autonomy:        checkpoint
mergePolicy:     AUTO-BOTTOM-UP           # NONE | OPERATOR | AUTO-BOTTOM-UP
round:           1
harness:         devin/claude-opus-5-5[1m]/headless   # optional: <harness>/<model-id>/<tier>
updatedAt:       2026-12-09T18:40:40Z
```

## OPEN FINDINGS

(none — carry cross-ticket findings here; not per-ticket blocks)
- 2026-12-09 — tooling seam (found in T1): while `drive-build.sh` runs, its lock dir `docs/build/LEDGER.md.drive-lock` sits in the memory root and `check-build-memory.sh` tree mode reports it as a layout violation. Workers validate the committed tree from a clean worktree instead (T1: no violations). The fix belongs in agent-skills (move the lock out of the memory root, or allowlist it), not in this repo; the lock is never removed by a worker.
- 2026-12-09 — tooling seam (found in T4): `internal/hook` TestRunEndsByTheDeadline (T2) is timing-flaky: it allows 50 ms around a 40 ms deadline, and a busy runner overshoots (PR #5 macOS run 48369170858: 51.07 ms, green on re-run; locally 1 in 120 at 86 ms under load). T4 did not touch internal/hook. A fix belongs in its own ticket (an insert, or with T9's degraded-mode hook work), never a relaxed budget inside an unrelated ticket.

## GATE DECISIONS

<!-- Append rows at the END, newest last. date = `date -u +%FT%TZ` at receipt; answer = the operator's
     exact words in quotes + channel; consequence = the recorder's labelled reading; kind ∈ decision |
     pre-authorization | confirmation | waiver | correction. A decomposition never writes a decision row. -->
| date | ticket | gate | item | answer (verbatim) | consequence | kind |
|---|---|---|---|---|---|---|
| 2026-12-09T07:58:28Z | * | dispatch | worker effort | "Ok, let's start orchestrate-build but the fresh implement-spec devin agents should use Claude Opus 5.5 1M high not xhigh effort. Proceed" (CLI chat) | every ticket worker runs `devin --model claude-opus-5-5-high` (1M); supersedes the xhigh in Decomposition decisions; also the go-ahead for SETUP and headless dispatch with unattended writes (`--yolo`) | correction |
| 2026-12-09T15:31:18Z | T1 | external | ext:retargeted-false-positive | "Fix the script (Recommended)" (CLI question tool) | fix external-state.sh to accept `<branch>@<sha>` in the BUILD_INDEX base cell (agent-skills PR #20, branch stevenvitali/external-state-base-sha); the loop runs from that fixed clone until #20 merges | decision |
| 2026-12-09T15:38:11Z | * | external | ext:merge-in-order | "you can merge PR's when they're ready. please do that now and in future and continue" (CLI chat) | the orchestrator merges each chain PR bottom-up into its base with a merge commit once its CI reads pass and it is not the ticket in progress; also covers tooling PRs it opened (agent-skills #20) · expires: GATE-ACCEPT · voided-by: the operator revoking it, or a red/pending CI read on the PR to be merged | pre-authorization |

## RETURN PASS

| ticket | gates | what the operator must do | re-run line |
|---|---|---|---|

## PHASE LOG — Round 1

<!-- The LAST region and the only append target: new entries go at EOF; a new round opens
     `## PHASE LOG — Round <n>`. One entry per event, <= 2 KiB, no markup before the kind:
     `<date -u +%F> — <ID> <kind> — branch · PR · base · summary · **Verify:** … · **Deferrals:** … · **Deviations:** … · chainTip → … · next → …`
     with optional `· ci: … · layer: … · harness: …`. kind ∈ done | blocked | inserted | split | gate |
     pause | round | correction | restored | repair | harness-switch | retroactive | audit. A repair names its gap:
     `repair — close: <what> (<worker>, why)` / `repair — ci: #<n> read pass`; a second close repair in a
     round sets blockedOn. -->

- 2026-12-09 — ROUND1 round — Ledger created by decompose-spec from `docs/claude-beckon-spec.md` (v1.0, canonical); 13 tickets + GATE-G1 + HUMAN-H1; tail=minimal; plan revisable at run time.
- 2026-12-09 — SETUP round — worktree `/Users/stevenvitali/claude-beckon-build` on `stevenvitali/claude-beckon` at pinned base `d6c4fed`; baseline: greenfield (no build yet; T1 creates it); no agentic tickets, so no benchmark fixture; worker effort corrected xhigh → high (GATE DECISIONS 2026-12-09T07:58:28Z); autonomy checkpoint; dispatch headless via drive-build.sh (devin, claude-opus-5-5-high, --yolo) · chainTip → stevenvitali/claude-beckon · next → T1 · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T1 done — branch stevenvitali/claude-beckon-t1-scaffold · PR #1 · base stevenvitali/claude-beckon@c6b7193 · Go module + final §9 command tree (stubs), 0/1/2 exit helper, §10 config with defaults→file→env→flags, agent seam types + claude-code registered, platform guard, CI, no-network deps test; ADR-001…004 · **Verify:** gofmt/vet/`go test -race` green (33 tests), 6-target cross build+vet, go1.23.12 run, 6 mutation checks caught; config dump == §10 · **Deferrals:** none · **Deviations:** hook/focus stubs exit 0 per REQ-CL-6 (ADR-002); internal/platform added (ADR-001); ~2.5k counted lines vs 1.6k budget, no compaction · chainTip → stevenvitali/claude-beckon-t1-scaffold · next → T2 · ci: pass #1@0251589 (windows-build 48259549519; lint 48259549519; test (macos-latest) 48259549519; test (ubuntu-latest) 48259549519) · layer: engineered · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T1 blocked — branch stevenvitali/claude-beckon-t1-scaffold · PR #1 · base stevenvitali/claude-beckon · boundary confirm (§2.3 step 5): `external-state.sh` exit 3, `retargeted(#1: stevenvitali/claude-beckon@c6b7193 → stevenvitali/claude-beckon)`. Cause: the T1 worker wrote BUILD_INDEX row 1 (commit 3088e68, line 14) with base cell `stevenvitali/claude-beckon@c6b7193`; the script compares that first word with GitHub's baseRefName. `gh pr view 1` shows base stevenvitali/claude-beckon and nobody moved it, so no external event happened. An in-place fix of the row is refused by `check-build-memory.sh --staged` (BM-HIST-01), so the operator chooses one: (a) authorize a one-line correction of that base cell to `stevenvitali/claude-beckon (c6b7193)`, recorded as a GATE DECISIONS correction row; (b) fix external-state.sh in agent-skills to strip an `@sha` suffix; (c) waive until PR #1 merges. T1 itself is complete: ci: pass #1@3088e68 (all 4 checks), validator tree + range clean · **Deferrals:** none · nextTicket stays T2 · ci: pass #1@3088e68 · layer: engineered · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T1 repair — ci: external — false retargeted(#1) cleared by fixing `external-state.sh` (agent-skills PR #20; operator decision 2026-12-09T15:31:18Z); re-read with the fixed script: `external: clean` (origin/main @d6c4fed ancestor of chainTip @4ac4c0e); PR #1 ci: pass (4 checks) · chainTip → stevenvitali/claude-beckon-t1-scaffold · next → T2 · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T1 gate — operator pre-authorized in-order merges (GATE DECISIONS 2026-12-09T15:38:11Z, ext:merge-in-order, expires GATE-ACCEPT); mergePolicy → AUTO-BOTTOM-UP · chainTip → stevenvitali/claude-beckon-t1-scaffold · next → T2 · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T2 done — branch stevenvitali/claude-beckon-t2-hook-spool · PR #3 · base stevenvitali/claude-beckon-t1-scaffold@42b5d9c · `hook` hot path (≤4 MiB stdin, 40 ms deadline, silent, exit 0), allowlisted enrichment + payload trim via claudecode.CaptureHook, internal/proc (sysctl, /proc), spool schema + reader API, CI hook gate, tools/trace-capture; ADR-005…007 · **Verify:** go test + -race green (73 tests), 6-target build+vet, Linux go1.23 container, all 95 trace payloads replayed, never-fail matrix (14 cases), strict gate p99 macOS 0.50 ms / Linux 0.83 ms in CI, 12 mutations caught, fuzz clean · **Deferrals:** opened D-T2-1 (H → T4); closed none · **Deviations:** internal/hook package + optional agent.HookCapturer (ADR-005); x/sys v0.35.0 for the go 1.23 floor (ADR-006); trim extends to prompt/tool_response (ADR-005); ~2.9k counted lines vs 1.4k budget, no compaction · external: PR #3 merged by SteveVitali 2026-12-09T16:30:38Z before this closeout (pre-auth excludes the ticket in progress; head = CI-green ee7cb11) · chainTip → stevenvitali/claude-beckon-t2-hook-spool · next → T3 · ci: pass #3@ee7cb11 (test (macos-latest) 48346228546; test (ubuntu-latest) 48346228546; windows-build 48346228546; lint 48346228546) · layer: fixture-verified · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T3 done — branch stevenvitali/claude-beckon-t3-init-hooks · PR #4 · base stevenvitali/claude-beckon-t2-hook-spool@7b4757a (PR base main) · `init [--dry-run] [--force] [--uninstall]` / `uninstall [--dry-run]` for hooks: config-dir discovery (REQ-F-3, claude-as aware), settings.json resolved to the real file + de-duplicated, backup once, splice-only edit of the 12 REQ-CL-1 handlers (exact path + ["hook"]), uninstall prints cp/rm lines; internal/fileedit, agent.HookInstaller, the doctor step framework; ADR-008, ADR-009 · **Verify:** go test + -race green (113 tests, 43 new incl. a fuzz target), 6-target build+vet, go1.23.12 + Linux golang:1.23 container (non-root), FuzzEditHooks 246k execs clean, 20/21 mutations caught (survivor: the read-back guard call site; guard tested directly), real-binary smoke in a scratch HOME (init+uninstall byte-identical) · **Deferrals:** none opened; none closed (D-T2-1 stays with T4) · **Deviations:** internal/fileedit outside ADR-001 (ADR-009); optional HookInstaller seam (ADR-008); uninstall gains --dry-run; empty hooks/event left by removal is dropped (meaning-identical); ~1.7k counted non-test + ~1.5k test lines vs 1.1k budget, no compaction · external: expected chain-merged(T1,T2); PR #4 carries T2 closeout commits 61f1dd7, 7b4757a · chainTip → stevenvitali/claude-beckon-t3-init-hooks · next → T4 · ci: pass #4@5615271 (test (macos-latest) 48356375588; test (ubuntu-latest) 48356375588; windows-build 48356375588; lint 48356375588; macOS job re-run after a runner-less cancel) · layer: engineered · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T4 done — branch stevenvitali/claude-beckon-t4-state-engine · PR #5 · base stevenvitali/claude-beckon-t3-init-hooks@23f93df (PR base main) · pure state engine (internal/state: vocabulary, Apply/Observe/Reconcile/CheckLiveness/Seen/Tick, Fold, Sources), claudecode ParseHookEvent + registry poller (mtime, tolerant, procStart UTC) + `agents --json` lister, internal/store state.json schema 1; ADR-010, ADR-011 · **Verify:** go test -race green, 6-target build+vet, go1.23.12 green, golden replay 15/15 fixtures (I5, I7, /clear asserts), 24/24 mutations caught, live read-only registry (21/21 starts match) + agents --json checks; 5 new real fixtures (§15.1 #3 #4 #7 #8 #11 #12) · **Deferrals:** opened D-T4-1…6 (V: interactive/inaccessible §15.1 fixtures → T9), D-T4-7 (H: golden banners → T6); closed D-T2-1 · **Deviations:** procStart is UTC (live check); fixed T2 truncText invalid-UTF-8 overrun found by CI fuzz; ~2.1k non-test + 2.0k test lines vs 2.6k budget, no compaction · external: PR #4 merged by SteveVitali 2026-12-09T17:19:38Z (GitHub); this PR carries T3 closeout 378f004, 23f93df · chainTip → stevenvitali/claude-beckon-t4-state-engine · next → T5 · ci: pass #5@43cd91f (test (macos-latest) 48369170858; test (ubuntu-latest) 48369170858; windows-build 48369170858; lint 48369170858); macOS job re-run after a timing flake (OPEN FINDINGS) · layer: fixture-verified · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T4 repair — external: chain-merged(T4) (pre-authorized 2026-12-09T15:38:11Z) — PR #5 merged by SteveVitali 2026-12-09T18:18:35Z (GitHub merge time) at the CI-green code head 43cd91f, before the closeout commit 8af8ff2 was pushed; 8af8ff2 and this entry reach main through T5's PR; `external-state.sh`: `external: expected — chain-merged(T1,T2,T3,T4)`, origin/main @440e22e · chainTip → stevenvitali/claude-beckon-t4-state-engine · next → T5 · harness: devin/claude-opus-5-5[1m]/headless
- 2026-12-09 — T5 done — branch stevenvitali/claude-beckon-t5-status-cli · PR #6 · base stevenvitali/claude-beckon-t4-state-engine@28daf8e (PR base main) · `status` with `--json`/`--all`/`--line`/`--ascii`: internal/ui (legend + ASCII, order, phrases, rows with headless children, table, line, safe text), state.Peek (read-only fold) + state.Compute (daemon-down fallback: spool, registry as two polls, liveness, tick), store.DaemonUp (heartbeat ≤ 30 s), Session.LastEpisode; ADR-012 · **Verify:** go test -race green (24 new tests), 6-target build+vet, go1.23.12 green, gofmt both toolchains, 17/17 mutations caught, drive-build fixture (I1 step I5, B1-bg) renders `◐ … 1 shell running` never waiting, I1 through the real hook then the fallback, `--line` p99 1.02 ms local / 2.93 ms CI macOS strict on 30 sessions, read-only smoke on the operator's registry · **Deferrals:** none opened; none closed · **Deviations:** `--json` is an envelope {schema, source, sessions} (ADR-012); additive state.json field last_episode; ~690 non-test lines vs 800 budget, no compaction · chainTip → stevenvitali/claude-beckon-t5-status-cli · next → T6 · ci: pass #6@e09c9ba (test (macos-latest) 48376170046; windows-build 48376170046; lint 48376170046; test (ubuntu-latest) 48376170046) · layer: fixture-verified · harness: devin/claude-opus-5-5[1m]/headless

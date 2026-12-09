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
nextTicket:      T1
lastCompleted:   (none)
blockedOn:       (nothing)          # REAL blocks only; a pending gate is a RETURN PASS row
pauseRequested:  false
returnPass:      (none)             # comma-separated ticket ids only
manifest:        docs/tickets/00_MANIFEST.md
canonicalSpec:   docs/claude-beckon-spec.md
memoryRoot:      docs/build
dispatchTarget:  headless · worker=devin/claude-opus-5-5[1m]/high · window=1M · confirmed
buildWorktree:   /Users/stevenvitali/claude-beckon-build
buildBranchBase: stevenvitali/claude-beckon
pinnedBaseSha:   d6c4fed9045ee281d5e7567c479b91ef1f73368d
chainTip:        stevenvitali/claude-beckon
benchmarkSet:    N/A
autonomy:        checkpoint
mergePolicy:     OPERATOR           # NONE | OPERATOR | AUTO-BOTTOM-UP
round:           1
harness:         devin/claude-opus-5-5[1m]/headless   # optional: <harness>/<model-id>/<tier>
updatedAt:       2026-12-09T07:58:28Z
```

## OPEN FINDINGS

(none — carry cross-ticket findings here; not per-ticket blocks)

## GATE DECISIONS

<!-- Append rows at the END, newest last. date = `date -u +%FT%TZ` at receipt; answer = the operator's
     exact words in quotes + channel; consequence = the recorder's labelled reading; kind ∈ decision |
     pre-authorization | confirmation | waiver | correction. A decomposition never writes a decision row. -->
| date | ticket | gate | item | answer (verbatim) | consequence | kind |
|---|---|---|---|---|---|---|
| 2026-12-09T07:58:28Z | * | dispatch | worker effort | "Ok, let's start orchestrate-build but the fresh implement-spec devin agents should use Claude Opus 5.5 1M high not xhigh effort. Proceed" (CLI chat) | every ticket worker runs `devin --model claude-opus-5-5-high` (1M); supersedes the xhigh in Decomposition decisions; also the go-ahead for SETUP and headless dispatch with unattended writes (`--yolo`) | correction |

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

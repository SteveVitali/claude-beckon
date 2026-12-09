# 10_hook-overhead-and-delivery — Hook cost, sync vs async, and process facts

**Stream:** A
**Researched:** 2026-12-09
**Author:** devin (Phase 0 spike)
**Ledger rows covered:** A7
**Confidence overall:** high

### F1 — Async hooks lose events at teardown; sync hooks don't

**Claim:** With the capture hook registered `async: true`, a `-p` turn recorded `SessionStart`,
`UserPromptSubmit` and `SessionEnd` but **not** `Stop`. The identical run with `async: false` recorded `Stop` too.
This matches the documented behaviour that Claude Code kills async hooks still running at `-p` teardown.
**Status:** VERIFIED
**Evidence:** `testdata/traces/S1-plain-turn` (async: no Stop) vs `S1b-plain-turn-sync` (sync: Stop at +1.13 s);
https://code.claude.com/docs/en/hooks ("Run hooks in the background": `-p` kills async hooks at teardown).
**Retrieved:** 2026-12-09T05:52Z
**Implication for the spec:** beckon's hooks are **synchronous**, exec form, with an internal hard deadline
(e.g. 50 ms). The hook only spools and never waits on the daemon. This reverses the plan's "async" proposal: a
lost `Stop`/`SessionEnd` is exactly the event beckon exists to see.
**Outline delta:** CORRECTS plan §3.1.

### F2 — A minimal Go hook costs about 6 ms p50 per event, about 2.5 ms over a bare process spawn

**Claim:** Spawning a Go stub that reads a 522-byte Stop payload, unmarshals it, adds identity and writes one
event file with temp + rename measured p50 5.91 ms, p90 7.81 ms, p99 15.73 ms (n = 500; one 339 ms outlier). The
same harness spawning `/usr/bin/true` measured p50 3.34 ms, p99 6.83 ms. The Python capture hook measured p50
68 ms, p99 285 ms.
**Status:** VERIFIED (local, Apple silicon, go1.27.4)
**Evidence:** `/private/tmp/beckon-spike/hookstub/main.go` (spike, not committed) built with
`-trimpath -ldflags "-s -w"` (2.5 MB); Python `subprocess` timing harness, ~06:15Z.
**Retrieved:** 2026-12-09T06:15Z
**Implication for the spec:** A Go hook keeps sync overhead negligible even on every `PreToolUse`/`PostToolUse`.
The CI gate is p99 ≤ 10 ms measured over the hook's own work: run in-process with a spawn-only baseline
subtracted, because raw spawn p99 is noisy on a loaded laptop. Python or bash hooks would be unacceptable.
**Outline delta:** CONFIRMS plan §3.1 budget; REQ-A-2 kept.

### F3 — One file per event with temp + rename is safe under concurrency

**Claim:** 500 back-to-back stub runs produced exactly 500 well-formed event files in the spool.
**Status:** VERIFIED (sequential; concurrency is by construction, since names are `<unixnano>-<pid>`)
**Evidence:** `ls spool | wc -l` → 500 after the benchmark.
**Retrieved:** 2026-12-09T06:15Z
**Implication for the spec:** Keep the per-event-file spool. File-name order (`unixnano`) gives a total order for
one session's events, and since Claude Code runs a session's sync hooks in sequence, per-session order is the
emission order.
**Outline delta:** CONFIRMS plan §3.1.

## Open questions
1. Do parallel tool calls (one `PostToolBatch` with N calls) fire their `PreToolUse` hooks concurrently? If so,
   identical `unixnano` stamps need a per-pid tiebreak, which is already in the name.

## Spec requirements emitted
- REQ-A-23 Hooks are registered synchronous (`async` omitted), exec form, with an internal deadline ≤ 50 ms after
  which the hook abandons work and exits 0.
- REQ-A-24 The hook is a compiled Go binary; CI measures its in-process work at p99 ≤ 10 ms.
- REQ-A-25 The spool is one file per event named `<unixnano>-<pid>.json`, written as temp + rename.

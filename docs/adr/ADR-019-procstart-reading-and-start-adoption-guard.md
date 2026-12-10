# ADR-019: The procStart reading, start adoption guarded by liveness, and the start-mismatch count

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T8a
- **Requirement ids:** REQ-AR-13, REQ-A-16, REQ-ST-6, REQ-PO-6
- **Spec:** §2.1 (REQ-A-16), §2.5 (REQ-ST-6), §3.3 (REQ-AR-5, REQ-AR-13), §5.1 (REQ-PO-6); amends ADR-011's
  "procStart is UTC" bullet; additive to ADR-010's `state.json` schema 1

## Context
At GATE-G1 the live install posted "Exited unexpectedly" for a live background session, and posted it again about
every ExitedTTL (docs/build/reports/GATE-G1-live-evidence.md §9(b)). Three things combined:
- ADR-011 kept a local-time fallback for `procStart`: when the UTC reading was more than 1 h from `startedAt`, the
  local reading was taken if it landed within 1 h. A `bg-spare` is pre-forked and claimed hours later (note 13), so
  `startedAt − procStart` can be many hours. For pid 6659 (UTC−5, claimed 5.6 h after it started) the local
  reading landed 36 min from `startedAt` and won. The start was 5 h wrong.
- `lookup` let a session seeded by `agents --json` (start unknown, key `…:0`) adopt that start without checking it
  against the live process.
- `CheckLiveness` then failed the wrong start and reported a crash, as REQ-AR-13 and REQ-PO-6 specify. After the
  click, `Seen` moved it to `Exited`; ExitedTTL dropped it; the next listing re-seeded `…:0`, and the cycle repeated.

Every live record checked (21 on 2026-12-09, 22 on 2026-12-10, including two bg-spares) renders `procStart` in
UTC. No local rendering has ever been seen.

## Decision
- **procStart reading** (`claudecode.procStart`). The answer is the UTC reading. A process cannot start after its
  own session, so a UTC reading later than `startedAt + procStartSlack` (1 h of clock and rounding noise) is
  impossible. Only then is the text re-read in local time, and the local reading is kept only if it is not itself
  later than `startedAt + procStartSlack`. When both readings are impossible the answer is zero (unknown start),
  and the engine matches the record by pid. Nearness to `startedAt` never chooses a reading. Consequence: a local
  rendering is recognised only east of UTC. West of UTC a local reading is always later than the UTC one, so a
  local rendering there reads as an earlier start. The engine guard below turns that into a counted, harmless
  mismatch, not a crash.
- **Start adoption guarded by liveness** (`state.Engine`). A start *contradicts* pid when the pid is alive but not
  as the process that started then: `alive(pid, 0) && !alive(pid, start)`.
  - `lookup` never lets an unknown-start session adopt a contradicting start, and never re-keys it to one. This
    covers every path that changes a session's start. `create` only keys new sessions, and `Restore` replays
    recorded keys. `Reconcile` already skips a reading whose start is not alive.
  - A hook event whose start contradicts comes from a process that is gone and whose pid is now reused (the hook's
    start is sysctl's). It is not folded into the live process's session. It keys its own session (REQ-A-16), as
    the base already did for any event of a gone process, and liveness then treats that process as gone.
  - A dead pid contradicts nothing, so adoption still works as before. A spool replay (REQ-AR-7) of a hook event,
    whose start comes from sysctl, still joins the restored `…:0` session, with no duplicate key and no false
    crash.
  - `Observe` handles a registry reading whose exact key is unknown and whose start contradicts. It counts the
    reading, then finds the pid's live session with the start unknown. It applies the reading only when the
    reading's sessionId is non-empty and equals that session's `SessionID`, and then with its start blanked, so
    the status applies and nothing is adopted. Otherwise it drops the reading before `refresh`. A stale record of
    a reused pid (note 08 F6) carries another sessionId, so it never moves the live session nor overwrites its
    `Job`, `Name`, `Version`, `Needs` or `SessionID`.
- **The adapter parses, the engine decides.** `claudecode` stays a pure parser and does not import
  `internal/proc`: the adapter decides what the text says, and the engine (with its injected `Alive`) decides
  whether that matches the process.
- **`registry_start_mismatch`** is a new `Health` field in `state.json`. It is **always written**, like its
  siblings (no `omitempty`), and it is additive to schema 1: older readers ignore it (plain `json.Unmarshal`), and
  older files read as 0.
  - It counts each distinct (config dir, pid, contradicting start) once per daemon run. The de-duplicating set is
    in memory and never persisted, so a 2 s re-read of the same cached record is not counted again. The count
    itself is restored with `state.json`, so it is cumulative across restarts: the same record counts once per
    run.
  - Both sites count: the `Observe` contradiction (with or without a matching session) and the adoption refused in
    `lookup`. On the hook path that is a replayed event of a process gone since, whose pid is reused.
  - Only the daemon's engine writes it (invariant 2). Doctor rendering is not part of this decision.

## Consequences
- A live process is never reported crashed because its start was misread, however long before its session it
  started (REQ-PO-6 holds as written). The deterministic replay of the live case (`TestLiveCase6659Replay`)
  shows one session keyed by the real start, no `:0` duplicate and no banner.
- When a start reading disagrees with the process, beckon degrades to matching by pid and shows the count
  (REQ-ST-6). It does not degrade to a crash.
- One extra liveness lookup (two `sysctl` calls) per registry reading whose exact key is unknown. A healthy steady
  state hits the exact key and costs nothing. A session kept at `…:0` by the sessionId exception, or a stale
  record, pays the lookup on every poll.
- A non-zero `registry_start_mismatch` means one of two things. Either a start was misread, or a stale registry
  file of a gone process (note 08 F6) names a pid that another live process now holds. Triage it with that pid's
  registry file and `events.log`.
- A local rendering west of UTC, should a version ever ship one, would key a session by an earlier start than the
  process's. It would be counted, matched by pid through its sessionId, and never adopted.

## Alternatives considered
- **Keep the nearness window, but widen or narrow it.** No window can tell a local rendering from a pre-started
  process. In UTC−5 any spare claimed 4–6 h after it started picks the wrong reading.
- **A sysctl cross-check inside the poller** (`procStart` picks whichever reading `proc.Alive` confirms). Rejected:
  - the parser would do a process lookup for every record on every 2 s poll;
  - the liveness decision would be split across two packages;
  - the engine guard already gives the same safety where liveness is decided.
- **Drop the local fallback entirely.** This would be simpler, but an east-of-UTC local rendering would then read as
  an impossible future start. The fallback costs a few lines and is exact where it can be.

## Revisit trigger
A Claude Code version renders `procStart` in local time, or `registry_start_mismatch` is non-zero on a real install.

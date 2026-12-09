# ADR-010: The state vocabulary, the engine, and the state.json schema

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T4
- **Requirement ids:** REQ-A-3, REQ-A-15, REQ-A-16, REQ-A-19, REQ-A-27, REQ-ST-3, REQ-ST-4, REQ-ST-5, REQ-ST-7, REQ-ST-9, REQ-ST-10, REQ-AR-3, REQ-AR-6
- **Spec:** §2, §3.2, §3.3; manifest § Phase gates & ownership notes (T4 owns the state vocabulary and the state.json schema)

## Context
T5 (status), T6 (daemon, policy), T9 and T11 all read what this ticket defines: the state names, the session record,
and the transitions the policy keys its banners on. The spec's transition table (§2.4) leaves some interactions
open: what a later hook event means for a block, what "registry-only" means for done, what a crashed session
becomes when it is seen, and what happens to a background session whose process the supervisor parks.

## Decision
- **Vocabulary** (`internal/state`): `working · blocked · background · done · idle · error · exited`, exactly
  §2.3, with `Block.Kind` ∈ the six §2.3 kinds. The policy's input is a `Change` (`key, at, from, to, block,
  cause`, plus `episode` and `after_background` at `quiescent`). Causes: `new, prompt, turn, blocked, unblocked,
  stop, quiescent, ended-without-stop, failure, seen, clear, end, crash, parked, registry, drop`. The "finished"
  trigger is `quiescent` (REQ-ST-10), never `stop`; `ended-without-stop` never finishes (REQ-A-15).
- **Engine shape.** `Engine` is pure and single-writer: `Apply(event, terminal)`, `Observe(reading, pollTime)`,
  `Reconcile(dir, listing, at, complete)`, `CheckLiveness(at)`, `Seen(key, at, cause)`, `Tick(now)`; liveness is
  the one injected function. `Fold` (spool → engine, REQ-AR-6) and `Sources` (registry/agents ticks) are glue the
  daemon (T6) schedules.
- **Precedence (REQ-ST-5).** Hook events always apply (they are authoritative and arrive in spool order); a
  registry reading applies only when its `statusUpdatedAt` is strictly newer than the newest hook event. The
  provisional-done check of REQ-ST-10 is the one exception: it accepts readings back to Stop − 1 s.
- **Unblock (REQ-ST-9).** "Any later event in the thread" counts only progress events (tool events,
  PermissionRequest, prompts, Stop/StopFailure); Notification and unpaired SubagentStop are not progress — the
  6 s `permission_prompt` notification lands inside every block. A block on a tool the matcher does not deliver
  (no PreToolUse) counts as the thread's one open use.
- **Interpretations.** A session with no hooks follows the registry rows literally, so it reaches `idle`, never
  `done` (done needs a Stop). Seen on a session whose process is gone is `exited`, not `idle`. A background
  session whose process exits while `claude agents --json` still lists it is `parked` (state kept, never a crash)
  until the listing drops it. A Stop with no tasks but a paired subagent still running is `background`; that
  subagent's paired SubagentStop then makes it a provisional `done`. Headless attribution accepts a parent of any
  kind (trace P5: a headless driver's foreground child). Exited sessions drop after 10 min.
- **state.json, schema 1** (`internal/store`): `{schema, written, daemon{pid,version,heartbeat}, sources{…counters},
  sessions[]}`, a session being `state.Session` (key, banner key, identity, kind, profile, state + since, detail,
  error, block, turn, episode, subagents, tasks, seen, provisional/stop_at, hooked, ended/parked, parent,
  terminal, last_message ≤ 1 KB, needs, last_event/last_reading, threads, idle_poll). Written temp + rename,
  0600; readers refuse any other major (and a missing one) with a message naming both versions. No JSON tag reuses
  a Claude Code field name (REQ-AG-2 guard).

## Consequences
T5 renders from `state.Session`; T6 maps causes to banners and writes the snapshot; T9 feeds presence as
`Seen(…, SeenPresence)` (REQ-D-6 at a Stop becomes a seen right after it). Within schema 1, fields may be added
(optional; readers ignore unknown fields); renaming or removing one is schema 2 and needs an ADR. The engine's
working fields (threads, idle_poll, busy_after_stop) are in the snapshot so a daemon restart could restore them;
T6 decides whether it does (REQ-AR-7 seeds from the sources).

## Alternatives considered
- Registry readings applied on equal footing by timestamp in both directions (an older hook event ignored after a
  newer reading): spool order is already causal per session, and dropping a late Stop would lose a finished banner.
- `done` for registry-only sessions on busy → idle: indistinguishable from an interrupt, and the table says idle.
- A crash seen → `idle`: would list a dead process as an idle live session.

## Revisit trigger
A new Claude Code hook event or registry status the table does not cover, a second agent adapter, or T6/T9
needing a cause or field this vocabulary lacks.

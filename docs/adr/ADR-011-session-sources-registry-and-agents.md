# ADR-011: Session sources — the registry poller, `claude agents --json`, and the seam additions

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T4
- **Requirement ids:** REQ-A-4, REQ-A-5, REQ-A-10, REQ-A-12, REQ-ST-6, REQ-AR-13, REQ-AG-1, REQ-AG-2
- **Spec:** §2.5, §3.3, §3.6; research notes 01 F4–F5, 08 F6

## Context
REQ-AG-1 fixes `Agent.PollSessions(dir)` but not a slow listing; the spec wants `claude agents --json` per config
dir, tolerant parsing with counted degradations, mtime-gated reads, and liveness by pid + `procStart`. None of
the registry's semantics is documented.

## Decision
- **Registry** (`claudecode.PollSessions`): reads `<dir>/sessions/*.json`, re-reading a file only when its size or
  mtime changed (a per-adapter cache, mutex-guarded). Every field is optional; `status` ∉ {busy, idle, waiting,
  shell} and unknown `waitingFor` values set `Observation.Unknown` (counted as `registry_unknown`) and map
  conservatively (unknown status: no transition; unknown reason: `dialog`, REQ-ST-11). A missing dir is a
  `PollError{Unavailable}` (`registry_unavailable`); torn records are skipped and counted (`registry_skipped`).
- **procStart is UTC.** Read as local time, all 21 live records on the operator's machine were 5 h off sysctl;
  read as UTC, all 21 match (checked 2026-12-09 against `TZ=UTC ps -o lstart=` and `startedAt`). Should a
  version render it in local time, `startedAt` (±1 h) picks the right reading; unreadable → zero start, and the
  engine matches the record by config dir + pid.
- **`claude agents --json`** through a new optional interface `agent.SessionLister{ListSessions(ctx, dir)}` (the
  ADR-005/008 pattern: `Agent` keeps the spec's method set). It runs the resolved claude (configured, PATH, then
  `~/.local/bin/claude`) with `CLAUDE_CONFIG_DIR=<dir>` in argv-only exec (no shell), a 10 s timeout, one dir per
  reconcile tick (§3.4). Its entries carry no status time, so they seed unknown live sessions and refresh names /
  job ids / `needs`, and pid-less entries mark parked background sessions; they never move a known session's state.
- **Seam additions** (additive, ADR-004 allows them): `Event.Profile`, `Event.Job`; `Observation.Profile/Job/Needs/
  Unknown`; `agent.ErrUnsupportedEvent` (Fold drops such events and counts them), `agent.PollError`;
  `claudecode.Delivered` (whether the installed handlers receive a payload — the golden replay filters the
  catch-all captures through it); `claudecode.RegistryDir`.

## Consequences
Doctor (T7) reads the counters from state.json. A registry format change degrades to hooks-only and shows up as
counts, never as wrong states. The agents listing costs one process per dir per 30 s.

## Alternatives considered
- Parsing `procStart` in local time (ps's default): wrong on this machine for every record.
- Adding `ListSessions` to `Agent`: changes the spec's method set (REQ-AG-1).
- Driving state from agents `status`: it has no timestamp and reports `shell` as busy (note 01 F5).

## Revisit trigger
A Claude Code version changes the registry's fields or `procStart` rendering, `agents --json` gains a status time,
or a second adapter needs a different listing shape.

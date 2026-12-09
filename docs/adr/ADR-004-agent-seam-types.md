# ADR-004: Agent seam — the normalized Event and Observation types

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T1
- **Requirement ids:** REQ-AG-1, REQ-AG-2
- **Spec:** §2.4, §3.6

## Context
REQ-AG-1 fixes the `Agent` method set; REQ-AG-2 requires agent-neutral `Event`/`Observation` types in the
§2.4 vocabulary, with no Claude Code payload field name read outside the adapter. T2 owns the spool event schema
and T4 the state vocabulary, so the types must be a stable base those tickets extend.

## Decision
- `agent.Agent` keeps the spec's signatures exactly; per-adapter dependencies (environment, home, extra config
  dirs) are injected through the adapter's constructor, not added to the methods.
- `EventKind` values are the §2.4 input names (`SessionStart` … `SessionEnd`): the engine's vocabulary, which
  another agent's adapter maps onto. Agent-specific interpretation happens in the adapter: it sets `SessionKind`
  (REQ-ST-1), `Origin` (REQ-A-20), `Block` (from tool names and waiting reasons, REQ-ST-11) and `Notice`.
- `Observation` carries a polled `SessionStatus` (busy/idle/waiting/shell/unknown) and `UpdatedAt`, the
  agent-reported status time (REQ-ST-8), never a file mtime.
- JSON tags are beckon's own names; none reuses a Claude Code field name. `internal/agent/neutral_test.go` fails
  if a listed Claude Code field name appears as a string literal or struct-tag key outside
  `internal/agent/claudecode`, `tools/` and `testdata/`.
- The registry is explicit (`agent.NewRegistry(claudecode.New())` in `cmd`), not `init()` registration.

## Consequences
T2 may add fields (e.g. the REQ-CL-3 enrichment) and T4 may add helpers; renaming or removing a field after T2
spools it needs an ADR. The guard's field list is conservative and may need additions as adapters grow.

## Alternatives considered
- Neutral renamings of the event kinds (`turn-stop`, …): a second vocabulary to keep in sync with the spec.
- Passing Claude Code's raw JSON through to the engine: violates REQ-AG-2.

## Revisit trigger
A second agent adapter is written, or T2/T4 need a field whose meaning differs from the one defined here.

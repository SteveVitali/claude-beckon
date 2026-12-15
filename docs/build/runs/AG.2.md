# Run ledger — AG.2 · The Codex adapter

- **Spec:** docs/tickets/21_AG.2__codex-adapter.md (spec v1.2 REQ-AG-3, REQ-AG-5; ADR-034)
- **Base:** stevenvitali/claude-beckon-ag1 (PR #29). PR base: that branch (stacked).
- **Branch:** stevenvitali/claude-beckon-ag2
- **Config:** in-session build; Live stage offline-only (the fixtures come from the sandboxed recordings of ADR-034); Production mutations: none
- **Harness:** devin-cli/claude-opus-5-5/high
- **Started:** 2026-12-15T19:48:00Z
- **Closed:** 2026-12-15T19:35:14Z

## Deferrals read
D-V101-1…15 are still OPEN and owed before v1.1.0; AG.2 closes none and opens none. The live Codex check is AG.3's.

## What changed
- `internal/agent/codex`: the adapter.
  - Config dir: `$CODEX_HOME` or `~/.codex`, discovered only when it exists. Process name `codex`.
  - Capture keeps only the fields the engine reads: no prompt, tool output, model or transcript path.
  - Parse covers the ten events:
    - A subagent's `UserPromptSubmit` and `Stop` are ignored.
    - A subagent's tool events go to its thread (`agent_id`).
    - `Interrupt` closes the turn with no banner; `PermissionRequest` blocks.
  - `hooks.json` install, uninstall and inspect go through `hookfile`, with the shell-string handler.
  - `Work` reports `<shell> -c` children; `Critical` covers degraded mode.
  - `HookNote`: `init` prints the `/hooks` trust step.
  - Doctor's trust row is ok, warn or info, depending on whether a Codex event has reached beckon (from `state.json`).
- Engine, from replaying the trace:
  - Codex reports `SubagentStart` after the spawning turn's `Stop`, so a provisional `done` now goes `background`
    when a subagent starts.
  - A running subagent's tool events no longer reopen a turn that has ended.
  - Without these two, the replay posts a premature "finished" banner, or never finishes the first job; both were
    mutation-checked.
- `agent.Trim` (generic payload cutter), `agent.HookNoter`, `hookfile.Spec.Apply/Present`. The REQ-AG-2 guard now
  exempts every adapter package.
- Fixtures: `testdata/traces/agents/codex-sandbox/events.jsonl` (18 recorded hook runs, paths sanitised), kept out
  of the Claude Code golden table's directory scan.

## Evidence
- `go test -race ./...`, `go vet ./...`, gofmt (Go 1.23.12): clean. Hook gate: pass.
- New tests:
  - Codex adapter: TestParseRecordedEvents, TestReplayRecordedSession (the full recorded session through the
    engine with the observed process table), TestHooksRoundTrip, TestConfigDirs, TestCritical, TestDoctorTrust.
  - Engine and doctor: TestSubagentReportedAfterTheStop, TestSubagentToolsDoNotReopenTheTurn,
    TestHooksStepAgentNote.
- A dev build's `init --dry-run` in a throwaway HOME lists `~/.codex/hooks.json` with its 10 events and the trust
  note.

> Correction 2026-12-15T19:50:53Z (`date -u`): the **Started** stamp above was estimated, not read from the clock, and it wrongly falls after **Closed**. AG.2 began after AG.1's closeout commit d3d17e3 (2026-12-15T19:24:30Z); its first commit, af709e1, is 2026-12-15T19:35:16Z.

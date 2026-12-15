## Summary

AG.1 of spec amendment A-10 (Codex and Devin support): the agent-neutral plumbing. With this in place, AG.2 and AG.3 only add adapters. Claude Code's behaviour, handler and settings output are unchanged.

- **Shared hook file editor** (`internal/agent/hookfile`): moved out of `claudecode` and parameterised. It also gets helpers for the shell-string handler Codex and Devin use (`'<exe>' hook --agent <id>`).
- **`hook --agent <id>`**: picks the adapter.
  - An adapter can name its process, and the hook takes the nearest ancestor with that name as the session pid.
  - An adapter can refuse a run as another agent's; Claude Code refuses Devin's runs of its hooks (`DEVIN_PROJECT_DIR`, REQ-AG-6).
- **Engine (REQ-AG-5)**:
  - Process-table background work (`ObserveWork`): only children started 300 ms or more before the `Stop` count.
  - A probed session's provisional `done` waits for a process poll after its `Stop`.
  - Inferred subagents are retired by continuation `Stop`s, with a 10-minute quiet valve.
  - An `Interrupt` event closes the turn with no banner.
- **Daemon**: one `ps` per registry tick, only while a probed session is between its `Stop` and its confirmation, or in `background`.
- **`sources.agents`** (REQ-AG-7): validated. init, doctor, status and the daemon use the listed agents; uninstall uses every agent.
- **Titles**: `[codex]` / `[devin]` in banner titles and status rows.

Requirement ids: REQ-AG-1, REQ-AG-2, REQ-AG-5, REQ-AG-6, REQ-AG-7.

#### Test plan

- [x] `go test -race ./...`, `go vet ./...`, gofmt (Go 1.23.12)
- [x] Hook gate (`BECKON_HOOK_GATE=1`)
- [x] New engine, sources, hook, hookfile, config, policy and registry tests. Mutation-checked: the confirm gate and the continuation retire
- [ ] CI

Run ledger: `docs/build/runs/AG.1.md`.

Generated with [Devin](https://devin.ai)

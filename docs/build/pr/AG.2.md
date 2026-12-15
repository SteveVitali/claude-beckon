## Summary

AG.2 of spec amendment A-10: the **Codex adapter** (REQ-AG-3, plus REQ-AG-5's Codex legs). Stacked on AG.1 (#29).

- **`internal/agent/codex`**:
  - Config dir: `$CODEX_HOME` or `~/.codex`, only when it exists. Process name `codex`.
  - The spool keeps only the fields the engine reads: no prompt, tool output, model or transcript path.
  - Parse covers the ten events: a subagent's own prompt and stop are ignored, its tool events go to its thread, `Interrupt` closes the turn quietly, and `PermissionRequest` blocks.
  - `hooks.json` install, uninstall and inspect through the shared editor, with the handler `'<exe>' hook --agent codex`.
  - Background shells come from the process poll.
  - `init` prints the one-time `/hooks` trust step, and `doctor` warns until a Codex event has reached beckon.
- **Two engine fixes found by replaying the recorded session**:
  - Codex reports `SubagentStart` after the spawning turn's `Stop`, which used to confirm "finished" while the subagent ran.
  - A subagent's tool events reopened the ended turn.
- **Fixture**: `testdata/traces/agents/codex-sandbox` (recorded in a sandbox, paths sanitised). `TestReplayRecordedSession` drives it through the engine with the observed process table:
  - background subagent → `background` → `done` ("all background work done");
  - background shell → `background` → `done`;
  - denied approval → idle, no banner.

#### Test plan

- [x] `go test -race ./...`, vet, gofmt (Go 1.23.12), hook gate
- [x] Codex parse, replay, hooks round trip, config dirs, critical, doctor; engine ordering tests; doctor note test
- [x] Mutation checks: both engine fixes are required by the replay
- [ ] CI
- [ ] Live sandbox check (AG.3)

Run ledger: `docs/build/runs/AG.2.md`.

Generated with [Devin](https://devin.ai)

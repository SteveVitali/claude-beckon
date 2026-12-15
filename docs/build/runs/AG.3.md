# Run ledger — AG.3 · The Devin adapter, docs and the live check

- **Spec:** docs/tickets/22_AG.3__devin-adapter.md (spec v1.2 REQ-AG-4, REQ-AG-5, REQ-AG-6, REQ-AG-7; ADR-034)
- **Base:** stevenvitali/claude-beckon-ag2 (PR #30). PR base: that branch (stacked).
- **Branch:** stevenvitali/claude-beckon-ag3
- **Config:** in-session build. Live stage: sandboxed Codex and Devin sessions against a dev build's sandbox daemon
  (`XDG_STATE_HOME`/`XDG_CONFIG_HOME` under `/private/tmp/beckon-live`, `CLAUDE_BECKON_NO_NOTIFY=1`), never the
  operator's live install. Production mutations: none.
- **Harness:** devin-cli/claude-opus-5-5/high
- **Started:** 2026-12-15T19:35:36Z (AG.2's closeout commit ee99707; work began after it)
- **Closed:** 2026-12-15T19:50:16Z

## Deferrals read
D-V101-1…15 are still OPEN and owed before v1.1.0; AG.3 closes none and opens none. Its own live check ran in this
run (below).

## What changed
- `internal/agent/devin`: the adapter.
  - Config dir `~/.config/devin`, discovered only when it exists; process name `devin` (the `devin … acp`
    process).
  - Capture keeps only the fields the engine reads. It keeps no prompt, and no tool output except
    `run_subagent`'s, which names the background subagent.
  - Parse covers seven events: `ask_user_question` and `exit_plan_mode` block until their `PostToolUse`; a
    background `run_subagent` result starts an inferred subagent; `PermissionRequest` blocks.
  - `config.json` install, uninstall and inspect go through `hookfile`, next to the operator's own hooks.
  - `Work` reports `<shell> -c` children; `Critical` covers degraded mode.
- Engine: the process poll ignores children that started within 5 s of the session process. Those are helpers the
  agent starts with itself (an MCP server run through `sh -c`), which would otherwise hold every turn in
  background. This is an implementation detail of REQ-AG-5's "background work".
- Registered in the registry and in `hook --agent devin`.
- Docs:
  - README: an Agents section, the new key, and both new hook files and the `ps` poll under "What it touches".
  - `docs/CAPABILITIES.md`: the Agents table.
  - CHANGELOG: an Unreleased "Added" entry.
- Fixture: `testdata/traces/agents/devin-sandbox/events.jsonl` (22 recorded hook runs, paths sanitised).

## Evidence
- `go test -race ./...`, `go vet ./...`, gofmt (Go 1.23.12): clean. Hook gate: pass. `tools/privacy-check.sh
  --tree`: clean.
- New tests:
  - Devin adapter: TestParseRecordedEvents, TestReplayRecordedSession (the full recorded session through the
    engine with the observed process table), TestHooksRoundTrip, TestCritical.
  - Engine: TestProbeIgnoresStartupHelpers.
- Live, 2026-12-15 (UTC), the sandbox daemon's `events.log` and `status`:
  - Codex, background shell `sleep 40`: `done` → `background` at 19:40:59; `background` → `done` at 19:41:37;
    quiescent at 19:41:40, decision "Finished · 44s · all background work done".
  - Codex, background subagent: `background` from 19:42:35 to 19:43:09; "Finished · 41s · all background work
    done" at 19:43:12.
  - Codex, approval denied: `blocked` at 19:43:51; "Needs your permission · Bash" at 19:43:53 (2 s grace); the
    `Interrupt` went idle at 19:43:58 and removed the banner. No file was created.
  - Devin, background subagent: `background` at 19:45:02, the subagent's tools showed `working`, then the
    continuation `Stop` → `done` at 19:45:12; "Finished · 15s · all background work done" at 19:45:15.
  - Devin, approval: "Needs your permission · exec" at 19:45:55, removed on approval at 19:46:00. The background
    shell `sleep 30` held `background` from 19:46:03 to 19:46:31; "Finished · 41s · all background work done" at
    19:46:34.
  - Devin, `ask_user_question`: "Asked you a question · Pick a colour" at 19:47:00, removed at 19:47:03; "Finished ·
    10s" with the reply.
  - The sandbox daemon also queued "Hooks missing" health banners for the operator's real `~/.codex/hooks.json`
    and `~/.config/devin/config.json`. This is expected: an upgraded daemon asks for `init` until the new agents'
    hooks are installed.
  - Codex's folder trust entry in `~/.codex/config.toml` was restored from a copy taken before the run (checksum
    identical). The sandbox runs left session history in Codex and Devin.

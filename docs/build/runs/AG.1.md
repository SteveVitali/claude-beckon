# Run ledger — AG.1 · Agent-neutral plumbing for more than one agent

- **Spec:** docs/tickets/20_AG.1__agent-neutral-plumbing.md (spec v1.2, A-10; ADR-034)
- **Base:** stevenvitali/claude-beckon-a10-spec (PR #28). PR base: that branch (stacked).
- **Branch:** stevenvitali/claude-beckon-ag1
- **Config:** in-session build by the operator's coding agent; Live stage offline-only; Production mutations: none
- **Harness:** devin-cli/claude-opus-5-5/high
- **Started:** 2026-12-15T19:12:00Z
- **Closed:** 2026-12-15T19:23:45Z

## Deferrals read
I read `docs/tickets/DEFERRALS.md`. The OPEN rows are D-V101-1…15, the live checks owed before v1.1.0. AG.1 has
no live stage and closes none of them. It opens none: the live Codex and Devin checks belong to AG.3.

## What changed
- `internal/agent/hookfile`: the byte-preserving hook file editor, moved out of `claudecode` and parameterised. It
  also has helpers for the shell-string handler (`'<exe>' hook --agent <id>`) that Codex and Devin will use.
  `claudecode` now runs on it; its tests are unchanged and pass.
- Hook: `hook --agent <id>`. An unknown id spools nothing and still exits 0.
  - The new `agent.ProcessNamer` makes the nearest ancestor with the agent's process name the session pid.
  - The new `agent.ErrForeign` spools nothing.
  - Claude Code refuses a run whose environment has `DEVIN_PROJECT_DIR` (REQ-AG-6). The key is read for its
    presence only, and is added to `IdentityEnv` (REQ-AR-4 guard).
- Engine (REQ-AG-5):
  - Process-table background work comes in through `ObserveWork`, with the 300 ms rule.
  - A probed session's provisional `done` confirms only after a process poll that follows its `Stop`, or after 3 ×
    `registry_poll` when none comes.
  - Inferred subagents are retired by continuation `Stop`s, with a 10-minute quiet valve.
  - The new `Interrupt` event closes the turn with no banner.
- `Sources.PollRegistry` polls the processes (`ps`) once, and only while a probed session needs it; a failed
  listing is counted in `Health.WorkFailed`. The daemon wires `Options.Procs` and `Options.Probed`
  (`agent.WorkReporter`).
- `sources.agents` (REQ-AG-7) covers the default, validation (unknown or duplicate ids), the starter file and §10.
  The registry is built from `agentSpec`.
  - init, doctor, status, focus and the daemon use the listed agents.
  - uninstall uses every agent; the spec text was amended on PR #28 to say so.
- Titles: `Session.AgentTag()` puts `[codex] ` / `[devin] ` in banner titles and status rows.

## Evidence
- `go vet ./...`, gofmt (Go 1.23.12): clean. `go test -race ./...`: all packages pass.
- Hook gate (`BECKON_HOOK_GATE=1`, TestHookGate, TestHookNeverFails, TestRunEndsByTheDeadline,
  TestStatusLineGate): pass.
- New tests:
  - Hook: TestCaptureFindsTheNamedAncestor, TestRunSpoolsNothingForAForeignRun, TestClaudeCodeRefusesDevinsRun,
    TestHookAgentArgument.
  - Hook file editor: TestShellCommandQuoting, TestOwnsAndOther, TestShellRoundTrip,
    TestInvalidJSONNamesTheProgram.
  - Engine and sources: TestProbeShellHoldsBackground, TestProbeIgnoresProcessesAtTheStop,
    TestProbeConfirmsWithoutAPoll, TestUnprobedSessionIgnoresWork, TestInferredSubagentRetiredByContinuationStop,
    TestInferredSubagentsCountDown, TestInferredSubagentValve, TestExactSubagentNotRetired,
    TestInterruptClosesTheTurn, TestSourcesProbeWork, TestShellTasks, TestAgentTag.
  - Config, policy and registry: TestSourcesAgents (+2 invalid cases), TestTitleAgentTag, TestShippedAgents,
    TestSourcesAgentsLimitTheRegistry.
- Mutation checks:
  - Removing the confirm-after-a-poll gate fails TestProbeShellHoldsBackground and TestProbeConfirmsWithoutAPoll.
  - Removing the continuation retire fails TestInferredSubagentRetiredByContinuationStop and
    TestInferredSubagentsCountDown.
- The REQ-AG-2 guard (TestNoClaudeCodeFieldsOutsideAdapter) caught a hook test that used `hook_event_name`; I
  fixed the test.

## Notes
- A local work-in-progress commit was made with `--no-verify` by mistake. It was undone (`git reset --soft`) before
  any push, and the real commit ran the repo's hooks.

> Correction 2026-12-15T19:50:53Z (`date -u`): the **Started** stamp above was estimated, not read from the clock. The branch's first commit, 0ba521f, is 2026-12-15T19:23:48Z, and work began after the spec commit 25597ac (2026-12-15T19:08:21Z).

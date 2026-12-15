# ADR-034: Codex and Devin adapters, and background work their Stop does not report

- **Status:** Accepted
- **Date:** 2026-12-15
- **Ticket:** A-10 (AG.1, AG.2, AG.3)
- **Requirement ids:** REQ-AG-1…REQ-AG-7
- **Spec:** §3.6, §4.1, §10, Appendix D (v1.2)

## Context
The operator asked for banners from Codex and Devin sessions as well as Claude Code's, with the same rule: a banner
when a turn ends and no background work is left, or when the agent asks for input. The agent seam (REQ-AG-1)
was built for this, but v1 shipped one adapter, and Claude Code's `Stop` payload names the work still running
(`background_tasks`) while its session registry confirms quiescence.

The operator chose research first. Sandboxed interactive sessions of Codex 0.171.0 and Devin 3000.12.57 were
recorded on 2026-12-15 with a capture-only hook (payload, selected environment, process ancestry), with the user configs
not loaded (Devin `--config` with `read_config_from.claude = false`; Codex project hooks in a trusted sandbox
folder, its user `notify` overridden). Findings:

| | Codex 0.171 | Devin 3000.12 |
|---|---|---|
| Hook config | `$CODEX_HOME/hooks.json` (or `[hooks]` in `config.toml`); shell command string | `hooks` in `~/.config/devin/config.json`; shell command string |
| Needs input | `PermissionRequest` (denying it ends the turn with `Interrupt`) | `PermissionRequest`; questions are `PreToolUse` of `ask_user_question`, answered at its `PostToolUse` |
| Turn end | `Stop` (`last_assistant_message`, `turn_id`) | `Stop` (`last_assistant_message`, `prompt_id`) |
| Work running at the Stop | not reported | not reported |
| Subagents | `SubagentStart` / `SubagentStop` with `agent_id`; the subagent's own events carry `agent_id`, including a `UserPromptSubmit` | `run_subagent` (`is_background: true`) returns `agent_id=…`; no event marks its end; its tool events carry the parent's ids; its completion wakes the parent for a turn that ends in a `Stop` with no `UserPromptSubmit` |
| Background shells | `PreToolUse` with no `PostToolUse`, ever; runs as `/bin/zsh -c <cmd>` under `codex` | `PostToolUse` says `Command running in background with ID: …`; runs as `bash -c <cmd>` under `devin … acp`; nothing marks its end |
| Hook environment | the terminal's only: no Codex variable | `DEVIN_PROJECT_DIR` and `CLAUDE_PROJECT_DIR` |
| Process chain | hook → `codex` | hook → `devin … acp` → `devin` |
| Other children | `node_repl`, `codex-code-mode` (long-lived) | none seen in the sandbox (MCP servers would be) |
| Trust | a user hook runs only after `/hooks` review trusts its hash | none |
| Session registry | none stable | none found |

## Decision
1. **Two adapters behind the existing seam** (REQ-AG-3, REQ-AG-4). The agent id travels in the handler's command
   line (`hook --agent codex`), since Codex's hook environment names no agent. The session process is the hook's
   nearest ancestor with the agent's process name, and the session key stays `<config dir>:<pid>:<start>`.
   Neither agent has a registry: `PollSessions` returns nothing, and liveness (REQ-AR-13) and `SessionEnd` end a
   session, as for a Claude Code session whose registry cannot be read.
2. **Background work is counted, not assumed** (REQ-AG-5).
   - Codex's subagents are exact.
   - Shells for both agents come from the process table: the live `<shell> -c` children of the session process.
     The traces show that this is the only signal that a background shell ended. The 300 ms rule keeps other hook
     handlers that run at the `Stop` from counting.
   - Devin's background subagents are inferred: started from `run_subagent`'s result, retired one per
     continuation `Stop`. A 10-minute quiet valve drops any left over, so a miscount delays the finished banner but
     never loses it.
   - The engine waits for one process poll after a `Stop` before confirming `done`, so a background shell is seen
     before the banner decision.
3. **No double counting from Devin** (REQ-AG-6). Devin reads Claude Code's hook files by default, so beckon's Claude
   Code hook would also run inside Devin. That run is dropped when `DEVIN_PROJECT_DIR` is set.
4. **The hook file editor is shared.** `internal/agent/hookfile` holds the byte-preserving editor that
   `claudecode` had: install, uninstall and inspect of a `hooks` → event → matcher-group document. Each adapter
   supplies its events, its handler JSON, how it recognises its own handler, and its file. Claude Code's handler
   and behaviour are unchanged.
5. **`sources.agents`** (REQ-AG-7) lets a user drop an agent. An agent whose config dir does not exist is skipped.
6. **Titles** of Codex and Devin sessions carry `[codex]` / `[devin]`, since the session has no registry name.

## Consequences
- Codex users approve beckon's hooks once in `/hooks`. Until then Codex skips them, and only `doctor` can say
  so: nothing reaches beckon.
- The daemon runs `ps` once per `registry_poll` while a Codex or Devin session is between its `Stop` and its
  confirmation, or is in `background`. It never runs `ps` when no such session exists.
- Devin's inferred subagent count can drift when completions are batched. The valve bounds the cost to a late
  banner. Its tool events carry no subagent id, so a background subagent's tool calls show the session as working.
- A background command detached from the agent (`nohup … &`, re-parented to launchd) is invisible, as it is for
  Claude Code.
- Fixtures from these traces are sanitised before they enter `testdata/traces/` (ADR-020).

## Alternatives considered
- **A banner at every Codex or Devin `Stop` until tracking is proven:** simpler, but it is the behaviour the
  operator asked to get rid of.
- **Reading the agents' transcripts or session databases** (`~/.codex/sessions`, Devin's history) for running
  work: richer, but neither is a documented interface (Codex's docs say the transcript format is not stable), and
  both are large files to poll.
- **Telling a Devin subagent's tool events apart by `tool_use_id` shape:** the parent and the subagent showed
  different shapes in one trace, but that depends on the model and provider.
- **A separate binary or hook per agent:** more surface for the same `hook` hot path; the `--agent` argument
  keeps one handler shape per file and one recogniser.

## Revisit trigger
- Codex or Devin start reporting running work in `Stop`, gain a subagent-end hook (Devin), or document a session
  registry.
- Devin stops reading `~/.claude/settings.json` hooks, or starts exporting `DEVIN_PROJECT_DIR` to the shells it
  runs.
- A golden trace shows the 300 ms rule or the continuation-`Stop` rule misclassifying.

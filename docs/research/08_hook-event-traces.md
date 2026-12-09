# 08_hook-event-traces — Real hook + registry traces across a scenario matrix

**Stream:** A
**Researched:** 2026-12-09
**Author:** devin (Phase 0 spike, run in the planning session's context)
**Ledger rows covered:** A4
**Confidence overall:** high for the scenarios run; open items listed below

**Method.** A capture hook (`/usr/bin/python3 capture.py`, exec form, **sync**) was registered for 25 hook events
through `--settings <file>`, so only the sandbox sessions got it. The operator's `settings.json` and live sessions
were untouched. A sampler polled `<cfg>/sessions/*.json` every 250 ms for sessions under the sandbox cwd. Runs used
Claude Code 2.1.340 (`~/.local/bin/claude`), Haiku 4.5, the `~/.claude-episteme` profile (S0/S0b used the default
dir, which was at its weekly limit), cwd `/private/tmp/beckon-spike/proj`. Sanitised fixtures:
`testdata/traces/<scenario>/{events,registry}.jsonl` (+ `steps.txt` marking interactive steps). Home is rewritten to
`/Users/u`, only allowlisted env keys are kept, and no token values appear.

| Scenario | Mode | What it exercises |
|---|---|---|
| S0, S0b | `-p`, default dir (weekly limit) | usage-limit rejection, async vs sync |
| S1, S1b | `-p` | plain turn, async vs sync |
| S2 | `-p` | 20 s foreground Bash |
| S3 | `-p` | subagent (Agent tool) running Bash |
| S4 | `-p`, bad model | fallback model, no failure |
| I1 | interactive (pty) | I1 plain · I2 permission · I3 AskUserQuestion · I4 foreground loop · I5 background shell → auto turn · I6 idle 75 s · I7 Esc interrupt · I8 `/clear` · `/exit` |
| I2-crash | interactive | `kill -9` of an idle session |
| B1-bg | `claude --bg`, then `claude attach` in a new iTerm2 tab | background session: permission, background shell, auto turn |

### F1 — A plain turn is UserPromptSubmit → Stop; Stop carries the final text and the in-flight work

**Claim:** Each turn yields `UserPromptSubmit` (with `prompt`, `prompt_id`, `permission_mode`) and, at the end,
`Stop` with `last_assistant_message`, `background_tasks` and `session_crons`. `prompt_id` is shared by every event
of the turn, including `Stop`.
**Status:** VERIFIED
**Evidence:** `testdata/traces/S1b-plain-turn-sync/events.jsonl`, `I1-interactive/events.jsonl` (steps I1, I3).
**Retrieved:** 2026-12-09T06:05Z
**Implication for the spec:** `prompt_id` is the turn key. Duration = `Stop` time − the matching
`UserPromptSubmit` time.
**Outline delta:** CONFIRMS plan §4.

### F2 — Permission and AskUserQuestion both go through PermissionRequest, immediately

**Claim:** For a Bash call that needs approval, `PermissionRequest` (with `tool_name`, `tool_input`,
`permission_suggestions`, but **no `tool_use_id`**) fires about 70 ms after `PreToolUse`. `AskUserQuestion` also
fires `PermissionRequest` with `tool_name: "AskUserQuestion"`. In both cases `Notification(permission_prompt,
"Claude needs your permission")` follows about 6.0 s later. The wait ends with `PostToolUse` for the same
`tool_use_id` as the preceding `PreToolUse`. The registry shows `waiting`, with `waitingFor` `"permission prompt"`
for Bash and `"input needed"` for AskUserQuestion, within about 1 s.
**Status:** VERIFIED
**Evidence:** `I1-interactive/events.jsonl` + `registry.jsonl`, steps I2 (+1.45 s PermissionRequest, +7.46 s
Notification) and I3 (+49.75 s PermissionRequest(AskUserQuestion), +55.78 s Notification).
**Retrieved:** 2026-12-09T06:05Z
**Implication for the spec:** `blocked` begins at `PermissionRequest`; its kind comes from `tool_name`
(AskUserQuestion → question, ExitPlanMode → plan, else permission), not from the notification text, which says
"permission" for both. A `PermissionRequest` is matched to the last open `PreToolUse` in the same
thread (main or `agent_id`). The built-in 6 s notification is redundant for beckon.
**Outline delta:** CORRECTS plan §4 (no separate `PreToolUse(AskUserQuestion)` trigger needed; the "2 s grace" is still valid).

### F3 — Background shells: Stop lists them, and completion starts a new turn on its own

**Claim:** A `run_in_background` Bash returns from `PostToolUse` in about 5 ms, and the turn's `Stop` lists the
task (`{"id","type":"shell","status":"running","description","command"}`). While it runs, the registry
`status` is **`shell`**. When it finishes, Claude Code starts a turn by itself: `UserPromptSubmit` whose `prompt`
begins `<task-notification><task-id>…</task-id>…<status>completed</status>`. That turn ends with `Stop`
(`background_tasks: []`), and the registry goes `busy` → `idle`.
**Status:** VERIFIED
**Evidence:** `I1-interactive` step I5 (+2.99 s Stop with 1 task; registry `shell`; +42.17 s self-started
`UserPromptSubmit`; +44.27 s `Stop` with `[]`; registry `idle`); `B1-bg` (same sequence in a background session).
**Retrieved:** 2026-12-09T06:13Z
**Implication for the spec:** see note 09 (quiescence). Registry `shell` means **turn over, background shell(s)
running**, not a foreground shell. This corrects note 01 F4/F6.
**Outline delta:** CORRECTS plan §4 (`working:shell` row) and note 01.

### F4 — Hidden internal agents emit SubagentStop with no SubagentStart

**Claim:** After most interactive `Stop` events, about 3–9 s later, a `SubagentStop` arrives with
`agent_type: ""`, no preceding `SubagentStart`, and `last_assistant_message` such as `"(no suggestion)"` (Claude
Code's prompt-suggestion helper). Real subagents emit `SubagentStart`/`SubagentStop` with a non-empty
`agent_type` (e.g. `general-purpose`), and their tool events carry `agent_id`/`agent_type`.
**Status:** VERIFIED
**Evidence:** `I1-interactive` (steps I2/I3/I5, `agent_type: ""`); `S3-subagent` (`agent_type: "general-purpose"`,
`agent_id` on inner `PreToolUse`/`PostToolUse`/`PostToolBatch`).
**Retrieved:** 2026-12-09T06:05Z
**Implication for the spec:** Subagent accounting counts only `SubagentStart`-paired agents with non-empty
`agent_type`. Unpaired or empty-type `SubagentStop` is ignored, and tool events with `agent_id` are attributed to
the subagent (REQ-A-11).
**Outline delta:** EXTENDS plan §4.

### F5 — Esc interrupt and usage-limit rejection leave a turn open with no closing event

**Claim:** Pressing Esc during a foreground Bash produced no `Stop`, no `StopFailure`, no `PostToolUse` and no
`PostToolUseFailure`; only the registry flipped `busy` → `idle`. A prompt rejected by the weekly usage limit
(`-p`) produced `UserPromptSubmit` → `SessionEnd` and no `Stop`/`StopFailure`, even with sync hooks. `StopFailure`
could not be provoked: the org's model restriction substitutes a fallback model instead of failing (S4).
**Status:** VERIFIED (interrupt, usage limit); INACCESSIBLE (StopFailure trigger)
**Evidence:** `I1-interactive` step I7; `S0b-usage-limit-sync`; `S4-stopfailure` stderr "Model … is restricted …
Using claude-opus-5-5 instead".
**Retrieved:** 2026-12-09T06:08Z
**Implication for the spec:** The state engine must close a turn when the registry says `idle` (or the process is
gone) while hooks still have it open: "ended without Stop" (interrupted / rejected), with no "finished" banner.
`StopFailure` handling stays doc-driven until a fixture exists (A4 follow-up).
**Outline delta:** CORRECTS plan §4 (sources: the registry is needed for turn closure, not just refinement).

### F6 — Session identity: `/clear` rotates the session id on the same pid; crash leaves a stale registry file

**Claim:** `/clear` emits `SessionEnd(reason: "clear")` and then `SessionStart(source: "clear")` with a **new**
`session_id`. The registry record (same pid) switches `sessionId`. `/exit` emits `SessionEnd(reason:
"prompt_input_exit")` and removes the registry file. `kill -9` emits nothing and leaves `<cfg>/sessions/<pid>.json`
behind, and `claude agents --json` omits the dead pid.
**Status:** VERIFIED
**Evidence:** `I1-interactive` step I8 and the end of the run; `I2-crash` (only `SessionStart`; registry file present
after `kill -9`, removed by hand afterwards).
**Retrieved:** 2026-12-09T06:09Z
**Implication for the spec:** A live session is keyed by (config dir, pid, process start time), with `session_id`
as a rotating attribute. Terminal identity and mute state follow the pid across `/clear`. Liveness checks must
use pid + start time, as claude-hibernate does. A dead pid without `SessionEnd` is an unexpected exit.
**Outline delta:** CORRECTS plan §3.3 event schema (key) and §4 (`exited`).

### F7 — Hook processes: PPID is claude, `CLAUDE_PID` is provided, no tty, own session

**Claim:** Under exec form, the hook's parent is the claude process, and Claude Code also exports `CLAUDE_PID`,
`CLAUDE_CODE_SESSION_ID`, `CLAUDE_PROJECT_DIR`, `CLAUDE_CODE_ENTRYPOINT` (`cli` | `sdk-cli`),
`CLAUDE_CODE_SESSION_ATTENDED` (`1` interactive, `0` for `-p` and background), `CLAUDE_CODE_MESSAGING_SOCKET`,
and `CLAUDE_JOB_DIR` (background sessions only). The hook runs in its own session (`getsid` ≠ claude's) with no
controlling tty; the claude process itself has the terminal tty (e.g. `ttys027`).
**Status:** VERIFIED
**Evidence:** every `events.jsonl` (`ppid_comm: claude`, `env`); `S2`/`I2-crash` env values;
`B1-bg` (`CLAUDE_JOB_DIR=…/jobs/5d705e9a`).
**Retrieved:** 2026-12-09T06:10Z
**Implication for the spec:** The hook reads `CLAUDE_PID` (falling back to PPID) and resolves the tty with one
`ps` call, or better a sysctl. `CLAUDE_JOB_DIR` / `ATTENDED=0` + `entrypoint` classify the session kind without
the registry.
**Outline delta:** CONFIRMS plan §6.1; EXTENDS with better identity sources.

## Open questions
1. ExitPlanMode / plan approval, MCP elicitation, compaction (`PreCompact`/`PostCompact`), `/resume` and `--fork`,
   `/loop` crons, monitors and background subagents were not run. They're follow-ups for the build's fixture
   ticket.
2. `StopFailure` payloads from a real API error (needs an account that can produce one; maybe a forced
   rate-limit).
3. Does interactive usage-limit rejection behave like `-p`? (likely an `idle` registry with no `Stop`; the
   `quota_auto_resume_*` notifications suggest a waiting mode.)

## Spec requirements emitted
- REQ-A-13 The turn key is `prompt_id`; turn duration is measured from `UserPromptSubmit` to the matching close.
- REQ-A-14 `blocked` starts at `PermissionRequest`. Its kind is derived from `tool_name`; it ends at the matching
  `PostToolUse`/`PostToolUseFailure`, a later event in the same thread, or a registry `busy` reading.
- REQ-A-15 A turn left open by hooks is closed by a registry `idle` reading, or by process death, and marked
  ended-without-Stop; no "finished" banner fires for it.
- REQ-A-16 A live session is keyed by (config dir, pid, process start time); `session_id` rotates on `/clear`.
- REQ-A-17 Only `SubagentStart`-paired subagents with non-empty `agent_type` count as running subagents.
- REQ-A-18 Spike fixtures in `testdata/traces/` are the seed of the state engine's golden tests.

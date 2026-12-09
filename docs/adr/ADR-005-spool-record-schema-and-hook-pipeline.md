# ADR-005: Spool record schema and the hook pipeline

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T2
- **Requirement ids:** REQ-A-2, REQ-A-6, REQ-A-23, REQ-A-25, REQ-AR-4, REQ-CL-2, REQ-CL-3, REQ-D-8, REQ-AG-1, REQ-AG-2
- **Spec:** §3.2, §3.6, §4.2; manifest § Phase gates & ownership notes (T2 owns the spool event schema)

## Context
T2 owns the spool file schema that T4 (state engine) and T6 (daemon) consume. The ticket names its shape,
`{v:1, ts, agent, payload, enrich:{…}}`; the spec fixes the enrichment (REQ-CL-3), the file naming (REQ-A-25), the
deadline (REQ-A-23) and the trimming of `last_assistant_message` and `tool_input`. Four questions were open: where
the hot path lives, how the hook reaches agent-specific knowledge without widening `agent.Agent` (ADR-004), what
else the payload trim covers, and what a background session's "terminal identity" includes.

## Decision
- **Record** (`internal/spool.Record`, `v: 1`): `ts` (UTC, its UnixNano is the file name's first part), `agent`
  (adapter id), optional `error` (stdin was not a JSON object; the record still names the process), `enrich`, and
  `payload` (the agent's own payload, trimmed by its adapter, spliced in without re-validation). `enrich`: `pid`,
  `pid_from` (`env` | `ppid`), `start` (RFC 3339, µs on macOS, s on Linux), `config_dir`, `profile`, `markers`
  (raw REQ-ST-1 kind markers keyed by their env names, classified in T4), `background`, `cwd`, and the terminal
  identity: `terminal` (the 11 REQ-CL-3 keys only), `tty` (device path), `ancestry` (`[{pid,name}]` above the agent,
  nearest first, for the GUI ancestor of REQ-A-6). Unknown major versions are refused by `spool.Read`.
- **Files:** `<unixnano>-<pid>.json` (pid = the hook's own process), dir 0700, file 0600, written as a hidden
  `.<name>.tmp` + rename. Reader API: `List` (apply order: unixnano, then pid, numerically), `Read`, `Remove`,
  `Quarantine` (→ `bad/`, REQ-AR-6), `SweepTemps` (temp files an abandoned hook left).
- **Pipeline:** a new package `internal/hook` (outside ADR-001's list; this ADR records it) holds the hot path:
  `Run` does the work in a goroutine and returns at **40 ms** whatever happens, recovering any panic. 40 ms is
  inside REQ-A-23's "≤ 50 ms" and leaves 10 ms for process exit, so the whole in-process run ends inside the
  50 ms the never-fail matrix asserts. `cmd/claude-beckon/hook.go` only binds it to the process.
- **Seam:** the hook reaches Claude Code through a separate optional interface, `agent.HookCapturer`
  (`CaptureHook(raw, env) → Capture`), so `agent.Agent` keeps the spec's method set (ADR-004). Every Claude Code env
  name (`CLAUDE_PID`, `CLAUDE_CONFIG_DIR`, `CLAUDE_AS_PROFILE`, `CLAUDE_JOB_DIR`, `CLAUDE_CODE_ENTRYPOINT`,
  `CLAUDE_CODE_SESSION_ATTENDED`) and payload field name stays in `internal/agent/claudecode`.
- **Trim** (SHOULD-level extension of REQ-CL-3): besides `last_assistant_message` (1 KB) and `tool_input` (per-tool
  field lists), `prompt` is cut to 1 KB (REQ-A-20 needs only its prefix) and `tool_response` keeps only the scalar
  link fields `backgroundTaskId`, `interrupted`, `agentId`, `status`. Tool output (Bash stdout, subagent content,
  file bodies) can hold secrets, so keeping it would break REQ-AR-4. All other fields pass through untouched
  (REQ-ST-6), and a payload that needs no trimming is spooled byte-for-byte.
- **Background (REQ-D-8):** with `CLAUDE_JOB_DIR` set, all terminal identity (env, tty, ancestry) is discarded; pid,
  start time, config dir and markers are kept.

## Consequences
T4 parses `payload` through the claude-code adapter and reads identity from `enrich`; it never sees raw env.
Renaming or removing a field now needs an ADR, and adding one needs a reader that tolerates its absence. Under heavy
load an event whose work overruns 40 ms is dropped (the session is never delayed); the registry poll (REQ-A-4)
covers the gap. Measured in-process p99 is 1.7–3.5 ms (run ledger E-log), so the margin is wide.

## Alternatives considered
- Spooling the normalized `agent.Event` (the hook calls `ParseHookEvent`): this puts state-engine interpretation on
  the hot path and freezes T4's vocabulary into the spool before T4 exists.
- Adding a hook method to `agent.Agent`: changes the spec's method set (REQ-AG-1).
- A 50 ms deadline: the process could then overrun 50 ms by its exit time.
- Redacting tool output instead of dropping it: the state engine never reads it, so nothing would be gained.

## Revisit trigger
T4 or T6 needs a payload field the trim drops, a second agent adapter is written, or the hook gate's p99 rises
above 5 ms.

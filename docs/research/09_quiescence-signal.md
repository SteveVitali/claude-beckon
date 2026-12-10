# 09_quiescence-signal — Knowing when an agent loop is truly idle

**Stream:** A
**Researched:** 2026-12-09
**Author:** devin (Phase 0 spike)
**Ledger rows covered:** A5
**Confidence overall:** high for background shells; medium for other task types

### F1 — Background-shell completion arrives as a self-started turn, so hooks alone detect quiescence

**Claim:** When a background shell finishes, Claude Code starts a turn with `UserPromptSubmit` whose prompt
starts `<task-notification>` and includes `<task-id>` and `<status>completed</status>`. That turn's `Stop` lists
whatever work is still in flight. Quiescence is therefore the first `Stop` with empty `background_tasks` and empty
`session_crons`, after any `Stop` that had work in flight. No polling is needed for shells.
**Status:** VERIFIED (shells, interactive and background sessions)
**Evidence:** `testdata/traces/I1-interactive` step I5; `testdata/traces/B1-bg` (task `baogmfv1q`: `Stop` with 1
task at +5.7 s, `<task-notification>` turn at +32.2 s, `Stop` with `[]` at +36.1 s).
**Retrieved:** 2026-12-09T06:13Z
**Implication for the spec:** Thesis T2 is **partly refuted**. Hooks give quiescence directly. The registry is the
cross-check (`shell` while background shells run, `idle` after) and the fallback when hooks are missing.
**Outline delta:** CORRECTS plan §5 ("Fully quiescent … Depends on research A5" → resolved for shells).

### F2 — Registry `shell` = turn ended with background shells still running; that's the operator's misread state

**Claim:** In the sandbox, the registry showed `status: "shell"` exactly while a `run_in_background` shell ran after
`Stop`. A 25 s foreground loop stayed `busy`. Every live session showing `shell` at about 05:55Z had several
long-lived zsh children of the claude pid (for example pid 45381 had 5 zsh children aged 1–6 h). The tab-title glyph in
this state is `✳`, the same as idle (note 12).
**Status:** VERIFIED (sandbox); PARTIALLY VERIFIED (live sessions by process-tree inspection)
**Evidence:** `testdata/traces/I1-interactive/registry.jsonl` (I4 `busy`; I5 `shell` until the auto turn); local
`ps` over children of the live `shell` sessions, ~05:55Z.
**Retrieved:** 2026-12-09T06:00Z
**Implication for the spec:** The operator's `operator-session-A` sessions were most likely in this state. Their turn
had ended with a background wait loop pending on a headless build, and Claude Code would wake on completion.
beckon shows this as **in progress (background)**, never as waiting on you. Correction recorded in note 01.
**Outline delta:** CORRECTS plan §4 worked example (it is `background`, not `working:shell`).

### F3 — A turn that ends with work in flight is often not a stopping point, but sometimes it is

**Claim:** In the traces, a `Stop` with background tasks was followed by a self-started turn once the task
completed (F1). A long-lived background task (a dev server, a monitor) may never complete, and the model may have
asked a question in that `Stop`. Claude Code's own agent-view classifier makes the same judgement from the final
text: background job `5d705e9a` ended with `state: "blocked"` and
`needs: "Let me know when you'd like me to check the results."` even though nothing was pending.
**Status:** VERIFIED (observations); the policy consequence is a design judgement
**Evidence:** `testdata/traces/B1-bg`; `~/.claude-episteme/jobs/5d705e9a/state.json` and `timeline.jsonl` read at
~06:13Z (since removed with `claude rm`). https://code.claude.com/docs/en/agent-view ("A session that finished its
turn … reads done, not blocked") versus the observed `blocked`.
**Retrieved:** 2026-12-09T06:14Z
**Implication for the spec (proposed, needs operator confirmation, Q-17):** A `Stop` with background work becomes
`background` and does **not** post the "turn finished" banner at once. The episode continues, and the banner fires
when the session becomes quiescent, carrying the whole episode's duration, measured from the user's own prompt
rather than the self-started `<task-notification>` turn. Safety valve: if the background work is still running
after `background_grace` (default 10 min), post a softer "turn ended, N tasks still running" banner once. That
covers dev servers and questions asked mid-flight.
**Outline delta:** CORRECTS plan §5 trigger table.

### F4 — Turn and episode are different clocks

**Claim:** Self-started turns are short (2–4 s in the traces) and begin with `<task-notification>`, or with other
system-originated prompts per the docs ("turns Claude Code starts on its own").
**Status:** VERIFIED
**Evidence:** `I1-interactive` I5 (+42.17 → +44.27 s); `B1-bg` (+32.2 → +36.1 s); hooks doc `UserPromptSubmit`.
**Retrieved:** 2026-12-09T06:14Z
**Implication for the spec:** The min-duration rule (30 s) applies to the **episode**: from the last
user-originated `UserPromptSubmit` to quiescence. A 2 s auto turn ending a 3-hour build must count as 3 hours.
**Outline delta:** CORRECTS plan §5 ("Measured from `UserPromptSubmit` (including self-started turns)").

## Open questions
1. Background subagents, monitors, workflows and `/loop` crons: do they also complete through a self-started
   turn? (The docs list `session_crons`; recurring crons may never become quiescent, so treat a non-empty
   `session_crons` as "scheduled", which is quiescent for notification purposes.) Follow-up fixture.
2. A `<task-notification>` for a task that *failed* (`<status>failed</status>`?): same flow? Follow-up fixture.

## Spec requirements emitted
- REQ-A-19 Quiescence = a `Stop` with empty `background_tasks`, no paired running subagent, and the registry not
  `shell`/`busy`. Non-empty recurring `session_crons` count as "scheduled", which is quiescent for notifications.
- REQ-A-20 A `UserPromptSubmit` whose prompt starts with `<task-notification>` (or is otherwise system-originated)
  continues the current episode instead of starting a new one.
- REQ-A-21 The episode duration (user prompt → quiescence) drives the min-duration rule and banner text.
- REQ-A-22 Registry `shell` maps to `background` (in progress) and never to waiting or idle.

> Redacted 2026-12-10T09:08:58Z: 1 item(s) replaced by placeholders under ADR-020 (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z); earlier commits keep the original text.

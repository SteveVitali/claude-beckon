# 01_claude-code-state-surfaces — What Claude Code exposes about a session's state

**Stream:** A
**Researched:** 2026-12-09
**Author:** devin (opening planning session)
**Ledger rows covered:** A1, A2, A3, A7 (partial), A8 (partial)
**Confidence overall:** high for documented surfaces; medium for the unsupported registry

Claude Code on the operator's machine: `claude --version` → `2.1.332`; live sessions report versions 2.1.332–2.1.340
in their registry records (several binaries are in use at once, via `~/.local/share/claude/versions/`).

### F1 — Hooks are the event-driven, documented source for turn boundaries and input requests

**Claim:** The hook events we need exist and carry what we need: `UserPromptSubmit` (turn start, including turns
Claude Code starts on its own), `Stop` (main agent finished responding; not fired on user interrupt), `StopFailure`
(turn ended on an API error, with an `error` type such as `rate_limit` or `authentication_failed`),
`PermissionRequest` (fires immediately when a decision is needed), `Notification` (typed: `permission_prompt`
~6 s, `idle_prompt` ~60 s after a turn, `elicitation_dialog`, `agent_needs_input`, `agent_completed`, `auth_success`,
`quota_auto_resume_*`), `SubagentStart`/`SubagentStop`, `PreToolUse`/`PostToolUse` (e.g. for `AskUserQuestion`
and `ExitPlanMode`), and `SessionStart`/`SessionEnd`.
**Status:** VERIFIED
**Evidence:** https://code.claude.com/docs/en/hooks (lifecycle table; Notification matcher table; Stop/StopFailure
sections).
**Retrieved:** 2026-12-09 (session window 04:30Z–05:20Z)
**Implication for the spec:** Hooks are the primary state source. "Needs input" can be detected immediately
from `PermissionRequest` and `PreToolUse(AskUserQuestion|ExitPlanMode)`, without waiting for the built-in
6 s / 60 s notification timers.
**Outline delta:** CONFIRMS brief Q1.

### F2 — `Stop` carries `background_tasks`, `session_crons` and `last_assistant_message`

**Claim:** The Stop payload lists in-flight background tasks (`type` ∈ shell, subagent, monitor, workflow,
teammate, cloud session, MCP task) and session-scoped scheduled wakeups. The docs say these exist to tell
"session is done" from "session is paused waiting for background work". `last_assistant_message` gives the final
text without reading the transcript.
**Status:** VERIFIED
**Evidence:** https://code.claude.com/docs/en/hooks#stop-input
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** The state model separates `done` (turn over, nothing in flight) from `background`
(turn over, work still running). The "fully quiescent" trigger fires on background → idle, which needs a way to
observe the background work finishing (see open question 1).
**Outline delta:** EXTENDS brief Q3 — gives a documented signal for "no sub-agents / no shells".

### F3 — Hooks run without a controlling terminal, inherit the session's environment, and can be async

**Claim:** Command hooks run in their own session without `/dev/tty`. They inherit Claude Code's environment, so
terminal identity variables such as `TERM_PROGRAM`, `ITERM_SESSION_ID`, `TERM_SESSION_ID` and `TMUX_PANE` reach
the hook. `"async": true` runs a hook in the background without blocking Claude, and async hooks are not
time-limited. Exec form (`command` + `args`) spawns without a shell. Escape sequences can only be emitted through
the `terminalSequence` JSON field (allowlist: OSC 0/1/2/9/99/777 + BEL), and only from non-async hooks in
interactive sessions.
**Status:** VERIFIED
**Evidence:** https://code.claude.com/docs/en/hooks ("Hook input and output", "Command hook fields", "Emit terminal
notifications", "Run hooks in the background"). Local: `env` in an iTerm2 shell shows
`ITERM_SESSION_ID=w1t0p13:E3C0CE82-…`, `TERM_SESSION_ID` (same value), `TERM_PROGRAM=iTerm.app`,
`TERM_PROGRAM_VERSION=3.6.5`.
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** The hook captures terminal identity from the environment plus the claude process's
tty (`ps -o tty= -p $PPID`). It must be async, or return within a few ms, and never print a decision. In-tab
status escapes (OSC 21337 / 7501 / 1337 / 6) cannot be emitted through `terminalSequence`; they are outside the
allowlist.
**Outline delta:** EXTENDS brief Q2.

### F4 — The session registry has finer-grained live status than any documented surface, including `shell`

**Claim:** `<config>/sessions/<pid>.json` records `status` ∈ {`busy`, `idle`, `waiting`, `shell`}, plus
`waitingFor` (e.g. `"input needed"`), `statusUpdatedAt`, `kind` (`interactive` | `bg`), `entrypoint` (`cli` |
`sdk-cli`), `name`, `sessionId`, `messagingSocketPath` and `peerFeatures` (including `notify_idle`). `shell`
appears when the turn is blocked in a long foreground Bash tool call.
**Status:** PARTIALLY VERIFIED (observed, undocumented, unsupported surface)
**Evidence:** Local, 2026-12-09 ~05:00Z: `jq` over `~/.claude*/sessions/*.json` showed 20+ live records across
`~/.claude`, `~/.claude-episteme` and `~/.claude-episteme-2`. Pid 92032 ("`operator-session-A` (3)") had
`status: "shell"`. Its process tree showed a foreground `while pgrep -f 'drive-build[.]sh …'; do …; sleep 30` loop,
running for 4h51m, that waits on a headless `claude` (pid 87970, `entrypoint: sdk-cli`). claude-hibernate already
reads this registry (README "How detection works").
**Retrieved:** 2026-12-09T05:00Z (approx.)
**Implication for the spec:** The registry is a valuable secondary source, especially `shell` → working. Like
claude-hibernate, beckon must treat it as best-effort, degrade softly, and have `doctor` report whether it is
readable.
**Outline delta:** EXTENDS brief Q3.

### F5 — `claude agents --json` is the supported state read, but it is coarser and per config dir

**Claim:** `claude agents --json` is documented as "the supported way to read session state from outside Claude
Code". It lists every live session plus background sessions, with `state` (bg only: working/blocked/done/failed/
stopped), `status` (busy/waiting/idle), `waitingFor` (`permission prompt`, `input needed`, `sandbox request`,
`worker request`, `dialog open`), `pid`, `sessionId` and `name`. It reports registry `shell` as plain `busy`. It
only covers the config dir in `CLAUDE_CONFIG_DIR`.
**Status:** VERIFIED
**Evidence:** https://code.claude.com/docs/en/agent-view ("List sessions as JSON", "Read session state from a
script"). Local runs: default dir 7 entries; `CLAUDE_CONFIG_DIR=~/.claude-episteme` 20 entries in 0.48 s;
`~/.claude-episteme-2` 7 entries in 0.19 s. Pids 92032/64368 had registry `shell` but `agents --json`
`status: "busy"`.
**Retrieved:** 2026-12-09T04:50Z (approx.)
**Implication for the spec:** Use it as a slow reconciliation poll (tens of seconds) for background sessions and
sessions without hooks. Iterate every config dir, as claude-hibernate does.
**Outline delta:** CONFIRMS brief Q3; CORRECTS the assumption that one call sees every session.

### F6 — Claude Code's tab-title glyph can't tell "blocked in a long shell" from "idle"

**Claim:** In terminals without OSC 7501 support, Claude Code prefixes the tab title with a status glyph. On the
operator's iTerm2 3.6.5, busy sessions showed `◐`/`◑`, while both genuinely idle sessions and the
`status: "shell"` session (pid 92032, tty `/dev/ttys008`) showed `✳`. This is the misclassification the operator
reported ("marks it as waiting for user input, but actually … the shell script … is pending completion").
**Status:** VERIFIED (local observation; glyph meanings are undocumented)
**Evidence:** AppleScript listing `tty` + `name` of every iTerm2 session, ~05:05Z:
`/dev/ttys008 | ✳ operator-session-A (3) (claude)` alongside idle `✳` sessions and busy `◐` ones.
https://code.claude.com/docs/en/terminal-config ("See session status in your terminal"): the glyph is omitted in
terminals that report OSC 7501 support.
**Retrieved:** 2026-12-09T05:05Z (approx.)
**Implication for the spec:** beckon needs its own state model, in which a foreground shell, a running subagent or
a background task counts as in-progress. This is the strongest evidence for the operator's "own full stack"
choice (Q-1).
**Outline delta:** CONFIRMS brief Q3 need; CONTRADICTS the idea that native indicators suffice.

### F7 — Claude Code's built-in notifications are timer-gated and terminal-limited

**Claim:** With `preferredNotifChannel: "auto"` (default), Claude Code sends desktop notifications only in iTerm2,
Ghostty and Kitty. A finished turn notifies via `idle_prompt` about 60 s later, and only if the user hasn't typed
and no background agent is running. Permission prompts notify after ~6 s of no typing. Terminal.app gets at most a
bell; other terminals get nothing.
**Status:** VERIFIED
**Evidence:** https://code.claude.com/docs/en/terminal-config ("Get a terminal bell or notification");
https://code.claude.com/docs/en/settings-reference (`preferredNotifChannel`); hooks doc Notification note.
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** beckon's value is immediate, policy-driven notifications for every terminal and
every session kind. `init` must offer to set `preferredNotifChannel: "notifications_disabled"` so the user doesn't
get duplicates. Hooks still fire either way: the docs say the channel setting "changes only how you're alerted,
not whether your hook runs".
**Outline delta:** EXTENDS brief Q1/Q2.

### F8 — Agent view already notifies for background sessions, but only while it is open

**Claim:** While `claude agents` is open in a terminal, Claude Code notifies when a background session needs input,
finishes or fails, and fires `Notification` hooks `agent_needs_input` / `agent_completed`. Background sessions run
under a supervisor with no terminal attached. They are reached with `claude attach <id>`.
**Status:** VERIFIED
**Evidence:** https://code.claude.com/docs/en/agent-view ("Read session state", supervisor sections).
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** A background session has no originating tab. "Focus" for it means opening
`claude attach <id>` (under the right config dir / claude-as profile) in a new tab, or opening agent view. Its
hooks still fire inside the bg process, so the same hook pipeline covers it.
**Outline delta:** EXTENDS brief Q2.

## Open questions
1. What observable event, if any, marks the moment a background task listed in `Stop.background_tasks` finishes
   without starting a new turn? Candidates: registry `statusUpdatedAt`, `~/.claude/jobs/<id>/state.json`, child
   process exit, `SubagentStop`, a self-started turn's `UserPromptSubmit`. (ledger A5)
2. Exact registry `status` transition timing under permission prompts, AskUserQuestion, plan approval, compaction,
   `/clear` and resume. Capture traces. (ledger A4)
3. What do `◐`/`◑`/`✳` and any other title glyphs map to across versions? Can we rely on them for anything?
   (ledger A8; probably not — prefer hooks.)
4. Are headless `sdk-cli` / `-p` sessions noise to suppress by default, or useful? (Q register Q-12)

## Spec requirements emitted
- REQ-A-1 Hooks are the primary state source; beckon installs async, exec-form hooks for UserPromptSubmit,
  PreToolUse/PostToolUse (narrow matchers), PermissionRequest, Notification, SubagentStart/Stop, Stop,
  StopFailure, SessionStart, SessionEnd.
- REQ-A-2 The hook never blocks or alters Claude Code: always exits 0, prints no decision, has a p99 budget
  ≤ 10 ms, and stays silent when its own state dir is unavailable.
- REQ-A-3 The state model separates in-progress (model, tool, foreground shell, subagent), blocked (by kind),
  background, done-unseen, idle-quiescent, error and exited.
- REQ-A-4 The session registry is a secondary, best-effort source polled by mtime; `shell` maps to in-progress.
- REQ-A-5 `claude agents --json` is a slow reconciliation source, run per config dir and discovered as claude-hibernate does.
- REQ-A-6 Terminal identity (env vars + tty + GUI ancestor) is captured at SessionStart and refreshed on every hook.
- REQ-A-7 `init` offers to disable Claude Code's built-in notifications to avoid duplicates; `uninstall` restores the prior value.

## Correction 2026-12-09T05:44:16Z
REQ-A-7 is superseded by the operator's decision Q-10 (round 3: "No need to turn off claude code's built-in
notifications"). beckon never modifies `preferredNotifChannel`. `doctor` only notes, as information, that Claude
Code may also alert. F7 still stands as a finding.

## Correction 2026-12-09T06:16:12Z
F4 and F6 misread registry `status: "shell"`. The Phase 0 traces (notes 08 F3, 09 F2) show that `shell` means
**the turn ended while background shell(s) keep running**, not "blocked in a long foreground Bash call" (a
25 s foreground loop stays `busy`). The live sessions showing `shell` (pid 92032 et al.) had long-lived
`run_in_background` wait loops; their turns were over, and Claude Code would wake them when the loops finished.
The F6 conclusion still holds: the `✳` glyph is shared with idle, so native indicators misclassify this state.
beckon displays it as in-progress (background), as the operator asked.


> Redacted 2026-12-10T09:08:58Z: 2 item(s) replaced by placeholders under ADR-020 (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z); earlier commits keep the original text.

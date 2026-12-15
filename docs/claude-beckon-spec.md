# claude-beckon — product and systems design specification

- **Status:** canonical 2026-12-09 — ratified by the operator (Q-1…Q-20 resolved; ledger O3) · v1.2 (amended
  2026-12-15, A-10)
- **v1.1 → v1.2 delta (A-10, decompose-spec amendment protocol):** the operator asked for Codex and Devin support
  (2026-12-15); the research behind it is ADR-034 (sandboxed traces of Codex 0.171 and Devin 3000.12). §3.6 adds
  REQ-AG-3…REQ-AG-7: a `codex` and a `devin` adapter, background work for agents whose `Stop` does not report it,
  a guard against Devin running Claude Code's hooks, and `sources.agents`. REQ-AG-1 and REQ-AG-2 are reworded for
  more than one agent; §4.1 and Appendix D gain the Codex/Devin handler; §10 gains `sources.agents` with the code that reads it (AG.1). No requirement id is
  removed or renumbered.
- **v1.0 → v1.1 delta (GATE-ACCEPT amendments, decompose-spec amendment protocol):** the operator approved
  A-1…A-8 of `docs/build/CAPSTONE_CLOSURE.md` §4 (closes D-CAP.1-1), so the text matches shipped behaviour:
  - A-1: Ghostty focus is gated at ≥ 1.4, not 1.3 (§7 table REQ-D-3, §15.2; ADR-022 §3);
  - A-2: menubar items run `focus --banner <banner key>`, not `focus --key` (REQ-UI-6, §3.1 diagram; ADR-023 §6);
  - A-3: an AppArmor-confined `notify-send` posts without actions (REQ-C-10, REQ-PL-2; ADR-024 §4);
  - A-4: the formula pins both Homebrew service labels; Linux recognises `*.claude-beckon.service` units; the
    reserved-strings table gains `homebrew.claude-beckon.service` (REQ-F-9; ADR-026, ADR-027);
  - A-5: the README's "what it touches" lists at least the spec's items (REQ-CL-10; ADR-026 §7);
  - A-6: Terminal.app background attach opens a window, not a tab (REQ-D-4; ADR-018);
  - A-7: `init` step 6 posts one test banner for its own terminal; doctor reports the rest (REQ-CL-7; ADR-029);
  - A-8: §3.2 names the degraded-mode child as an `events.log` appender and adds `focus.json` (CAP.1 S6).

  A-9 (REQ-CL-6: exit 0 for a lock-refused daemon under a service manager) was not adopted; exit 2 stays
  (ADR-027). No requirement id is added, removed or renumbered.
- **v0.2 → v1.0 delta (ratification):** Q-17 confirmed as written; the §16 scope approved; S-11, S-12 and
  REQ-PR-6 approved; quiet hours dropped (REQ-PO-11 withdrawn, Q-19). No other change.
- **v0.1 → v0.2 delta, one paragraph:** folds in the fresh-context adversarial review (ledger O2; 20 findings,
  Appendix E). Changes:
  - a CLI → daemon command channel, which fixes a single-writer contradiction (REQ-AR-11);
  - an injection-safety rule for every external program and AppleScript (REQ-AR-12);
  - registry timing measured from `statusUpdatedAt`, plus confirmation of quiescence before the "finished" banner
    (REQ-ST-8, REQ-ST-10);
  - safe unblock matching for parallel tool calls (REQ-ST-9);
  - two service labels (REQ-F-9 supersedes REQ-F-7);
  - a normative release scope with an MVP cut (§16).

  Minor clarifications cover escalation ages, the storm guard, snooze, presence fallbacks, degraded-mode delivery
  on Linux, and glyphs. v0.1 was the initial synthesis of operator rounds 1–5 and the Phase 0 spikes.
- **Synthesized from:** the research notes under `docs/research/` (Appendix C) and the founding brief `docs/brief.md`.
  Binding inputs are the brief and the operator decisions register (`docs/research-ledger.md` §Q).
- **Supersedes:** every research note and `docs/claude-beckon-plan.md` on any point where they disagree.

## 0. Front matter

### 0.1 How to read this document
One self-contained spec. These contracts are adopted **by reference as normative**, at the versions read on
2026-12-09:
1. Claude Code's hooks reference (https://code.claude.com/docs/en/hooks), as observed on Claude Code 2.1.340.
2. `claude agents --json` (https://code.claude.com/docs/en/agent-view, "List sessions as JSON").
3. terminal-notifier 3.x's command line (README of julienXX/terminal-notifier 3.1.0).
4. The freedesktop Desktop Notifications protocol §9 (`Notify`, `ActionInvoked`, `NotificationClosed`).
5. The tool-family UX contract of claude-readout / claude-hibernate / claude-as (note 06 F2).

Where Claude Code behaviour is undocumented (the session registry `<cfg>/sessions/<pid>.json`), this spec records
what was observed and requires soft degradation. Section map: §1 product; §2–§5 behaviour (state, architecture,
hooks, policy); §6–§8 adapters and surfaces; §9–§11 CLI, config, install; §12–§14 platforms, verification,
distribution; §15 open items; appendices A–F. Diagrams are ASCII. "Operator" means the person running beckon (the
brief's author).

### 0.2 Requirement-ID convention
Every requirement carries a stable id **`REQ-<FAMILY>-<n>`**, **append-only**: an id is never renumbered or
reused, and a later change gets a new id or an explicit "superseded by" note.

| Family | Source | Scope |
|---|---|---|
| `A` | notes 01, 07–10, 12, 21 (stream A) | Claude Code surfaces, hooks, state inputs |
| `B` | note 02 (stream B) | native terminal status |
| `C` | notes 03, 14, 19 (stream C) | notification delivery |
| `D` | notes 04, 11, 13, 15–18 (stream D) | focus and presence |
| `E` | note 05 (stream E) | product positioning |
| `F` | notes 06, 20 (stream F) | family conventions, distribution |
| `PR` | this spec | product acceptance criteria |
| `ST` | this spec (ledger G1) | session state engine |
| `AR` | this spec (G3) | process architecture |
| `PO` | this spec (G2) | notification policy |
| `UI` | this spec (G6) | status surfaces |
| `CL` | this spec (G5) | CLI, init, doctor, uninstall |
| `CF` | this spec (G4) | configuration |
| `AG` | this spec (G7) | agent-adapter seam |
| `PL` | this spec | platforms |
| `TS` | this spec (G8) | verification |

Note-emitted ids are carried verbatim. **Superseded or withdrawn:** `REQ-A-7` (by Q-10; see S-2), `REQ-F-7` (by
REQ-F-9; S-13), `REQ-PO-11` (withdrawn, Q-19). These ids stay reserved and are never reused. Machine-readable pattern: `req_id_pattern: REQ-[A-Z]+-[0-9]+`.

### 0.3 Decision register summary (synthesis rulings)
Rulings that resolve conflicts between notes, or between notes and later operator decisions. Full detail is in
Appendix B.

| # | Conflict | Ruling |
|---|---|---|
| S-1 | REQ-A-1 says "async" hooks; note 10 shows async hooks lose `Stop` at `-p` teardown | Hooks are **synchronous**, exec form, 50 ms internal deadline (REQ-A-23). REQ-A-1 stands except the word "async" |
| S-2 | REQ-A-7 offers to disable built-in notifications; operator Q-10: "No need to turn off" | REQ-A-7 superseded; beckon never touches `preferredNotifChannel` |
| S-3 | REQ-A-4 "`shell` maps to in-progress" vs REQ-A-22 "`shell` maps to `background`" | Both hold: `shell` → state `background`, which every surface presents as in progress |
| S-4 | REQ-C-2 groups banners by session id; REQ-A-16 says session ids rotate on `/clear` | The banner group derives from the live-session key (§2.1), not `session_id` |
| S-5 | REQ-B-2 "warns about duplicate notification sources" vs the Q-10 handling ("overlap noted only") | `doctor` reports other notification sources **as information**, never as a warning or failure |
| S-6 | Note 09 F3 proposed no banner at a `Stop` with work in flight; operator Q-17: banner at every step by default, configurable | `notify.background_stop = "always"` by default; note 09's proposal survives as `"after_grace"` |
| S-7 | REQ-D-4 (always open an attach tab) vs REQ-D-9 (reuse an existing attach tab) | REQ-D-9 refines REQ-D-4 |
| S-8 | Plan draft 0 had a `working:shell` state; Phase 0 showed foreground shells look like any tool | No separate state: a foreground shell is `working` with the command as detail (REQ-A-3 "foreground shell" = `working`) |
| S-9 | 2 s "needs input" grace (Q-13) vs the hook's 50 ms deadline in degraded mode | Degraded-mode banners post immediately, without grace |
| S-10 | Q-15 text says libnotify ≥ 0.7.9; note 19 shows actions arrived in 0.7.10 | ≥ 0.7.10 (REQ-C-10); decision otherwise unchanged |
| S-11 | REQ-C-1 lists a `terminal-osc` adapter; policy lives in the daemon, which can't write `terminalSequence` | `terminal-osc` is deferred past v1. The adapter interface must not preclude it |
| S-12 | The confirmed Q-12 judgement says headless sessions are "attributed to their parent"; note 21 shows this is often impossible | Attribution is best-effort (REQ-A-27); re-presented at ratification |
| S-13 | REQ-F-7 "same label for `brew services` and `init`" is impossible: Homebrew generates `homebrew.mxcl.<formula>` | REQ-F-9 supersedes REQ-F-7: two labels, detected together |

### 0.4 Table of contents
1 Product · 2 Concepts and state model · 3 Architecture · 4 Hook contract · 5 Notification policy · 6 Delivery ·
7 Focus · 8 Status surfaces · 9 CLI · 10 Configuration · 11 Install, doctor, uninstall · 12 Platforms ·
13 Verification · 14 Distribution · 15 Open items and risks · 16 Release scope and milestones · A Requirement index · B Decision register ·
C Research index · D Glossary and reserved strings · E Review dispositions · F Brief coverage

---

## 1. Product

### 1.1 Problem
The operator runs ten or more Claude Code sessions at once, across iTerm2 tabs, a Zed terminal, background
(supervisor) sessions and several claude-as profiles. Turns take from 30 seconds to 30+ hours. They need to be told,
natively and immediately, when a session finishes or needs input, and taken straight to it. They also need to see
at a glance which sessions are working, which need them, and which are genuinely idle: no turn, no subagents, no
shells. Claude Code's own indicators can't do this. Its tab-title glyph is `✳` for idle sessions and for sessions
whose background build is still running (notes 01, 12). Its built-in notifications are timer-gated and limited to
three terminals (note 01 F7).

### 1.2 What beckon is
A single-binary tool in the claude-readout / claude-hibernate / claude-as family [Q-2]. It runs its own full stack
[Q-1]:
- hooks feeding a small resident daemon [Q-9];
- a state model built for this workload (§2);
- native notifications via terminal-notifier 3.x [Q-4], whose click focuses the originating pane (§7);
- status views across every session and profile (§8).

It is Claude Code-specific with an agent-adapter seam [Q-5]. It is macOS-first, with Linux at tier-2 [Q-3], and
written in Go [Q-7].

### 1.3 Non-goals (v1)
Answering prompts or approving permissions from a notification; remote/SSH sessions; Windows adapters (it builds,
untested); LLM-written banner text (REQ-E-2); in-tab status writing [Q-8 judgement, S-11-adjacent: ledger B3
dropped]; the `terminal-osc` channel (S-11); replacing Claude Code's in-session UI; managing or killing sessions.

### 1.4 Acceptance criteria
- **REQ-PR-1** For any non-headless session, a "needs input" banner posts within 3 s of `PermissionRequest`,
  including the 2 s grace. For a session without hooks it posts within 3 s of the registry record's
  `statusUpdatedAt`, because the grace runs from that time (REQ-ST-8). *(v0.2: R2.)*
- **REQ-PR-2** A "finished" banner posts within 3 s of the qualifying `Stop` (§5).
- **REQ-PR-3** Clicking a banner focuses the exact pane within 1.5 s for iTerm2, Terminal.app and Ghostty sessions,
  and for tmux/WezTerm/kitty where their prerequisites hold. For Zed/VS Code/Cursor/Warp it focuses the window or
  app; for background sessions, an attach tab.
- **REQ-PR-4** A session whose turn ended with background work still running is never presented as waiting-on-you
  or idle on any surface.
- **REQ-PR-5** No qualifying event is lost once its hook has spooled it. The daemon replays the spool on restart,
  and degraded mode (§3.5) posts the critical banners while the daemon is down. Storage-layer failures the hook
  cannot overcome (state dir unavailable, full disk) are reported by `doctor`'s spool checks (REQ-CL-8).
  *(v0.2: R18.)*
- **REQ-PR-6** With 30 live sessions the daemon averages < 1 % of one CPU and < 50 MB RSS. (Budget proposed here;
  confirm at ratification.)
- **REQ-PR-7** No network access at runtime (= REQ-E-2, REQ-F-4).
- **REQ-E-1** The README has an honest "Alternatives" section (as claude-as and claude-readout do), naming iTerm2
  3.7's native status and the leading hook scripts.
- **REQ-E-2** No network access at runtime: no LLM summaries; banner text comes from local data
  (`last_assistant_message` snippet, session name, cwd/branch, durations).

---

## 2. Concepts and state model

### 2.1 Live sessions, kinds and profiles
- **REQ-A-16** A live session is keyed by (config dir, pid, process start time); `session_id` rotates on `/clear`.
  The canonical key string is `<config dir>:<pid>:<start epoch seconds>`. The **banner key** is
  `beckon.` + the first 12 hex digits of SHA-256(key) (S-4).
- **REQ-ST-1** Session kind is classified at the first event, by these rules in order:
  1. `CLAUDE_JOB_DIR` set, or registry `kind: "bg"` → **background**.
  2. `CLAUDE_CODE_ENTRYPOINT=sdk-cli`, or `CLAUDE_CODE_SESSION_ATTENDED=0` without a job dir → **headless**.
  3. Otherwise → **interactive**.

  The kind never changes for a key.
- **REQ-ST-2** The **profile** is `CLAUDE_AS_PROFILE` when set; otherwise it's derived from the config dir
  (`~/.claude` → `default`, `~/.claude-<name>` → `<name>`).
- **REQ-F-3** Config-dir discovery matches claude-hibernate's, including claude-as awareness and an env override
  (`CLAUDE_BECKON_CONFIG_DIRS`).

### 2.2 Turns and episodes
- **REQ-A-13** The turn key is `prompt_id`; turn duration is measured from `UserPromptSubmit` to the matching close.
- **REQ-A-20** A `UserPromptSubmit` whose prompt starts with `<task-notification>` (or is otherwise
  system-originated) continues the current episode instead of starting a new one.
- **REQ-A-21** The episode duration (user prompt → quiescence) drives the min-duration rule and banner text.
- **REQ-ST-3** An **episode** opens at a user-originated `UserPromptSubmit` and closes at quiescence (REQ-A-19), at
  a turn error, or when the session exits. One session has at most one open episode.

### 2.3 States
- **REQ-A-3** The state model separates in-progress (model, tool, foreground shell, subagent), blocked (by kind),
  background, done-unseen, idle-quiescent, error and exited. (S-8: a foreground shell is `working`.)

| State | Meaning | Presented as (UI §8) | Counts as |
|---|---|---|---|
| `working` | Turn open: generating, running a tool (incl. foreground shell), or paired subagents running | `●` + current tool/command + elapsed; "n agents" | in progress |
| `blocked` (`permission` · `question` · `plan` · `elicitation` · `auth` · `dialog`) | Needs the operator | `▲` + kind + waited | needs you |
| `background` | Turn over; shells/subagents/monitors still in flight; Claude wakes when they finish | `◐` + "n shells/agents" + elapsed | **in progress** |
| `done` | Episode quiescent, not yet seen | `◆` + "finished · duration" | needs you (soft) |
| `idle` | Quiescent and seen (or seeded idle) | `○` | idle |
| `error` | Turn ended with an API error, or the session exited unexpectedly | `✖` + type | needs you |
| `exited` | Process gone (clean) | `∙`, kept for 10 min, then dropped | — |

- **REQ-A-22** Registry `shell` maps to `background` (in progress) and never to waiting or idle.
- REQ-PR-4 (§1.4) applies to every surface.

### 2.4 Transitions
- **REQ-ST-4** The state engine implements this table. "Thread" means the main agent, or one subagent keyed by
  `agent_id`.

| Input | Condition | Effect |
|---|---|---|
| `SessionStart` | `source` ∈ startup/resume/compact | create or update the live session; state from registry seed, else `idle` |
| `SessionStart` | `source: clear` | same key, new `session_id`; open episode closed (no banner); `idle` |
| `UserPromptSubmit` | user-originated | close any episode (no banner), open episode + turn → `working`; mark seen; clear banner |
| `UserPromptSubmit` | `<task-notification>` / system-originated | new turn in the open episode (open one if none) → `working` |
| `PreToolUse` | main thread | `working`; detail = tool (+ Bash `command`, truncated to 140 chars) since t |
| `PreToolUse` / `PostToolUse` | `agent_id` present | subagent detail only (REQ-A-11) |
| `PermissionRequest` | — | `blocked`, kind from `tool_name`: `AskUserQuestion` → question, `ExitPlanMode` → plan, else permission; matched to the thread's last open `PreToolUse` |
| `PostToolUse` / `PostToolUseFailure` | matches the blocked tool use, or any later event in that thread | unblock → `working` |
| `Notification` | `elicitation_dialog` / `elicitation_url_dialog` | `blocked: elicitation` until `elicitation_complete` / `elicitation_response` or a later thread event |
| `Notification` | `auth_storage_failure` | `blocked: auth` |
| `Notification` | `permission_prompt`, `idle_prompt`, `agent_*`, `quota_*`, `plugin_notification` | no transition; consistency check and logging only |
| `SubagentStart` | non-empty `agent_type` | +1 running subagent |
| `SubagentStop` | paired with a start | −1 running subagent; empty-type or unpaired → ignored (REQ-A-17) |
| `Stop` | non-empty `background_tasks` | turn closed → `background`; record the tasks |
| `Stop` | empty `background_tasks` (crons allowed) | turn closed; episode quiescent → `done`, or `idle` with no banner when the presence check at that moment shows the operator on that pane (REQ-D-6) |
| `StopFailure` | — | turn and episode closed → `error(<error>)` |
| `SessionEnd` | — | `exited(<reason>)`; `reason: clear` handled with the following `SessionStart` |
| registry `idle` | a turn is open, on 2 consecutive polls ≥ 2 s apart | close the turn "ended without Stop"; episode closed with no banner; → `idle` (REQ-A-15) |
| registry `waiting` | no hook-derived block | `blocked`, kind from `waitingFor` (`permission prompt` → permission, `input needed` → question, `sandbox request` → permission, `dialog open` / `worker request` / unknown → dialog; REQ-ST-11) |
| registry `shell` | state not `background` | → `background` (REQ-A-22) |
| registry `busy` | state `blocked` | unblock → `working` |
| pid dead | no `SessionEnd` | → `error(exited unexpectedly)` (REQ-PO-6) |

- **REQ-A-14** `blocked` starts at `PermissionRequest`. Its kind is derived from `tool_name`; it ends at the matching
  `PostToolUse`/`PostToolUseFailure`, a later event in the same thread, or a registry `busy` reading.
- **REQ-A-15** A turn left open by hooks is closed by a registry `idle` reading, or by process death, and marked
  ended-without-Stop; no "finished" banner fires for it.
- **REQ-A-19** Quiescence = a `Stop` with empty `background_tasks`, no paired running subagent, and the registry not
  `shell`/`busy`. Non-empty recurring `session_crons` count as "scheduled", which is quiescent for notifications.
- **REQ-ST-8** The entry time of a registry-derived state (a `waiting`, `shell` or `idle` reading) is the record's
  `statusUpdatedAt`; grace, escalation and durations run from it. *(v0.2: R2, R15.)*
- **REQ-ST-9** Unblock matching. `PermissionRequest` carries no `tool_use_id`, so it binds to the thread's most
  recent open `PreToolUse` with the same `tool_name`. The block clears on:
  - that tool use's `PostToolUse` / `PostToolUseFailure`;
  - a registry `busy` reading newer than the block (REQ-ST-8);
  - any later event in the thread, but only when the thread has exactly one open tool use.

  With parallel open tool uses, unrelated completions never clear it. *(v0.2: R4; refines REQ-A-14.)*
- **REQ-ST-10** Quiescence confirmation. A `Stop` with empty `background_tasks` makes the session `done`
  provisionally. Its banner (REQ-PO-2) waits for a registry reading with `statusUpdatedAt` ≥ the `Stop` time
  − 1 s that shows `idle`, or for `registry_poll` + 1 s if the registry is unreadable or doesn't move. A `shell`
  reading turns the session `background` instead, with no "finished" banner. *(v0.2: R5; makes REQ-A-19
  evaluable at event time.)*
- **REQ-ST-11** `waitingFor` values outside the mapped set, including the observed `worker request`, map to
  `blocked: dialog`. *(v0.2: R9.)*

### 2.5 Sources and precedence
- **REQ-A-1** Hooks are the primary state source. beckon installs hooks, exec form (synchronous, S-1), for
  UserPromptSubmit, PreToolUse/PostToolUse (narrow matchers), PermissionRequest, Notification, SubagentStart/Stop,
  Stop, StopFailure, SessionStart and SessionEnd.
- **REQ-A-4** The session registry is a secondary, best-effort source polled by mtime; `shell` maps to in-progress
  (as `background`, S-3).
- **REQ-A-5** `claude agents --json` is a slow reconciliation source, run per config dir and discovered as
  claude-hibernate does.
- **REQ-A-10** At daemon start and after `init`, every live session's state is seeded from the registry and `claude
  agents --json` before any hook event arrives.
- **REQ-A-12** Sessions without hooks (`disableAllHooks`, `--bare`, managed-only) fall back to registry-only state;
  `doctor` names the cause.
- **REQ-A-26** Title strings and glyphs are never a state source; they're only displayed (as the session name hint).
- **REQ-ST-5** Precedence. Hook events are authoritative for transitions. Registry readings close turns hooks left
  open, refine, and cover sessions without hooks. `agents --json` covers background sessions whose process has
  exited. Liveness (pid + start time) is authoritative for exit. Between hook events and registry readings, the
  newer timestamp wins, and a hook event wins a tie.
- **REQ-ST-6** Registry and `agents --json` parsing is tolerant. Unknown fields and values are ignored, a missing
  or unreadable registry degrades to hooks-only, and each degradation is counted for `doctor`.

### 2.6 Seen
- **REQ-ST-7** A session becomes **seen** when any of these happens: a user-originated `UserPromptSubmit`; its
  banner is clicked; `claude-beckon focus` targets it; or the presence check (REQ-D-7) sees its pane focused while
  the operator is active. Seen turns `done` → `idle` and `error` → `idle`, and removes the session's banner.
- **REQ-D-5** Focus also marks the session "seen" and removes its pending notification.

### 2.7 Subagents and headless children
- **REQ-A-11** Tool events carrying `agent_id` are attributed to the subagent, not the main thread.
- **REQ-A-17** Only `SubagentStart`-paired subagents with non-empty `agent_type` count as running subagents.
- **REQ-A-27** Headless sessions are linked to a parent only by process ancestry or an unambiguous match against a
  parent's in-flight background task command; otherwise they stay unattributed. Parent state never depends on the
  link.

### 2.8 Worked example (the operator's drive-build sessions)
You prompt → `working`. Claude starts `while pgrep -f drive-build…; sleep 30` with `run_in_background` and ends its
turn. `Stop` lists 1 shell, so the state is `background`, shown `◐ 1 shell · 4h51m`. Default policy posts
"Turn ended · 1 shell still running" (S-6, replacing any earlier banner). The loop ends → Claude Code's
`<task-notification>` turn → `working` → `Stop` with no tasks → `done`. Banner: "Finished · 5h 02m · all background
work done — <snippet>" (episode clock). Click → iTerm2 focuses the pane → `idle`, banner removed. The headless build
child is silent (Q-12) and unattributed when its driver is detached (REQ-A-27).

---

## 3. Architecture

### 3.1 Components (one binary, `claude-beckon`)
| Component | Invoked by | Role |
|---|---|---|
| `hook` | Claude Code, per hook event | Read the payload, enrich it, spool one event file, exit 0 (§4) |
| `daemon run` | launchd / systemd (`brew services` or `init`) | Single writer: fold events + polls into state, run policy, post and clear banners, track seen |
| `focus` | the notification click (`-execute`), `watch`, the menubar, the user | Resolve the target and bring the operator there (§7) |
| readers (`status`, `watch`, `menubar`) | the user / SwiftBar / claude-readout | Read `state.json`; never write state |

```
 Claude Code sessions (interactive · background · headless; any config dir / profile)
   │ sync exec-form hooks (50 ms deadline)        <cfg>/sessions/<pid>.json (mtime poll 2 s)
   ▼                                               claude agents --json per cfg dir (30 s) · pid liveness
 claude-beckon hook ─► spool/<unixnano>-<pid>.json        │
                         │ kqueue/inotify                  │
                         ▼                                 ▼
   claude-beckon daemon run ── state engine (§2) ── policy (§5) ── delivery adapter (§6)
        │ state.json (atomic)                                         │ click: -execute / ActionInvoked
        ▼                                                             ▼
   status · watch · menubar plugin · readout segment          claude-beckon focus --banner <banner key> (§7)
```

- **REQ-AR-1** One static Go binary provides every component; subcommands are the only entry points.
- **REQ-AR-2** The daemon is the only writer of `state.json` and `mutes.json`, and the only poster of banners
  outside degraded mode (REQ-AR-10). Other processes request changes through the command channel (REQ-AR-11) and
  never write state. `focus` may also remove its own session's banner directly (`-remove`), so the banner goes even
  while the daemon is down. Readers write nothing. *(v0.2: R1.)*
- **REQ-AR-11** Command channel. CLI processes (`focus`, `mute`, `unmute`, `snooze`, `watch` keys, menubar items) write
  one file `spool/cmd-<unixnano>-<pid>.json` (temp + rename):
  `{"v":1,"cmd":"seen|mute|unmute|snooze|clear-banner","banner":"<banner key>","until":"<RFC 3339>|null"}`.
  The daemon applies commands in name order in the same fold loop as events (REQ-AR-6). While the daemon is down,
  commands wait in the spool and apply at restart (REQ-AR-7), and `status` marks them pending. *(v0.2: R1.)*
- **REQ-AR-12** No session-derived text (names, cwd, prompts, assistant messages, tool input) is ever interpolated
  into shell, AppleScript or other program source. External programs receive it as separate argv elements, with
  no shell. AppleScript is static source that takes data through `on run argv`. The stored click command contains
  only the POSIX-quoted absolute binary path and the banner key (charset `beckon\.[0-9a-f]{12}`).
  *(v0.2: R13 and review category 7.)*

### 3.2 State directory: `${XDG_STATE_HOME:-~/.local/state}/claude-beckon/` (override `CLAUDE_BECKON_STATE_DIR`)
| Path | Writer | Content |
|---|---|---|
| `spool/` | hooks | one event file per hook event (REQ-A-25), deleted once folded |
| `state.json` | daemon | snapshot: schema version, daemon pid/version/heartbeat, sessions (key, ids, kind, profile, config dir, pid, cwd, name, state, detail, timestamps, blocked info, subagents, background tasks, seen, mute, terminal identity, banner record, last-message snippet ≤ 1 KB) |
| `events.log` | daemon; degraded-mode child (appends only) | rotating ring (≤ 5 MB) of folded events and decisions, for `doctor` and bug reports *(v1.1: A-8)* |
| `focus.json` | `focus` | the last click's ladder and script results *(v1.1: A-8)* |
| `mutes.json` | daemon | per-key mutes/snoozes with expiry |
| `heartbeat` | daemon | mtime touched every 5 s (degraded-mode check) |
| `daemon.lock` | daemon | single-instance lock (REQ-F-7) |

- **REQ-A-25** The spool is one file per event named `<unixnano>-<pid>.json`, written as temp + rename.
- **REQ-AR-3** `state.json` carries `"schema": 1`; readers refuse unknown major versions with a clear message.
  Writes are temp + rename.
- **REQ-AR-4** Nothing under the state dir contains secrets. The hook records an allowlist of env keys only
  (REQ-CL-3), never `CLAUDE_CODE_MESSAGING_TOKEN`, API keys or the full environment.

### 3.3 Daemon loop
- **REQ-AR-5** Inputs: spool notifications (kqueue on macOS, inotify on Linux, with a 1 s fallback scan); a registry
  poll every `sources.registry_poll` (2 s) by mtime; `claude agents --json` per config dir every
  `sources.agents_poll` (30 s); pid liveness with start time; wall-clock timers (grace, escalation, storm window,
  presence polls). Liveness is checked on every registry poll (REQ-AR-13).
- **REQ-AR-13** Liveness: the pid exists and its start time equals the recorded one (registry `procStart`, or sysctl).
  Registry precedence (REQ-ST-5) compares the record's `statusUpdatedAt`, never the file mtime; mtime only decides
  whether to re-read. *(v0.2: R15; `procStart` and `version` are present in live records, verified 2026-12-09.)*
- **REQ-AR-6** Events are applied per session in spool-name order (`unixnano`, then pid). A file that fails to parse
  is moved to `spool/bad/` and counted, never retried in a loop.
- **REQ-AR-7** On start: take the lock, seed from registry + agents (REQ-A-10), replay the spool, reconcile pending
  banners with the notifier's list (REQ-C-8), then begin notifying.
- **REQ-AR-8** Sleep/wake: a wall-clock jump > 30 s between ticks triggers a full reconciliation before any banner,
  and banners deferred across the gap go through the storm guard (REQ-PO-8).
- **REQ-AR-9** Hook health: every 10 min the daemon checks that beckon's handlers are still present in each
  resolved `settings.json`. If they're missing it posts one error banner (REQ-PO-6) per file per day. Health banners use the group `beckon.health` (Appendix D). *(v0.2: R12.)*

### 3.4 Performance budgets
- **REQ-A-24** The hook is a compiled Go binary; CI measures its in-process work at p99 ≤ 10 ms.
- REQ-PR-6 (§1.4) applies to the daemon. The registry poll stats files and re-reads only changed ones; `agents --json`
  runs at most one config dir at a time.

### 3.5 Degraded mode
- **REQ-AR-10** If the heartbeat is older than 30 s (daemon down), the hook still spools. For `PermissionRequest`
  and qualifying `Stop` events it also posts the banner itself, through the configured delivery adapter, as a
  detached child it doesn't wait for. These banners carry no grace (S-9) and follow per-session replace and mute,
  but not storm, escalation or presence rules. The daemon reconciles them when it returns. Where the configured adapter needs the daemon (Linux D-Bus), degraded mode uses
  `notify-send` on Linux, or terminal-notifier and then `osascript` on macOS. *(v0.2: R10.)*

### 3.6 Agent-adapter seam [Q-5]
- **REQ-AG-1** The daemon, hook and focus depend on an `Agent` interface: `ID()`, `DiscoverConfigDirs()`,
  `InstallHooks(dir)` / `UninstallHooks(dir)` / `HooksPresent(dir)`, `ParseHookEvent(stdin, env) → Event`,
  `PollSessions(dir) → []Observation`, `AttachCommand(session) → argv`. v1 shipped `claude-code` only; v1.2 adds
  `codex` and `devin` (REQ-AG-3…REQ-AG-7) *(v1.2: A-10)*.
- **REQ-AG-2** The normalized `Event` and `Observation` types are agent-neutral (§2.4 vocabulary). Nothing outside
  an agent's adapter package reads that agent's payload field names *(v1.2: A-10)*.
- **REQ-AG-3** *(v1.2: A-10)* The `codex` adapter (OpenAI Codex CLI). Hooks live in `$CODEX_HOME/hooks.json`
  (default `~/.codex`) for `SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PermissionRequest`,
  `SubagentStart`, `SubagentStop`, `Stop`, `Interrupt` and `SessionEnd`. The session process is the hook's nearest
  ancestor named `codex`; the config dir is `$CODEX_HOME`. Subagents come exactly from `SubagentStart` /
  `SubagentStop` (`agent_id`), and a subagent's own events (they carry `agent_id`) belong to its thread: its
  `UserPromptSubmit` is not a user prompt. `Interrupt` closes the turn with no banner. Codex runs a hook only once
  the user has trusted it in Codex's `/hooks` review: `init` says so, and `doctor` reports it until a Codex event
  has arrived.
- **REQ-AG-4** *(v1.2: A-10)* The `devin` adapter (Devin CLI). Hooks live under `hooks` in
  `~/.config/devin/config.json` for `SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`,
  `PermissionRequest`, `Stop` and `SessionEnd`, next to the user's own. The session process is the hook's nearest
  ancestor named `devin`; the config dir is `~/.config/devin`. A `PreToolUse` of `ask_user_question` (question) or
  `exit_plan_mode` (plan) blocks until that tool's `PostToolUse`. A `run_subagent` with `is_background: true` whose
  result names an `agent_id` starts an inferred subagent (REQ-AG-5).
- **REQ-AG-5** *(v1.2: A-10)* Background work for an agent whose `Stop` does not report it (Codex, Devin):
  - **Shells:** the live `<shell> -c` children of the session process, beckon's own hook excluded, polled every
    `registry_poll` while the session is a provisional `done` or `background`. At the `Stop`, only children that
    started at least 300 ms before it count. A provisional `done` is confirmed only after one such poll after its
    `Stop`, or 3 × `registry_poll` after it when no poll succeeds.
  - **Inferred subagents (Devin):** each `Stop` with no user prompt since the previous `Stop` retires the oldest
    inferred subagent. When inferred subagents are all the work left and no hook event has arrived for 10 minutes,
    they are dropped: a miscount delays the finished banner, never loses it.
  - `background` and `done` then behave as §2 and §5 say; REQ-PO-2 and REQ-PO-3 are unchanged.
- **REQ-AG-6** *(v1.2: A-10)* A Claude Code hook run whose environment holds `DEVIN_PROJECT_DIR` is Devin running
  Claude Code's hooks (Devin reads `~/.claude/settings.json` by default). Nothing is spooled for it.
- **REQ-AG-7** *(v1.2: A-10)* `sources.agents` (default `["claude-code", "codex", "devin"]`) names the agents beckon
  watches. `init`, `doctor`, `status` and the daemon consider only those, and skip an agent whose config dir does
  not exist; `uninstall` removes beckon's handlers from every agent's files, listed or not. A session of an agent other than Claude Code has its agent id in its title (`[codex] <name>`).

---

## 4. Hook contract

### 4.1 What `init` writes
One matcher group per event in each resolved `settings.json`, exec form, synchronous. For example (absolute path
resolved at `init` time):

```json
{ "hooks": {
  "Stop": [ { "hooks": [ { "type": "command", "command": "/opt/homebrew/bin/claude-beckon", "args": ["hook"], "timeout": 5 } ] } ],
  "PreToolUse": [ { "matcher": "AskUserQuestion|ExitPlanMode|Bash|Agent",
                    "hooks": [ { "type": "command", "command": "/opt/homebrew/bin/claude-beckon", "args": ["hook"], "timeout": 5 } ] } ]
} }
```

- **REQ-CL-1** Events registered: `SessionStart`, `UserPromptSubmit`, `PreToolUse` and `PostToolUse`
  (`AskUserQuestion|ExitPlanMode|Bash|Agent`), `PostToolUseFailure` (same matcher), `PermissionRequest`,
  `Notification`, `SubagentStart`, `SubagentStop`, `Stop`, `StopFailure`, `SessionEnd`. Each handler sets
  `"timeout": 5` as an outer guard (the inner deadline is 50 ms).
- **REQ-A-23** Hooks are registered synchronous (`async` omitted), exec form, with an internal deadline ≤ 50 ms after
  which the hook abandons work and exits 0.
- **REQ-A-8** `init`/`uninstall` resolve each config dir's `settings.json` to its real path, de-duplicate by
  resolved path, and write the target with an atomic replace. They never replace a symlink with a file.
- **REQ-A-9** beckon's handlers are recognised by exact executable path + `hook` arg; install/uninstall touch only
  those.

*(v1.2: A-10)* Codex and Devin run a handler as a shell command string, so their handler is
`'<abs path>/claude-beckon' hook --agent codex` (or `devin`) with `"timeout": 5`, recognised by that exact string
(REQ-AG-3, REQ-AG-4).

### 4.2 Hook behaviour
- **REQ-A-2** The hook never blocks or alters Claude Code: always exits 0, prints no decision, has a p99 budget
  ≤ 10 ms, and stays silent when its own state dir is unavailable.
- **REQ-CL-2** The hook reads stdin up to 4 MiB, prints nothing on stdout or stderr, and never reads or writes
  `/dev/tty`. Every failure path exits 0.
- **REQ-A-6** Terminal identity (env vars + tty + GUI ancestor) is captured at SessionStart and refreshed on every
  hook.
- **REQ-CL-3** Enrichment added to each spooled event:
  - `ts`, plus the claude pid (`CLAUDE_PID`, else PPID) and its start time and tty (sysctl, no subprocess);
  - the config dir (`CLAUDE_CONFIG_DIR`, else default), profile and kind markers (§2.1);
  - the allowlisted terminal env: `TERM_PROGRAM`, `TERM_PROGRAM_VERSION`, `ITERM_SESSION_ID`, `TERM_SESSION_ID`,
    `TMUX`, `TMUX_PANE`, `WEZTERM_PANE`, `KITTY_WINDOW_ID`, `KITTY_LISTEN_ON`, `ZED_TERM`, `__CFBundleIdentifier`
    (REQ-AR-4);
  - `cwd`.

  `last_assistant_message` is truncated to 1 KB, and `tool_input` to the fields the state engine uses.
- **REQ-D-8** For `kind = bg`, terminal identity from the hook env is discarded.
- **REQ-A-18** Spike fixtures in `testdata/traces/` are the seed of the state engine's golden tests.

---

## 5. Notification policy

### 5.1 Triggers [Q-6 all four; Q-13 defaults; Q-17 background stops]
| Id | Trigger | Default | Rule |
|---|---|---|---|
| **REQ-PO-1** | Needs input | on; `blocked_grace` 2 s | On entering `blocked` (registry-derived: at `statusUpdatedAt`, REQ-ST-8), start the grace timer. If still blocked when it fires, post. Headless never (REQ-PO-9). No minimum duration |
| **REQ-PO-2** | Finished | on; `min_turn` 30 s | At `done` (episode quiescent, confirmed per REQ-ST-10), post if the episode lasted ≥ `min_turn`. Text says "all background work done" when the episode passed through `background` (this covers the "fully quiescent" trigger) |
| **REQ-PO-3** | Turn ended with work in flight | `background_stop = "always"` [Q-17] | At every `Stop` with non-empty `background_tasks` whose episode has lasted ≥ `min_turn`, post (replacing). `"after_grace"`: post once if still `background` after `background_grace` (10 min). `"never"`: no banner |
| **REQ-PO-4** | Escalation | on; `escalate = ["10m","30m","2h"]` | While `blocked`, re-post (replacing) when the block reaches each listed age, measured from the first post (or the suppressed post, REQ-PO-7). The ladder resets on each new `blocked` entry and stops after its last step *(v0.2: R16)* |
| **REQ-PO-5** | Turn error | on | At `error` from `StopFailure`, post with the error type |
| **REQ-PO-6** | Unexpected exit / beckon health | on | pid dead without `SessionEnd`; beckon hooks missing (REQ-AR-9); notifier unauthorised (once per day). Health banners use group `beckon.health` |

A turn closed without `Stop` (Esc interrupt, usage-limit rejection) never posts (REQ-A-15).

### 5.2 Cross-cutting rules
- **REQ-C-2** There is one replaceable notification per session (group id derived from the live-session key per
  S-4), cleared when the session is seen or resumes working.
- **REQ-D-6** Suppression is evaluated once at post time: skip only if the host terminal is frontmost, its current
  session is this session, the operator is active (HID idle < 60 s) and the screen is unlocked.
- **REQ-PO-7** A suppressed banner is recorded as posted for the purposes of escalation timing. The session goes to
  `idle` (seen) for `done`/`error`, and stays `blocked` for blocked.
- **REQ-PO-8** Storm guard. If more than `storm_threshold` (4) banners would actually post (after mute and
  suppression) within `storm_window` (10 s), post one digest instead (group `beckon.digest`, "5
  sessions need you: 3 waiting · 2 finished"). Its click focuses the most urgent session: blocked oldest first,
  then error, then done. The held-back per-session banners are abandoned, with the digest as their record. Their
  sessions stay listed on every surface, and the escalation timers of held-back blocked sessions keep running.
  Also applied after wake (REQ-AR-8). *(v0.2: R11.)*
- **REQ-PO-9** Headless sessions never post [Q-12]. Background sessions post like interactive ones; their click
  goes to an attach tab (§7).
- **REQ-PO-10** Mute applies per live-session key with an optional expiry (`mute <s> --for 2h`). Snooze is a mute
  that ends at the session's next state change. A muted or snoozed session still updates state and surfaces, and
  its banners are skipped. Both are requested through the command channel (REQ-AR-11). *(v0.2: R19.)*
- **REQ-PO-11** *(Withdrawn at ratification, Q-19: "no need for quiet-hours". The id is reserved. Mute/snooze
  (REQ-PO-10) and macOS Focus modes cover the need.)*
- **REQ-PO-12** Each banner kind has a sound (`blocked` "Glass", `done` "default", `error` "Basso", escalation the
  blocked sound), each configurable or empty for silent.

### 5.3 Content [Q-14 snippet on]
- **REQ-PO-13** Banner fields:
  - Title: the session name, else the cwd leaf (+ ` (<branch>)`), prefixed `[<profile>] ` for non-default profiles.
  - Subtitle: the state phrase + duration, e.g. "Needs your permission · Bash", "Asked you a question", "Plan
    ready for approval", "Needs input (MCP)", "Finished · 5h 02m · all background work done", "Turn ended · 1
    shell still running · 12m", "Still waiting on you · 30m", "Turn failed · rate_limit", "Exited unexpectedly".
  - Body: for blocked, the tool command or question text; otherwise the first `snippet_chars` (140) of the last
    assistant message. For bg sessions the agent-view `needs` text is preferred (REQ-D-10). Empty when
    `snippet = false`.

  All text is local (REQ-E-2), and lock-screen visibility is left to macOS's per-app "Show previews" setting
  (default "When Unlocked", observed in note 14).
- **REQ-D-10** For bg sessions, agent-view `needs` text, read via `claude agents --json`, enriches banner content;
  agent-view `state` is never used for timing.
- **REQ-PO-14** Claude Code's built-in notifications are left on [Q-10]. beckon never modifies
  `preferredNotifChannel`.
- **REQ-A-7** *(superseded by Q-10, S-2; id reserved.)*

---

## 6. Delivery adapters
- **REQ-C-1** The notifier is an adapter interface. v1 adapters are `terminal-notifier` (macOS default),
  `osascript` (fallback, no click) and `notify-send` (Linux tier-2). `terminal-osc` is deferred past v1 (S-11), and
  the interface must not preclude it.
- **REQ-C-3** The click action runs `claude-beckon focus` by absolute path, with no reliance on the user's shell
  PATH.
- **REQ-C-7** Click actions run with a minimal PATH: every executable in the click and focus paths is invoked by
  absolute path.
- **REQ-C-8** The daemon reconciles pending banners with `-list` on start.
- **REQ-C-9** Linux delivery is native D-Bus from the daemon (`Notify` with `replaces_id` per session, focus on
  `ActionInvoked`); `notify-send` is the fallback.
- **REQ-C-10** The Q-15 wording is corrected to libnotify ≥ 0.7.10 for `notify-send` actions. An
  AppArmor-confined `notify-send` (Ubuntu ≥ 26.04) has no actions: beckon detects the confinement, posts without
  actions, and doctor prints the local override; the daemon's own D-Bus client keeps actions. *(v1.1: A-3,
  ADR-024 §4.)*
- **REQ-F-8** The notifier binary path is configurable and auto-discovered (brew prefix, `~/Applications`,
  `/Applications`).
- **REQ-C-11** terminal-notifier invocation (argv, no shell, REQ-AR-12):
  - `-title`, `-subtitle`, `-message`;
  - `-group <banner key>`;
  - `-sound <name>`, omitted when silent;
  - `-execute "'<abs>/claude-beckon' focus --banner <banner key>"`.

  To clear: `-remove <banner key>`. Fire-and-forget: the daemon waits at most 2 s for the post (0.11 s observed,
  note 14). *(v0.2: R13.)*
- **REQ-C-12** The `osascript` fallback (`display notification`) is used only when terminal-notifier is missing or
  unauthorised. It has no click action, and `doctor` says so.

---

## 7. Focus
- **REQ-D-1** A focus adapter interface resolves a captured terminal identity to the most precise reachable target,
  degrading in steps; it never errors from a click.
- **REQ-CL-4** `claude-beckon focus (--banner <banner key> | --key <key> | --pid <pid> | <name>)`:
  1. Load the session from `state.json`, falling back to the spool and registry when the daemon is down.
  2. Pick the adapter by kind and terminal identity and run it.
  3. Request `seen` through the command channel (REQ-AR-11) and remove its banner.

  A session that has exited or been dropped falls back to activating the app of `focus.attach_terminal`, and this
  is logged. Exit 0 in every case; failures are logged for `doctor`. *(v0.2: R1, R19.)*

| Context (identity) | Adapter | Granularity | Evidence |
|---|---|---|---|
| iTerm2 (`ITERM_SESSION_ID`, tty) | **REQ-D-2** first-class: UUID-keyed, `it2` on ≥ 3.7, AppleScript otherwise, < 1.5 s · **REQ-B-3** on ≥ 3.7, prefer `it2 session focus <uuid>` when `it2` is present | pane | verified on 3.6.5 (note 04) |
| Terminal.app (tty) | **REQ-D-11** match the tab by tty, select it, raise the window, activate; AppleScript timeout ≤ 5 s | tab | verified (note 15) |
| Ghostty (tty) | **REQ-D-3** version-gated (≥ 1.4: terminals expose their tty from 1.4.0), tty-keyed `focus` *(v1.1: A-1, ADR-022)* | pane | documented (note 04) |
| tmux (`TMUX`, `TMUX_PANE`) | **REQ-D-13** `switch-client -c <most recent client_tty> -t <TMUX_PANE>` on the session's socket, then focus the outer terminal by `client_tty`; with no client, open an attach tab | pane | documented, unverified: the capability matrix may add `select-pane -t %N` (note 16; v0.2 R20) |
| WezTerm (`WEZTERM_PANE`) | **REQ-D-14** `activate-pane --pane-id $WEZTERM_PANE`, then app activate | pane | documented (note 17) |
| kitty (`KITTY_WINDOW_ID`, `KITTY_LISTEN_ON`) | **REQ-D-15** `kitten @ --to $KITTY_LISTEN_ON focus-window --match id:$KITTY_WINDOW_ID`, or app activate when there's no socket; `doctor` explains the kitty.conf requirement | pane | documented (note 17) |
| Zed / VS Code / Cursor / Warp | **REQ-D-16** for editor terminals (`TERM_PROGRAM` ∈ {zed, vscode} or the editor bundle id), open the project dir with the editor's CLI at window level, else app activate | window | Zed env checked (note 18) |
| Background session (job id) | **REQ-D-4** / **REQ-D-9** (S-7): focus the existing attach client's tab if the registry shows it watched; otherwise open `claude attach <jobId>` in a new tab (iTerm2) or window (Terminal.app, which cannot script a new tab without Accessibility) of the main terminal, through `claude-as <profile>` when applicable *(v1.1: A-6, ADR-018)* | tab | verified (note 13) |
| Headless | none | — | Q-12 |
| unknown | GUI-ancestor app activate (PPID walk to the first app bundle), else no-op | app | — |

- **REQ-D-12** Every AppleScript-based adapter runs with a timeout. A -1712 timeout or -1743 not-authorised result
  is reported to `doctor`'s next run and degrades to app-activate.
- **REQ-D-17** The "main terminal" for new attach tabs is `focus.attach_terminal`. `auto` means the terminal hosting
  the most live interactive sessions, else iTerm2 if installed, else Terminal.app.
- **REQ-D-7** "Seen" tracking polls only for sessions in `done`/`blocked`, only while their terminal is frontmost,
  at ≥ 5 s intervals. *(Refined by REQ-D-19.)*
- **REQ-D-19** The presence-based seen poll covers sessions in `done`, `blocked` and `error` (refines REQ-D-7).
  *(v0.2: R7.)*
- **REQ-D-18** Presence inputs: terminal `frontmost` and current session via the terminal adapter; HID idle via IOKit
  (`ioreg` fallback); screen lock via the console session dictionary. Each is cheap enough for post-time checks
  (≤ 0.7 s measured, note 11).
- **REQ-D-20** A presence input that can't be read (frontmost app, current session, HID idle, screen lock) counts
  against suppression and against seen: the banner posts, and the session isn't marked seen. Screen-lock detection
  and the Terminal.app / Ghostty current-session queries are capability-matrix items (§15.2). *(v0.2: R14.)*

---

## 8. Status surfaces [Q-8: in this order; v1 = 8.1–8.4]
- **REQ-B-1** beckon does not rely on any terminal's native status display for correctness; native status is an
  optional, additive surface.
- **REQ-UI-1** Every surface uses the same legend and order: blocked first (oldest wait first), then error, done,
  working, background, idle. Glyphs are `▲ ✖ ◆ ● ◐ ○`, and `--ascii` / non-UTF-8 locales use `! x * > ~ .`.
  `background` is always worded as in progress ("1 shell running"), never "waiting" (REQ-PR-4). `exited` rows use `∙` (ASCII `-`). *(v0.2: R17.)*

### 8.1 `status`
- **REQ-UI-2** `claude-beckon status` prints one row per non-exited, non-headless session: glyph · title ·
  `[profile]` · state phrase + detail · age in state · terminal (e.g. `iTerm2 w1t0p13`, `Zed`, `bg 5d705e9a`).
  `--all` adds headless and recently exited sessions (headless rows are indented under their parent when
  attributed, REQ-A-27). `--json` emits `state.json`'s session array (schema 1).
- **REQ-UI-3** When the daemon is down, `status` computes state itself from the spool and registry, and says so in
  a footer line.

### 8.2 `watch`
- **REQ-UI-4** `claude-beckon watch` is a live full-screen view of the same rows, refreshed on `state.json` change
  (≤ 1 s). Keys: `↑↓` select · `enter` focus · `a` attach (bg) · `m` mute 1 h · `s` snooze until next change ·
  `/` filter · `q` quit. It works over SSH (no notifier needed).

### 8.3 claude-readout segment
- **REQ-UI-5** `claude-beckon status --line` prints one short line within 10 ms from `state.json`, e.g.
  `beckon 2▲ 1◆ 5● 3◐`, empty when nothing needs attention (configurable). README documents the claude-readout
  `custom` segment that calls it (`timeout_ms = 50`, `cache_ttl_s = 5`).

### 8.4 Menubar (SwiftBar/xbar plugin)
- **REQ-UI-6** `claude-beckon menubar install [--app swiftbar|xbar]` writes a plugin script into the app's plugin
  directory. The script calls `claude-beckon status --json` and renders the counts in the bar, plus one menu item
  per session that runs `claude-beckon focus --banner <banner key>` on click (the CLI keeps `--key`, REQ-CL-4).
  `menubar uninstall` removes it. beckon never installs SwiftBar/xbar itself; `doctor` says whether one is present.
  *(v1.1: A-2, ADR-023 §6.)*

### 8.5 In-tab status
Deferred past v1 (ledger B3 dropped; Q-11 judgement: no tab-status writes in v1).

---

## 9. CLI surface
- **REQ-CL-5** Commands (cobra; `--help` on each; global `--config`, `--no-color`):

| Command | Purpose |
|---|---|
| `init [--dry-run] [--force] [--uninstall]` | install hooks (§4.1), the daemon service, the notifier bootstrap (§11.1) |
| `uninstall` | alias of `init --uninstall` |
| `doctor [--json] [--fix]` | evidence per check (§11.2) |
| `status [--json] [--all] [--line] [--ascii]` | §8.1, §8.3 |
| `watch` | §8.2 |
| `focus (--banner B \| --key K \| --pid P \| NAME)` | §7 |
| `mute \| unmute \| snooze SESSION [--for DURATION]` | REQ-PO-10 |
| `notify --test [--kind blocked\|done\|error]` | post a sample banner whose click runs the real focus path on the current terminal session |
| `menubar install \| uninstall` | §8.4 |
| `daemon run \| start \| stop \| status` | `run` is what the service invokes |
| `config path \| edit \| validate \| dump` | as in claude-readout |
| `version [--json]`, `completion SHELL` | as in claude-readout |
| `hook` (hidden) | invoked by Claude Code only |

- **REQ-CL-6** Exit codes follow the family: 0 success (including "nothing to do"), 1 operational failure, 2 usage
  error or refused operation. `hook` and `focus` always exit 0.

---

## 10. Configuration
- **REQ-CF-1** TOML at `${XDG_CONFIG_HOME:-~/.config}/claude-beckon/config.toml` (override `CLAUDE_BECKON_CONFIG`).
  Every key is optional, and the defaults below equal the behaviour with no file. Unknown keys are reported by
  `config validate` and `doctor`, never fatal.

```toml
[notify]
blocked = true
blocked_grace = "2s"
turn_done = true
min_turn = "30s"
background_stop = "always"      # always | after_grace | never   (Q-17)
background_grace = "10m"
errors = true
crashes = true
escalate = ["10m", "30m", "2h"]
suppress_when_focused = true
storm_threshold = 4
storm_window = "10s"
background_sessions = true
snippet = true
snippet_chars = 140

[notify.sounds]
blocked = "Glass"
done = "default"
error = "Basso"

[notifier]
macos = "terminal-notifier"     # terminal-notifier | osascript
linux = "dbus"                  # dbus | notify-send
terminal_notifier_path = ""     # "" = auto-discover (REQ-F-8)

[focus]
attach_terminal = "auto"        # auto | iterm2 | terminal | ghostty | wezterm | kitty
applescript_timeout = "5s"

[sources]
agents = ["claude-code", "codex", "devin"]   # the agents beckon watches
config_dirs = []                # extra config dirs; ~/.claude and ~/.claude-* are auto-discovered
registry_poll = "2s"
agents_poll = "30s"

[status]
line_when_idle = ""             # text --line prints when nothing needs attention
```

- **REQ-CF-2** Precedence, lowest to highest: built-in defaults → config file → environment → flags. Environment
  overrides use `CLAUDE_BECKON_*` (`CONFIG`, `CONFIG_DIRS`, `STATE_DIR`, `NOTIFIER`, `NO_NOTIFY`; the last disables
  posting for tests and demos).
- **REQ-CF-3** The daemon reloads the config on change, with no restart needed. An invalid file keeps the last good
  config and raises a `doctor` finding.

---

## 11. Install, doctor, uninstall, and what it touches

### 11.1 `init`
- **REQ-F-2** `init`/`uninstall`/`doctor` follow the family contract (backup-once, idempotent, scoped, refuses to
  remove foreign entries).
- **REQ-CL-7** `init` steps, each idempotent and shown by `--dry-run`:
  1. Discover config dirs; resolve and de-duplicate their `settings.json` files (REQ-A-8).
  2. Back up each target once (`settings.json.claude-beckon-backup`).
  3. Write beckon's handlers (REQ-CL-1) without touching any other key.
  4. Install and start the daemon service (REQ-F-7).
  5. Bootstrap the notifier (REQ-C-5).
  6. Post one `notify --test` banner for the terminal running `init`. doctor reports each other terminal's
     Automation state (REQ-D-12). *(v1.1: A-7, ADR-029.)*
- **REQ-C-5** `init`/`doctor --fix` registers the notifier bundle with LaunchServices when it's unregistered, then
  runs `notify --test` so the permission prompt appears while the operator is watching. [Q-18: automatic;
  registration only, never modifying the bundle.]

### 11.2 `doctor`
- **REQ-CL-8** Checks, each `ok` / `warn` / `FAIL` with evidence, `--json` for CI:
  - Claude Code versions in use (registry `version`);
  - per config dir: hooks present, `disableAllHooks` / `allowManagedHooksOnly`, registry readable;
  - daemon: one instance, heartbeat age, service manager;
  - notifier: version ≥ 3.0, LaunchServices registration, authorization, alert style, previews (`-diagnose`);
  - Automation results recorded by adapters (REQ-D-12);
  - the terminal capability matrix for the terminals in use;
  - other notification sources, as information (S-5): Claude Code's built-in channel, iTerm2's Claude Code
    integration hook, iTerm2 escape-sequence alerts;
  - SwiftBar/xbar presence;
  - spool backlog and bad-file count.

  `--fix` applies only the safe remediations: reinstall missing handlers, register the notifier, restart the daemon.
- **REQ-B-2** `doctor` reports terminal version and native-status capability (iTerm2 ≥ 3.7.5 / OSC 7501 / iTerm2
  integration hook present) and reports other notification sources as information (S-5).
- **REQ-C-4** `doctor` verifies notifier version ≥ 3.0 and authorization (via `-diagnose`) and prints the System
  Settings path to fix it.
- **REQ-C-6** `doctor` reports notifier authorization, alert style and previews (`-diagnose`), and LaunchServices
  registration.

### 11.3 Uninstall
- **REQ-CL-9** `uninstall` does the following:
  - removes beckon's handlers from every resolved `settings.json` and leaves every other key byte-identical in
    meaning;
  - stops and removes the service and the menubar plugin, and removes beckon's banners;
  - leaves the config and state dirs and prints the `rm -rf` lines for them;
  - never restores a backup over newer content; it prints the `cp` line instead, like claude-readout.

### 11.4 What it touches (README section)
- **REQ-CL-10** The README lists at least: *(v1.1: A-5, ADR-026 §7)*
  - writes: beckon's handlers in `settings.json` (backed up once), the LaunchAgent plist / systemd unit, the state
    and config dirs, the optional menubar plugin file, LaunchServices registration of the notifier bundle, and
    (ADR-026 §7) the Linux state file `dbus-ids.json` and Homebrew's own service files;
  - runs: `terminal-notifier`, `osascript`, `lsregister`, `ioreg` (fallback), and `it2` / `tmux` / `wezterm` /
    `kitten` / `zed` / `code` / `claude attach` / `claude-as` when focusing, and (ADR-026 §7) `launchctl`,
    `systemctl --user`, `notify-send`, `cursor`, `open`, `lsappinfo`, `ps`, `plutil`, `defaults`, and `$EDITOR`
    for `config edit`;
  - reads: `<cfg>/sessions/*.json`, `claude agents --json`, the process table, the hook payloads.

  It also states: no network, no telemetry, and no Claude Code setting other than hooks is touched.
- **REQ-F-4** No network at runtime, enforced by a deps test as in claude-readout.

---

## 12. Platforms [Q-3]
- **REQ-PL-1** macOS 14+ on arm64 and amd64 is first-class: every adapter in §6–§7, launchd, and the CI test matrix.
  Verified on 14.4 (operator's machine).
- **REQ-PL-2** Linux is tier-2 [Q-15 as corrected by S-10]:
  - D-Bus notifier with click (REQ-C-9), `notify-send` fallback (actions with libnotify ≥ 0.7.10;
    none when AppArmor confines it, REQ-C-10; v1.1: A-3);
  - `systemd --user` service;
  - focus via tmux / kitty / WezTerm, else none; no X11/Wayland window raising;
  - core + adapters CI-tested on Linux, plus one manual GNOME check per release.
- **REQ-PL-3** Windows builds and `status` work. The hook, daemon and adapters are no-ops that report "unsupported
  platform" in `doctor`.

---

## 13. Verification
- **REQ-TS-1** **Golden traces.** The state engine is tested table-driven against `testdata/traces/` (REQ-A-18).
  Each fixture asserts the state sequence and the banners policy would post. M2 adds fixtures for the untraced
  scenarios in §15.1, recorded with the committed capture tool (REQ-TS-6).
- **REQ-TS-2** **Policy tests** with a fake clock and a fake notifier cover: grace and cancel, min-turn on episode
  time, `background_stop` modes, escalation ladder, storm guard, mute expiry, suppression, wake
  reconciliation, degraded mode.
- **REQ-TS-3** **Adapter shims** for `terminal-notifier`, `osascript`, `it2`, `tmux`, `wezterm`, `kitten`, `zed`,
  `claude`, `claude-as` and `lsregister` (claude-hibernate's `tests/shims` pattern), asserting exact argv,
  timeouts and degradation.
- **REQ-TS-4** **Hook gate:** the hook's in-process work has p99 ≤ 10 ms (REQ-A-24), with fuzzed stdin and a
  never-fail matrix (malformed JSON, no state dir, read-only FS, full disk, 4 MiB payload); exit 0 every time.
- **REQ-TS-5** **Integration:** a fake `claude` replays fixture payloads through the real hook into a real daemon
  in a throwaway HOME (with a space in it, as in claude-as), and the shim notifier's received posts are asserted.
- **REQ-TS-6** **Capture tool:** the Phase 0 harness is committed as `tools/trace-capture/`: the capture hook (Go),
  the registry sampler, a `--settings` runner and the sanitiser. It never touches the operator's `settings.json`.
- **REQ-TS-7** **Manual capability matrix** in `docs/CAPABILITIES.md`: each terminal × {identity captured, focus
  granularity, timing}. Also iTerm2 3.6.5 and 3.7.x, background attach, a claude-as profile, and a notification
  click after sleep.
- **REQ-TS-8** CI: macOS and Linux blocking (unit, golden, shims, integration, hook gate), Windows build-only,
  shellcheck for `install.sh`, the deps no-network test (REQ-F-4), and a GoReleaser snapshot dry-run.

---

## 14. Distribution
- **REQ-F-1** Go module `github.com/SteveVitali/claude-beckon`, cobra CLI, GoReleaser releases to the tap; formula
  depends on terminal-notifier on macOS.
- **REQ-F-6** The formula is generated by GoReleaser `brews:` with `dependencies: terminal-notifier (os: mac)` and a
  `service:` block running `claude-beckon daemon run`.
- **REQ-F-7** The LaunchAgent label is the same for `brew services` and `init`; `doctor` detects either and refuses
  to run two daemons. *(Superseded by REQ-F-9, S-13: Homebrew names its service `homebrew.mxcl.<formula>`.)*
- **REQ-F-9** Two service labels exist. `init` installs a LaunchAgent labelled `com.claude-beckon.daemon`, while
  `brew services` uses `homebrew.mxcl.claude-beckon` (macOS) and `homebrew.claude-beckon` (Linux,
  `homebrew.claude-beckon.service`), which the formula pins with the service `name` DSL. `doctor` and the daemon
  lock (REQ-AR-7) detect both and refuse to run two daemons, and `init` declines to install its own agent while the
  brew service is loaded. On Linux, init and doctor recognise any unit named `*.claude-beckon.service` that holds
  the daemon lock, or that ran the last daemon. *(v0.2: R3; v1.1: A-4, ADR-026, ADR-027.)*
- **REQ-F-5** Ships a SKILL.md so an agent can drive `doctor` / `init` / `status` conversationally.
- **REQ-PL-4** Release artefacts: darwin and linux × amd64 and arm64 tarballs with checksums; a curl `install.sh`
  that verifies the checksum (like claude-readout); `go install` reports `dev`. A Windows zip is built but not
  published.

---

## 15. Open items and risks

### 15.1 Not yet traced (fixture work in M2; spec behaviour is doc-derived until then)
1. Plan mode / `ExitPlanMode` approval.
2. MCP elicitation.
3. Compaction (`PreCompact`/`PostCompact`).
4. `/resume` and `--fork-session`.
5. `/loop` crons.
6. Monitors.
7. Background subagents.
8. A failed background task's `<task-notification>`.
9. `StopFailure` from a real API error.
10. Interactive usage-limit rejection and `quota_auto_resume_*`.
11. Parallel tool calls.
12. Headless children launched without detaching (REQ-A-27).

### 15.2 To verify in the capability matrix
- Ghostty 1.4 focus. *(v1.1: A-1.)*
- tmux `switch-client` with an outer terminal.
- WezTerm window raising.
- kitty with a socket.
- `zed <dir>` focusing (rather than duplicating) an existing window.
- Terminal.app multi-tab selection.
- A notification click after sleep and after reboot.
- The Automation prompt for terminal-notifier → each terminal.
- Screen-lock detection; Terminal.app and Ghostty current-session queries (REQ-D-20).
- tmux: whether `switch-client -t %N` alone selects the pane (REQ-D-13).

### 15.3 Risks
| Risk | Mitigation |
|---|---|
| The registry is an unsupported surface | Secondary source only; tolerant parsing (REQ-ST-6); `doctor` reports |
| Claude Code rewrites `settings.json` and drops hooks | REQ-AR-9 check + banner; `doctor --fix` |
| terminal-notifier: single maintainer, LaunchServices quirk | Adapter seam; REQ-C-5 bootstrap; osascript fallback |
| Automation prompts block AppleScript until answered | REQ-D-12 timeouts; `notify --test` pre-flight |
| Notification storms | REQ-PO-8; per-session replace |
| Sync hooks add latency to every matched event | Go binary (about 6 ms p50 measured), narrow matchers, 50 ms deadline |
| Behaviour drift across Claude Code versions (2.1.332–2.1.340 run concurrently today) | Version recorded per session; fixtures re-recorded on upgrades (release checklist) |

---

## 16. Release scope and milestones (normative; v0.2: R6)
- **REQ-PR-8** **MVP (operator dogfood)** = milestones M1–M3. It must run on the operator's machine before any
  further milestone starts. It isn't tagged publicly.
- **REQ-PR-9** **v1.0.0** = M1–M7, with the capability matrix (REQ-TS-7) filled for the operator's terminals
  (iTerm2, Terminal.app, Zed, background sessions). Any adapter still unverified at release is documented as such
  in `docs/CAPABILITIES.md` and the README.

| M | Scope (gating requirements) | Exit criterion |
|---|---|---|
| M1 | Scaffold (Go module, cobra, CI); `hook` + spool + normalized events; `init` / `uninstall` for hooks (REQ-A-2, A-8, A-9, A-23…A-25, CL-1…CL-3, F-2, TS-4) | handlers in every resolved `settings.json`; hook gate green |
| M2 | State engine + registry / `agents --json` reconciliation; `status`, `--json`, `--line`; extra fixtures for §15.1 (§2 in full, REQ-AR-3, AR-4, AR-6, AR-13, UI-1…UI-3, UI-5, TS-1, TS-6) | golden traces pass; the drive-build case shows `background · 1 shell`, never waiting |
| M3 | Daemon (launchd) + command channel; policy core (REQ-PO-1, PO-2, PO-5…PO-7, PO-13, PO-14); terminal-notifier adapter + bootstrap (C-1…C-8, C-11, C-12); focus for iTerm2, Terminal.app, background attach (D-1, D-2, D-4, D-5, D-8…D-12, B-3); `focus`, `notify --test`, `doctor` core (CL-4, CL-7, CL-8, AR-1, AR-2, AR-5, AR-7, AR-9, AR-11, AR-12) | **MVP**: on the operator's machine, a banner within 3 s of `Stop` / `PermissionRequest`, and a click lands on the exact tab |
| M4 | Remaining policy (REQ-PO-3, PO-4, PO-8…PO-10, PO-12); presence and seen (D-6, D-7, D-18…D-20); degraded mode (AR-10); sleep/wake (AR-8); remaining adapters (D-3, D-13…D-17) | policy tests (TS-2) green; matrix rows for the adapters available locally |
| M5 | `watch`, menubar plugin, readout-segment docs (REQ-UI-4, UI-6) | all three usable on the operator's machine |
| M6 | Linux tier-2 (REQ-C-9, C-10, PL-2) | Linux CI green + one manual GNOME check |
| M7 | Release: GoReleaser, tap formula with dependency + service, `install.sh`, README (Alternatives, What it touches, Uninstall), SKILL.md, CAPABILITIES (REQ-F-1, F-4…F-9, PL-1, PL-3, PL-4, E-1, CL-5, CL-6, CL-9, CL-10, CF-1…CF-3, TS-3, TS-5, TS-7, TS-8, AG-1, AG-2) | `brew install SteveVitali/tap/claude-beckon` works on a clean account |

Requirements not named in a row are cross-cutting. They hold from the milestone where their component first
appears.


---

## Appendix A — Requirement index

Generated from the spec text (every bold `**REQ-…**` is the defining occurrence). `Source` is the emitting note, or `spec` for a synthesis-level id. `AC hook` names the verification requirement (§13) that must exercise it. Milestone gating is in §16.

| id | § | source | AC hook |
|---|---|---|---|
| REQ-PR-1 | 1.4 | spec | TS-5, TS-7 |
| REQ-PR-2 | 1.4 | spec | TS-5, TS-7 |
| REQ-PR-3 | 1.4 | spec | TS-5, TS-7 |
| REQ-PR-4 | 1.4 | spec | TS-5, TS-7 |
| REQ-PR-5 | 1.4 | spec | TS-5, TS-7 |
| REQ-PR-6 | 1.4 | spec | TS-5, TS-7 |
| REQ-PR-7 | 1.4 | spec | TS-5, TS-7 |
| REQ-PR-8 | 16 | spec | TS-5, TS-7 |
| REQ-PR-9 | 16 | spec | TS-5, TS-7 |
| REQ-E-1 | 1.4 | note 05 | docs review |
| REQ-E-2 | 1.4 | note 05 | docs review |
| REQ-ST-1 | 2.1 | spec | TS-1, TS-5 |
| REQ-ST-2 | 2.1 | spec | TS-1, TS-5 |
| REQ-ST-3 | 2.2 | spec | TS-1, TS-5 |
| REQ-ST-4 | 2.4 | spec | TS-1, TS-5 |
| REQ-ST-5 | 2.5 | spec | TS-1, TS-5 |
| REQ-ST-6 | 2.5 | spec | TS-1, TS-5 |
| REQ-ST-7 | 2.6 | spec | TS-1, TS-5 |
| REQ-ST-8 | 2.4 | spec | TS-1, TS-5 |
| REQ-ST-9 | 2.4 | spec | TS-1, TS-5 |
| REQ-ST-10 | 2.4 | spec | TS-1, TS-5 |
| REQ-ST-11 | 2.4 | spec | TS-1, TS-5 |
| REQ-A-1 | 2.5 | note 01 | TS-1, TS-5 |
| REQ-A-2 | 4.2 | note 01 | TS-4 |
| REQ-A-3 | 2.3 | note 01 | TS-1, TS-5 |
| REQ-A-4 | 2.5 | note 01 | TS-1, TS-5 |
| REQ-A-5 | 2.5 | note 01 | TS-1, TS-5 |
| REQ-A-6 | 4.2 | note 01 | TS-1, TS-5 |
| REQ-A-7 | 5.3 | note 01 | — (superseded) |
| REQ-A-8 | 4.1 | note 07 | TS-1, TS-5 |
| REQ-A-9 | 4.1 | note 07 | TS-1, TS-5 |
| REQ-A-10 | 2.5 | note 07 | TS-1, TS-5 |
| REQ-A-11 | 2.7 | note 07 | TS-1, TS-5 |
| REQ-A-12 | 2.5 | note 07 | TS-1, TS-5 |
| REQ-A-13 | 2.2 | note 08 | TS-1, TS-5 |
| REQ-A-14 | 2.4 | note 08 | TS-1, TS-5 |
| REQ-A-15 | 2.4 | note 08 | TS-1, TS-5 |
| REQ-A-16 | 2.1 | note 08 | TS-1, TS-5 |
| REQ-A-17 | 2.7 | note 08 | TS-1, TS-5 |
| REQ-A-18 | 4.2 | note 08 | TS-1, TS-5 |
| REQ-A-19 | 2.4 | note 09 | TS-1, TS-5 |
| REQ-A-20 | 2.2 | note 09 | TS-1, TS-5 |
| REQ-A-21 | 2.2 | note 09 | TS-1, TS-5 |
| REQ-A-22 | 2.3 | note 09 | TS-1, TS-5 |
| REQ-A-23 | 4.1 | note 10 | TS-4 |
| REQ-A-24 | 3.4 | note 10 | TS-4 |
| REQ-A-25 | 3.2 | note 10 | TS-4 |
| REQ-A-26 | 2.5 | note 12 | TS-1, TS-5 |
| REQ-A-27 | 2.7 | note 21 | TS-1, TS-5 |
| REQ-B-1 | 8 | note 02 | TS-3, TS-7 |
| REQ-B-2 | 11.2 | note 02 | TS-3, TS-7 |
| REQ-B-3 | 7 | note 02 | TS-3, TS-7 |
| REQ-AR-1 | 3.1 | spec | TS-5 |
| REQ-AR-2 | 3.1 | spec | TS-5 |
| REQ-AR-3 | 3.2 | spec | TS-5 |
| REQ-AR-4 | 3.2 | spec | TS-5 |
| REQ-AR-5 | 3.3 | spec | TS-5 |
| REQ-AR-6 | 3.3 | spec | TS-5 |
| REQ-AR-7 | 3.3 | spec | TS-5 |
| REQ-AR-8 | 3.3 | spec | TS-5 |
| REQ-AR-9 | 3.3 | spec | TS-5 |
| REQ-AR-10 | 3.5 | spec | TS-5 |
| REQ-AR-11 | 3.1 | spec | TS-5 |
| REQ-AR-12 | 3.1 | spec | TS-3 (argv assertions), security review |
| REQ-AR-13 | 3.3 | spec | TS-5 |
| REQ-AG-1 | 3.6 | spec | unit tests + review |
| REQ-AG-2 | 3.6 | spec | unit tests + review |
| REQ-AG-3 | 3.6 | A-10 (ADR-034 traces) | unit tests + golden traces |
| REQ-AG-4 | 3.6 | A-10 (ADR-034 traces) | unit tests + golden traces |
| REQ-AG-5 | 3.6 | A-10 (ADR-034 traces) | engine tests (fake clock, fake process table) |
| REQ-AG-6 | 3.6 | A-10 (ADR-034 traces) | unit tests |
| REQ-AG-7 | 3.6 | A-10 | config + step tests |
| REQ-PO-1 | 5.1 | spec | TS-2 |
| REQ-PO-2 | 5.1 | spec | TS-2 |
| REQ-PO-3 | 5.1 | spec | TS-2 |
| REQ-PO-4 | 5.1 | spec | TS-2 |
| REQ-PO-5 | 5.1 | spec | TS-2 |
| REQ-PO-6 | 5.1 | spec | TS-2 |
| REQ-PO-7 | 5.2 | spec | TS-2 |
| REQ-PO-8 | 5.2 | spec | TS-2 |
| REQ-PO-9 | 5.2 | spec | TS-2 |
| REQ-PO-10 | 5.2 | spec | TS-2 |
| REQ-PO-11 | 5.2 | spec | — (withdrawn, Q-19) |
| REQ-PO-12 | 5.2 | spec | TS-2 |
| REQ-PO-13 | 5.3 | spec | TS-2 |
| REQ-PO-14 | 5.3 | spec | TS-2 |
| REQ-C-1 | 6 | note 03 | TS-3, TS-7 |
| REQ-C-2 | 5.2 | note 03 | TS-3, TS-7 |
| REQ-C-3 | 6 | note 03 | TS-3, TS-7 |
| REQ-C-4 | 11.2 | note 03 | TS-3, TS-7 |
| REQ-C-5 | 11.1 | note 14 | TS-3, TS-7 |
| REQ-C-6 | 11.2 | note 14 | TS-3, TS-7 |
| REQ-C-7 | 6 | note 14 | TS-3, TS-7 |
| REQ-C-8 | 6 | note 14 | TS-3, TS-7 |
| REQ-C-9 | 6 | note 19 | TS-3, TS-7 |
| REQ-C-10 | 6 | note 19 | TS-3, TS-7 |
| REQ-C-11 | 6 | spec | TS-3, TS-7 |
| REQ-C-12 | 6 | spec | TS-3, TS-7 |
| REQ-D-1 | 7 | note 04 | TS-3, TS-7 |
| REQ-D-2 | 7 | note 04 | TS-3, TS-7 |
| REQ-D-3 | 7 | note 04 | TS-3, TS-7 |
| REQ-D-4 | 7 | note 04 | TS-3, TS-7 |
| REQ-D-5 | 2.6 | note 04 | TS-3, TS-7 |
| REQ-D-6 | 5.2 | note 11 | TS-3, TS-7 |
| REQ-D-7 | 7 | note 11 | TS-3, TS-7 |
| REQ-D-8 | 4.2 | note 13 | TS-3, TS-7 |
| REQ-D-9 | 7 | note 13 | TS-3, TS-7 |
| REQ-D-10 | 5.3 | note 13 | TS-3, TS-7 |
| REQ-D-11 | 7 | note 15 | TS-3, TS-7 |
| REQ-D-12 | 7 | note 15 | TS-3, TS-7 |
| REQ-D-13 | 7 | note 16 | TS-3, TS-7 |
| REQ-D-14 | 7 | note 17 | TS-3, TS-7 |
| REQ-D-15 | 7 | note 17 | TS-3, TS-7 |
| REQ-D-16 | 7 | note 18 | TS-3, TS-7 |
| REQ-D-17 | 7 | spec | TS-3, TS-7 |
| REQ-D-18 | 7 | spec | TS-3, TS-7 |
| REQ-D-19 | 7 | spec | TS-3, TS-7 |
| REQ-D-20 | 7 | spec | TS-3, TS-7 |
| REQ-UI-1 | 8 | spec | TS-5 |
| REQ-UI-2 | 8.1 | spec | TS-5 |
| REQ-UI-3 | 8.1 | spec | TS-5 |
| REQ-UI-4 | 8.2 | spec | TS-5 |
| REQ-UI-5 | 8.3 | spec | TS-5 |
| REQ-UI-6 | 8.4 | spec | TS-5 |
| REQ-CL-1 | 4.1 | spec | TS-3, TS-5 |
| REQ-CL-2 | 4.2 | spec | TS-4 |
| REQ-CL-3 | 4.2 | spec | TS-4 |
| REQ-CL-4 | 7 | spec | TS-3, TS-5 |
| REQ-CL-5 | 9 | spec | TS-3, TS-5 |
| REQ-CL-6 | 9 | spec | TS-3, TS-5 |
| REQ-CL-7 | 11.1 | spec | TS-3, TS-5 |
| REQ-CL-8 | 11.2 | spec | TS-3, TS-5 |
| REQ-CL-9 | 11.3 | spec | TS-3, TS-5 |
| REQ-CL-10 | 11.4 | spec | TS-3, TS-5 |
| REQ-CF-1 | 10 | spec | TS-2, TS-5 |
| REQ-CF-2 | 10 | spec | TS-2, TS-5 |
| REQ-CF-3 | 10 | spec | TS-2, TS-5 |
| REQ-F-1 | 14 | note 06 | TS-8, release checklist |
| REQ-F-2 | 11.1 | note 06 | TS-8, release checklist |
| REQ-F-3 | 2.1 | note 06 | TS-8, release checklist |
| REQ-F-4 | 11.4 | note 06 | TS-8, release checklist |
| REQ-F-5 | 14 | note 06 | TS-8, release checklist |
| REQ-F-6 | 14 | note 20 | TS-8, release checklist |
| REQ-F-7 | 14 | note 20 | — (superseded by F-9) |
| REQ-F-8 | 6 | note 20 | TS-8, release checklist |
| REQ-F-9 | 14 | spec | TS-8, release checklist |
| REQ-PL-1 | 12 | spec | TS-8, release checklist |
| REQ-PL-2 | 12 | spec | TS-8, release checklist |
| REQ-PL-3 | 12 | spec | TS-8, release checklist |
| REQ-PL-4 | 14 | spec | TS-8, release checklist |
| REQ-TS-1 | 13 | spec | CI |
| REQ-TS-2 | 13 | spec | CI |
| REQ-TS-3 | 13 | spec | CI |
| REQ-TS-4 | 13 | spec | CI |
| REQ-TS-5 | 13 | spec | CI |
| REQ-TS-6 | 13 | spec | CI |
| REQ-TS-7 | 13 | spec | CI |
| REQ-TS-8 | 13 | spec | CI |

Total: 153 requirement ids (66 carried from notes, 87 synthesis-level). Superseded or withdrawn (ids reserved): REQ-A-7 (by Q-10), REQ-F-7 (by REQ-F-9), REQ-PO-11 (withdrawn, Q-19).

---

## Appendix B — Decision register

### B.1 Operator decisions (verbatim answers are in the ledger §Q)
| Q | Question | Ruling | Spec |
|---|---|---|---|
| Q-1 | Native-first vs own full stack | Own full stack | §1.2 |
| Q-2 | Name | claude-beckon | throughout |
| Q-3 | Platforms | macOS first, Linux tier-2 | §12 |
| Q-4 | Notifier | terminal-notifier 3.x | §6 |
| Q-5 | Agents | Claude Code + agent seam | §3.6 |
| Q-6 | Default triggers | all four families | §5.1 |
| Q-7 | Language | Go | REQ-F-1 |
| Q-8 | Status surfaces | status/watch → readout segment → menubar; in-tab deferred | §8 |
| Q-9 | Daemon | resident daemon + degraded mode | §3.3, §3.5 |
| Q-10 | Built-in notifications | left on; overlap noted only | REQ-PO-14, S-2, S-5 |
| Q-11 | iTerm2 | support 3.6.5 and ≥ 3.7 equally; no tab writes in v1 | §7, §8.5 |
| Q-12 | Headless | silent; listed under parent when attributable (best-effort, S-12) | REQ-PO-9, REQ-A-27 |
| Q-13 | Defaults | 2 s grace, 30 s min-turn, 10 m / 30 m / 2 h escalation, storm guard 4 / 10 s | §5, §10 |
| Q-14 | Snippets | on; previews per macOS setting | REQ-PO-13 |
| Q-15 | Linux tier-2 scope | as REQ-PL-2 (libnotify floor corrected, S-10) | §12 |
| Q-16 | bg-session click | reuse attach tab, else new attach tab | REQ-D-9 |
| Q-17 | Banner at a `Stop` with work in flight | "always" by default, configurable (confirmed at O3) | REQ-PO-3, S-6 |
| Q-18 | Auto LaunchServices registration | yes, automatically | REQ-C-5 |
| Q-19 | Quiet hours | dropped ("no need for quiet-hours") | REQ-PO-11 withdrawn |

### B.2 Synthesis rulings
S-1 … S-12 as tabled in §0.3. Each names the requirements it reconciles.

### B.3 Ratification (O3), operator round 7, 2026-12-09
1. Q-17 restated and confirmed: "Yes, confirm 'always'" (REQ-PO-3 as written).
2. S-12 / REQ-A-27 headless best-effort: approved ("Headless: best-effort link").
3. REQ-PR-6 resource budget: approved ("Daemon budget").
4. S-11 `terminal-osc` deferred past v1: approved ("Terminal-OSC later").
5. Quiet hours: **dropped** ("no need for quiet-hours"). REQ-PO-11 withdrawn (Q-19).
6. §16 release scope (MVP = M1–M3; v1.0.0 = M1–M7): approved ("Approve as written").

---

## Appendix C — Research index
| Note | Title | Ledger rows | Key outcome |
|---|---|---|---|
| 01 | Claude Code state surfaces | A1–A3, A7, A8 | hooks primary; registry and `agents --json` secondary; title glyphs misleading (corrected re `shell`) |
| 02 | Native terminal status | B1, B2 | OSC 7501, iTerm2 3.7 Session Status; last writer wins |
| 03 | Notification delivery | C1, C3, C5 | terminal-notifier 3.x viable; alerter not |
| 04 | Focus mechanisms | D1, D3 | iTerm2 select verified; Ghostty 1.3 AppleScript |
| 05 | Prior art | E1 | crowded niche; beckon's differentiators |
| 06 | Family conventions | F1 | Go+GoReleaser or bash; UX contract; claude-as awareness |
| 07 | Hook install mechanics | A6 | hot reload; symlink-safe writes; coexistence |
| 08 | Hook event traces | A4 | 10 scenarios; PermissionRequest; turns without Stop; `/clear` rotation |
| 09 | Quiescence signal | A5 | `<task-notification>` auto turn; `shell` = background; episode clock |
| 10 | Hook overhead and delivery | A7 | sync, not async; Go about 6 ms p50 |
| 11 | Presence detection | D8 | iTerm2 frontmost/current session; HID idle |
| 12 | Title and OSC emission | A8 | `◐`/`◑` working, `✳` everything else; OSC 9 built-in alerts |
| 13 | Background-session attach | D7 | supervisor env misleading; attach detection |
| 14 | terminal-notifier spike | C2 | click → exact tab verified; LaunchServices registration needed |
| 15 | Terminal.app focus | D2 | tab by tty verified (0.74 s) |
| 16 | tmux focus | D4 | `switch-client -t <pane>` (docs) |
| 17 | WezTerm / kitty focus | D5 | `activate-pane`; `kitten @ focus-window` (docs) |
| 18 | Editor terminals | D6 | Zed env + CLI; window level |
| 19 | Linux notifications | C4 | D-Bus `ActionInvoked`; libnotify 0.7.10 |
| 20 | Distribution | F2 | `brews:` + dependency + service |
| 21 | Headless attribution | A9 | best-effort only |

Fixtures: `testdata/traces/{S0,S0b,S1,S1b,S2,S3,S4,I1-interactive,I2-crash,B1-bg}/`.

---

## Appendix D — Glossary and reserved strings

**Glossary.**
- **Live session:** one running claude process, keyed per REQ-A-16.
- **Turn:** `UserPromptSubmit` → close.
- **Episode:** a user prompt → quiescence (REQ-ST-3).
- **Quiescent:** REQ-A-19.
- **Background (state):** the turn is over, but work is in flight.
- **Background session:** a supervisor-hosted `claude --bg` / agent-view session.
- **Headless:** `-p` / SDK sessions.
- **Seen:** REQ-ST-7.
- **Banner:** one OS notification.
- **Storm:** REQ-PO-8.
- **Registry:** `<cfg>/sessions/<pid>.json`.

**Reserved strings.**

| What | Value |
|---|---|
| Binary | `claude-beckon` |
| Hook handler | `<abs path>/claude-beckon` + args `["hook"]`; Codex and Devin: the shell command `'<abs path>/claude-beckon' hook --agent codex` / `devin` (v1.2: A-10) |
| LaunchAgent label / systemd unit | `com.claude-beckon.daemon` / `claude-beckon.service` (from `init`, macOS / Linux), plus Homebrew's `homebrew.mxcl.claude-beckon` / `homebrew.claude-beckon.service` (from `brew services`, macOS / Linux, pinned by the formula's `name` DSL) (REQ-F-9; v1.1: A-4) |
| Banner groups (= banner keys) | `beckon.<12 hex>` per session; `beckon.digest`; `beckon.health` |
| Command files | `spool/cmd-<unixnano>-<pid>.json` (REQ-AR-11) |
| State dir | `${XDG_STATE_HOME:-~/.local/state}/claude-beckon/` |
| Config | `${XDG_CONFIG_HOME:-~/.config}/claude-beckon/config.toml` |
| settings backup | `settings.json.claude-beckon-backup` |
| Env prefix | `CLAUDE_BECKON_*` |
| Live-session key | `<config dir>:<pid>:<start epoch>` |

---

## Appendix E — Review dispositions
Ledger row O2: a fresh-context adversarial review of v0.1 by a separate read-only agent, given only the spec, the
ledger, the brief, the notes and the fixtures (not the authoring history), on 2026-12-09. Dispositions use
`accept | adapt | rebut | defer`. Every `accept` / `adapt` is folded into v0.2.

| # | Finding (abridged) | Severity | Disposition | Change / rationale |
|---|---|---|---|---|
| R1 | No CLI → daemon channel, though `focus`, `mute`, `snooze` and `watch` must change daemon-owned state; contradicts single writer | blocker | accept | REQ-AR-11 command channel; REQ-AR-2 reworded; REQ-CL-4, REQ-PO-10 use it |
| R2 | Registry-only "needs input" can exceed 3 s (poll + grace) | major | accept | REQ-ST-8: grace runs from `statusUpdatedAt`; REQ-PR-1 reworded |
| R3 | `brew services` can't use a custom label (`homebrew.mxcl.<formula>`) | major | accept | Verified in Homebrew `service.rb:92`. REQ-F-9 supersedes REQ-F-7 (S-13); Appendix D updated |
| R4 | "Any later event in the thread" clears a block, which is wrong with parallel tool calls | major | accept | REQ-ST-9 matching rule (tool name binding; one-open-tool-use condition) |
| R5 | Quiescence can't be evaluated at `Stop` against a stale registry read; mtime vs `statusUpdatedAt` ambiguity | major | accept | REQ-ST-10 provisional `done` + confirmation; REQ-AR-13 precedence by `statusUpdatedAt` |
| R6 | No normative milestone / MVP cut; "M2" dangles | major | accept | §16: REQ-PR-8 (MVP = M1–M3), REQ-PR-9 (v1.0 = M1–M7), milestone table with gating ids |
| R7 | `error` → `idle` via presence is unreachable (poll set is done/blocked only) | minor | accept | REQ-D-19 extends the poll set to `error` |
| R8 | Registry `version` field unverified | minor | rebut | Live records carry `"version"` (e.g. `"2.1.340"`) and `"procStart"` (checked 2026-12-09 on `~/.claude-episteme/sessions/*.json`; the spike sampler simply didn't record them). REQ-ST-6 tolerance stands; REQ-AR-13 now uses `procStart` |
| R9 | `waitingFor: worker request` unmapped; no fallback for unknown values | minor | accept | REQ-ST-11 + transition table: unknown → `dialog` |
| R10 | Degraded mode on Linux can't use the daemon's D-Bus connection | minor | accept | REQ-AR-10 names the fallbacks |
| R11 | Storm guard: held-back banners' fate and what counts are undefined | minor | accept | REQ-PO-8: abandoned (digest is the record); counts only banners that would actually post |
| R12 | `beckon.health` reserved but unused | minor | accept | REQ-AR-9 and REQ-PO-6 use it |
| R13 | `-execute` string built from the raw key (config dir path) is breakable or injectable | minor | accept | REQ-C-11 passes the opaque banner key; new REQ-AR-12 bans interpolating session-derived text into shell / AppleScript |
| R14 | Screen-lock detection and non-iTerm2 current-session queries presented as settled | minor | accept | REQ-D-20 conservative fallback; added to §15.2 |
| R15 | Liveness cadence unspecified; precedence timestamp ambiguous | minor | accept | REQ-AR-13 |
| R16 | Escalation "age" ambiguous; no reset rule | minor | accept | REQ-PO-4 row: measured from the first (or suppressed) post; resets per block |
| R17 | No ASCII glyph for `exited` | nit | accept | REQ-UI-1: `∙` / `-` |
| R18 | "No event lost" too absolute (storage failures before spooling) | nit | accept | REQ-PR-5 narrowed to "once spooled" |
| R19 | Snooze semantics; focus on a dropped session undefined | nit | accept | REQ-PO-10 (snooze = until next state change); REQ-CL-4 dropped-session fallback |
| R20 | tmux `switch-client -t %N` may not select the pane | nit | adapt | The tmux manual says `-t` "may refer to a pane … to change session, window and pane" (note 16 F1), so the mechanism stands. It's now marked unverified, with a `select-pane` fallback to be decided in the capability matrix (§7 table, §15.2) |

No finding was deferred.

---

## Appendix F — Brief coverage (superset proof)
Every obligation extracted from `docs/brief.md` (tracked in `docs/OUTLINE_TRACE.md`) is discharged:

| OL | Brief obligation | Discharged by |
|---|---|---|
| OL-1 | Notify when a session finishes a response | REQ-PO-2, REQ-PO-3, REQ-PR-2 |
| OL-2 | Notify when the agent requests interactive input | REQ-PO-1, REQ-PR-1, REQ-ST-4 (blocked kinds) |
| OL-3 | Native macOS notification | §6 (REQ-C-1, REQ-C-11), REQ-PL-1 |
| OL-4 | Click takes the user to the originating terminal session | §7 (REQ-D-1…REQ-D-18), REQ-PR-3 |
| OL-5 | Ten or more concurrent sessions | REQ-PO-8, REQ-C-2, REQ-PR-6, §8 |
| OL-6 | Turns from 30 s to 30 h+ | episode clock (REQ-A-21, REQ-ST-3), REQ-PO-4, REQ-AR-8 |
| OL-7 | At a glance: in progress vs requesting input vs idle (no subagents / shells) | §2.3, REQ-A-19, REQ-A-22, REQ-PR-4, §8 |
| OL-8 | Tailored to Claude Code, iTerm2 on Mac primary | §1.2, REQ-D-2, REQ-B-3 |
| OL-9 | As terminal-agnostic as possible | §7 table, REQ-UI-4 (`watch` works anywhere), §12 |
| OL-10 | Family member, published on the Homebrew tap | §14, REQ-F-1…REQ-F-8, REQ-E-1 |
| OL-11 | Research/design tracked in repo memory with a meta-planning ledger | process obligation: `docs/research-ledger.md`, notes 01–21 (Appendix C) |

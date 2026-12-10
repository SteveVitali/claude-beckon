# claude-beckon — plan draft (systems design + implementation sketch)

**Status:** DRAFT 3, pre-synthesis. It folds in the Phase 0 spikes (notes 07–20, fixtures in `testdata/traces/`).
Q-1…Q-16 are decided; Q-17 and Q-18 (new from Phase 0) are open. Not the spec. The canonical spec
(`docs/claude-beckon-spec.md`) is written next (ledger row O1), then adversarially reviewed (O2) and ratified by
you (O3).
**Written:** 2026-12-09 (opening planning session).
**How to read:** `[decided Q-n]` marks your decisions (verbatim in the ledger's Q register). `[judgement]` marks a
call I made at your request ("use your best judgement") that you confirmed in round 4. `[proposed]` marks a design
choice you accepted wholesale in round 3 ("All your recs sound good") that may still be refined. `[research Xn]` points at an open ledger row whose result can change
the design. Evidence lives in `docs/research/01–20`. `[corrected P0]` marks a change Phase 0 forced.

---

## 1. What we're building

A family tool (claude-readout · claude-hibernate · claude-as · **claude-beckon**) that watches every Claude Code
session on the machine. It posts a native notification the moment a session needs you, finishes a turn worth
looking at, goes fully quiet, has waited too long, or fails. Clicking the notification takes you to the session's
tab or pane. It also shows the true state of every session at a glance.

**In scope (v1)**
- Every Claude Code session kind: interactive terminal sessions, background/supervisor sessions (`claude --bg`,
  agent view), every config dir and claude-as profile. Headless `-p`/SDK sessions stay silent: anything in them
  that would notify bubbles up to their parent session [decided Q-12].
- macOS first-class; Linux tier-2; portable Go core [decided Q-3, Q-7].
- Notifications via terminal-notifier 3.x [decided Q-4], behind an adapter interface.
- All four trigger families on by default [decided Q-6]: needs input (immediate), turn finished (above a minimum
  duration), fully quiescent, escalation + errors.
- Focus adapters for iTerm2 (first-class), background-session attach, Terminal.app, Ghostty ≥ 1.3, tmux, WezTerm,
  kitty; Zed / VS Code / Cursor / Warp at app or window level.
- Claude Code only, with an agent-adapter seam for Codex/Devin later [decided Q-5].

**Out of scope (v1)**
- Answering prompts or approving permissions from the notification (`-reply`/`-action`); a candidate for v2.
- Remote/SSH sessions (later: OSC passthrough or a forwarder); Windows (builds, untested).
- LLM-summarised banners: they need a network call per turn, and the family promises no network at runtime.
- Replacing Claude Code's in-session UI or status line (but see §8.3: a claude-readout segment).

## 2. Findings that shape the design

| # | Finding | Consequence | Evidence |
|---|---|---|---|
| 1 | Hooks give immediate, documented turn/input events. `Stop` carries `background_tasks` and `last_assistant_message` | Hooks are the primary source; "done" vs "background" is decidable at turn end | note 01 F1–F2 |
| 2 | Claude Code's title glyph shows `✳` for idle sessions **and** for sessions whose turn ended while a background wait loop (e.g. `while pgrep drive-build…`) still runs. The registry calls that state `shell`; `claude agents --json` says `busy` | We need our own state model, in which `background` counts as in progress; native indicators misclassify exactly your workload [corrected P0: `shell` = background shells after the turn, not a foreground shell] | note 01 F4–F6 + correction; note 09 F2; note 12 |
| 2a | When a background shell finishes, Claude Code starts a turn by itself (`UserPromptSubmit` with `<task-notification>`), which ends in a `Stop` with no tasks left | Quiescence is visible from hooks alone; the registry is the cross-check | note 09 F1 |
| 2b | Esc-interrupt and usage-limit rejections leave a turn open: no `Stop`, no `StopFailure`, only the registry flips to `idle`. Crashes leave a stale registry file | The registry poll is required to **close** turns, not just to refine them | note 08 F5–F6 |
| 2c | Async hooks are killed at `-p` teardown and lost the `Stop` event; a Go hook costs about 6 ms p50 | Hooks run **sync**, with an internal deadline | note 10 |
| 3 | Built-in notifications are timer-gated (~60 s after a turn, ~6 s for permission), only in iTerm2/Ghostty/kitty, and only while you seem "away" | beckon notifies immediately, everywhere; the built-in ones stay on [decided Q-10] | note 01 F7 |
| 4 | iTerm2 3.7.9 (you have 3.6.5) adds native tab status, a Cockpit, `it2 session focus`. All status writers share one slot, last writer wins | Support both versions, require no upgrade, write no tab status in v1 [judgement Q-11] | note 02 |
| 5 | terminal-notifier 3.1 on your Mac: post 0.11 s, no lingering process, `-group` replaces, clicking ran `-execute` and landed on the exact iTerm2 tab (you confirmed). macOS refused it until the bundle was registered with LaunchServices (`lsregister -f`) | Notifier choice proven; `init` needs a permission bootstrap step (Q-18) | notes 03, 14 |
| 6 | iTerm2 AppleScript select-by-tty works on 3.6.5 (1.24 s); session id = `$ITERM_SESSION_ID` UUID. Terminal.app tab-by-tty works (0.74 s). Ghostty 1.3 has `focus` + `tty`. An unanswered Automation prompt blocks AppleScript until it times out | Exact-pane focus is reachable for your main terminals; AppleScript runs with timeouts | notes 04, 15 |
| 6a | A background session's hook env carries the *supervisor's* terminal id, not a real one; an attached one is visible as a `claude attach <id>` process on a real tty, and its registry `unwatched` flips | Ignore terminal env for bg sessions; focus = existing attach tab, else a new attach tab | note 13 |
| 7 | Of your 13 live interactive sessions, 11 are in iTerm2, 1 in Zed, 1 headless; most run under the `~/.claude-episteme` profile; several run in the background under the supervisor | Priorities: iTerm2 → bg attach → Zed → the rest; config-dir discovery is mandatory | note 04 F4, note 06 F3 |
| 8 | About ten small hook-script projects do "banner + click-to-focus"; none models shells/subagents/background, many-session scale, bg sessions, or profiles | That gap is beckon's reason to exist | note 05 |

## 3. Architecture

```
 Claude Code session (any terminal · background · any config dir / claude-as profile)
   │ hooks: sync, exec-form (50 ms deadline)       registry  <cfg>/sessions/<pid>.json  (poll by mtime ~2 s)
   ▼                                                  │      claude agents --json per cfg dir (~30 s)
 claude-beckon hook ──► spool/  (one file per event,  │      process table (liveness, tty, children)
   ≤10 ms p99, always exit 0     write-temp + rename) │             │
                         │ fsnotify / kqueue          ▼             ▼
            ┌────────────────────────────────────────────────────────────────────┐
            │ claude-beckon daemon  (launchd LaunchAgent / systemd --user; single │
            │ writer)                                                            │
            │  agent adapter (claude-code) → normalized events                   │
            │  state engine: per-session state machine + reconciliation          │
            │  policy engine: triggers · grace · min-turn · suppression · storm  │
            │                 guard · escalation ladder · quiet hours · mute/seen│
            │  timers (wall clock) · sleep/wake reconcile · focus/seen tracker   │
            └──────────┬─────────────────────────────┬───────────────────────────┘
                       │ state.json (atomic)          │ notifier adapter
                       ▼                              ▼
       status · watch (TUI) · menubar? · in-tab?   terminal-notifier (macOS) · notify-send (Linux)
                                                    · terminal OSC 9/777/99 (optional) · osascript (fallback)
                                                      │ click → -execute
                                                      ▼
                                   claude-beckon focus --session <id>
                                   iTerm2 · Terminal.app · Ghostty · tmux · WezTerm · kitty ·
                                   Zed/VS Code/Cursor/Warp (app/window) · background → claude attach
```

### 3.1 `claude-beckon hook` (hot path)
- Installed as **synchronous, exec-form** command hooks (`"command": "<abs path>", "args": ["hook"]`), so no
  shell is involved, with an internal hard deadline of 50 ms [corrected P0: async hooks lost `Stop` at `-p`
  teardown; a Go hook costs about 6 ms p50, so sync is affordable].
- Events: `SessionStart`, `UserPromptSubmit`, `PreToolUse`/`PostToolUse`/`PostToolUseFailure` (matcher
  `AskUserQuestion|ExitPlanMode|Bash|Agent`), `PermissionRequest`, `Notification`, `SubagentStart`/`SubagentStop`,
  `Stop`, `StopFailure`, `SessionEnd` (traced in note 08).
- Reads stdin JSON and adds: the claude pid (`$CLAUDE_PID`, falling back to `$PPID`, both verified), its tty,
  config dir, claude-as profile (`CLAUDE_AS_PROFILE`), session kind (`CLAUDE_JOB_DIR` → background;
  `CLAUDE_CODE_ENTRYPOINT=sdk-cli` / `CLAUDE_CODE_SESSION_ATTENDED=0` → headless), terminal identity (§6.1) and a
  timestamp. Truncates large fields (last message → about
  1 KB). Writes one event file atomically into `spool/`, then exits 0. It prints nothing and makes no decision.
- Never fails the session: malformed input, a missing or unwritable state dir or a full disk all exit 0 silently.
  CI holds a p99 ≤ 10 ms budget gate, like claude-readout's render gate.
- **Degraded mode:** if the daemon's heartbeat is stale (> 30 s), the hook posts the two critical notifications
  (blocked, done ≥ min-turn) itself, so the core promise survives a dead daemon [proposed].

### 3.2 `claude-beckon daemon`
- One resident process per user: launchd LaunchAgent on macOS (KeepAlive), systemd `--user` on Linux
  [decided Q-9]. The same label serves `brew services` (formula `service` block) and `init`'s own plist
  (note 20).
- Consumes the spool (deletes each file after folding it in), polls the registry by mtime (~2 s) and
  `claude agents --json` per config dir (~30 s, slow reconciliation for background sessions and sessions started
  before hooks were installed), and checks pid liveness (pid + process start time).
- At start and after `init`, seeds every live session from the registry before any hook event arrives. Hook
  edits hot-reload into running sessions, so they start reporting mid-turn (note 07).
- Closes turns that hooks left open: a registry `idle` (or a dead pid) while a turn is open means "ended without
  Stop" (Esc interrupt, usage-limit rejection, crash), with no "finished" banner [corrected P0, note 08 F5].
- Owns `state.json`, written atomically on every change, for every reader. Keeps an `events.log` ring buffer for
  debugging.
- Timers run on wall clock. On wake from sleep it reconciles every session first, then notifies, with a storm
  guard (§5), so you don't get a burst of stale alerts.
- Periodically checks that beckon's hooks are still in each `settings.json` (Claude Code can rewrite the file) and
  notifies once if they've been dropped.

### 3.3 Agent adapter seam [decided Q-5]
An internal interface the daemon and hook depend on: `InstallHooks/UninstallHooks(configDir)`,
`ParseHookEvent(stdin, env) → Event`, `DiscoverConfigDirs()`, `PollSessions()`, `AttachCommand(session)`. Only
the `claude-code` implementation ships. Normalized event (v1):

```json
{"v":1,"agent":"claude-code","ts":"…Z","session":"<uuid>","pid":92032,"config_dir":"~/.claude-episteme",
 "profile":"episteme","kind":"interactive|background|headless","event":"turn_start|turn_end|turn_error|
 blocked|unblocked|tool_start|tool_end|subagent_start|subagent_end|session_start|session_end|notice",
 "detail":{…},"cwd":"…","name":"…","term":{"program":"iTerm.app","iterm_session":"E3C0…","tty":"/dev/ttys008",
 "tmux_pane":null,"wezterm_pane":null,"kitty_window":null,"gui_app":"com.googlecode.iterm2"}}
```

## 4. Session state model [proposed; corrected by Phase 0]

A live session is keyed by **(config dir, pid, process start time)**. `session_id` rotates on `/clear` and is an
attribute, so terminal identity and mute state survive it (note 08 F6). Work is tracked per **turn** (`prompt_id`)
and per **episode**: from your prompt until the loop is quiescent, including any turns Claude Code starts on its
own when background work finishes (`<task-notification>`; note 09).

| State | Meaning | Entered from (examples) | Shown as |
|---|---|---|---|
| `working` | A turn is open: generating, running a tool (incl. a foreground shell), or subagents running | `UserPromptSubmit`; `PreToolUse`/`PostToolUse`; `SubagentStart` (paired, non-empty `agent_type`); registry `busy` | `●` + tool / command + elapsed, "n agents" |
| `blocked:<kind>` | Needs you: `permission`, `question` (AskUserQuestion), `plan` (ExitPlanMode), `elicitation`, `auth` | `PermissionRequest` (kind from `tool_name`); `Notification(elicitation_*)`; registry `waiting` + `waitingFor` | `▲` + kind + waited |
| `background` | Turn over, but shells/subagents/monitors are still in flight; Claude will wake when they finish | `Stop` with non-empty `background_tasks`; registry `shell` | `◐` + "n tasks", e.g. "1 shell · 4h51m" (in progress, never "waiting") |
| `done` | Episode over, nothing in flight, **you haven't looked yet** | `Stop` with empty `background_tasks` | `◆` |
| `idle` | Quiescent and seen | `done` + seen | `○` |
| `error` | Turn ended on an API error / rate limit | `StopFailure` (`error` type) | `✖` + type |
| `exited` | Process gone | `SessionEnd`; dead pid without `SessionEnd` = unexpected exit | `∙` |

Rules from the traces: tool events with `agent_id` belong to the subagent, not the main thread. A
`SubagentStop` with empty `agent_type` and no `SubagentStart` (Claude Code's internal prompt-suggestion helper) is
ignored. `blocked` ends at the matching `PostToolUse`, at a later event in that thread, or at a registry `busy`
reading. Scheduled crons (`session_crons`) count as quiescent for notifications ("scheduled").

**Sources and precedence:** hook events are authoritative for transitions. The registry closes turns hooks left
open, refines (`shell`, `waitingFor`) and covers sessions without hooks. `agents --json` covers background
sessions whose process has exited, and supplies their `needs` text. Liveness is authoritative for `exited`. A
conflict resolves in favour of the newest timestamped observation, with hook events breaking ties. Title glyphs
are never a source.

**"Seen"** means any of: you submit a prompt (`UserPromptSubmit`); you click its notification; the daemon sees its
tab focused while you're active (terminal frontmost + current session + HID idle < 60 s), polled only for
`done`/`blocked` sessions while their terminal is frontmost (note 11).

**Worked example: your "`operator-session-A` (3)" session** [corrected P0]. You prompt →
`working`. Claude starts the drive-build wait loop with `run_in_background` and ends its turn → `Stop` lists 1
shell → `background`, shown as `◐ 1 shell · 4h51m`. No banner, because it isn't waiting on you (Q-17). The loop
ends → Claude Code starts a `<task-notification>` turn → `working` → `Stop` with no tasks → `done`. Banner: "`operator-session-A`
(3) — finished after 5h 02m — <snippet>", where 5h 02m is the whole episode. Click →
iTerm2 focuses `/dev/ttys008`; the session becomes `idle` and the banner is removed.

## 5. Notification policy [decided Q-6 triggers, Q-13 defaults]

| Trigger | Default | Notes |
|---|---|---|
| Needs input | on, **2 s grace** | Immediate in practice. The grace absorbs prompts that another hook answers by itself (claude-as's permission hook clears its dialog in about 0.5 s) and auto-mode classifier approvals. Cancelled if unblocked within the grace. |
| Turn finished | on, only if the **episode** lasted ≥ **30 s** | Fires at a `Stop` with nothing in flight (`done`). The duration is the episode's: from your prompt, through any self-started `<task-notification>` turns [corrected P0, note 09 F4]. A turn closed without `Stop` (Esc, usage-limit rejection) never fires it. |
| Fully quiescent | on | `background` → `done` (the last background task finished and Claude's wake-up turn ended). Detectable from hooks alone (note 09 F1). Same banner as "finished", with "all background work done". |
| Turn ended with work in flight | **[proposed Q-17]** no banner at that `Stop`; one softer banner if the work is still running after `background_grace` = 10 min ("turn ended · 1 shell still running") | Avoids "done" banners for sessions that will keep working on their own, while still covering dev servers and mid-flight questions. |
| Escalation | on: **10 m, 30 m, 2 h** then stop | Re-posts (replacing) "still waiting on you (30 m)" while `blocked`. |
| Errors | on | `StopFailure` (rate limit, auth, server), unexpected exit, beckon's own hooks missing. |

Cross-cutting rules [proposed]:
- **One banner per session** (`-group beckon.<session>`), replaced on each update and removed when seen or when
  the session resumes working.
- **Suppression:** no banner if that session's tab is focused and you're active. Still recorded in state.
- **Storm guard:** more than 4 banners within 10 s (e.g. wake from sleep, a rate-limit reset) → one digest
  ("5 sessions need you"); clicking it focuses the most urgent one.
- **Quiet hours** and **mute/snooze** per session (`claude-beckon mute <session> --for 2h`).
- **Headless** (`entrypoint: sdk-cli`, `-p`) never notify [decided Q-12]. They're hidden from `status` unless
  `--all`, and attributed to their parent session when process ancestry links them (parent detail: "shell · 1
  headless agent") [judgement]. Background (supervisor) sessions notify normally; for their click, see §6.2 [judgement Q-16].
- **Content:** title = session name (or `cwd` leaf + branch); subtitle = state + duration; body = first ~140
  chars of `last_assistant_message`, or the permission tool / question text. No network. Snippet on by default;
  lock-screen privacy is left to macOS's per-app "Show previews" setting (default "When Unlocked") [judgement Q-14].
- **Claude Code's built-in notifications stay on** [decided Q-10]. beckon never touches `preferredNotifChannel`.
  Overlap is small: beckon's banner arrives first, and Claude Code's idle alert fires only about 60 s later, only in
  iTerm2/Ghostty/kitty, and only if you haven't typed since. `doctor` says this, as information only [judgement].
- Distinct sounds per kind (blocked vs done vs error), configurable.

## 6. Terminal identity and focus

### 6.1 Capture (in the hook, every event)
Environment: `TERM_PROGRAM`, `TERM_PROGRAM_VERSION`, `ITERM_SESSION_ID`, `TERM_SESSION_ID`, `TMUX`, `TMUX_PANE`,
`WEZTERM_PANE`, `KITTY_WINDOW_ID`, `KITTY_LISTEN_ON`, Ghostty/VS Code/Zed markers, `__CFBundleIdentifier`. Process:
the claude pid's tty, plus a walk up the PPID chain to the first GUI app (bundle id), the technique from
claude-ping. Session: kind, config dir, profile.

### 6.2 Resolve (on click, `claude-beckon focus`): degrade step by step, never error
exact pane → tab → window → app activate → no-op (+ log)

| Context | Mechanism | Granularity | Status |
|---|---|---|---|
| iTerm2 ≥ 3.7 | `it2 session focus <uuid>` | pane | documented (note 02) |
| iTerm2 < 3.7 | AppleScript: session whose `id` = UUID (tty fallback) → `select` window/tab/session, `activate` | pane | **verified on 3.6.5** (note 04 F1) |
| Ghostty ≥ 1.3 | AppleScript `focus (terminal whose tty is …)` | pane | documented (note 04 F2) |
| Terminal.app | AppleScript tab by `tty` → `selected`, window `index 1`, `activate` | tab | **verified** (0.74 s; note 15) |
| tmux (any outer terminal) | `switch-client -c <most recent client_tty> -t $TMUX_PANE` (changes session, window and pane in one go), then focus the outer terminal by that `client_tty`; with no client, an attach tab | pane | documented (note 16) |
| WezTerm / kitty | `wezterm cli activate-pane --pane-id $WEZTERM_PANE` + app activate / `kitten @ --to $KITTY_LISTEN_ON focus-window --match id:$KITTY_WINDOW_ID` (needs remote control) | pane | documented (note 17) |
| Zed / VS Code / Cursor / Warp | `zed <project dir>` / `code`/`cursor` CLI to raise that project's window, else app activate | window/app | Zed env + CLI checked (note 18) |
| Background (supervisor) session | if it's already attached in some tab (the `claude attach` client has a tty), focus that tab; otherwise open a new tab in the terminal you use most (iTerm2 here) running `claude attach <id>` under the session's config dir (via `claude-as <profile>` for claude-as profiles) | tab / new tab | [judgement Q-16]; **verified** detection + attach tab (note 13) |
| Headless | none: never notifies; surfaced through its parent session | n/a | [decided Q-12] |

Focus marks the session seen and removes its banner. The click handler runs under terminal-notifier's identity,
with `PATH=/usr/bin:/bin:/usr/sbin:/sbin` and `PWD=/`, so every executable is invoked by absolute path. macOS asks
for Automation consent the first time each app controls each terminal, and an unanswered prompt blocks
AppleScript until it times out (-1712). So every AppleScript runs with a ≤ 5 s timeout and degrades to app
activate; `notify --test` and `doctor` pre-flight the prompts (notes 14, 15).

## 7. CLI surface [proposed]

| Command | What it does |
|---|---|
| `init [--dry-run] [--uninstall] [--force]` | Install beckon's sync hooks into every distinct **resolved** `settings.json` (claude-as profiles share one; symlinks are never replaced by files; backup once; idempotent; only beckon's entries). Install/start the daemon. Bootstrap the notifier: register it with LaunchServices if needed [proposed Q-18], then post a test banner so the macOS permission prompt appears while you're watching. Touches no other Claude Code setting [decided Q-10] |
| `doctor [--json] [--fix]` | Claude Code version(s); hooks present per config dir (and `disableAllHooks` / managed-only overrides); daemon alive (one, whether brew-services or `init`); notifier ≥ 3.0, LaunchServices registration, authorization / alert style / previews (`-diagnose`); Automation permissions; terminal capability matrix; other notification sources (Claude Code built-in, iTerm2 integration), as information only; iTerm2 version |
| `status [--json] [--all] [--line]` | Table of every session: state, kind, profile, terminal, duration, detail. `--line` is a one-liner for status lines |
| `watch` | Live TUI. Keys: enter focus · a attach · m mute · s snooze · / filter |
| `focus <session\|name\|pid>` | What the notification click runs; also handy by hand |
| `mute` / `unmute` / `snooze <session> [--for D]` | Per-session silence |
| `notify --test [--kind …]` | Post a sample banner and test its click path end to end |
| `daemon run\|start\|stop\|status` | Daemon control (`run` is what launchd invokes) |
| `config path\|edit\|validate\|dump` | As in claude-readout |
| `version`, `completion` | As in claude-readout |
| `hook` (hidden) | Invoked by Claude Code only |

## 8. Configuration, state, and what it touches

### 8.1 Config: `${XDG_CONFIG_HOME:-~/.config}/claude-beckon/config.toml` (all optional)
```toml
[notify]
blocked = true
blocked_grace = "2s"
turn_done = true
min_turn = "30s"
quiescent = true
errors = true
crashes = true
escalate = ["10m", "30m", "2h"]
suppress_when_focused = true
storm_threshold = 4
storm_window = "10s"
quiet_hours = ""              # e.g. "23:00-07:30"
headless = false
background_sessions = true
snippet = true
snippet_chars = 140

[notify.sounds]
blocked = "Glass"
done = "default"
error = "Basso"

[focus]
attach_terminal = "auto"      # where background-session attach opens

[sources]
config_dirs = []              # extra; ~/.claude and ~/.claude-* are auto-discovered (as claude-hibernate does)
registry_poll = "2s"
agents_poll = "30s"
```
Sketch only; the real schema is row G4. Env overrides follow the family pattern
(`CLAUDE_BECKON_CONFIG`, `CLAUDE_BECKON_CONFIG_DIRS`, `CLAUDE_BECKON_STATE_DIR`, `CLAUDE_BECKON_NOTIFIER`, …).

### 8.2 State: `${XDG_STATE_HOME:-~/.local/state}/claude-beckon/`
`spool/` (pending events) · `state.json` (snapshot) · `events.log` (ring) · `daemon.pid`/heartbeat · `mutes.json`.

### 8.3 Status surfaces [decided Q-8: this order; v1 scope is judgement]
In build order. v1 ships 1–3; 4 is deferred past v1 [judgement Q-8/Q-11]:
1. **`status` + `watch`**, always (portable, cheap, the definitive cross-everything view).
2. **A claude-readout segment** (`custom` segment running `claude-beckon status --line`): every session's status
   line shows e.g. `beckon 2▲ 5● 3◆`, so wherever you are you can see what's waiting elsewhere. Pure family
   synergy, near-zero cost.
3. **Menubar**: a generated SwiftBar/xbar plugin first (reads `status --json`, clicks run `focus`). A native
   menubar app only if that proves inadequate.
4. **In-tab status** (iTerm2 `it2 set-status` / titles): deferred past v1. Claude Code's own OSC 7501 / title
   writes would overwrite ours unless disabled (ledger B3, dropped for v1).

### 8.4 What it touches (README section, family contract)
Writes beckon's hook entries into each config dir's `settings.json`, backing the file up once and leaving every
other key alone. Writes a LaunchAgent plist (or uses `brew services`) and the state and config dirs above.
No other Claude Code setting (in particular, not `preferredNotifChannel`). Runs `terminal-notifier`, `osascript` (terminal control),
`it2`/`tmux`/`wezterm`/`kitty` when present, and `claude agents --json`. Reads `<cfg>/sessions/*.json` and the
process table. No network, no telemetry.

## 9. Verification strategy [proposed]
- **Golden traces:** research spike A4 records real hook + registry sequences for about 15 scenarios. They're
  sanitised into fixtures, and the state engine is tested table-driven against them with a fake clock.
- **Policy tests:** fake clock and fake notifier covering grace, min-turn, storm guard, escalation, quiet hours,
  suppression and sleep/wake.
- **Hook:** p99 ≤ 10 ms gate in CI; fuzzed stdin; a never-fail test matrix.
- **Adapter shims:** `terminal-notifier`, `osascript`, `it2`, `tmux`, `wezterm`, `kitty`, `claude` as shims
  (claude-hibernate's `tests/shims` pattern) asserting exact argv.
- **Integration:** a fake `claude` drives the real hook → spool → daemon → shim notifier in a throwaway HOME.
- **Manual capability matrix** (`docs/CAPABILITIES.md`, as in claude-readout): iTerm2 3.6.5 and 3.7.9,
  Terminal.app, Ghostty 1.3, Zed, tmux-in-iTerm2, background session, claude-as profile.
- CI: macOS + Linux blocking; Windows build-only; shellcheck `install.sh`; a deps test forbidding network
  packages.

## 10. Distribution [decided family fit; details proposed]
Go module `github.com/SteveVitali/claude-beckon`; GoReleaser for darwin/linux × amd64/arm64. The formula is
pushed to `SteveVitali/homebrew-tap` through GoReleaser `brews:`, kept despite its deprecation for the same
reasons as claude-readout (Linuxbrew; no quarantine of unsigned binaries). It declares
`dependencies: terminal-notifier (os: mac)` and a `service:` block running `claude-beckon daemon run` (note 20).
Also: a curl `install.sh` with checksum; `go install`; `SKILL.md`; a README with a demo tape and "What it touches / Caveats / Alternatives /
Uninstall" sections.

## 11. Phased plan

**Phase 0: validation spikes: DONE (2026-12-09).** Notes 07–20; fixtures `testdata/traces/` (10 scenarios).
T1 confirmed (with registry closure for interrupts); T2 partly refuted (hooks see quiescence for shells); T3
confirmed and explained (`✳` = any non-working state); T4 confirmed (click → exact tab, after a LaunchServices
registration); T5 confirmed for iTerm2 and Terminal.app (documented for Ghostty, tmux, WezTerm, kitty); T6 still
holds (escalation, `background_grace`, turn closure and seen-tracking need a resident process); T7 holds (Linux via
native D-Bus, note 19). Not yet traced: plan mode, MCP elicitation, compaction, `/resume`, `/loop`, background
subagents, `StopFailure`. These are fixture work in M2.

**Phase 1: spec.** O1 synthesize → O2 fresh-context adversarial review → O3 your ratification. Then
`decompose-spec` turns it into a ticket chain and `orchestrate-build` drives it.

**Build milestones (to be decomposed into tickets):**
| M | Scope | Exit criterion |
|---|---|---|
| M1 | Scaffold (Go, cobra, CI), `hook` + spool + normalized events, `init`/`uninstall` for hooks, latency gate | hooks installed in all config dirs; p99 ≤ 10 ms |
| M2 | State engine + registry/agents reconciliation (incl. closing hook-open turns) + `status`/`--json`; extra fixtures for the untraced scenarios | golden traces pass; your `operator-session-A` case shows `background · 1 shell`, never waiting |
| M3 | Daemon (launchd) + policy core (blocked / done ≥ min-turn / errors) + terminal-notifier adapter + iTerm2 focus + `focus`/`notify --test`/`doctor` | end to end on your machine: a banner within 3 s of `Stop`, a click lands on the exact tab |
| M4 | Quiescent, escalation, storm guard, quiet hours, mute/snooze; Terminal.app/Ghostty/tmux/WezTerm/kitty/Zed adapters; bg attach; claude-as awareness | capability matrix filled |
| M5 | `watch` TUI; claude-readout segment; SwiftBar/xbar menubar plugin generator | all three usable on your machine |
| M6 | Linux tier-2: native D-Bus notifier in the daemon (`ActionInvoked` → focus; `notify-send` fallback, libnotify ≥ 0.7.10 for actions), systemd unit, tmux/kitty/wezterm focus | Linux CI + one manual GNOME check |
| M7 | Release: GoReleaser, tap formula, install.sh, README/CAPABILITIES/ARCHITECTURE, SKILL.md, demo; v0.1.0 | `brew install SteveVitali/tap/claude-beckon` works |

## 12. Risks and mitigations
| Risk | Mitigation |
|---|---|
| The registry and title glyphs are unsupported surfaces and can change | Registry is secondary; hooks are primary; `doctor` reports what works; everything degrades softly (the claude-hibernate stance) |
| Claude Code rewrites `settings.json` and drops hooks (iTerm2's docs note this happens) | Daemon checks periodically, notifies once, and `doctor --fix` reinstalls |
| terminal-notifier: single maintainer, freshly revived | Adapter seam; osascript fallback; an own Swift helper remains a future option |
| macOS Automation (TCC) prompts on first focus per terminal; an unanswered prompt blocks AppleScript until timeout | ≤ 5 s AppleScript timeouts, degrading to app activate; `doctor` and `notify --test` pre-flight the prompts |
| terminal-notifier refused to post until registered with LaunchServices (seen on your Mac) | `init` / `doctor --fix` register it (Q-18) and post a test banner; `doctor` reports authorization via `-diagnose` |
| A background session's env points at the wrong terminal (the supervisor's) | bg sessions ignore terminal env; focus = attach (note 13) |
| Turns that end without `Stop` (Esc, usage limit, crash) | Registry/liveness closure; never a "finished" banner for them |
| Notification storms (wake, rate-limit reset, 10 sessions ending together) | Storm guard + per-session replace + wake reconciliation |
| Overlap with Claude Code's built-in or iTerm2 3.7 notifications | Left on by your choice (Q-10). beckon's banner arrives first; the built-in idle alert only fires if you haven't typed. `doctor` explains |
| Hook overhead in tool-heavy sessions (sync hooks) | Exec form, narrow matchers, Go static binary (about 6 ms p50 per event, measured), 50 ms internal deadline, latency gate |
| Several Claude Code versions running at once (2.1.332–2.1.340 seen) | Tolerant parser; feature-detect per session `version` |

## 13. Decisions and judgement calls

**Decided (round 3, "All your recs sound good"):** Go (Q-7); status surfaces in the §8.3 order (Q-8); a resident
daemon with a hook-only safety net (Q-9); Claude Code's built-in notifications left on (Q-10); headless sessions
silent (Q-12); defaults of 2 s grace, 30 s min-turn, 10 m / 30 m / 2 h escalation and the storm guard (Q-13).

**Judgement calls, confirmed in round 4:**
1. **Q-8 scope:** v1 ships `status` + `watch`, the claude-readout segment and a SwiftBar/xbar plugin; in-tab
   status is deferred past v1.
2. **Q-10 handling:** no de-dup logic; `doctor` notes the possible overlap, as information only.
3. **Q-11:** support iTerm2 3.6.5 and ≥ 3.7 equally; no upgrade required; no tab-status writes in v1.
4. **Q-12 visibility:** headless sessions hidden from `status` (shown with `--all`) and attributed to their parent.
5. **Q-14:** snippet on by default; lock-screen privacy via macOS's "Show previews" setting.
6. **Q-15:** Linux tier-2 means `notify-send` (with click where libnotify ≥ 0.7.10, corrected from 0.7.9 by note 19), `systemd --user`,
   tmux/kitty/WezTerm focus, Linux CI, one manual GNOME check; no X11/Wayland window raising.
7. **Q-16:** background-session click focuses an existing attach tab, else opens `claude attach <id>` in a new
   tab of your main terminal, via claude-as when relevant.

**New from Phase 0 (open):**
- **Q-17:** a turn that ends with background work in flight gets no banner at that `Stop`. You're notified when
  the episode goes quiescent, plus one softer banner if the work is still running after 10 min (§5).
- **Q-18:** `init` / `doctor --fix` may register terminal-notifier with LaunchServices (registration only), which
  your install needed before macOS would let it post.

**Facts that changed the plan without needing a decision:** hooks are synchronous (async lost events); registry
`shell` means background shells after a turn, not a foreground shell; turns can end without `Stop` and are closed
from the registry; the Q-15 libnotify floor is 0.7.10, not 0.7.9 (note 19).

Next: ledger row O1, synthesizing the spec, once Q-17 and Q-18 are answered.

> Redacted 2026-12-10T09:08:58Z: 3 item(s) replaced by placeholders under ADR-020 (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z); earlier commits keep the original text.

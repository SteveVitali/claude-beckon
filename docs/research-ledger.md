# claude-beckon — research & design ledger

This is the meta-planning ledger: the durable work list, the operator's decisions, and what happens next. It is
living until the spec is ratified, then frozen. Layout and vocabularies follow the build-memory contract
(`synthesize-spec` / `build-memory` skills).

- **Status vocabulary:** `open` → `in-progress` → `done` | `blocked-on-operator` | `dropped(reason)`.
  Every row ends `done` with **evidence**: a note path, a source actually fetched, or an explicit decision +
  rationale.
- **Owner vocabulary:** `R` research · `D` design · `A` architecture · `P` product · `S` synthesis.
- **⚑** marks an operator-fixed constraint (do not relitigate).
- **Nothing cited that was not read.**

## CURRENT STATE

```
projectStatus:   DONE             # NOT_STARTED | IN_PROGRESS | BLOCKED | PAUSED | DONE
nextUnit:        (none)             # hand-off: docs/decomposition-prompt.md → decompose-spec
lastCompleted:   O3
blockedOn:       (nothing)
pauseRequested:  false
brief:           docs/brief.md
specOut:         docs/claude-beckon-spec.md
memoryRoot:      docs
autonomy:        interactive (operator in the loop)
round:           1
updatedAt:       2026-12-09T07:36:15Z
```

Plan draft for review: `docs/claude-beckon-plan.md`. That is a pre-synthesis sketch, not the spec. The spec is
written by row O1 after the open rows below are done.

## 0. Working theses (to be tested, not assumed)

- **T1 — Hooks are sufficient for turn/input transitions.** Every working → blocked/done/error transition the
  operator cares about is visible from hook events within ~100 ms. (A1, A4)
- **T2 — Quiescence needs more than hooks.** "Turn over and no sub-agents/shells/monitors left" can't be decided from
  `Stop` alone. It needs a poll (registry, jobs state, process tree) to see background work finish. (A2, A5)
- **T3 — Native terminal status is not sufficient.** Claude Code's title glyph and OSC 7501 reports, and iTerm2's
  derived status, misclassify long foreground shells. beckon needs its own state model. (A8, B1, B3; note 01 F6)
- **T4 — terminal-notifier 3.x is a reliable click-action notifier on macOS 14+.** (C1, C2)
- **T5 — Exact-pane focus is reachable for the operator's real terminals** (iTerm2 always; Ghostty ≥ 1.3;
  Terminal.app; tmux). Zed/VS Code reach window level only. (D1–D7)
- **T6 — A small resident daemon is required.** Escalation timers, quiescence polling, coalescing and seen-tracking
  need one long-lived single writer; a daemonless hook-only design can't do them. (G3)
- **T7 — A portable Go core with thin per-OS adapters ships macOS fully and Linux at tier-2 without forking the
  design.** (F1, C4, G3)

## A. Claude Code ground truth (state surfaces)

| id | item | owner | status | evidence |
|---|---|---|---|---|
| A1 | Hook event catalogue and payloads relevant to state (Stop, StopFailure, Notification types, PermissionRequest, PreToolUse AskUserQuestion/ExitPlanMode, Subagent*, Session*) | R | done | `docs/research/01_claude-code-state-surfaces.md` F1–F3 |
| A2 | Session registry fields and status vocabulary (`busy`/`idle`/`waiting`/`shell`, `waitingFor`, `kind`, `entrypoint`) | R | done | note 01 F4 (observed; unsupported surface) |
| A3 | `claude agents --json` semantics, coverage per config dir, cost | R | done | note 01 F5 (0.19–0.48 s per dir) |
| A4 | **Spike:** capture real hook-event + registry traces for a scenario matrix (permission prompt, AskUserQuestion, plan approval, MCP elicitation, long foreground Bash, background Bash, subagent, monitor, `/loop`, compaction, `/clear`, resume, rate limit, Ctrl-C interrupt, crash, bg session, claude-as profile). Become golden fixtures for the state engine | R | done | `docs/research/08_hook-event-traces.md`; fixtures `testdata/traces/` (10 scenarios) |
| A5 | How to observe background tasks / subagents finishing without a new turn (for the "fully quiescent" trigger) | R | done | `docs/research/09_quiescence-signal.md` (T2 partly refuted: hooks give quiescence for shells) |
| A6 | Hook install mechanics: settings.json per config dir, claude-as shared links, coexistence with claude-hibernate and iTerm2 `it2 handle-agent-hook`, Claude Code rewriting settings and dropping hooks, `--bare`/`-p` behaviour | R | done | `docs/research/07_hook-install-mechanics.md` |
| A7 | Hook overhead and async semantics (exec form, async no-timeout, `-p` teardown kills, ordering guarantees between concurrent async hooks) | R | done | `docs/research/10_hook-overhead-and-delivery.md` (sync, not async; Go p50 5.9 ms) |
| A8 | Title glyph and OSC 7501 states that Claude Code emits, by version | R | done | `docs/research/12_title-and-osc-emission.md` |
| A9 | Headless-session → parent attribution (added during O1 to back the confirmed Q-12 judgement) | R | done | `docs/research/21_headless-attribution.md` (best-effort only) |

## B. Native terminal status & notification landscape

| id | item | owner | status | evidence |
|---|---|---|---|---|
| B1 | iTerm2 3.7 Session Status, Claude Code integration, Cockpit, `it2` CLI | R | done | `docs/research/02_native-terminal-status.md` F2–F3 |
| B2 | OSC 7501 spec and adoption (programs, terminals) | R | done | note 02 F1 |
| B3 | Conflict analysis: if beckon writes in-tab status (iTerm2 `it2 set-status`, titles), how it interacts with Claude Code's own OSC 7501 / title writes; cost of `CLAUDE_CODE_DISABLE_TERMINAL_TITLE=1` | R | dropped(in-tab status deferred past v1 — Q-8/Q-11 judgement) | Q-8, Q-11 |

## C. Notification delivery

| id | item | owner | status | evidence |
|---|---|---|---|---|
| C1 | terminal-notifier 3.x capabilities | R | done | `docs/research/03_notification-delivery.md` F1 |
| C2 | **Spike:** terminal-notifier 3.1 on macOS 14.4: first-run permission, `-execute` on click after process exit / after sleep / after reboot, `-group` replace, `-remove`, Focus modes, `-diagnose` output, sound per kind | R | done | `docs/research/14_terminal-notifier-spike.md` (click → exact tab confirmed by operator; needed lsregister) |
| C3 | alerter / NSUserNotification-era tools / osascript fallback status | R | done | note 03 F2 |
| C4 | Linux tier-2: `notify-send --action --wait` vs D-Bus ActionInvoked; which desktops | R | done | `docs/research/19_linux-notifications.md` |
| C5 | Terminal-native OSC 9/777/99 via synchronous hook `terminalSequence` as an optional channel | R | done | note 03 F3 |

## D. Focus adapters

| id | item | owner | status | evidence |
|---|---|---|---|---|
| D1 | iTerm2: UUID/tty-keyed select; `it2 session focus` on ≥ 3.7 | R | done | `docs/research/04_focus-mechanisms.md` F1 (verified locally, 1.24 s) |
| D2 | Terminal.app: tab by tty, window raise | R | done | `docs/research/15_terminal-app-focus.md` (verified, 0.74 s) |
| D3 | Ghostty ≥ 1.3 AppleScript (`focus`, `tty`) | R | done | note 04 F2 |
| D4 | tmux: pane select + outer-terminal focus via client tty | R | done | `docs/research/16_tmux-focus.md` (docs only) |
| D5 | WezTerm (`wezterm cli activate-pane`), kitty (`kitty @ focus-window`) | R | done | `docs/research/17_wezterm-kitty-focus.md` (docs only) |
| D6 | Zed / VS Code / Cursor: best reachable granularity | R | done | `docs/research/18_editor-terminals.md` |
| D7 | Background (supervisor) sessions: attach in new tab, claude-as aware; or agent view | R | done | `docs/research/13_background-session-attach.md` (verified attach detection) |
| D8 | "User is looking at this session" detection (frontmost app, selected session tty, HID idle) and TCC prompts | R | done | `docs/research/11_presence-detection.md` |

## E. Prior art

| id | item | owner | status | evidence |
|---|---|---|---|---|
| E1 | Survey of Claude Code notifier / focus tools; differentiation | R | done | `docs/research/05_prior-art.md` |

## F. Family conventions & distribution

| id | item | owner | status | evidence |
|---|---|---|---|---|
| F1 | Model repos: language, packaging, UX contract, multi-account | R | done | `docs/research/06_family-conventions.md` |
| F2 | GoReleaser `brews:` with macOS-only `depends_on "terminal-notifier"` and a `service do` block; launchd vs `brew services` for the daemon | R | done | `docs/research/20_distribution.md` |

## G. Design & architecture

| id | item | owner | status | evidence |
|---|---|---|---|---|
| G1 | Session state machine (states, transitions, sources, conflict resolution) | D | done | spec v0.1 §2 |
| G2 | Notification policy engine (triggers, min-turn threshold, suppression when focused, coalescing/digest, escalation ladder, quiet hours, mute/snooze) | D | done | spec v0.1 §5 |
| G3 | Process architecture (hook → spool → daemon; launchd/systemd; daemonless degradation; sleep/wake; single writer) | A | done | spec v0.1 §3 |
| G4 | Config schema (TOML) and env overrides | D | done | spec v0.1 §10 |
| G5 | CLI surface | P | done | spec v0.1 §9, §11 |
| G6 | At-a-glance status surfaces (CLI/TUI, readout segment, menubar; in-tab deferred) | P | done | spec v0.1 §8 |
| G7 | Agent-adapter seam (Claude Code now; Codex/Devin later) | A | done | spec v0.1 §3.6 |
| G8 | Test strategy (golden traces, shims, latency gate, manual terminal matrix) | D | done | spec v0.1 §13 |

## O. Spec synthesis & review process

| id | item | owner | status | evidence |
|---|---|---|---|---|
| O0 | Opening interactive session: two operator question rounds, first-pass research notes 01–06, plan draft | S | done | this ledger; `docs/claude-beckon-plan.md` |
| O1 | Draft the spec from the ledger + notes (after A4, A5, C2, D2, D4, D7, D8, G1–G6) | S | done | `docs/claude-beckon-spec.md` v0.1 (141 REQ ids; rulings S-1…S-12); `docs/OUTLINE_TRACE.md` (OL-1…OL-11 covered) |
| O2 | Fresh-context adversarial review of the spec | S | done | spec v0.2 Appendix E (20 findings: 1 blocker, 5 major, 9 minor, 5 nit; 18 accept, 1 adapt, 1 rebut, 0 defer); reviewer: separate read-only agent, fresh context, operator-authorised ("spin off a headless devin if you need fresh context") |
| O3 | Operator ratification round; write `docs/decomposition-prompt.md` for decompose-spec | S | done | spec v1.0 canonical; `docs/decomposition-prompt.md` |

## Q. Operator decisions register

| id | question (abridged) | decision | unblocks / new rows |
|---|---|---|---|
| Q-1 | Native-first gap-filler vs own full stack vs try native first | **Own full stack.** Operator (round 1, verbatim): "I don't think the beahvior of the iterm one is exactly what I want. for example the [operator session A] session has a headless agent running (not a sub-agent) so iterm marks it as waiting for user input, but actually it's not because the shell script running the headless claude sub-agent is pending completion. Plus iterm's indication of which are in progress vs. not is not clear enough. And we still need system notifications. So I think we should try the 'Own full stack' option." | G1–G6; T3 corroborated by note 01 F6 |
| Q-2 | Name | **claude-beckon** (round 1) | repo `~/claude-beckon`; `SteveVitali/claude-beckon` |
| Q-3 | Platform scope v1 | **macOS first, Linux tier-2** (round 2). Operator's prior question (round 1): "we can't make it OS-agnostic? Or would that be too complicated? I thought our other repos worked on linux and other OS's?" | C4, F2, T7 |
| Q-4 | Notifier delivery | **terminal-notifier 3.x** (round 2) | C2 |
| Q-5 | Agent scope | **Claude Code + agent seam** (round 2) | G7 |
| Q-6 | Default triggers | **All four** (round 2): needs input immediately; turn finished (min duration); fully quiescent; escalate + errors | G2, A5 |
| Q-7 | Implementation language | **Go** — confirmed (round 3: "All your recs sound good") | F1, F2 |
| Q-8 | At-a-glance status surfaces | **Recommended order accepted** (round 3: "All your recs sound good"): `status` + `watch`, then the claude-readout segment, then a menubar (SwiftBar/xbar plugin first), with in-tab status last. Judgement call, **confirmed by the operator in round 4**: v1 ships the first three; in-tab status is deferred past v1 (see Q-11) | G6; B3 dropped |
| Q-9 | Resident daemon (launchd/systemd) vs daemonless hooks | **Daemon, with the hook-only degraded mode as a safety net** (round 3: "All your recs sound good") | G3, F2 |
| Q-10 | Disable Claude Code built-in notifications on `init` (`preferredNotifChannel: notifications_disabled`) to avoid duplicates | **No: leave them on; beckon never touches `preferredNotifChannel`** (round 3: "No need to turn off claude code's built-in notifications"). Judgement call, **confirmed by the operator in round 4**: no de-dup logic; `doctor` prints an informational line that Claude Code may also alert (≈6 s permission / ≈60 s idle, iTerm2/Ghostty/kitty only, and only if you haven't typed or focused) | A6; REQ-A-7 superseded |
| Q-11 | iTerm2: upgrade 3.6.5 → 3.7.9? If so, should beckon write tab status (fighting Claude Code's OSC 7501 unless disabled) or leave tabs alone? | Operator indifferent (round 3: "I can upgrade iterm2 or not"). Judgement call, **confirmed by the operator in round 4**: beckon supports both 3.6.5 (AppleScript) and ≥ 3.7 (`it2`), requires no upgrade, and writes **no** tab status in v1; `doctor` mentions overlap if iTerm2's own Claude Code integration is installed | B3 dropped; D1 |
| Q-12 | Headless sessions (`entrypoint: sdk-cli`, `-p`): excluded from notifications by default? | **Silent** (round 3: "headless sessions stay silent -- anything that happens in them that would create a notification would bubble up to their parent claude code session anyway"). Judgement call, **confirmed by the operator in round 4**: hidden from `status` by default (shown with `--all`), and attributed to the parent session when the process ancestry links them (the parent's detail reads e.g. "shell · 1 headless agent") | G1, G5 |
| Q-13 | Defaults: min turn duration (30 s?), escalation ladder (10 m / 30 m / 2 h?), coalescing window | **Accepted as proposed** (round 3: "All your recs sound good"): 2 s blocked grace, 30 s min-turn, escalation 10 m / 30 m / 2 h then stop, storm guard > 4 banners in 10 s | G2, G4 |
| Q-14 | Banner content: last-message snippet on screen/lock screen OK? (privacy) | Judgement call, **confirmed by the operator in round 4**: snippet **on** (≈140 chars), configurable; lock-screen privacy left to macOS's per-app "Show previews" setting (default "When Unlocked") | G2 |
| Q-15 | Linux tier-2 definition of done | Judgement call, **confirmed by the operator in round 4**: `notify-send` adapter with click action (libnotify ≥ 0.7.9 `--action --wait`; plain banner otherwise); `systemd --user` unit; focus via tmux / kitty / WezTerm, else none; core + adapters CI-tested on Linux; one manual GNOME check; X11/Wayland window raising out of scope (Fact correction, decision unchanged: the `notify-send` action floor is libnotify ≥ 0.7.10, not 0.7.9; note 19.) | C4 |
| Q-16 | Clicking a background-session notification: new tab with `claude attach`, or open agent view? | Judgement call, **confirmed by the operator in round 4**: focus the tab where that session is already attached, if any; otherwise open a new tab in the terminal you use most (iTerm2 here) running `claude attach <id>` under the session's config dir (through `claude-as <profile>` for claude-as profiles) | D7 |
| Q-17 | A turn that ends with background work still running (Stop with `background_tasks`): post "turn finished" at once, or wait for quiescence? | **Banner at every Stop by default, configurable** (round 5, verbatim: "perhaps banner at every step by default but configurable"). Interpretation **confirmed at O3** (2026-12-09T07:36:15Z, CLI question tool, verbatim: "Yes, confirm 'always'"): every `Stop` that meets the min-duration rule posts, replacing the session's banner ("turn ended · N tasks still running"), and quiescence posts again ("finished · all background work done"). Config `notify.background_stop = "always" (default) \| "after_grace" \| "never"`, with `background_grace` for `after_grace` | G2 |
| Q-18 | terminal-notifier's Homebrew install needed `lsregister -f` before macOS would allow it to post (note 14 F1). May `init` / `doctor --fix` register it automatically? | **Yes, automatically** (round 5: "Yes, automatically"): registration only, never modifying the bundle, then a test banner | G5, REQ-C-5 |
| Q-19 | Quiet hours (REQ-PO-11, offered at ratification) | **Dropped** (2026-12-09T07:36:15Z, CLI question tool, verbatim: "no need for quiet-hours"). REQ-PO-11 withdrawn; id reserved | spec §5.2 |
| Q-20 | Ratification items: release scope §16; headless best-effort (S-12); daemon budget REQ-PR-6; terminal-osc deferred (S-11) | **Approved** (2026-12-09T07:36:15Z, CLI question tool, verbatim: "Approve as written"; "Headless: best-effort link", "Daemon budget", "Terminal-OSC later"; and "Ratify now") | spec canonical v1.0 |

## Change log
<!-- append-only; one line per edit, stamped from the clock at the moment of writing -->
- 2026-12-09T05:20:32Z — repo `~/claude-beckon` created (`git init`, no commits); brief recorded verbatim.
- 2026-12-09T05:23:30Z — ledger created (synthesize-spec mode=plan, adapted for an interactive opening session): theses T1–T7, streams A–G, O, Q register with operator rounds 1–2; notes 01–06 written from this session's research; nextUnit A4; paused for operator review of the plan draft.
- 2026-12-09T05:27:35Z — plan draft 0 written (`docs/claude-beckon-plan.md`); `AGENTS.md` and `docs/README.md` added; planning check clean; paused for operator review (Q-7…Q-16 open).
- 2026-12-09T05:44:16Z — operator review of plan draft 0 (round 3, verbatim: "All your recs sound good. No need to turn off claude code's built-in notifications. I can upgrade iterm2 or not. headless sessions stay silent -- anything that happens in them that would create a notification would bubble up to their parent claude code session anyway. for the rest, use your best judgement and just double check with me on the judgement calls you made"). Q-7, Q-9, Q-10, Q-12, Q-13 decided; Q-8 order decided; judgement calls on Q-8 scope, Q-10 handling, Q-11, Q-12 visibility, Q-14, Q-15, Q-16 recorded as agent-drafted, pending confirmation. B3 dropped; G6 unblocked.
- 2026-12-09T05:51:09Z — round 4: the operator confirmed every judgement call (answers: Q-16 "Reuse attach tab, else new"; Q-8 "status+watch+readout+menubar"; Q-14 "On, previews when unlocked"; approved "Q-10: overlap noted only", "Q-11: both iTerm2s", "Q-12: headless under parent", "Q-15: Linux tier-2 scope"). All Q rows decided; plan → draft 2; nextUnit A4, paused for the go-ahead.
- 2026-12-09T06:52:22Z — Phase 0 run (operator: "Proceed"): rows A4–A8, C2, C4, D2, D4–D8, F2 done, with notes 07–20 and fixtures `testdata/traces/`. Deviation: rows ran sequentially in this session's context, not fresh contexts (no subagents requested), with the operator present for prompts and the click test. Corrections: note 01 (registry `shell` semantics), plan to be revised (sync hooks, background policy, init permission bootstrap). Notes 16–20 `Retrieved` stamps first written as estimates later than the clock; corrected to the real fetch window (06:47Z–06:51:50Z) before this entry. New open questions Q-17 and Q-18; nextUnit O1, paused for them. Spike side effects: terminal-notifier 3.1 installed and registered with LaunchServices and authorised; Terminal.app Automation granted to iTerm2; one bg session created and removed with `claude rm`; sandbox in /private/tmp/beckon-spike.
- 2026-12-09T06:55:06Z — plan draft 3: Phase 0 corrections folded in (sync hooks, `background` semantics, episode clock, registry turn closure, init notifier bootstrap, verified focus rows, D-Bus on Linux, brews + service); Q-15 fact correction (libnotify ≥ 0.7.10); Q-17/Q-18 listed in plan §13.
- 2026-12-09T06:57:30Z — round 5: Q-17 answered ("perhaps banner at every step by default but configurable"; interpretation recorded for confirmation at O3); Q-18 answered ("Yes, automatically"); operator chose "Write the spec now". O1 in progress.
- 2026-12-09T06:59:53Z — row A9 added and closed during O1 (note 21): headless attribution is best-effort; the confirmed Q-12 judgement will be re-presented as such at ratification.
- 2026-12-09T07:05:29Z — O1 done: spec v0.1 written from notes 01–21 (`docs/claude-beckon-spec.md`; 66 note ids carried verbatim, 75 synthesis ids; REQ-A-7 reserved/superseded; rulings S-1…S-12; Appendix B.3 lists five items for ratification). `docs/OUTLINE_TRACE.md` added. Design rows G1–G8 closed into spec sections. nextUnit O2 (needs a fresh context); paused for the operator.
- 2026-12-09T07:30:51Z — operator round 6: "use your best judgement and continue. spin off a headless devin if you need fresh context from here and then proceed". O2 done: a fresh-context read-only reviewer agent returned R1–R20, all dispositioned in spec Appendix E and folded into spec v0.2 (command channel REQ-AR-11, injection safety REQ-AR-12, ST-8…ST-11, F-9 supersedes F-7 per Homebrew `service.rb:92`, §16 release scope with MVP cut). 153 REQ ids. O3 ratification started.
- 2026-12-09T07:36:15Z — O3 ratification (operator round 7): Q-17 confirmed; Q-19 quiet hours dropped (REQ-PO-11 withdrawn); Q-20 scope and judgement items approved; "Ratify now". Spec flipped to canonical v1.0. `docs/decomposition-prompt.md` written. **Ledger frozen at ratification, round 1.**

> Redacted 2026-12-10T09:08:58Z: 1 item(s) replaced by placeholders under ADR-020 (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z); earlier commits keep the original text.

# ADR-012: Status surfaces — legend, phrases, `--json` shape and the daemon-down fallback

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T5
- **Requirement ids:** REQ-UI-1, REQ-UI-2, REQ-UI-3, REQ-UI-5, REQ-PR-4, REQ-B-1, REQ-A-21
- **Spec:** §2.3, §8.1, §8.3; §3.2 (heartbeat), §3.5 (stale threshold)

## Context
T5 renders the state for humans and scripts. The spec fixes the glyphs, the order of the states, the row's
columns and the `--line` example, but leaves open several choices later surfaces (`watch` and the menubar in T11,
`focus`'s fallback in T8) build on: the order within a state, the exact phrases, the `--json` shape, how a reader
decides the daemon is down, how it computes state without it, and where a done row gets its "finished · duration".

## Decision
- **Package.** `internal/ui` holds the legend (`Glyph`), the order (`Order`), visibility (`Visible`), the phrases
  (`Phrase`), the terminal name (`Terminal`), rows (`Rows`), the table (`Table`) and the line (`Line`). It is pure: it
  reads `state.Session` values only, never a terminal's own status or a title's glyphs (REQ-B-1, REQ-A-26).
- **Order.** Legend order (blocked, error, done, working, background, idle, exited; an unknown state after exited).
  Within a state the oldest entry first — for blocked the block's start, so the longest wait leads (REQ-UI-1) —
  then the key. With `--all` an attributed headless session follows its parent, indented two spaces per level.
- **Phrases.** working: `working · <tool detail> · n agents`; blocked: `blocked: <kind> · <detail>`; background:
  `<n shells, n agents, …> running` — counted from the Stop's tasks, else the running subagents, else `shell
  running` for a registry `shell` reading that lists nothing — never "waiting" or "idle" (REQ-PR-4); done:
  `finished · <episode duration>`; idle; `error: <type>`; `exited: <reason>`. ASCII mode uses ` - ` as the
  separator and `...` for an ellipsis. Free-text cells are cut (title 40, phrase 64 runes).
- **ASCII.** `--ascii`, or a locale whose first set of `LC_ALL`, `LC_CTYPE`, `LANG` is not UTF-8 (none set is
  POSIX, so ASCII). In ASCII mode every cell is ASCII: other runes become `?`.
- **Safe text.** Session-derived text loses control and format characters (escape sequences, bidi overrides) and
  invalid UTF-8 before it is printed.
- **Terminal column.** From the hook's allowlisted terminal env: `tmux %N`, `iTerm2 w1t0p13`, `WezTerm pane N`,
  `kitty window N`, `Zed`, else the `TERM_PROGRAM` name (Terminal, Ghostty, VS Code, Warp, or as given) plus the
  tty; `bg <job>` for a background session, `headless` for a headless one.
- **`--json`.** `{"schema": 1, "source": "daemon" | "computed", "sessions": [...]}`: the sessions are state.json's
  session objects, unchanged, in the legend order; without `--all` only the rows the table shows. An envelope rather
  than a bare array so that a reader can refuse an unknown major version (REQ-AR-3) and know whether the daemon
  wrote what it reads.
- **`--line`.** `beckon` and the count per state in legend order for blocked, error, done, working and background
  (non-headless, non-exited sessions); `status.line_when_idle` (default empty: nothing printed, not even a newline)
  when none is blocked, error or done.
- **Daemon up or down.** The daemon is up when `<state dir>/heartbeat`'s mtime is at most 30 s old (REQ-AR-10's
  threshold; `store.DaemonUp`). Up: the readers read state.json; another major version is refused with exit 1;
  a missing or unreadable state.json is computed instead, and the footer says so. Down: computed, footer
  `(daemon not running: computed from the spool and the session registry)`. `--line` and `--json` compute too
  (no footer; `--json` says `"source": "computed"`), since a dead daemon's state.json is stale.
- **Computing without the daemon** (`state.Compute`): a fresh engine folds the spool read-only (`state.Peek`:
  nothing deleted or quarantined, REQ-AR-2), then reads every config dir's registry once and folds it as the
  daemon's last two polls would have seen it — a reading whose status time is at least `registry_poll` old is
  observed at `now − registry_poll` and again at `now` — so a turn the registry has shown idle that long closes as
  REQ-A-15 closes it, and a fresher idle reading does not. Then liveness and `Tick(now)`. `agents --json` is not
  run (slow; readers only). The loader is `(*globals).loadView` in `cmd/claude-beckon`, for `focus` (T8) to reuse.
- **`Session.LastEpisode`** (state.json schema 1, additive and optional, per ADR-010's rule): the duration of the
  episode that last went quiescent, set at confirmation, cleared when the next episode opens or the episode resets.
  A provisional done measures its episode to the Stop instead.

## Consequences
Every surface shares one legend and phrasing, so T11 renders `ui.Rows` and adds only its interaction. `--json` is a
public contract the menubar plugin (T11) consumes: changing it is a new ADR. The fallback is an approximation: no
seen marks, mutes or agent-view listings survive the daemon, exactly as on daemon restart (REQ-AR-7). REQ-AR-11's
"status marks pending commands" is T6's (it owns the command channel); `loadView` is where it plugs in. The
`status --line` p99 is timed in CI's strict-timing step (`TestStatusLineGate`, measured ~1 ms in-process with 30
sessions).

## Alternatives considered
- A bare session array for `--json` (the literal reading of REQ-UI-2): carries no schema or source, so a reader
  could neither refuse a future major version nor tell stale from live.
- Seeding the fallback from the stale state.json: keeps seen marks, but mixes a dead writer's view with fresh
  readings; the daemon itself does not do it on restart.
- One registry poll in the fallback: an Esc-interrupted turn would show `working` for as long as the daemon is down.
- Reading only state.json for `--line` when the daemon is down: a status bar showing a frozen count indefinitely.

## Revisit trigger
T11's menubar or watch needs another field or ordering; the daemon (T6) writes its liveness somewhere other than the
heartbeat file; the fallback's spool grows large enough that `status --line` misses 10 ms with the daemon down.

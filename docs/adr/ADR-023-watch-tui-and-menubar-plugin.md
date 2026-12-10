# ADR-023: The `watch` view on golang.org/x/term, and the SwiftBar/xbar plugin

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T11
- **Requirement ids:** REQ-UI-4, REQ-UI-6; uses REQ-AR-11 (command channel), REQ-UI-1/UI-2 (legend, rows), REQ-CL-8/CL-9
  (doctor, uninstall)
- **Spec:** §8.2, §8.4, §3.1, §11; ADR-001 (dependency policy), ADR-008 (install steps), ADR-012 (status surfaces)

## Context
T11 adds the two remaining status surfaces. The ticket notes that a TUI library is a new dependency and needs an ADR
(ADR-001's revisit trigger). REQ-UI-6 says the plugin "calls `claude-beckon status --json` and renders the counts",
with items that run `focus --key …`; the ticket's AC says the items run `focus --banner`, and invariant 3 says click
commands carry only the quoted binary path and the banner key. SwiftBar and xbar read plugin lines differently: xbar
rejects a line with a parameter it does not know (`symbolize` is SwiftBar's), and both split text from parameters at
the first `|`.

## Decision
1. **Dependency: `golang.org/x/term v0.34.0`, no TUI framework.** It gives raw mode, restore and the window size on
   every target (the Windows build included). Its `go.mod` asks `go 1.23.0` and exactly `golang.org/x/sys v0.35.0`,
   so ADR-001's Go floor and ADR-006's x/sys pin hold. It is the Go project's own module and imports nothing
   network-capable (`TestNoNetworkAccess`).
2. **The view is a pure model** (`internal/ui/watch.go`: `ParseKeys`, `Watch.Key`, `Watch.View`) reusing status's rows,
   legend, order and text cleaning (ADR-012). The selection follows its session (by key) across refreshes; `/` filters
   on title, profile, phrase and terminal; while the filter is typed the command letters are text. The command
   (`cmd/claude-beckon/watch.go`) draws on the alternate screen with the cursor hidden and line wrap off (a row of
   wide characters is cut, not wrapped), one column short of the width, and restores the terminal on `q`, ctrl-C (raw
   mode delivers it as a key), SIGINT/SIGTERM/SIGHUP or the end of input. Session text in the message and footer
   lines is cleaned like the rows'.
3. **Refresh:** a 250 ms tick stats `state.json` (mtime, size) and reloads on a change; it reloads at least once a
   second whatever it finds, so ages move, a stopped daemon is noticed (the view then computes the state itself, as
   `status` does, and says so) and REQ-UI-4's ≤ 1 s holds. The terminal size is read on each tick (no SIGWINCH, which
   Windows lacks). No kqueue/inotify watcher: the poll costs one `stat` per tick.
4. **Keys act like the commands of the same name, in process:** `enter` runs `focus --key <session>` (adapters,
   `seen` through the command channel, banner removal); `a` does the same for a background session (focus attaches,
   REQ-D-4) and only explains itself on any other; `m` spools `mute` until now + 1 h; `s` spools `snooze` with no
   expiry. The result is the message line. Nothing in watch writes `state.json` or `mutes.json` (REQ-AR-2).
5. **The plugin file** is `claude-beckon.5s.sh` (5 s refresh, claude-readout's cache TTL), marked by a fixed comment
   line. Its body is `"$beckon" status --json 2>/dev/null | "$beckon" menubar render`, with `beckon=` the
   shell-quoted absolute executable, preceded by `CLAUDE_BECKON_STATE_DIR=<dir>` when install ran with the state dir
   overridden (`CLAUDE_BECKON_STATE_DIR` or `XDG_STATE_HOME`), which the app's launchd environment would not carry.
   The file is written through a hidden temp file (`.claude-beckon-*`) and a rename, so neither app loads a partial
   or temporary plugin. The script calls `status --json` as REQ-UI-6 says, and the hidden
   `menubar render` turns that JSON into the menu in Go, so the legend, order and text cleaning are status's and the
   menu is golden-tested on every OS. A failed or unreadable status prints a failure menu (`✖`, "Run doctor").
6. **Items run `focus --banner <banner key>`** (the ticket's AC and invariant 3), not `focus --key`: a live-session
   key contains the config dir's path (`/…/.claude-x:<pid>:<start>`), which can hold spaces and the user's name, while a
   banner key is `beckon.` + 12 hex digits; and `--banner` is exactly what a banner click runs. The executable path is
   accepted only without `"`, `\`, `|` or control characters (`ui.PluginSafe`); otherwise install refuses and render
   writes no clicks. Session text has `|` replaced by `¦`. Every line carries `emojize=false`; `symbolize=false` is
   added only when the plugin runs under SwiftBar (`SWIFTBAR=1` in its environment). Clicks are `shell=` (xbar's
   name; SwiftBar reads `bash` or `shell`), `terminal=false refresh=true`.
7. **Where:** SwiftBar's folder is its `PluginDirectory` preference (`/usr/bin/defaults read com.ameba.SwiftBar
   PluginDirectory`); xbar's is `~/Library/Application Support/xbar/plugins`. An app is installed when
   `/Applications/<App>.app` or `~/Applications/<App>.app` exists. `menubar install` picks `--app`, else the one
   installed; with both it asks for `--app`, with none it refuses (beckon never installs them).
8. **Install step (ADR-008):** the plugin is a registered step. `init` refreshes an installed plugin whose executable
   or text changed but never adds one (the plugin is optional, REQ-CL-10); `uninstall` removes beckon's file from
   both apps' folders (REQ-CL-9); `doctor` reports SwiftBar/xbar presence and the plugin as ok / warn (stale or
   foreign) / info (REQ-CL-8). A file of the same name without the marker is never overwritten or removed.

## Consequences
The binary gains one small module. The plugin costs two short process starts per refresh (≈ 17 ms measured on the
operator's Mac). An upgrade that moves the executable is repaired by the next `init`, and `doctor` warns until then.
The menu cannot show text containing `|` verbatim. Whether SwiftBar and xbar render and click it as designed is
checked only from their parsers' source (SwiftBar `MenuLineParameters.swift`: `bash ?? shell`; xbar
`pkg/plugins/item_params.go`: `shell`/`bash`, unknown parameters rejected), not live: neither app is installed on the
operator's Mac (D-T11-1).

## Alternatives considered
- **bubbletea / tcell:** a framework and its transitive modules for one screen whose model is already pure and
  tested.
- **Raw mode through x/sys/unix ioctls directly:** no new module, but per-OS termios code (TIOCGETA vs TCGETS) and a
  Windows console path to write and keep; x/term is that code, maintained.
- **A plugin script that parses JSON itself** (jq, python3, JXA): none is guaranteed on a stock Mac except JXA, which
  would duplicate the legend and the cleaning in JavaScript, untestable off macOS.
- **`exec claude-beckon menubar render` with no `status --json`:** one process fewer, but it departs from REQ-UI-6's
  wording for no visible gain.
- **`focus --key`:** puts path-derived text into the click parameters (above).
- **init installing the plugin whenever an app is present:** writes into another app's folder unasked.

## Revisit trigger
SwiftBar or xbar changes its parameter syntax or its plugin-folder setting; a live run (D-T11-1) shows a line
rendered or clicked wrongly; the Go floor moves (then x/term with x/sys); watch needs mouse input or a second screen.

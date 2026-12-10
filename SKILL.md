---
name: claude-beckon
description: "Set up, diagnose and read claude-beckon, the native notifications and click-to-focus for every Claude Code session: why a banner did not come or a click went nowhere, which sessions need the user, and installing or removing it"
inputs:
  - name: mode
    required: true
    description: "'doctor' (diagnose the install, the daemon, the notifier and the terminals), 'init' (install the hooks and the daemon service, backing up settings.json), 'status' (which sessions need the user, and what each is doing), 'uninstall' (remove what init installed)."
---

# claude-beckon

> **Claude Code specific.** This skill drives the `claude-beckon` binary, which watches every Claude Code session
> on this machine and posts a native notification when one needs the user, finishes, has waited too long or fails;
> clicking it focuses the session's terminal. It reads Claude Code's config dirs (`~/.claude`, `~/.claude-<name>`)
> and is otherwise repo-agnostic. The CLI is `claude-beckon`, on PATH.

A missing notification has several possible causes the user cannot see: the hooks are not in that config dir's
`settings.json`, the daemon is not running, macOS has not allowed terminal-notifier to post, the session is
headless (never notifies), or the turn was shorter than `notify.min_turn`. A click that goes nowhere is usually a
missing Automation permission or a terminal beckon can only activate, not focus. `doctor` shows the evidence for
each.

## Recommended procedure

1. **Always start with `claude-beckon doctor`.** Read it out loud: every line is `ok`, `warn`, `FAIL` or `info` with
   its evidence (paths, versions, the service label, the notifier's permission and alert style). It exits 1 when a
   check FAILs; `doctor --json` gives `{schema, checks, fixed}`, each of `checks` a `{check, status, evidence}`.
2. **`init` is the command that changes things.** Run `claude-beckon init --dry-run` first and show the user what
   it would do. `init` backs up each `settings.json` once (`settings.json.claude-beckon-backup`), adds only
   beckon's hook handlers, installs the daemon service (LaunchAgent `com.claude-beckon.daemon`, or the systemd user
   unit `claude-beckon.service`) and registers terminal-notifier with LaunchServices. On macOS it also posts one
   test banner for the terminal it runs in. It is idempotent.
3. **`doctor --fix` applies only the safe remedies:** it reinstalls missing hook handlers, registers
   terminal-notifier, and starts the daemon (restarting it when its heartbeat is stale; on Linux it leaves a daemon
   run by Homebrew's unit to `brew services`). It posts a test banner after registering, or when terminal-notifier
   was never allowed to post — tell the user first.
4. **Never edit `settings.json` by hand for beckon,** and never touch another program's hooks. `init` and
   `uninstall` touch only beckon's handlers.
5. **Ask before anything visible.** `notify --test`, `init` and `doctor --fix` can post a banner, and the first
   post or click may raise a macOS permission prompt; say so before running them.

## Command reference

```bash
claude-beckon doctor [--json] [--fix]
claude-beckon init [--dry-run] [--force] [--uninstall]
claude-beckon uninstall [--dry-run]
claude-beckon status [--json] [--all] [--line] [--ascii]
claude-beckon watch
claude-beckon focus (--banner KEY | --key KEY | --pid PID | NAME)
claude-beckon mute SESSION [--for 2h] | unmute SESSION | snooze SESSION [--for 30m]
claude-beckon notify --test [--kind blocked|done|error]
claude-beckon menubar install [--app swiftbar|xbar] | menubar uninstall
claude-beckon daemon run | start | stop | status [--json]
claude-beckon config path | edit | validate | dump
claude-beckon version [--json]
```

Exit codes: 0 success (including "nothing to do"), 1 operational failure, 2 usage error or a refused action (for
example a second daemon). `focus` always exits 0.

## Reading `status`

One row per live session, those that need the user first: `▲` blocked (a permission, a question, a plan), `✖`
error, `◆` done and not yet seen, `●` working, `◐` background (the turn is over but shells, subagents or
background tasks still run — **not** waiting for the user), `○` idle. `status --json` is
`{schema, source, sessions}`: `sessions` is the daemon's `state.json` session array, `source` is `daemon` or
`computed`. `status --all` adds headless and exited sessions. When the daemon is down, `status` computes the
state itself and says so under the table.

## Diagnosing the common complaints

| Complaint | What to check in `doctor` | Fix |
|---|---|---|
| "No notification at all" | `hooks <config dir>` rows; `daemon`; `notifier authorization` | `claude-beckon init` for missing hooks (or `doctor --fix`); `claude-beckon daemon start`; allow terminal-notifier in System Settings > Notifications |
| "No notification for one session" | is it headless (`status --all` lists it, under its parent session when that is shown)? a profile dir `init` did not find (a `~/.claude-<name>` dir counts only with a `.claude-as` marker, `sessions/` or `projects/`)? | headless sessions never notify; add the dir to `sources.config_dirs` (the daemon picks it up) and re-run `init` |
| "Finished turns don't notify" | `config dump`: `notify.turn_done`, `notify.min_turn` | turns shorter than `min_turn` (30 s) are skipped on purpose |
| "The click does nothing" | `focus automation`, `focus last`, `focus <terminal>` | allow terminal-notifier under System Settings > Privacy & Security > Automation; some terminals are app-level only (see docs/CAPABILITIES.md) |
| "Banners have no text" | `notifier previews` | set Show previews to Always for terminal-notifier |
| "Two daemons / service FAIL" | `daemon service` row: both `com.claude-beckon.daemon` and `homebrew.mxcl.claude-beckon` loaded | keep one: `brew services stop claude-beckon`, or `claude-beckon uninstall` then `brew services start claude-beckon` and `init` again |
| "Banners on Linux are not clickable" | `notifier` and `notifier fallback` rows (AppArmor) | add the local AppArmor override `doctor` prints |

## Configuration

TOML at `${XDG_CONFIG_HOME:-~/.config}/claude-beckon/config.toml`; every key is optional. `config dump` prints
the resolved configuration and `config validate` reports problems. The daemon applies every change without a
restart (a changed `[notifier]` switches the delivery adapter; new `sources.config_dirs` are listed at once); a
file with errors is refused and the last good configuration kept, which `doctor`'s `config reload` row reports.
Environment overrides (`CLAUDE_BECKON_CONFIG`, `CLAUDE_BECKON_CONFIG_DIRS`, `CLAUDE_BECKON_STATE_DIR`,
`CLAUDE_BECKON_NOTIFIER`, `CLAUDE_BECKON_NO_NOTIFY`) take effect when the daemon starts.

## Caveats

- beckon makes **no network requests**, and touches no Claude Code setting other than its own hooks.
- `uninstall` never restores the settings backup over the current file; it prints the `cp` line. It leaves the
  config and state dirs and prints the `rm -rf` lines.
- On Linux, run the daemon through `init`'s unit **or** `brew services`, not both (README, "Running the daemon").

## More

`README.md` for the overview and "What it touches", `docs/CAPABILITIES.md` for what a click reaches in each
terminal, `docs/claude-beckon-spec.md` for the specification.

Community project. Not affiliated with or endorsed by Anthropic.

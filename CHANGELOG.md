# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), with two extra sections for the first release — what
was verified on real machines and what is known not to be — and the project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.1.0] — 2026-12-16

Codex and Devin CLI support, and the live checks owed since 1.0.0. Every terminal and editor adapter but iTerm2 3.7's
`it2` path is now verified on a real Mac (`docs/CAPABILITIES.md`). Still owed: iTerm2 ≥ 3.7, the screen-lock leg of
presence, a click after sleep or reboot, `watch` over SSH and the GNOME check.

### Added

- **Codex and Devin CLI sessions** get beckon's states, banners and click-to-focus, with the same rule as Claude
  Code's: a banner when the agent asks for input, and when a turn ends with no background work left. `init`
  installs the hooks into `~/.codex/hooks.json` and `~/.config/devin/config.json`; Codex asks you to trust them
  once in `/hooks`. Background subagents and shells are counted from the agents' events and the process table,
  since neither agent reports them at the end of a turn.
- **`sources.agents`** chooses the agents beckon watches (default `["claude-code", "codex", "devin"]`).

### Fixed

- **Ghostty: looking at a session's pane now counts as presence.** Ghostty 1.4's AppleScript reports `frontmost` as
  false even when it is in front, so beckon never held a banner back or marked a session seen in Ghostty; beckon now
  asks Launch Services which app is in front.
- **Cursor installed as "Grok Build".** Homebrew's `cursor` cask now installs `/Applications/Grok Build.app` (same
  bundle id); beckon finds it there, so `doctor` and focus treat it as Cursor.

## [1.0.2] — 2026-12-14

One fix, checked by the test suite and the release and brew rehearsals. The live checks owed since 1.0.0 are still
owed, and `docs/CAPABILITIES.md` keeps those rows documented-only.

### Fixed

- **macOS, banner click from another Space:** clicking a banner now takes you to the session's iTerm2, Terminal.app
  or Ghostty window when it sits on another desktop or in full screen. Before, the click selected the pane but left
  you where you were. After its AppleScript selects the pane, `focus` now activates the terminal through `open -b`,
  which switches to that window's Space.

## [1.0.1] — 2026-12-11

Fixes from the capstone closure (CAP.3). They are checked by the test suite and the release and brew rehearsals
on clean macOS and Linux runners. The live checks still owed since 1.0.0 (other terminals and editors, iTerm2 3.7,
presence at the screen, a click after sleep, SwiftBar, `watch` over SSH, the GNOME check) were not run for this
release; `docs/CAPABILITIES.md` keeps those rows documented-only.

### Fixed

- **Linux, `daemon status`** reports the systemd user unit's state (active with its pid, installed but not active,
  not installed) instead of "launchd is macOS only".
- **Linux, `brew services`:** `init`, `doctor` and `daemon stop` now recognise Homebrew's
  `homebrew.claude-beckon.service` when it runs the daemon.
  - `init` and `doctor --fix` add no second service beside it, nor beside it when it is installed but stopped.
  - `doctor` reports it as healthy, warns when both services are present, and advises restarting the service that
    last ran the daemon (while it is installed) rather than running `init`.
  - `daemon stop` and doctor's restart name the `brew services` command instead.
- **macOS, both services loaded:** doctor's failure now names the fix (`brew services stop claude-beckon`).
- **A banner posted while the daemon was down** is adopted by the returning daemon instead of being posted a second
  time. terminal-notifier lists delivery times to the second, so a block that began earlier in the same second
  looked newer than its banner.

### Changed

- **The configuration reloads completely.** A change to `[notifier]` swaps the delivery adapter, a change to
  `sources.config_dirs` picks up the new Claude Code config dirs, and a change to `[focus]` updates the presence
  check, all without a daemon restart. The new adapter is checked, and so connected, at once. Environment overrides still apply at daemon start.
- **Release notes** come from this file's section for the version and pass the privacy check before publishing.
  GoReleaser's commit-subject changelog is off.

## [1.0.0] — 2026-12-10

First release.

### Added

- **The hook** (`claude-beckon hook`, run by Claude Code): spools each event in a few milliseconds — synchronous,
  a 50 ms deadline, always exit 0, no output — so a session is never slowed or broken by it.
- **The daemon** (`daemon run`): the single writer behind beckon. It folds hook events, Claude Code's session
  registry and `claude agents --json` into one state per live session — working, blocked, background, done, idle,
  error, exited — that knows about background shells, subagents and background tasks; replays the spool after a
  restart; reloads the configuration on change; and survives sleep and wake.
- **Notifications** through terminal-notifier on macOS (osascript as a fallback) and D-Bus on Linux (notify-send as
  a fallback): needs input (after a 2 s grace, with escalations), finished, failed and crashed; one banner per
  session, replaced in place; a digest when several need you at once; mute, unmute and snooze; held back while you
  are looking at that pane. Banner text comes from local data only.
- **Click-to-focus** (`focus`): the iTerm2 pane, the Terminal.app tab, the Ghostty, tmux, WezTerm or kitty pane, the
  Zed, VS Code or Cursor window, and a reusable attach tab for background sessions; the application where a pane
  cannot be reached.
- **Status views:** `status` (with `--json`, `--all`, `--line` for a claude-readout segment, `--ascii`), `watch` (a
  live full-screen view with keys to focus, attach, mute and snooze) and a SwiftBar/xbar menubar plugin.
- **`init` / `uninstall` / `doctor`:** hooks in every Claude Code config dir (claude-as profiles included), backed
  up once; the daemon as a LaunchAgent or a systemd user unit; the notifier's LaunchServices registration; a
  `doctor` report with evidence per check and `--fix` for the safe remedies.
- **Distribution:** archives for macOS and Linux (amd64, arm64) with checksums, the Homebrew formula with a
  `brew services` service, a checksum-verifying `install.sh`, and a `SKILL.md` for driving beckon from Claude
  Code.

### Verified

- On macOS 14.4 (Apple silicon) with real Claude Code sessions: banners within 3 s of a finished turn or a
  permission request; a press on the real banner landing on the exact iTerm2 3.6 pane (0.24 s) and Terminal.app
  tab (0.34–0.51 s), and on an attach tab for a background session (opened, then reused); `focus` raising the Zed
  window that has the session's project; the LaunchAgent starting the daemon at load and restarting it after a
  kill; sessions on claude-as profiles.
- On every change in CI: macOS and Linux test suites (golden traces of real hook sessions, policy, adapter shims,
  a fake `claude` through the real hook into a real daemon), the hook's latency gate, a no-network test, the D-Bus
  adapter and notify-send against a real session bus, a Windows build, and a release rehearsal that installs the
  snapshot's formula with `brew` on macOS and Linux runners.

### Known limitations

- **Documented only** — built and tested against stand-ins, not yet run on a real machine: focus in iTerm2 3.7
  (`it2`), Ghostty, tmux, WezTerm, kitty, VS Code, Cursor and Warp; a click after sleep or a restart; a claude-as
  profile's background session; the menubar plugin inside SwiftBar or xbar; presence with someone at the screen.
  `docs/CAPABILITIES.md` lists each with what is owed.
- **Linux is tier-2:** CI-tested; the per-release check on a GNOME desktop is still owed for 1.0.0. On Ubuntu
  26.04, AppArmor keeps banners posted while the daemon is down from being clickable unless the override `doctor`
  prints is added.
- **On Linux, `init` cannot see Homebrew's systemd unit:** run the daemon through one of them (README).
- **Windows:** built, not published; `status` only.

[Unreleased]: https://github.com/SteveVitali/claude-beckon/compare/v1.1.0...HEAD
[1.1.0]: https://github.com/SteveVitali/claude-beckon/compare/v1.0.2...v1.1.0
[1.0.2]: https://github.com/SteveVitali/claude-beckon/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/SteveVitali/claude-beckon/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/SteveVitali/claude-beckon/releases/tag/v1.0.0

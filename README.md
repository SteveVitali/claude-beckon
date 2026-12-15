# claude-beckon

[![CI](https://github.com/SteveVitali/claude-beckon/actions/workflows/ci.yml/badge.svg)](https://github.com/SteveVitali/claude-beckon/actions/workflows/ci.yml)

Native notifications for every Claude Code session you have running — **when it needs you, finishes, has waited
too long or fails** — and a click on the banner takes you to the exact pane it runs in. `claude-beckon status`
shows every session's true state at a glance:

```
▲  infra    [work]  blocked: permission · rm -rf build    45s    Terminal ttys004
✖  nightly          error: rate_limit                     12m    bg 5d705e9a
◆  docs             finished · 5h02m                      5m     Zed
●  api      [work]  working · Bash: make test · 2 agents  1m     iTerm2 w1t2p0
◐  build    [work]  1 shell running                       4h51m  iTerm2 w1t0p13
○  notes            idle                                  3h00m  iTerm2 w0t1p0
```

Claude Code's own indicators cannot tell a session that is idle from one whose turn ended with a background build
still running: both show the same tab glyph. beckon keeps its own state model, fed by Claude Code's hooks and its
session registry, that knows about shells, subagents and background tasks — so a session whose build is still
running reads `background`, never "waiting for you", and a second banner tells you when all of it is done. It handles
many sessions at once: one banner per session, replaced rather than stacked; a digest when several need you at
once; escalation for a question left unanswered; mute and snooze; interactive, background (`claude --bg`) and
[claude-as](https://github.com/SteveVitali/claude-as) profile sessions alike.

It watches [Codex](https://github.com/openai/codex) and Devin CLI sessions too, with the same rule: a banner when
the agent asks for input, and when a turn ends with no background work left ([Agents](#agents)).

A single static Go binary: a small resident daemon, a hook that spools each event in a few milliseconds, and no
network access, ever.

## Install

**Homebrew** (macOS and Linux):

```bash
brew install SteveVitali/tap/claude-beckon
```

On macOS this also installs [terminal-notifier](https://github.com/julienXX/terminal-notifier), which posts the
clickable banners. If Homebrew ever reports the tap as untrusted, `brew trust SteveVitali/tap` allows it.

**curl** (macOS and Linux; downloads the release archive and verifies its checksum before installing):

```bash
curl -fsSL https://raw.githubusercontent.com/SteveVitali/claude-beckon/main/install.sh | sh
```

It installs to `~/.local/bin` and changes nothing else. Pass options through the pipe with `sh -s --`:
`| sh -s -- --dry-run` prints the plan, `--prefix ~/bin` picks the directory, `--version v1.0.0` a release. On
macOS install terminal-notifier yourself (`brew install terminal-notifier`); without it banners come from
`osascript` and a click does not take you anywhere.

**Go:**

```bash
go install github.com/SteveVitali/claude-beckon/cmd/claude-beckon@latest
```

A `go install` build reports its version as `dev`: the release build stamps the version, commit and date.

Windows builds are made but not published. On Windows `status`, `watch`, `config`, `doctor` and `version` run;
`init`, `uninstall`, the daemon, `notify`, `mute`, `unmute`, `snooze` and `menubar` refuse with exit 2, the hook
and `focus` do nothing and exit 0, and `doctor` warns that there is no daemon service there.

## Quick start

```bash
claude-beckon init --dry-run   # what init would change, changing nothing
claude-beckon init             # hooks in every Claude Code config dir, the daemon service, the notifier
claude-beckon doctor           # every part of the install, with its evidence
claude-beckon notify --test    # a sample banner: clicking it runs the real focus path
claude-beckon status           # every live session's state
```

`init` finds every Claude Code config dir (`$CLAUDE_CONFIG_DIR`, and `~/.claude` when it exists; every
`<dir>-<name>` profile beside them, such as claude-as makes, that holds a `.claude-as` marker, `sessions/` or
`projects/`; the dirs in `sources.config_dirs`), backs each `settings.json` up once and adds beckon's hook handlers — nothing else in the
file changes. On macOS it installs the daemon as a LaunchAgent, registers terminal-notifier with LaunchServices
and posts one test banner for the terminal you run it in; on Linux it installs the daemon as a systemd user unit. The first banner makes macOS ask whether terminal-notifier may post notifications,
and the first click on a terminal's banner asks for Automation permission for that terminal: allow both.

### Running the daemon: `init` or `brew services`, not both

The daemon runs once per user. There are two ways to start it at login:

- **`claude-beckon init`** installs its own service: the LaunchAgent `com.claude-beckon.daemon` on macOS, the
  systemd user unit `claude-beckon.service` on Linux. This is the way for every install method.
- **`brew services start claude-beckon`** runs it as Homebrew's service instead (`homebrew.mxcl.claude-beckon` on
  macOS). You still run `claude-beckon init` once, for the hooks. On macOS, start Homebrew's service **before**
  `init`: `init` then sees it and installs no LaunchAgent of its own. If `init` has already installed its
  LaunchAgent, keep that one: with both loaded, `doctor` FAILs and the second daemon is refused and retried every
  10 s until `brew services stop claude-beckon`.

**On Linux, use one or the other — `init`'s unit is the one to use.** While Homebrew's systemd unit
(`homebrew.claude-beckon.service`) runs the daemon, `init` sees it and installs no `claude-beckon.service` of its
own, `doctor` reports it, and `daemon stop` tells you to stop it with `brew services stop claude-beckon`. With
`brew services start` after `init`, Homebrew's unit is refused on the daemon lock and restarted on failure until
systemd's start limit stops it, and `doctor` reports `claude-beckon.service` running the daemon. Only one daemon
ever runs. To switch to Homebrew's: `systemctl --user disable --now claude-beckon.service`, then `brew services
start claude-beckon`.

## Commands

| Command | What it does |
|---|---|
| `init` | install the hooks, the daemon service and the notifier bootstrap. Idempotent; `--dry-run`, `--force`, `--uninstall` |
| `uninstall` | remove exactly what `init` installed (alias of `init --uninstall`) |
| `doctor` | check everything, each line `ok`, `warn`, `FAIL` or `info` with its evidence; exits 1 on a FAIL. `--json`, `--fix` (the safe remedies only) |
| `status` | one row per live session, those that need you first. `--json`, `--all`, `--line`, `--ascii` |
| `watch` | `status` as a live full-screen view: `enter` goes to a session, `a` attaches to a background one, `m` mutes it for an hour, `s` snoozes it, `/` filters, `q` quits |
| `focus` | bring you to a session's terminal (`--banner`, `--key`, `--pid` or its name); what a banner click runs |
| `mute` / `unmute` / `snooze` | silence a session (`mute --for 2h`), resume it, or silence it until its state next changes (`snooze --for 30m` caps it) |
| `notify --test` | post a sample banner (`--kind blocked\|done\|error`) whose click runs the real focus path |
| `menubar install \| uninstall` | the SwiftBar/xbar plugin |
| `daemon run \| start \| stop \| status` | `run` is what the service invokes |
| `config path \| edit \| validate \| dump` | where the config is read from, edit it, check it, print it resolved |
| `version`, `completion` | version, commit and build date (`--json`); shell completions |

Global flags: `--config <file>`, `--no-color`. Exit codes: 0 success (including "nothing to do"), 1 operational
failure, 2 usage error or a refused action. The hook and `focus` always exit 0.

The states, in the order `status` sorts them:

| | | |
|---|---|---|
| `▲` `!` blocked | waiting for you: a permission, a question, a plan to approve | banner after a 2 s grace, then escalations |
| `✖` `x` error | the turn failed (an API error such as a rate limit) or the session crashed | banner |
| `◆` `*` done | finished, and you have not looked yet | banner (turns of 30 s or more) |
| `●` `>` working | a turn is running | — |
| `◐` `~` background | the turn is over but shells, subagents or background tasks still run | a banner when the turn ends (`notify.background_stop`), and `done` when the work finishes |
| `○` `.` idle | nothing running, nothing to see | — |
| `∙` `-` exited | the session ended (`status --all`) | — |

Headless (`claude -p`, SDK) sessions never post; `status --all` lists them. A banner is skipped while you are looking at that very pane,
and a `done` banner is taken away when you go to the session.

## Status line, watch and menubar

**claude-readout segment.** [claude-readout](https://github.com/SteveVitali/claude-readout) can show
`beckon 2▲ 1◆ 5● 3◐` in Claude Code's status line: `status --line` prints it from the daemon's state within
10 ms, and prints nothing when no session needs you (`status.line_when_idle` sets other text). Add a
`custom` segment to `~/.config/claude-readout/config.toml`. A file with any `[[segment]]` rows replaces
claude-readout's default list, so put it in your full list (`claude-readout config dump` prints the one in use):

```toml
[[segment]]
kind = "custom"
zone = "R"
rank = 90
command = "claude-beckon status --line"
timeout_ms = 50
cache_ttl_s = 5
```

**watch** is a full-screen `status` that redraws within a second of any change. It needs no notifier, so it is
meant to work over SSH too (not yet tried over a real SSH connection).

**Menubar.** With [SwiftBar](https://github.com/swiftbar/SwiftBar) or [xbar](https://xbarapp.com) installed,
`claude-beckon menubar install` adds a plugin that shows the counts in the menu bar and lists every session;
clicking one goes to it. beckon never installs SwiftBar or xbar itself.

## Configuration

Every key is optional: with no file, the defaults apply. `claude-beckon config edit` opens
`${XDG_CONFIG_HOME:-~/.config}/claude-beckon/config.toml` (or the `--config` / `CLAUDE_BECKON_CONFIG` file),
writing a commented starter file first if there is none; `config dump` prints every key with its value;
`config validate` reports problems by file and key. The daemon applies every change without a restart: `[notify]`
and the poll intervals at once, a changed `[notifier]` by switching its delivery adapter, `sources.config_dirs` by
listing the new dirs, and `[focus]` for its presence check (an invalid file keeps the last good configuration, and
`doctor` says why). A banner already showing is replaced or removed through the new adapter where it can reach it (osascript cannot
remove banners, so after a switch to it the old ones stay until macOS clears them). `[status]` and `[focus]` are
read by each `status` and `focus` run. Environment overrides take effect when the daemon starts.

```toml
[notify]
turn_done = true                # a banner when a turn of min_turn or more finishes
min_turn = "30s"
background_stop = "always"      # always | after_grace | never: a turn that ends with work still running
escalate = ["10m", "30m", "2h"] # re-post a blocked session's banner after these waits
snippet = true                  # the last assistant message, first 140 characters, in the banner

[notifier]
macos = "terminal-notifier"     # or osascript (no click actions)
linux = "dbus"                  # or notify-send

[focus]
attach_terminal = "auto"        # auto | iterm2 | terminal | ghostty | wezterm | kitty: where attach tabs open

[sources]
agents = ["claude-code", "codex", "devin"]   # the agents beckon watches
config_dirs = []                # extra Claude Code config dirs; ~/.claude and its profiles are found anyway
```

`config dump` also lists the keys this example leaves out (grace periods, the storm threshold, sounds, poll
intervals and more).

Precedence, lowest to highest: built-in defaults → the config file → the environment (`CLAUDE_BECKON_CONFIG`,
`CLAUDE_BECKON_CONFIG_DIRS`, `CLAUDE_BECKON_STATE_DIR`, `CLAUDE_BECKON_NOTIFIER`, `CLAUDE_BECKON_NO_NOTIFY`) →
flags. `CLAUDE_BECKON_CONFIG_DIRS` is `:`-separated and replaces `sources.config_dirs`; `CLAUDE_BECKON_NO_NOTIFY`,
set to anything but a false value, stops all posting.

## Agents

`init` installs beckon's hooks into every agent it finds, and `sources.agents` (default all three) chooses which
ones beckon watches.

| Agent | Hooks | Background work it knows about | Notes |
|---|---|---|---|
| Claude Code | every config dir's `settings.json` | shells, subagents and background tasks, from Claude Code itself | interactive, `claude --bg` and claude-as profile sessions |
| Codex | `$CODEX_HOME/hooks.json` (`~/.codex`) | subagents, exactly; background shells, from the process table | Codex runs a new hook only after you trust it: open `/hooks` in Codex once after `init` (`doctor` warns until it does) |
| Devin CLI | `hooks` in `~/.config/devin/config.json`, next to your own | background subagents (inferred from `run_subagent`); background shells, from the process table | Devin also runs Claude Code's hooks; beckon ignores those runs, so a Devin session is never counted twice |

Codex and Devin sessions are titled `[codex] <dir>` and `[devin] <dir>`; a click focuses their pane like any
other session's. Neither agent reports, at the end of a turn, what is still running, so beckon counts it itself.
For Devin, a background subagent's finish is inferred from the extra turn it triggers; if that ever miscounts, the
"finished" banner arrives 10 minutes late, never not at all. A command detached from the agent (`nohup … &`) is
invisible to beckon, as it is for Claude Code. [ADR-034](docs/adr/ADR-034-codex-and-devin-adapters.md) has the
details.

## Platforms and terminals

**macOS 14 and later** (Apple silicon and Intel) is first-class: every adapter and launchd, verified on macOS
14.4, with CI on Apple silicon runners for every change (Intel binaries are cross-compiled; a release is
installed on an Intel runner too).
**Linux is tier-2**: banners through the desktop's D-Bus notification server (with `notify-send` as the fallback),
a systemd user service, focus through tmux, WezTerm and kitty panes and no window raising. It is CI-tested against
a real D-Bus daemon and libnotify; a check on a GNOME desktop is still owed for this release.

What a click reaches depends on the terminal. Each row says whether it has been verified on a real Mac or is
documented only — the mechanism comes from the terminal's documentation and has not been run there yet;
[docs/CAPABILITIES.md](docs/CAPABILITIES.md) has the details and the evidence.

| Terminal | A click reaches | Status |
|---|---|---|
| iTerm2 3.6 | the pane | verified |
| iTerm2 3.7+ | the pane, via `it2` | documented only |
| Terminal.app | the tab | verified |
| Zed | the window with the session's project | verified |
| background sessions (`claude --bg`) | a tab attached to the session in iTerm2 or Terminal.app, reused on the next click (`focus.attach_terminal` set to Ghostty, WezTerm or kitty: that app only, not a tab) | verified (iTerm2, Terminal.app) |
| Ghostty 1.4+ | the pane (older Ghostty: the app) | documented only |
| tmux, inside iTerm2, Terminal.app or Ghostty | the pane, in the terminal showing it | documented only |
| WezTerm, kitty | the pane (kitty needs `allow_remote_control` and `listen_on`; `doctor` prints the lines) | documented only |
| VS Code, Cursor | the window with the session's project | documented only |
| Warp, any other terminal | the application | documented only (Warp); the fallback for the rest |
| Linux: tmux, WezTerm, kitty | the pane, without raising the window | CI only |

Not yet verified on a real Mac either: a click after the Mac slept or restarted, a claude-as profile's background
session, the SwiftBar/xbar menubar inside the app, and presence with someone at the screen (a banner held back
while you look at that pane, a lock screen) — each is built and tested against stand-ins.

## What it touches

No network access at runtime, ever — a test fails if the binary links an HTTP, RPC, mail or TLS client package,
or if any of beckon's own packages imports `net`. No telemetry, no analytics, no update check. No Claude Code setting other than its hooks is touched.

**Writes:**

- beckon's hook handlers in each Claude Code config dir's `settings.json` — `init` and `doctor --fix` only, the
  real file behind any symlink, backed up once to `settings.json.claude-beckon-backup` beside it; every other key and every other
  program's handler is left as it was;
- beckon's hook handlers in Codex's `$CODEX_HOME/hooks.json` (`~/.codex`) and under `hooks` in Devin's
  `~/.config/devin/config.json`, when those dirs exist and `sources.agents` names the agent — the same rules: backed
  up once beside the file, nothing else touched;
- the daemon service: the LaunchAgent `~/Library/LaunchAgents/com.claude-beckon.daemon.plist` (macOS) or the
  systemd user unit `${XDG_CONFIG_HOME:-~/.config}/systemd/user/claude-beckon.service` (Linux). With
  `brew services`, Homebrew writes its own (`homebrew.mxcl.claude-beckon`, `homebrew.claude-beckon.service`) and
  logs to `$(brew --prefix)/var/log/claude-beckon.log`; `init` and `doctor --fix` rewrite `init`'s own;
- the state dir `${XDG_STATE_HOME:-~/.local/state}/claude-beckon/`: `state.json`, `mutes.json`, `spool/` (the
  hook's events and the CLI's commands to the daemon; unreadable files set aside in `spool/bad/`), `heartbeat`, `daemon.lock`, `events.log` (and
  `events.log.1`), `focus.json`, `daemon.log` (the LaunchAgent's output), and on Linux `dbus-ids.json`;
- the config dir `${XDG_CONFIG_HOME:-~/.config}/claude-beckon/` — only when you run `config edit`;
- the menubar plugin `claude-beckon.5s.sh` in SwiftBar's or xbar's plugin folder — `menubar install`, and `init`
  brings an installed one up to date;
- the LaunchServices registration of terminal-notifier's app bundle (`init`, `doctor --fix`), never the bundle
  itself;
- the banners themselves, through the notifier.

**Runs:**

- to post: `terminal-notifier`, or `osascript` without it (macOS); the session bus's notification server, or
  `notify-send` (Linux);
- to manage the service: `launchctl` (macOS), `systemctl --user` (Linux); `lsregister` to register the notifier;
- to read the background shells of a Codex or Devin session: `ps`, once per poll, and only while such a session's turn
  has just ended or has work running;
- to focus a session: `osascript` (iTerm2, Terminal.app, Ghostty), `it2`, `tmux`, `wezterm`, `kitten`, `zed`,
  `code`, `cursor`, `open`, and `claude attach` or `claude-as` for a background session;
- to know where you are: `ioreg` (screen lock and idle time), `lsappinfo` (the frontmost app), `ps` (the process
  table), and the terminal's own current-pane query (`osascript`, `tmux list-clients`, `wezterm cli list-clients`,
  `kitten @ ls`);
- to list sessions: `claude agents --json`;
- `plutil` (the terminals' versions and iTerm2's preferences), `defaults` (SwiftBar's plugin folder);
- `config edit` runs `$VISUAL` or `$EDITOR` (else `nano`, `vim` or `vi`).

**Reads:**

- the hook payloads Claude Code hands each hook on stdin;
- each config dir's session registry `<config dir>/sessions/*.json`, and `claude agents --json`;
- the process table: each session's process, tty and parents;
- the config file, `settings.json` (to check beckon's hooks) and, for `doctor`, Claude Code's managed settings,
  `.claude.json` and the terminals' versions and preferences; on Linux `/proc/self/cgroup` and the AppArmor profile of `notify-send`.

## Caveats

- **Claude Code's own notifications stay on.** beckon does not turn them off; `doctor` lists the other
  notification sources on the machine (Claude Code's built-in channel, iTerm2's Claude Code integration, iTerm2
  escape-sequence alerts) so you can decide.
- **iTerm2 3.7 has its own session status and notifications.** beckon coexists with them; with both on, you may
  get two banners for one event. See [Alternatives](#alternatives).
- **macOS asks first.** Notification permission for terminal-notifier, and Automation permission from
  terminal-notifier to each terminal it focuses. Until a permission is granted the banner still posts but a click
  does nothing; `notify --test` triggers both prompts while you are watching.
- **The session registry is not a supported Claude Code interface.** beckon parses it tolerantly and degrades
  when it changes; `doctor` reports what it could not read.
- **While the daemon is down,** a permission request or a finished turn still gets its banner: the hook starts a
  short-lived poster for it (no grace, digest or escalation), and `status` computes the state from the spool.
  Nothing spooled is lost: the daemon replays it on start.
- **On Ubuntu 26.04,** AppArmor's `notify-send` profile hides the click actions, so banners posted while the
  daemon is down are not clickable; `doctor` prints the local override that lifts it. The daemon's own banners are
  unaffected.

## Alternatives

Worth knowing about, and for some setups they are enough:

- **iTerm2 3.7** has first-party Claude Code status: a status dot and subtitle on each tab, a Cockpit across all
  windows, per-status notifications whose click reveals the session, and an optional Claude Code integration that
  installs hooks of its own. If you work in iTerm2 only, try it first. beckon differs in its state model (a
  session whose background build is still running is never "waiting for you"), in covering every terminal plus
  background and headless sessions, and in policy for many sessions (one banner per session, digests, escalation,
  mute).
- **Hook scripts.** Many small projects wire Claude Code's `Stop` and `Notification` hooks to a macOS banner, often
  with click-to-focus by tty for iTerm2 and Terminal.app — for example
  [claude-terminal-focus](https://github.com/syymza/claude-terminal-focus),
  [claude-code-notify](https://github.com/filiphric/claude-code-notify) and
  [claude-ping](https://github.com/prabhavagrawal7/claude-ping). For one or two sessions in one terminal they are
  simpler than a daemon.
- **Claude Code's built-in notifications** (`preferredNotifChannel`): nothing to install, but they reach only
  iTerm2, Ghostty and kitty, and a finished turn is announced about a minute later, only if you have not typed
  since.

## Uninstall

```bash
claude-beckon uninstall          # = init --uninstall
```

It removes beckon's handlers from every `settings.json` (every other key stays as it is), stops and removes the
daemon service `init` installed (Homebrew's is left to `brew services stop`) and the menubar plugin, and takes beckon's banners away. It never restores the backup over your
current file — it prints the `cp` line instead — and it leaves the config and state dirs, printing the `rm -rf`
lines that remove them. Then remove the binary:

```bash
brew services stop claude-beckon; brew uninstall claude-beckon   # a Homebrew install
rm ~/.local/bin/claude-beckon                                    # an install.sh install
```

## Using as an Agent Skill

The repo doubles as a skill directory ([`SKILL.md`](SKILL.md)), so Claude Code can drive `doctor`, `init` and
`status` for you:

```bash
ln -s /path/to/claude-beckon ~/.claude/skills/claude-beckon
```

Then *"why didn't I get a notification?"* or *"set up claude-beckon"* in any conversation.

## Development

```bash
go test -race ./...
go vet ./...
gofmt -l .
scripts/release-check.sh   # a GoReleaser snapshot and the checks a release depends on
```

CI runs on macOS and Linux (blocking: unit, golden traces, shims, integration, the hook's latency gate, the
no-network test), builds Windows, runs shellcheck, rehearses the release, and installs the snapshot's formula with
`brew` on clean macOS and Linux runners: `brew services start`, exactly one daemon, `doctor` with no FAIL (on
Linux, `notifier` excepted: the runner has no desktop notification server). [RELEASING.md](RELEASING.md) is the release process; [docs/CAPABILITIES.md](docs/CAPABILITIES.md)
the terminal matrix; [docs/claude-beckon-spec.md](docs/claude-beckon-spec.md) the specification.

## Related

Part of a family of Claude Code tools: [claude-readout](https://github.com/SteveVitali/claude-readout) (a
terminal-aware status line), [claude-hibernate](https://github.com/SteveVitali/claude-hibernate) (hibernate and
wake sessions across reboots) and [claude-as](https://github.com/SteveVitali/claude-as) (several accounts on one
machine).

Community project. Not affiliated with or endorsed by Anthropic. "Claude" is Anthropic's trademark.

## License

[MIT](LICENSE)

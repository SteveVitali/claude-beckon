# v1.1.0 live checks (owed rows D-V101-1…15)

Recorded 2026-12-16T02:31:49Z (`date -u`) by the operator's coding agent (devin-cli/claude-opus-5-5/high) on the operator's Mac (macOS 14.4, Apple silicon), with a release-candidate build of `main` (1.1.0-rc1…rc3: ee61a9f, then PR #32's fixes) running against a sandbox state dir (`XDG_STATE_HOME`/`XDG_CONFIG_HOME` under `/private/tmp/beckon-rc`) and a sandbox daemon, never the operator's live install. Except where a check says otherwise, a session is a stand-in: a shell in the terminal under test runs beckon's real hook (`SessionStart`, a turn) and then stays alive as the session process. It is captured exactly as a Claude Code session in that terminal would be (environment, tty, GUI ancestry); what is under test is focus and presence. Test apps were installed with Homebrew for these checks and uninstalled afterwards (operator consent). The operator chose to skip the lock-screen leg, the SSH check, the click after sleep and after reboot, and the iTerm2 3.7 upgrade; the GNOME check needs a Linux desktop. Those are carried as D-V110-1…6.

## D-V101-11 claude-as background attach — 2026-12-15T23:09:20Z
- RC build 1.1.0-rc1 (ee61a9f), sandbox state dir. Job: `claude-as episteme-2 --bg --model haiku` (e6ff49c8), key …episteme-2:7064:1797376044.
- First `focus --key`: "opened an attach tab in iterm2 on /dev/ttys025", 1272 ms; the tab's process `claude attach e6ff49c8` carries CLAUDE_AS_PROFILE=episteme-2, CLAUDE_CONFIG_DIR=~/.claude-episteme-2 (claude-as exec'd claude).
- Second `focus --key`: "attach client pid 30656 on /dev/ttys025; iTerm2 selected session", 1129 ms; still one attach client.
- Observation: an earlier first attempt (job 5b7a094d) hit "osascript did not answer within 5s (-1712)" creating the tab in the full-screen window; by hand the same script took 1.8 s and every later run passed. Not reproduced.
## D-V101-4 tmux — 2026-12-15T23:10:53Z
- tmux 3.8a (`-L beckonlive`), iTerm2 3.6.5. Stand-in session in pane %1 (window `back`, not current; another pane active there); client attached in an iTerm2 tab on /dev/ttys029; my own tab in front.
- With a client: "tmux client on /dev/ttys029 switched to pane %1; iTerm2 selected session on /dev/ttys029", **1203 ms**; tmux shows %1 active in the now-current window, and iTerm2's current session is the client's tty.
- §15.2: `switch-client -c <tty> -t %1` **alone** (no select-window/select-pane) made window `back` current and %1 its active pane, on tmux 3.8a. beckon still runs the selects in the same call (ADR-022).
- No client (`detach-client`): "no tmux client attached: attaching to session $0; opened an attach tab in iterm2 on /dev/ttys029", **443 ms**; the new client shows live:back %1.
- Edge seen: closing the client's iTerm2 tab left a stale tmux client for a few seconds; a click then found the client but no iTerm2 session on its tty and activated iTerm2 (app level). The next click after tmux dropped it opened the attach tab.
## D-V101-3 Ghostty — 2026-12-15T23:31:51Z
- Ghostty 1.4.0 (brew cask). First AppleScript call raised the Automation prompt (iTerm2 → Ghostty); the operator allowed it; `doctor`: `focus automation ghostty` ok, `focus ghostty` info (1.4.0, by tty).
- Stand-in session in a Ghostty tab (`TERM_PROGRAM=ghostty`, tty /dev/ttys017); iTerm2 in front: `focus --key` → "Ghostty focused the terminal on /dev/ttys017; activated com.mitchellh.ghostty", **655 ms**, frontmost became Ghostty.
- Second Ghostty tab opened in front (Cmd-T): `focus --key` → **516 ms**; Ghostty's front window's selected tab is the session's (`session.sh`).
## D-V101-5 WezTerm — 2026-12-16T00:32:58Z
- WezTerm 20240203-110809-5046fc22 (cask), launched as an app (`open -na … start -- session.sh`). Session in pane 0 (WEZTERM_PANE=0, TERM_PROGRAM=WezTerm); pane 1 split and made active; iTerm2 in front.
- `focus --key` → "wezterm activated pane 0; activated com.github.wez.wezterm", **337 ms**. Before: pane 1 active; after: pane 0 active; frontmost became WezTerm (§15.2: `activate-pane` plus app activation brings the window forward).
- A first try at 693 ms ended with Chrome in front: the operator was then using Chrome, which took focus back. It was re-run with the operator hands-off.
- Caveat seen: `wezterm cli` without `--no-auto-start` starts a second mux server whose pane ids collide with the GUI's; beckon always passes `--no-auto-start`.
## D-V101-6 kitty — 2026-12-16T00:34:13Z
- kitty 0.51.1 (cask); no kitty.conf. Without remote control: stand-in session in a kitty window (no KITTY_LISTEN_ON) → "kitty has no remote-control socket …; activated net.kovidgoyal.kitty", **184 ms**, app level; `doctor` `focus kitty` prints the two lines (`allow_remote_control socket-only`, `listen_on unix:/tmp/kitty`).
- With `-o allow_remote_control=socket-only --listen-on unix:/tmp/kitty-beckon`: session in window 1, window 2 launched and active, iTerm2 in front → "kitty focused window 1; activated net.kovidgoyal.kitty", **143 ms**; after: window 1 active and focused, kitty frontmost. (A first run with a second kitty instance open activated the other instance; instances are told apart only by bundle id.)
## D-V101-7 VS Code — 2026-12-16T02:04:08Z
- VS Code (cask), stand-in session in the integrated terminal of the proj-vscode window, started by a folder-open task (TERM_PROGRAM=vscode, __CFBundleIdentifier=com.microsoft.VSCode). A second window (proj-other) was open; iTerm2 in front.
- `focus --key` → "vscode opened /private/tmp/beckon-rc/proj-vscode", **1198 ms**; frontmost became com.microsoft.VSCode; the operator saw the proj-vscode window come forward, with no duplicate window.
- Earlier tries at 1149 and 1522 ms also ran `code`, but the operator was using another app at the time, so frontmost could not be read.
## D-V101-8 Cursor — 2026-12-16T02:04:08Z
- Homebrew's `cursor` cask now installs **Grok Build.app** (same bundle id com.todesktop.230313mzl4w4u92, CLI `/opt/homebrew/bin/cursor`). beckon's install paths only knew `/Applications/Cursor.app`; that was fixed on the live-fixes branch (CursorApps, hostApps).
- Stand-in session in Cursor's integrated terminal (TERM_PROGRAM=vscode, __CFBundleIdentifier=com.todesktop.230313mzl4w4u92 → told apart from VS Code); `focus --key` → "cursor opened /private/tmp/beckon-rc/proj-cursor" (runs `cursor`, not `code`), **1159 ms**; frontmost became Cursor; the operator saw the proj-cursor window come forward, with no duplicate.
## D-V101-9 Warp — 2026-12-16T02:07:49Z
- Warp (cask; the operator signed in first, since Warp takes no commands before that). Stand-in session typed into a Warp window: identity TERM_PROGRAM=WarpTerminal, __CFBundleIdentifier=dev.warp.Warp-Stable.
- iTerm2 in front, `focus --key` → "activated dev.warp.Warp-Stable" (app level, as designed), **295 ms**; frontmost became Warp, with the operator watching. An earlier try at 1020 ms ended with Chrome in front, while the operator was using it.
## D-V101-12 menubar (SwiftBar) — 2026-12-16T02:12:09Z
- SwiftBar (cask), plugin folder set to a scratch dir. `menubar install` wrote `claude-beckon.5s.sh`; `doctor` showed `menubar app` and `menubar plugin (SwiftBar)` ok; SwiftBar's log shows the plugin running.
- SwiftBar quit once after its first-run setup; after a relaunch the operator saw the counts in the menu bar, opened the menu and clicked a live session, and reported its pane came forward. **But** neither focus.json nor the daemon's events.log recorded the click (SwiftBar's log shows the mouse action at 02:11:43Z): the item's command did not run. Investigated below.
- focus.json last: at 2026-12-15T19:00:56.348736Z · iterm2 pane 229 ms
- `menubar uninstall` removed the file; doctor then reported the plugin not installed.
- Retest with a watcher: the operator's menu clicks did run. The daemon's events.log has `seen` commands at 02:13:43Z (beckon.d27e05995043) and 02:13:52Z (beckon.24b6b57121a6), and focus.json last = `--banner beckon.24b6b57121a6` → "opened an attach tab in iterm2 on /dev/ttys030", 489 ms. That row was a `claude --bg` session, so a new attach tab is the designed behaviour (REQ-D-4/D-9); the operator noticed "sometimes it opens a fresh iTerm session", which is these background rows. The first report (02:11:43Z) recorded nothing, most likely a click on a row that was already in front, or a missed click.
## D-V101-2 presence — 2026-12-16T02:16:13Z (operator at the screen, nudging the mouse; HID idle 19.5 s and 41.2 s, under 60 s)
- (A) The session's iTerm2 tab in front: turn → `done` (02:15:36) → `idle/seen` at 02:15:37, before confirmation; **no banner posted**.
- (B1) My own tab in front: turn → `done` → quiescent → **post** at 02:15:48.
- (B2) I selected the session's tab: `done → idle/seen` and **remove seen** at 02:15:58, within 10 s (REQ-D-7, REQ-D-19).
## D-V101-3 Ghostty presence (with PR #32's fix) — 2026-12-16T02:25:15Z
- Ghostty frontmost (System Events), operator active (HID idle 16.6 s): turn in the Ghostty session → `done` → quiescent → **suppress** at 02:25:05. Before the fix the same setup posted (Ghostty's own `frontmost` read false).

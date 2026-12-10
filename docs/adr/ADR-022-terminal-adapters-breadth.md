# ADR-022: Ghostty, tmux, WezTerm, kitty and editor adapters; their presence inputs

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T10
- **Requirement ids:** REQ-D-3, REQ-D-13, REQ-D-14, REQ-D-15, REQ-D-16, REQ-TS-7; implements T9's presence interface
  (REQ-D-18, REQ-D-20) for these terminals
- **Spec:** §7 (focus table), §15.2; notes 04 F2, 16, 17, 18; contract `docs/tickets/11_T10__terminal-adapters-breadth.md`

## Context
T8 shipped iTerm2, Terminal.app, background attach and the GUI-ancestor fallback (ADR-018); T9 the presence interface
(ADR-021). T10 adds the rest of the §7 table. Of those terminals only Zed is installed on the operator's Mac, so the
tmux, Ghostty, WezTerm, kitty, VS Code, Cursor and Warp paths are built from their documentation and verified by shim
tests only (DEFERRALS D-T10-1…7). Constraints: no cgo, no new dependencies, every program by absolute path with
session data only in argv (REQ-AR-12, REQ-C-7), no network at runtime (REQ-F-4), no Automation prompt where a
prompt-free way exists.

## Decision
1. **Which adapter.** `TerminalOf` checks `TMUX`/`TMUX_PANE` first (a tmux pane is tmux's whichever terminal shows
   it), then a terminal that sets its own `TERM_PROGRAM` (ghostty, WezTerm, zed, vscode, WarpTerminal; Cursor is
   `vscode` told apart by its `__CFBundleIdentifier`), then `KITTY_WINDOW_ID` (kitty sets no `TERM_PROGRAM`, so its
   window id outranks an iTerm2 or Terminal.app identity inherited from the shell kitty was started in), then
   iTerm2 and Terminal.app as before, then `WEZTERM_PANE` and `ZED_TERM`. With none of these, the process tree
   decides: a Ghostty, Zed, VS Code or Cursor bundle above the session selects that adapter (tty or cwd suffices),
   anything else is the GUI-ancestor fallback.
2. **tmux (REQ-D-13).** One tmux call reads the pane's `#{pane_tty}` and lists the clients. If the pane's tty is
   not the session's, the `TMUX` variables were inherited (an editor or terminal launched from a tmux shell): tmux
   is left alone and the session is routed by its other variables. Otherwise the client with the highest
   `client_activity` is picked, and one call runs
   `switch-client -c <tty> -t %N ; select-window -t %N ; select-pane -t %N`. The spec leaves open (§15.2) whether
   `switch-client -t %N` alone selects the pane; the manual says it does, but no tmux was available to check. The
   two selects repeat it where it does and supply it where it does not, at no extra process. The outer terminal is
   then found from the process on the client's tty and focused by that tty (iTerm2, Terminal.app, Ghostty), else
   its application is activated. A `tmux -CC` control client (iTerm2's tmux integration) has a gateway tab, not the
   pane's, on its tty, so after the switch iTerm2 is only activated. With no client, `display-message` reads the pane's session id (it must match
   `^\$[0-9]+$`), the pane is selected, and a tab in the main terminal runs
   `<tmux> -S <socket> attach-session -t <id>` through `osa.CommandLine`. `TMUX`'s socket must be absolute and
   `TMUX_PANE` must match `^%[0-9]+$`, or tmux is not run. Any failure ends at the application above the session,
   else the main terminal: a pane's processes descend from the daemonised tmux server, which has no application.
3. **Ghostty (REQ-D-3) — MET-DIFFERENTLY: gated at 1.4, not 1.3.** A static AppleScript reads the ids and ttys of
   Ghostty's terminals and `focus`es the one on the session's tty. Note 04 F2 read the `tty` property from the
   sdef on Ghostty's main branch; Ghostty's 1.4.0 release notes (2026-10-27) say the AppleScript `terminal` class
   "now expose[s] `pid` … and `tty`" (GH-11592), so 1.3's preview dictionary has no tty to key on. The gate reads
   `CFBundleShortVersionString`: below 1.4 Ghostty is only activated (on 1.3 the script could only fail, and would
   leave a false Automation warning in `doctor`); an unreadable version tries the script (Ghostty may live outside
   /Applications), and any script failure degrades to activating Ghostty and is recorded for `doctor` like
   iTerm2's. The spec's "≥ 1.3" in §7 and §15.2 needs the same correction (an open finding for reconciliation).
4. **WezTerm and kitty (REQ-D-14, REQ-D-15).** `wezterm cli --no-auto-start activate-pane --pane-id N` (a click must
   never start a mux server) and `kitten @ --to <socket> focus-window --match id:N`, each followed by activating the
   application, since neither CLI promises to raise the window. kitty is driven only through a `unix:` socket: a
   `tcp:` `KITTY_LISTEN_ON` is refused, because focus makes no network connection.
5. **Editors (REQ-D-16).** The editor's CLI (`zed`, `code`, `cursor`, found in the app bundle or Homebrew's bin) opens
   the **git work tree holding the session's cwd**, else the cwd itself. Live on Zed 1.32: `zed <project>` switched
   the window that had the project open to it (no new window, Zed in front, 0.31–0.78 s), but
   `zed <project>/sub` opened `sub` as a new project in the threads sidebar. Claude Code's `cwd` can be a
   subdirectory, so the work tree is the better guess at what the editor has open. No application activation follows
   the CLI: Zed came to the front by itself. The work-tree climb stops at the home directory (a dotfiles repository
   there is not every project's). The CLI runs only when `__CFBundleIdentifier` is the release build's or absent:
   Zed Preview, VS Code Insiders and VS Code forks report the same `TERM_PROGRAM`, and the release CLI would open
   the project in (or launch) another application. Without the CLI, a directory or a matching build, the
   application above the session is activated, else the bundle id. Warp has no CLI that selects a tab: app activate.
6. **Presence inputs (REQ-D-18).** Ghostty: a read-only script like iTerm2's (frontmost, focused terminal of the front
   window). WezTerm and kitty cannot say whether they are frontmost through a CLI, so the frontmost application comes
   from Launch Services (`lsappinfo front`, then `lsappinfo info -only bundleid` with the ASN rewritten into the
   0x-prefixed form that `info` reads): no Apple event, so no Automation prompt. Then `wezterm cli list-clients`
   (the least idle client's focused pane) or `kitten @ ls` (the focused window). tmux: the frontmost terminal must
   be iTerm2, Terminal.app or Ghostty, its current tab's tty must be a client of the pane's server, and that client's
   current pane must be the session's: by the pane's tty when the session's tty is known (so inherited variables
   never match), else by `TMUX_PANE`. Editors and Warp have no presence input: a session there is never taken as
   present (REQ-D-20), so its banners always post and it is never marked seen by looking.
7. **Programs are found once per process.** `focus` resolves them per click; the daemon resolves them at start, so a
   terminal installed later gets a presence input after the daemon restarts.

## Consequences
- Every new adapter degrades to activating its application and never fails a click (REQ-D-1); none adds an
  Automation prompt except Ghostty's, which is the documented mechanism.
- tmux focus costs two short tmux calls and one `ps`; tmux presence one `lsappinfo` pair, one AppleScript read and one
  tmux call, only for sessions inside tmux.
- In a monorepo opened at a subdirectory in the editor, the work-tree guess opens the repository root as another
  project. Accepted: the common case is a project opened at its root.
- An attach tab (background sessions, a tmux pane with no client) still opens only in iTerm2 or Terminal.app; a main
  terminal of Ghostty, WezTerm or kitty is activated instead (REQ-D-17 is T8's; DEFERRALS D-T10-10).
- WezTerm is reached through its default socket: a second WezTerm instance's panes are not (`WEZTERM_UNIX_SOCKET` is
  not captured). Accepted for v1; documented in `docs/CAPABILITIES.md`.

## Alternatives considered
- **`select-pane` only when `switch-client` fails:** a successful switch that leaves the wrong pane is not an error,
  so the fallback would never run where it matters.
- **Open the cwd as is:** live-shown to add a subdirectory as a new Zed project.
- **Read the editor's open projects (Zed's workspace database):** exact, but couples beckon to an editor's private
  storage, which tolerant parsing (REQ-ST-6) cannot make stable.
- **System Events for the frontmost application:** an Automation prompt for System Events; Launch Services needs none.
- **Activate the editor after its CLI:** unnecessary for Zed (it came to the front), and `open -b` would launch a
  stable build next to a Preview build.

## Revisit trigger
Any of: the first live run of tmux, Ghostty, WezTerm, kitty, VS Code, Cursor or Warp (D-T10-1…7) contradicts a
mechanism above; Ghostty changes its AppleScript dictionary again (it was a preview in 1.3 and changed in 1.4); Zed or VS Code changes how its CLI treats an
already-open project; the operator asks for attach tabs in Ghostty, WezTerm or kitty.

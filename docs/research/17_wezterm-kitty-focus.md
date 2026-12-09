# 17_wezterm-kitty-focus — WezTerm and kitty focus APIs

**Stream:** D
**Researched:** 2026-12-09
**Author:** devin (Phase 0, docs only: neither terminal is installed)
**Ledger rows covered:** D5
**Confidence overall:** medium

### F1 — WezTerm: `wezterm cli activate-pane --pane-id N`

**Claim:** `wezterm cli activate-pane` "Activates the current pane, or the pane specified via the `--pane-id`
parameter", available since 20230326-111934-3666303c.
**Status:** VERIFIED (documentation); UNVERIFIED (whether it also raises the GUI window)
**Evidence:** `gh api repos/wezterm/wezterm/contents/docs/cli/cli/activate-pane.md`.
**Retrieved:** 2026-12-09T06:51Z (fetched between 06:47Z and 06:51:50Z; per-fetch stamps not captured)
**Implication for the spec:** The WezTerm adapter runs `wezterm cli activate-pane --pane-id $WEZTERM_PANE`, then
activates the WezTerm app (AppleScript `activate` on macOS) in case the window isn't raised.
**Outline delta:** CONFIRMS plan §6.2.

### F2 — kitty: `kitten @ focus-window --match id:N` needs remote control and a socket

**Claim:** Remote control requires `allow_remote_control` (or `remote_control_password`) in kitty.conf. Control
from outside kitty, which a notification click is, needs a socket (`--listen-on unix:/path`, addressed with
`kitten @ --to`). The docs use `kitten @ focus-window --match …` to focus windows.
**Status:** VERIFIED (documentation)
**Evidence:** `gh api repos/kovidgoyal/kitty/contents/docs/remote-control.rst` ("Remote control via a socket",
`focus-window` examples).
**Retrieved:** 2026-12-09T06:51Z (fetched between 06:47Z and 06:51:50Z; per-fetch stamps not captured)
**Implication for the spec:** The kitty adapter needs `KITTY_WINDOW_ID` and `KITTY_LISTEN_ON` (captured from the
hook env). Without a socket it degrades to app activate, and `doctor` explains the two kitty.conf lines that
enable it.
**Outline delta:** CONFIRMS plan §6.2.

## Spec requirements emitted
- REQ-D-14 WezTerm adapter: `activate-pane --pane-id $WEZTERM_PANE`, then app activate.
- REQ-D-15 kitty adapter: `kitten @ --to $KITTY_LISTEN_ON focus-window --match id:$KITTY_WINDOW_ID`, or app activate
  when there's no socket; `doctor` explains the kitty.conf requirement.

# 14_terminal-notifier-spike — terminal-notifier 3.1 on the operator's macOS 14.4

**Stream:** C
**Researched:** 2026-12-09
**Author:** devin (Phase 0 spike; operator clicked the prompts and the notification)
**Ledger rows covered:** C2
**Confidence overall:** high (one machine, one install)

### F1 — The Homebrew install could not post until its app bundle was registered with LaunchServices

**Claim:** `brew install terminal-notifier` (3.1.0 bottle, ad-hoc signed `terminal-notifier.app` in the Cellar,
wrapped by a bash `exec` shim) first failed with "Could not request notification permission: Notifications are
not allowed for this application" (exit 3). `usernoted` logged "Failed to validate
/opt/homebrew/Cellar/terminal-notifier/3.1.0/terminal-notifier.app for use with identifier
fr.julienxx.oss.terminal-notifier". Launching it with `open -W -n …app` posted nothing and requested no
permission. After `lsregister -f <app>`, the next post raised the macOS permission prompt; the operator allowed it,
and `-diagnose` then reported `authorization authorized`, `alert style banners`, `previews when unlocked`, "No
problems found".
**Status:** VERIFIED (sequence observed); PARTIALLY VERIFIED (causality: one run; lsregister was the change
immediately before success)
**Evidence:** command outputs ~06:40–06:46Z; `log show --predicate 'process == "usernoted"'` (validation failure
line); `terminal-notifier -diagnose` before ("not requested yet", "alert style none") and after.
**Retrieved:** 2026-12-09T06:46Z
**Implication for the spec:** `doctor` checks this explicitly: authorization status via `-diagnose`, and whether
LaunchServices knows the bundle (`lsregister -dump` lookup by bundle id). `init` and `doctor --fix` run `lsregister
-f` on the installed bundle, then send one test post so the prompt appears while the operator is watching
(`notify --test`). The first-run "denied" readout seen during the prompt is a race: re-check after the prompt
closes. Worth an upstream issue/caveat to terminal-notifier and homebrew-core (A6-style coexistence: don't patch
others' installs beyond registration).
**Outline delta:** CORRECTS plan §7 `init` (permission bootstrap step) and REQ-C-4.

### F2 — Post is fast and fire-and-forget; clicking runs `-execute` later from the app bundle

**Claim:** A post with `-group` and `-execute` returned in 0.11 s, leaving no process. Clicking the banner 4 s
later ran the `-execute` command, which logged a marker and focused this iTerm2 session (by session id, via
AppleScript); the operator confirmed they landed on the exact tab. At click time the command's environment was
`PATH=/usr/bin:/bin:/usr/sbin:/sbin`, `PWD=/`, `__CFBundleIdentifier=fr.julienxx.oss.terminal-notifier`.
**Status:** VERIFIED
**Evidence:** `/private/tmp/beckon-spike/c2-click.sh` (spike script); marker `2026-12-09T06:47:19Z focused`;
operator answer "Yes, landed here".
**Retrieved:** 2026-12-09T06:47Z
**Implication for the spec:** The click action is a single absolute-path exec: `-execute '<abs>/claude-beckon focus
--session <key>'`, with no reliance on PATH or the user's shell. `focus` must find `osascript`, `it2` etc. by
absolute path. Automation (TCC) for the click path is attributed to terminal-notifier's bundle. No prompt was
reported here, but `doctor` should probe it.
**Outline delta:** CONFIRMS T4; CONFIRMS REQ-C-3.

### F3 — `-group` replaces, `-list` shows one entry, and clicked or removed notifications leave the list

**Claim:** Two posts to `beckon.spike` one second apart left one delivered notification (the second); `-list`
showed exactly it. After the click, and after `-remove beckon.spike`, `-list` returned nothing.
**Status:** VERIFIED
**Evidence:** `terminal-notifier -list beckon.spike` outputs ~06:47Z.
**Retrieved:** 2026-12-09T06:47Z
**Implication for the spec:** One banner per session with `-group beckon.<key>` (REQ-C-2) works as designed, and
`-list` lets the daemon reconcile which banners are still pending, for example after a restart.
**Outline delta:** CONFIRMS plan §5.

## Open questions
1. Behaviour after sleep/reboot: is a still-delivered notification's `-execute` honoured when clicked from
   Notification Center the next morning? (Likely yes, since actions are stored with the notification per the
   README; verify during the build.)
2. Focus modes and Scheduled Summary interactions (`-diagnose` reports them; not exercised).

## Spec requirements emitted
- REQ-C-5 `init`/`doctor --fix` registers the notifier bundle with LaunchServices when it's unregistered, then
  runs `notify --test` so the permission prompt appears while the operator is watching.
- REQ-C-6 `doctor` reports notifier authorization, alert style and previews (`-diagnose`), and LaunchServices
  registration.
- REQ-C-7 Click actions run with a minimal PATH: every executable in the click and focus paths is invoked by
  absolute path.
- REQ-C-8 The daemon reconciles pending banners with `-list` on start.

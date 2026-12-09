# 03_notification-delivery — Posting native notifications with click actions

**Stream:** C
**Researched:** 2026-12-09
**Author:** devin (opening planning session)
**Ledger rows covered:** C1, C3
**Confidence overall:** medium-high (docs read; nothing tested on this machine yet)

### F1 — terminal-notifier 3.x was rebuilt on UserNotifications (Aug 2026) and keeps click actions

**Claim:** terminal-notifier 3.0.0 (2026-08-23), the first release in nine years, moved to Apple's
UserNotifications framework. 3.1.0 (2026-08-30) is current in Homebrew. Supported: `-group` (one notification per
group, re-posting replaces it), `-remove ID|ALL`, `-list`, `-execute COMMAND` (runs via `/bin/sh -c` on click; use
absolute paths), `-open URL`, `-activate BUNDLE_ID`, `-sound`, `-subtitle`, `-action`/`-reply` (these make the
process wait), `-timeout`, scheduled delivery (`-at`/`-in`), and `-diagnose` (reports authorization, alert style,
Focus, Scheduled Summary). Removed: `-sender`, `-appIcon`, `-ignoreDnD`. A custom icon needs a rebuilt copy
(`make icon ICON=… APP_NAME=…`). Click actions are stored with the notification and run when it is clicked. Not
notarized, but Homebrew installs are not quarantined.
**Status:** VERIFIED (documentation)
**Evidence:** https://github.com/julienXX/terminal-notifier/releases/tag/3.0.0; `gh release list -R
julienXX/terminal-notifier` (3.1.0 2026-08-30); README via `gh api repos/julienXX/terminal-notifier/readme`
("Click actions", "-diagnose", install notes); https://formulae.brew.sh/formula/terminal-notifier (3.1.0; bottles
for sonoma/sequoia/tahoe).
**Retrieved:** 2026-12-09T05:10Z (approx.)
**Implication for the spec:** The macOS notifier adapter uses `terminal-notifier ≥ 3.0`:
`-group beckon.<session>` gives replace-not-stack per session, `-execute '<abs>/claude-beckon focus --session <id>'`
handles the click, and `-remove` runs when the session is seen. `doctor` wraps `-diagnose`. Notifications will show
under terminal-notifier's name and icon, a trade-off the operator accepted (Q-4).
**Outline delta:** CONFIRMS brief Q2 is feasible without our own Swift app.

### F2 — alerter and NSUserNotification-era tools are unreliable on current macOS

**Claim:** alerter 26.x still uses NSUserNotification. It defaults to impersonating `com.apple.Terminal`, so clicks
launch Terminal. Its UNUserNotificationCenter migration (issue #61) is still open as of 2026-11-10, with a report
that 26.5 shows nothing on macOS 27. A postmortem (scott2b/muster) records `terminal-notifier -execute` (2.x)
click handling breaking on Sequoia, and that a Swift UNUserNotificationCenter helper needs an .app bundle and
signing.
**Status:** VERIFIED (third-party reports)
**Evidence:** https://github.com/vjeantet/alerter/issues/61, /issues/59, /releases;
https://github.com/scott2b/muster/blob/main/clickable-notifications-postmortem.md
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** Require terminal-notifier ≥ 3.0 and refuse 2.x in `doctor`. Keep a terminal-native
fallback (OSC 9/777/99) and a last-resort `osascript display notification` (no click action).
**Outline delta:** EXTENDS brief Q2.

### F3 — Terminal-native notifications (OSC 9/777/99) get exact-tab click focus for free, but only in-band

**Claim:** A hook can return `terminalSequence` with OSC 9 (iTerm2, WezTerm, Windows Terminal), OSC 777 (Ghostty,
Warp, urxvt) or OSC 99 (kitty). The terminal then posts the notification itself, and its click focuses the
originating tab. This works only from synchronous hooks, in interactive sessions with the UI open. iTerm2 needs
"Notification Center Alerts" with "Send escape sequence-generated alerts" enabled. On this machine the Default
profile has `BM Growl: True`, i.e. Notification Center alerts on.
**Status:** VERIFIED (docs); PARTIALLY VERIFIED (local setting read)
**Evidence:** https://code.claude.com/docs/en/hooks#emit-terminal-notifications;
https://code.claude.com/docs/en/terminal-config (iTerm2 alert settings); local `plistlib` read of
`com.googlecode.iterm2.plist` → Default profile `{'BM Growl': True, 'Visual Bell': True, …}`.
**Retrieved:** 2026-12-09T05:15Z (approx.)
**Implication for the spec:** Keep this as an optional secondary channel ("terminal" notifier adapter). It is
the best cross-OS, SSH-friendly path, but it needs a synchronous hook and cannot cover background sessions,
escalation or digests. Not the v1 default (Q-4 → terminal-notifier).
**Outline delta:** EXTENDS brief Q2.

## Open questions
1. Empirical check on macOS 14.4: does `terminal-notifier 3.1 -execute` run on click after the posting process has
   exited, including after a reboot or sleep? Does `-group` replacement work? What permission prompt appears on
   first run? (ledger C2 — spike)
2. How does terminal-notifier behave under Focus modes and Scheduled Summary? (`-diagnose` output) (C2)
3. Linux: `notify-send --action` / `--wait` (libnotify ≥ 0.7.9) vs `gdbus` org.freedesktop.Notifications
   ActionInvoked. (C4)

## Spec requirements emitted
- REQ-C-1 The notifier is an adapter interface; v1 adapters are `terminal-notifier` (macOS default), `osascript`
  (fallback, no click), `terminal-osc` (optional), `notify-send` (Linux tier-2).
- REQ-C-2 There is one replaceable notification per session (group id derived from session id), cleared when the
  session is seen or resumes working.
- REQ-C-3 The click action runs `claude-beckon focus` by absolute path, with no reliance on the user's shell PATH.
- REQ-C-4 `doctor` verifies notifier version ≥ 3.0 and authorization (via `-diagnose`) and prints the System
  Settings path to fix it.

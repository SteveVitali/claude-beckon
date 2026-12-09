# 19_linux-notifications — Linux tier-2 delivery and click handling

**Stream:** C
**Researched:** 2026-12-09
**Author:** devin (Phase 0, docs only)
**Ledger rows covered:** C4
**Confidence overall:** medium

### F1 — `notify-send` gained `--action` and `--wait` in libnotify 0.7.10, not 0.7.9

**Claim:** libnotify's NEWS lists under "New in 0.7.10": "notify-send: Add option to wait until notification has
been closed" and "notify-send: Add support for notification actions and responses". The current release is 0.8.9.
**Status:** VERIFIED
**Evidence:** https://gitlab.gnome.org/GNOME/libnotify/-/raw/master/NEWS (lines 211–217; head "New in 0.8.9").
**Retrieved:** 2026-12-09T06:51Z (fetched between 06:47Z and 06:51:50Z; per-fetch stamps not captured)
**Implication for the spec:** A factual correction to the Q-15 wording, which said "≥ 0.7.9"; the decision itself
is unchanged. `notify-send --wait` holds a process open per notification, so it's only the fallback adapter.
**Outline delta:** CORRECTS plan §13 item 6 / Q-15 text (version).

### F2 — The freedesktop protocol delivers clicks as an `ActionInvoked` D-Bus signal

**Claim:** `org.freedesktop.Notifications.ActionInvoked(UINT32 id, STRING action_key)` "is emitted when … the user
performs some global 'invoking' action upon a notification. For instance, clicking somewhere on the notification
itself." `NotificationClosed` reports dismissal.
**Status:** VERIFIED (specification)
**Evidence:** https://specifications.freedesktop.org/notification-spec/latest/protocol.html (§9.2.2).
**Retrieved:** 2026-12-09T06:51Z (fetched between 06:47Z and 06:51:50Z; per-fetch stamps not captured)
**Implication for the spec:** The Linux adapter lives in the daemon. It calls `Notify` over the session bus (Go,
`godbus`) with a default action, keeps the returned id ↔ session map, and runs focus on `ActionInvoked`. No
process per notification, and replace-per-session uses `replaces_id`. `notify-send` (with `--action --wait` when
≥ 0.7.10, otherwise a plain banner) is the fallback when the daemon can't reach the bus.
**Outline delta:** EXTENDS plan §3.7 / §11 M6.

## Spec requirements emitted
- REQ-C-9 Linux delivery is native D-Bus from the daemon (`Notify` with `replaces_id` per session, focus on
  `ActionInvoked`); `notify-send` is the fallback.
- REQ-C-10 The Q-15 wording is corrected to libnotify ≥ 0.7.10 for `notify-send` actions.

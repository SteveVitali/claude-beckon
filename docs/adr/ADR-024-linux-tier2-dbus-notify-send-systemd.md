# ADR-024: Linux tier-2: a D-Bus client of our own, notify-send in degraded mode, the systemd user unit

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T12
- **Requirement ids:** REQ-C-9, REQ-C-10, REQ-PL-2, REQ-CL-7, REQ-CL-9; uses REQ-AR-10 (degraded mode), REQ-F-4
  (no network), REQ-AR-12 (text as data), REQ-C-3/C-7 (the click runs `focus` by absolute path)
- **Spec:** §6, §12, §11, §3.5; note 19; ADR-001 (dependency policy), ADR-006 (x/sys), ADR-008 (install steps),
  ADR-014 (Notifier interface, banner key), ADR-021 (degraded mode)

## Context
T12 makes beckon work on Linux at tier-2. Note 19 F2 suggested godbus for the session bus. ADR-001 allows no
dependency beyond cobra and go-toml without an ADR, and its deps test forbids any package of ours from importing a
network-capable package; godbus dials `tcp:` and `nonce-tcp:` addresses through `net`. The freedesktop notification
protocol has no way to list what a server shows, a click (`ActionInvoked`) reaches only a process that is still
connected, and GNOME Shell sends it to the notifying connection. Degraded mode (REQ-AR-10) names notify-send on Linux
because the D-Bus adapter needs the daemon. Linux has no window raising (REQ-PL-2 non-goal).

## Decision
1. **A minimal D-Bus client in `internal/notify`, no new dependency.** `dbuswire.go` implements the wire format (both
   byte orders, signature-driven marshal/unmarshal, header fields), SASL EXTERNAL, `Hello`, `AddMatch`, method calls
   with a 5 s timeout and signals. The socket is opened with `golang.org/x/sys/unix` (ADR-006), non-blocking so
   deadlines and Close work; only `unix:path=` / `unix:abstract=` addresses are dialled — any other transport is
   refused (`ErrNetworkBus`, REQ-F-4). godbus was the alternative (see below).
2. **The D-Bus adapter (REQ-C-9).** `Notify(app "claude-beckon", replaces_id, "", Title, Subtitle⏎Body, actions,
   hints, -1)`: one server id per banner key, so a post replaces that key's banner; the `default` action (label
   "Open session") only when the process has a click handler; hints `urgency` normal and `sound-name` (or
   `suppress-sound` when silent; a macOS system sound such as the default Glass becomes the theme sound
   `message-new-instant`); body markup escaped when the server advertises `body-markup` (session text stays
   data, REQ-AR-12); text that is not UTF-8 repaired (the bus drops a peer that sends it; the encoder refuses it).
   On connecting the adapter asks the bus who owns `org.freedesktop.Notifications` (`GetNameOwner`) and accepts
   signals only from that unique name — any client may emit them — with match rules that name the sender too;
   `NameOwnerChanged` for the name (a restarted server) moves it and drops the ids. `ActionInvoked(id, "default")`
   runs the click handler with the key; `NotificationClosed` forgets the id;
   `CloseNotification` is Remove; `List` returns nothing (the protocol cannot list). The daemon's click handler runs
   `<abs>/claude-beckon focus --banner <key>` as a child, argv only — the same command terminal-notifier's `-execute`
   runs — so focus, seen and the banner's removal follow one path on both platforms. A post (connect included)
   has one deadline, `PostWait` (2 s), as terminal-notifier's: the daemon posts inline.
3. **Banner ids kept in the state dir** (`dbus-ids.json`, written only by the daemon's adapter, atomically): a
   restarted daemon, which re-posts what it cannot list, replaces its banners in place instead of duplicating them;
   uninstall closes them (`LinuxStep.Uninstall`, REQ-CL-9). Ids are the server's, not beckon's, and the protocol
   checks no ownership on `replaces_id` or `CloseNotification`; so the file records the bus's guid (SASL `OK`) and
   the server's unique name, and its ids are used — by the daemon, degraded mode and uninstall alike — only while
   both still hold (a new login, a reboot or a restarted server makes them another application's ids). On Linux
   the notifier step comes before the service in `init`, so `uninstall` (reverse order) closes the banners after
   the daemon that posts them has stopped.
4. **notify-send (REQ-C-10).** Used by degraded mode (hook-post, always) and by `notifier.linux = "notify-send"`.
   argv only, `--` before the text, markup always escaped (it cannot ask the server). With libnotify ≥ 0.7.10 and a
   click handler: `--action=default=Open session --wait`; the waiting child prints `default` when clicked and the
   handler runs focus; hook-post waits for it, bounded by `NotifySendWait` (30 min). Older: a plain banner, and
   `Check`/doctor say clicks do not work. With libnotify ≥ 0.8.0 a degraded post replaces the daemon's banner for its
   session (`--replace-id` from the id file, read only, only when the bus and server it names are the current
   ones). A server without actions makes notify-send show the banner plainly and exit 1: that is a post, not an
   error. **AppArmor:** AppArmor's own `notify-send` profile, enforced on Ubuntu 26.04 (Linux CI's image), lets it
   call only `GetServerInformation` and `Notify`; `GetCapabilities` is denied, so notify-send never sees actions.
   `NotifySend.Confined` reads the profile and any `/etc/apparmor.d/local/notify-send` override (only when AppArmor
   is enabled and the profile attaches to the path in use); a confined notify-send posts without an action, and
   doctor's `notifier fallback` row gives the override that lifts it (send `GetCapabilities`, receive
   `ActionInvoked`/`NotificationClosed`). beckon never edits AppArmor policy.
5. **The systemd user unit (REQ-PL-2, Appendix D `claude-beckon.service`).** `daemon.Service` grows a `Systemctl`
   runner (only `osGlobals` sets it) and branches on GOOS: init writes `$XDG_CONFIG_HOME/systemd/user/
   claude-beckon.service` (default `~/.config`), `daemon-reload`, `enable`, `start` (`restart` when the unit changed
   under a running daemon); uninstall `disable --now`, removes it, `daemon-reload`; doctor reports not installed /
   differs from what init writes / inactive / not enabled; `daemon start|stop` and `doctor --fix` drive it. Values
   are quoted for systemd (`"`, `\`, `%%`, and `$$` in ExecStart). `Restart=on-failure` with
   `RestartPreventExitStatus=2`: a refused start (another daemon holds the lock) is not repeated every 5 s. The
   daemon names its service from `/proc/self/cgroup`. systemctl without a user manager (`systemctl --user
   show-environment` fails: WSL, a container, SSH without lingering) skips the step and says to run `daemon run`.
6. **Focus on Linux (REQ-PL-2).** `Focuser.Linux`: tmux (the macOS path up to `switch-client` + selects, then
   stop — the client's terminal is not raised; no client: nothing), WezTerm `activate-pane`, kitty `focus-window`;
   activating an application is never attempted; any other terminal, a background or an exited session: level none
   with a step that says why. Programs are found at fixed absolute paths (`focus.LinuxApps`).
7. **`notify --test` on Linux** posts the sample banner, then waits up to 60 s for the click and runs the same focus;
   a server without actions, or a notify-send older than 0.7.10, is reported as a failure of the click path.
8. **The completeness audit (deliverable 4)** is two throwaway-HOME round-trip tests, one per platform, that assert
   every installed artifact is reported by doctor and removed by uninstall, and that only the settings backups,
   beckon's state and the standard service directories remain.

## Consequences
- No new module dependency; the deps test still holds (no package of ours imports `net`). The cost is ≈ 870 lines of
  wire code we own (most of T12's overrun of its 1300-line budget), tested by round trips, rejection cases, a stand-in server on a unix socket (macOS and Linux) and,
  on Linux CI, a real `dbus-daemon` with the real libnotify (`BECKON_DBUS=1` under `dbus-run-session`).
- A degraded-mode banner on Linux holds a notify-send process until it is clicked or closed (at most 30 min); two
  degraded posts for one session do not replace each other (notify-send prints its id only at exit) — the first one
  replaces the daemon's banner, a later one adds a banner. The daemon, when back, replaces its own by id.
- After a daemon restart the protocol gives no list, so a blocked session's banner is posted again — in place, by id.
- GNOME Shell sends `ActionInvoked` to the notifying connection: a banner posted by a daemon that has since
  restarted is no longer clickable (it is replaced on the next post for its session).
- Not verified on a real desktop: GNOME Shell's handling is owed by the operator (D-T12-1).
- On Ubuntu 26.04 as shipped, degraded-mode banners are not clickable (the AppArmor profile above) unless the
  operator adds the local override; the daemon's D-Bus adapter, which runs unconfined, is unaffected.

## Alternatives considered
- **godbus/dbus/v5:** mature and complete, but a new dependency (ADR-001), larger than the subset needed, and it
  reaches `tcp:` buses through `net`; restricting it to unix addresses would be our check on top of its code.
- **notify-send (or gdbus) everywhere:** a process per banner, no `replaces_id` before libnotify 0.8, no close —
  note 19 F1 keeps it as the fallback only.
- **Listing through `dbus-ids.json`:** reporting kept ids as showing would hide a banner the operator dismissed
  while the daemon was down; re-posting in place is the safer reading.
- **Raising the terminal window on X11/Wayland:** a non-goal (REQ-PL-2, the ticket's out-of-scope list).

## Revisit trigger
The GNOME check (D-T12-1) shows clicks or replacement behaving differently from the protocol; a desktop needs a
transport other than a unix socket; or notify-send gains a way to report its id before it exits.

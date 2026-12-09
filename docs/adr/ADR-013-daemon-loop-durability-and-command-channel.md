# ADR-013: The daemon loop — durability, the start sequence, timers and the command channel

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T6
- **Requirement ids:** REQ-AR-2, REQ-AR-5, REQ-AR-7, REQ-AR-11, REQ-CF-3, REQ-PR-5 (groundwork)
- **Spec:** §3.2, §3.3, §10 (REQ-CF-3); manifest § Phase gates (T6 owns the timer/clock abstraction and the command-file schema)

## Context
T6 makes the daemon the single writer. Three things are left open by the spec and shared with later tickets:
how a daemon killed at any instant restarts without losing a spooled event or posting a banner twice (AC2,
REQ-PR-5), how time reaches the loop and the policy (T9 adds escalation, storm and presence timers to it), and the
command files' schema and meaning (`focus`, `mute`, `watch` and the menubar write them in T8, T9 and T11).

## Decision
- **Fold, then act, then make durable, then delete.** One loop turn (`Step`) folds every spool file — events and
  commands together, in name order (`spool.ListAll`) — into the engine *without deleting them*
  (`state.FoldEntry`), runs the due polls and `Tick`, hands the changes to the policy, writes `state.json`, and only
  then deletes the folded files. The snapshot names them (`applied`, an additive schema-1 field), and a starting
  daemon deletes the files its snapshot names before replaying the rest. Ignored events are deleted and bad files
  moved to `spool/bad/` at once, since neither changes state.
- **Restart restores, it does not rebuild.** `Open` takes the lock and restores the engine from `state.json`
  (`state.Restore`, parked set included) and the policy's records from its `policy` field; an unreadable or
  other-schema snapshot is logged and the daemon starts from the sources and rewrites it.
- **Start sequence (REQ-AR-7):** discover the dirs that exist → seed (registries, then every dir's `agents --json`)
  → replay the spool → check liveness → `Tick` → list the notifier's banners and reconcile → act on every change →
  write. Liveness is checked *after* the replay (`Sources.Seed` no longer checks it): a session that ended while the
  daemon was down left its `SessionEnd` in the spool, and checking first took that clean exit for a crash.
- **No double posts.** A banner posted just before a kill is recognised from the notifier's own list
  (`Policy.Reconcile`, ADR-014), so the replay that re-derives the same change does not post it again.
- **Time.** All time enters through `Options.Now` (the daemon), the calls' `now` (engine, policy). `Engine.Due`,
  `Policy.Due` and the poll, heartbeat (5 s) and health (10 min) deadlines give `Daemon.Next`; the loop sleeps until
  then, wakes early on a kqueue (macOS) / inotify (Linux) signal from the spool, and scans at least every second.
  `agents --json` is spread over `agents_poll`: one dir per turn, every dir once per period, never two at once.
- **Command channel (REQ-AR-11).** `spool/cmd-<unixnano>-<pid>.json`, `{"v":1,"cmd":…,"banner":…,"until":…}` with
  `until` RFC 3339 or `null`, written temp + rename by `spool.WriteCommand`, which validates the verb and the
  banner key (`beckon\.[0-9a-f]{12}`). Meanings: `seen` → `Engine.Seen` (cause focus) and the banner goes; with no
  session left it removes the banner alone; `clear-banner` → remove the banner; `mute`/`snooze` → a `mutes.json`
  entry by banner key with `until` (snooze flagged); `unmute` → drop it. Expired mutes drop at each write. An
  invalid command file is quarantined like a bad event. `status` counts waiting commands under its table.
- **Config hot-reload (REQ-CF-3).** The loop stats the config file at most once a second; a new size or mtime
  reloads it. A file with errors of its own (unreadable, invalid TOML, a bad value) keeps the last good
  configuration and records the messages in `state.json` `daemon.config_error` (and `daemon status`) for doctor; a
  clean reload clears it. `[notify]` and `sources.registry_poll` apply at once; `sources.config_dirs` needs a
  restart (the adapter is built with it).
- **`events.log`**: one JSON line per change, decision, command and spool disposition; at 2.5 MB it rotates to
  `events.log.1`, so the pair stays within §3.2's 5 MB.

## Consequences
Every crash point of a turn is covered by one test (`TestCrashAndRestartLosesNothingPostsOnce`: killed after the
fold, after the posts, after the write, at every busy step of I1's first three banners; 22 mutations of the
protocol and policy all caught). A turn that changed nothing writes nothing but the 5 s heartbeat snapshot.
`agents --json` still runs synchronously inside a turn (about 0.5 s on the operator's Mac), which delays a fold by
that much once per `agents_poll / dirs`; T7 measures the end-to-end latency.

## Alternatives considered
- Delete each event as it folds (T4's `Fold`): a kill between the delete and the next snapshot loses the event.
- A write-ahead journal beside `state.json`: more files and code for what one name list in the snapshot gives.
- A spool cursor (highest name folded): a hook whose file lands late with an older timestamp would be skipped.
- A Unix socket for commands: the deps test forbids `net`, and files wait for a daemon that is down.

## Revisit trigger
T7's latency measurement shows the synchronous `agents --json` (or the snapshot write) delaying banners past
REQ-PR-1/2; a command needs a payload beyond a banner key and an expiry; the spool needs a second consumer.

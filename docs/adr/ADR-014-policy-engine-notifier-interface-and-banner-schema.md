# ADR-014: The policy engine, the notifier interface and the banner key + click schema

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T6
- **Requirement ids:** REQ-C-1, REQ-C-2, REQ-PO-1, REQ-PO-2, REQ-PO-5, REQ-PO-6, REQ-PO-7, REQ-PO-13, REQ-PO-14, REQ-D-10, REQ-AR-12
- **Spec:** §5.1–§5.3, §6 (REQ-C-1, REQ-C-11); manifest § Phase gates (T6 owns the policy structure, the notifier interface and the banner key + click schema)

## Context
T7 (terminal-notifier), T8 (`focus --banner`), T9 (the rest of §5) and T12 (Linux) all build on the shapes T6
chooses here. The spec fixes the triggers and texts but not how the policy consumes state, what "one replaceable
banner" means on a restart, or what a click carries beyond REQ-AR-12's charset.

## Decision
- **Structure.** `policy.Policy` takes a batch of `state.Change`s with a lookup of the engine's sessions
  (`Handle`), advances in time (`Tick`), reports its next deadline (`Due`), reconciles with the notifier at start
  (`Reconcile`) and posts health banners (`Health`). It reads each session *as it stands after the batch*, so a
  state left within the batch never posts. Its durable state (`Snapshot`: the record of the banner each session
  shows, by live-session key, and each health id's last local day) lives in `state.json` `policy`; `Edits` tells the
  daemon when to write it. T9 adds its triggers as further cases of `trigger`/`Tick` and implements `Suppressor`.
- **Triggers.** A block (`CauseBlocked`, or a session seeded blocked) arms a grace timer from the block's start —
  the registry reading's status time for a registry-derived one — and `Tick` posts it if the same block still holds.
  `CauseQuiescent` posts "Finished · <episode>" when the episode ≥ `min_turn` (`· all background work done` after
  background). `CauseFailure` posts "Turn failed · <type>", `CauseCrash` "Exited unexpectedly". Each obeys its
  `[notify]` switch. Headless sessions never post: REQ-PO-1 states it and the operator decided it (Q-12), and the
  MVP dogfood (GATE-G1) would otherwise drown in the drive-build children's banners; T9 still owns and stamps
  REQ-PO-9.
- **One banner per session (REQ-C-2).** The banner key is the session's (`state.BannerKey`); a new banner replaces
  the old one with a post, never a remove-then-post. The banner goes when the session is seen, a prompt or `/clear`
  shows the operator is there, or the session moves to a state the banner does not report: working, idle,
  background, a done awaiting confirmation, exited (a clean exit included) or dropped.
- **Idempotent posting.** `post` skips a banner whose record already holds the same subtitle posted at or after
  the trigger (the block's start, the Stop, the failure, a crashed session's last sign of life), to the second.
  At start, `Reconcile` adopts the notifier's list as that record — so a banner posted just before a kill is not
  posted again by the replay — removes listed or recorded banners of sessions that are gone or need nothing, leaves
  `beckon.health` / `beckon.digest` alone, and re-arms the grace timers of blocked sessions without their banner.
- **Suppression bookkeeping (REQ-PO-7).** When the `Suppressor` (T9's presence check) says so, the banner is
  recorded (`Suppressed`, with its time, for escalation) and not shown; a done or error one then sees its session
  (idle) through the engine; a blocked one stays blocked.
- **Content (REQ-PO-13).** Title: name, else cwd leaf + ` (<branch>)` read from `.git/HEAD` (no git process),
  `[profile] ` for a non-default profile, ≤ 80 characters. Subtitles as §5.3; the kinds §5.3 does not spell out read
  "Needs you to sign in" (auth) and "Needs your input" (dialog, or a registry block of no known kind); durations
  `45s`, `12m`, `5h 02m`, `2d 03h`. Body: the block's command or question; else agent view's `needs` for a background
  session (REQ-D-10), else the last reply; `snippet_chars` runes; empty with `snippet = false`. Control and format
  characters are dropped, line breaks folded. `Sound` is left empty: sound choice is REQ-PO-12 (T9).
- **Notifier interface (REQ-C-1).** `Post(Banner)`, `Remove(key)`, `List() []Listed` (key, subtitle, delivered
  time; `nil` where an adapter cannot list). Nothing assumes a notification centre, so a terminal-osc adapter fits.
  `notify.Fake` (tests) and `notify.None` (posts nothing: `CLAUDE_BECKON_NO_NOTIFY`, and the daemon's adapter until
  T7 wires terminal-notifier) ship now.
- **Banner key + click schema.** Keys: `beckon.<12 hex>` per session, plus the reserved `beckon.digest` and
  `beckon.health` (`notify.ValidKey`). The click command is `notify.ClickCommand(exe, key)`: the POSIX-quoted
  absolute binary path and `focus --banner <key>`, refused for a relative path or any other key. T7 passes it as
  `-execute`, T8 parses `--banner`.

## Consequences
The golden fixtures now assert their banners (`TestGoldenTraceBanners`, closing D-T4-7): I1 gives exactly the
permission, finished (32 s), question and finished (44 s, after background) banners; headless fixtures none; I2's
crash "Exited unexpectedly"; B1-bg's background session its permission and finished. Mute and snooze are recorded
(ADR-013) but not yet honoured: that, and the CLI that asks for them, is T9's REQ-PO-10.

## Alternatives considered
- Evaluating each change against the session at that change: needs per-change snapshots from the engine and
  flashes banners for states left within a batch.
- Persisting pending grace timers: they are derived from the blocked sessions on restore.
- A click payload carrying the session key or pid: REQ-AR-12 limits it to the banner key, which `focus` resolves.

## Revisit trigger
T9's escalation or storm guard needs a record field beyond time and subtitle; an adapter cannot report the subtitle
in its list (then match on key and time alone); a second agent needs a different banner-key scheme.

# ADR-021: Policy completion, presence inputs and degraded mode

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T9
- **Requirement ids:** REQ-PO-3, REQ-PO-4, REQ-PO-8, REQ-PO-9, REQ-PO-10, REQ-PO-12, REQ-D-6, REQ-D-7, REQ-D-18,
  REQ-D-19, REQ-D-20, REQ-AR-8, REQ-AR-10, REQ-PR-5, REQ-PR-6, REQ-TS-2; REQ-CL-4 (conformance fix)
- **Spec:** §5, §7 (REQ-D-6, D-7, D-18…D-20), §3.3 REQ-AR-8, §3.5 REQ-AR-10, §1.4 REQ-PR-5/6; contract
  `docs/tickets/10_T9__policy-presence-degraded.md`

## Context
T9 completes the policy T6 started, adds presence (suppression and seen), degraded mode and wake reconciliation, and
meets the daemon's resource budget. The ticket owns the presence-input interface that T10 implements for its own
terminal adapters. Two operator decisions bind it (LEDGER GATE DECISIONS 2026-12-10T08:34:53Z): "One digest banner
(Recommended)" and "Follow spec: activate (Recommended)". The constraints: no cgo and no new dependencies
(ADR-001), the hook's 50 ms deadline and silence, and a single writer for state and banners outside degraded mode.

## Decision
- **The storm guard is a queue flushed once per daemon step.** `Policy.Step` runs Handle's and Tick's work and then
  one flush, so the banners a wake defers (crashes and done confirmations from Handle, expired graces and ladder
  steps from Tick) meet the guard together, and none posts only to be taken down into the digest (review finding).
  Handle and Tick called alone flush at their end. Banners a step would post wait. If the
  sessions with a banner in the last `storm_window`, these included, number more than `storm_threshold`, one digest
  posts under `beckon.digest`. The digest's title is "N sessions need you", its subtitle counts by kind, its kind and
  sound are the most urgent, and its body is the members' titles. The window's banners still showing are removed;
  the members' records point at the digest, which goes when its last member clears. One session's banners replace
  each other, so they count once.
- **Start-up blocks (operator decision).** On the daemon's first reconciliation, blocks that began before it started
  and have no shown banner form the start-up group. With two or more, they are held until `blocked_grace` after the
  start and then post as one digest. A single start-up block posts alone. Only blocks that began after the start
  escalate. The ladders are in memory, not persisted, so a restart never escalates an older block.
- **Wall-clock times.** The policy drops the monotonic reading of every time it is given (`Round(0)`). Go compares two
  monotonic readings on the monotonic clock, which stops in a sleep, so a ladder step or storm window kept on it would
  measure across a sleep as if no time had passed (review finding).
- **Escalation ladder** (REQ-PO-4): the re-posts run from the first banner at the sorted `notify.escalate` offsets,
  with the subtitle "Still waiting on you · <age>". A step missed in a sleep posts once. The ladder ends with the
  block. A re-post's trigger is the block's start (an after_grace banner's, the entry to background), so a reading
  that ends the block but is dated just before the re-post still clears it.
- **Reconciliation re-arms timers only at start-up.** The first reconciliation re-arms the grace of each blocked
  session without its banner and the after_grace timer of each background session without one (neither survives a
  restart otherwise). A wake's reconciliation re-arms nothing: the timers are still held, and a block without its
  banner there is one the operator has seen. A listed digest with no member is taken down.
- **background_stop** (REQ-PO-3): with `always`, a Stop with work in flight posts "Turn ended · <work> · <age>" if the
  episode lasted `min_turn`. With `after_grace`, it posts once after `background_grace` if the session is still in
  the background. With `never`, nothing posts. This changes the golden B1 and I1 banner lists and the fake-claude
  integration test, which now also expect the turn-ended banner.
- **Presence inputs** (REQ-D-18): `internal/presence.Checker` takes a `Locate` (terminal → `Terminal.Current()`), an
  `Idle` and a `Locked`.
  - HID idle and the lock are read through `/usr/sbin/ioreg`, which the spec names as the fallback, because IOKit
    needs cgo. Idle is read with a depth-4 walk (`-c IOHIDSystem -k HIDIdleTime -d 4`, about 3.7 ms of CPU) and
    falls back to the class search (`-r`, about 13 ms) when the walk does not reach IOHIDSystem; it runs at every
    post and seen poll, so it is most of REQ-PR-6's child CPU.
  - iTerm2's and Terminal.app's current pane come from read-only AppleScripts in `internal/focus`. They never launch
    the app.
  - Readings are cached for 1 s. The checker reads idle first, then the terminal, then the lock, and reads the lock
    only for a pane the operator would otherwise be at.
  - An input that cannot be read counts against presence (REQ-D-20).
- **Seen poll every 10 s** (REQ-D-7 allows ≥ 5 s). It runs off the daemon loop, for done and error sessions and for
  blocked sessions whose banner is showing.
  - At the machine, one poll costs about 46 ms of CPU: ioreg idle about 11 ms, osascript about 28 ms, ioreg lock
    about 7 ms (measured 2026-12-10).
  - At 5 s that is about 0.9 % of a core, which alone nearly uses REQ-PR-6's 1 % for the whole daemon. At 10 s it is
    about 0.46 %.
- **Degraded mode is a detached child.** After a successful spool write, the hook asks the agent whether the event is
  critical (`agent.CriticalEvents`; for Claude Code, PermissionRequest or Stop). If so, the daemon's heartbeat is
  older than 30 s and `CLAUDE_BECKON_NO_NOTIFY` is unset, the hook starts `claude-beckon hook-post <spool file>` in a
  new session (Setsid) and does not wait for it.
  - The child folds state.json and every unapplied spool file, as the daemon would. Its banner comes from
    `policy.Degraded`, with the daemon's own content and key: blocked at once, and finished or turn-ended for a Stop
    whose episode qualifies.
  - It honours mutes and posts through the configured delivery adapter (terminal-notifier, then osascript). It logs
    a "degraded mode" decision to events.log.
  - When the daemon returns it adopts the banner from the notifier's list. Replayed changes dated before an adopted
    banner's trigger do not clear it (`Policy.newer`), and a block already shown does not re-arm its grace.
- **An ended background session's click activates the terminal app (operator decision; REQ-CL-4 conformance).** That
  is the exited fallback, so the click never runs `claude attach`. "Ended" means exited, or a background session
  whose `Ended` is set. A crashed *interactive* session still focuses its pane, as T7 built.
- **A digest click** focuses the most urgent of the sessions the digest holds (state.json's `digest` records; every
  session when those cannot be read) and asks the daemon, through `clear-banner beckon.digest`, to drop the digest's
  records. `clear-banner` is the only command that may name `beckon.digest`.
- **Health banners name the day's problems** (closes D-T7-4). A second problem the same day posts "N problems need
  you" in the one `beckon.health` slot, with every problem in the body.
- **Snapshot fields:** `Record.digest` and `Snapshot.health_text` are additive, so older state.json files read
  unchanged.
- **Resource reading:** `daemon run` logs a "usage" line to events.log once started and at a clean stop. The line holds
  CPU seconds of its own and of its finished children, and its peak RSS. REQ-PR-6's test reads these lines, so it
  counts the ioreg, osascript, terminal-notifier and `claude` children that macOS does not add to a parent's
  wait4 usage.

## Consequences
- A burst of more than `storm_threshold` sessions, from a wake, a start-up or a real storm, is one banner. Clicking
  it focuses the most urgent session: blocked first, oldest block first.
- Blocks that were already pending when the daemon started never escalate, even across a later restart.
- The seen latency is up to 10 s plus the 1 s cache.
- Degraded mode posts the same banner the daemon would, on the same key, so nothing is posted twice when the daemon
  comes back. The child costs one process start per critical event, and only while the daemon is down.
- The Linux degraded path (`notify-send`) arrives with T12's delivery adapter (D-T9-1). Until then the hook starts no
  child off macOS, and a child that finds no delivery adapter posts and logs nothing.
- The seen poll holds the presence checker's lock for its reads, so a post-time suppression check waits for it; it
  then uses the cached readings, so the wait is no longer than reading them itself (review finding, kept).
- The launchd daemon's presence AppleScript needs Automation consent for iTerm2 and Terminal. Until the operator
  grants it, each read fails, so every banner posts and nothing is marked seen (REQ-D-20). doctor's Automation check
  (T7) covers focus but not presence yet.

## Alternatives considered
- **Persisted escalation ladders.** Rejected. A restart would re-arm ladders for blocks that predate it, which the
  operator decision forbids.
- **Digest only above storm_threshold at start-up.** The operator chose a digest for two or more start-up blocks.
- **IOKit through cgo or purego for idle and lock.** Rejected: ADR-001 allows neither, and ioreg reads both in about
  10 ms.
- **The hook posting in-process.** Rejected. terminal-notifier takes about 100 ms, so the 50 ms deadline and the
  hook's silence would be at risk.
- **A 5 s seen poll.** Rejected on its measured cost; the spec's ≥ 5 s allows 10 s.

## Revisit trigger
- REQ-PR-6's 10-minute measurement exceeds 0.8 % CPU on any supported Mac, or the operator reports seen being slow.
- A Mac's registry puts IOHIDSystem deeper than the depth-4 walk (each idle read then costs both reads).
- T10's adapters need a presence input this interface cannot express.
- A Claude Code release adds a critical event beyond PermissionRequest and Stop.
- The operator asks for start-up blocks to escalate.

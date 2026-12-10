# ADR-028: The daemon re-wires its notifier, config dirs and presence check on a config change

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** CAP.3
- **Requirement ids:** REQ-CF-3
- **Spec:** §10

## Context
REQ-CF-3 says "the daemon reloads the config on change, with no restart needed." T6's reload re-applied only
`[notify]` and the poll intervals. `[notifier]` (the delivery adapter), `sources.config_dirs` (the agent
registries) and `[focus]` (the presence check behind `suppress_when_focused`) needed `daemon stop` and
`daemon start`, and the README said so. CAP.1 graded REQ-CF-3 PARTIAL and routed it here: either close it, or
document a restart-required subset honestly with an ADR.

## Decision
Close it. The daemon gains `Options.Rewire func(config.Config) Wiring`. The CLI builds this callback from the
same code that builds the startup wiring (`globals.wiring`).

On each valid reload, the daemon compares the old and new config and swaps only what changed:
- **`[notifier]` changed:** builds the new adapter and hands it to the policy (`Policy.SetNotifier`).
  - It then checks the new adapter at once. A check connects it: the D-Bus client listens for clicks only once
    connected.
  - The old adapter, if it is an `io.Closer` (the D-Bus client), is closed after any health check that is using it
    returns (`closeRetired`).
  - That old check's answer is about the old adapter, so it is dropped, and the new adapter is checked instead.
- **`sources.config_dirs` changed:** builds the new agent registry, re-runs discovery and resets the agents poll.
- **`[focus]` changed:** swaps the suppressor and the presence looker (`Policy.SetSuppressor`).

Each swap is logged as `config {"rewired": …}`. With `CLAUDE_BECKON_NO_NOTIFY` set, the notifier stays `None`.

## Consequences
- REQ-CF-3 is met for every table the daemon reads. `[status]` and `[focus]` are also read by each `status` and
  `focus` run.
- A banner already on screen stays on screen. The policy replaces or removes it through the new adapter wherever
  that adapter can address it:
  - terminal-notifier, by group;
  - the D-Bus client, through the ids in the shared id file;
  - not osascript, which can remove nothing.

  So a switch to osascript leaves the old banners until macOS clears them. The README says so.
- Environment overrides (`CLAUDE_BECKON_*`) still take effect only at daemon start. They are process
  environment, not the config file.

## Alternatives considered
- **A documented restart-required subset.** The spec forbids it ("no restart needed"), and the change is small.
- **Re-exec the daemon on any change.** This loses in-memory timers (grace, escalation, background grace) and
  would race the lock.

## Revisit trigger
- A new config table is read by the daemon at start: it must join `rewire`, or this ADR is superseded.
- An adapter gains state that cannot be swapped mid-run.

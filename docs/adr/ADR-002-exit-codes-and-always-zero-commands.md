# ADR-002: Exit-code helper, and hook/focus stubs exit 0

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T1
- **Requirement ids:** REQ-CL-5, REQ-CL-6, REQ-PL-3
- **Spec:** §9, §4.2; manifest cross-cutting invariant 1

## Context
The ticket says every stub exits 2 with "not implemented in this build". REQ-CL-6 says `hook` and `focus`
always exit 0, and invariant 1 says the hook never harms a session (exit 0, no output). Exit 2 from a Claude Code
hook is a blocking error for several events, so a stub hook exiting 2 would harm sessions once T3 installs it.
cobra also reports usage errors (unknown command, bad flag, wrong arguments) as plain errors, indistinguishable
from operational failures.

## Decision
- **Deviation from the ticket's stub rule, in favour of the spec:** `hook` is a silent no-op that exits 0 with
  no output whatever its arguments (flag parsing disabled); `focus` prints "not implemented in this build" on
  stderr and exits 0. Every other stub exits 2.
- One helper (`cmd/claude-beckon/exit.go`) maps results to codes: an `exitError` carries an explicit code
  (`usageErrorf`, `refused` → 2); any other error is 1 if the command ran and 2 if cobra rejected the
  invocation first. The root's `PersistentPreRunE` marks the point where a command starts running, after
  running cobra's required-flag and flag-group checks itself so those are usage errors too. Command annotations
  mark `hook`/`focus` as always-zero and `hook` as silent.
- Platform-specific commands (`init`, `uninstall`, `focus`, `notify`, `daemon …`, `hook`) carry a
  `native` annotation, inherited by subcommands; off macOS/Linux they refuse with "unsupported platform" (exit 2),
  except that `hook` stays a silent 0 and `focus` stays 0.

## Consequences
The CL-6 guarantees hold from the first build, and later tickets never touch the exit-code mapping, only RunE. A
subcommand that defines its own `PersistentPreRunE` would bypass the root's (cobra runs only the nearest); none
may do so without moving the logic.

## Alternatives considered
- Literal ticket rule (hook and focus exit 2): contradicts REQ-CL-6 and invariant 1.
- Classifying cobra errors by message text: brittle across cobra versions.

## Revisit trigger
cobra changes its hook order, or a command needs its own persistent pre-run hook.

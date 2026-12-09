# ADR-008: The init / uninstall / doctor step framework

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T3
- **Requirement ids:** REQ-CL-7, REQ-CL-9, REQ-F-2, REQ-CL-6, REQ-AG-1
- **Spec:** §11.1, §11.3, §9, §3.6; manifest § Phase gates & ownership notes (T3 owns the framework); invariant 8

## Context
T3 owns the step framework every installer after it extends: T6 adds the service, T7 the notifier bootstrap and
the Automation pre-flight, T11 the menubar plugin, T12 the systemd unit. Invariant 8 requires every installed
artifact to have an uninstall step and a doctor check in the ticket that installs it. REQ-CL-7 requires each init
step to be idempotent and shown by `--dry-run`. REQ-AG-1 fixes the `Agent` method set (`InstallHooks(dir)` and
so on), but those methods cannot express what the framework needs: de-duplicating several config dirs that share
one real file, showing an edit under `--dry-run` before it happens, and backing the file up first.

## Decision
- `internal/doctor` holds the framework: `Step{Name, Install(Options), Uninstall(Options), Check()}`, with
  `Options{DryRun, Force}`. Each action has an `Outcome` (Info < Unchanged < Skipped < Changed < Refused <
  Failed). `Run` installs steps in order and uninstalls them in reverse. `Report.Write` prints each step's
  actions marked `+ = - ! x`, then every step's notes. `init` and `uninstall` (`cmd/claude-beckon/init.go`) list
  their steps in `installSteps`; a later ticket appends its own step there.
- Exit status (REQ-CL-6): the worst outcome decides. Any `Failed` gives 1. Otherwise any `Refused` gives 2 (a
  refused operation: a file beckon will not edit). Everything else gives 0, including "nothing to do". The other
  targets are still processed when one is refused, so a broken profile does not block the rest.
- `--force` reinstalls what is already in place. For hooks, that rewrites handlers that are already exactly
  right; it never overrides a refusal. `uninstall` (the alias) takes `--dry-run`, and `init` takes `--dry-run`,
  `--force` and `--uninstall`. Both now take no positional arguments.
- The uninstall trailer (REQ-CL-9): for the default config location it prints `rm -rf <config dir>`. For a
  config named by `--config` or `CLAUDE_BECKON_CONFIG` it prints `rm <file>`, never `rm -rf` of a directory
  the user chose, which may hold other files. It prints `rm -rf <state dir>`, and the `cp <backup> <file>` line
  for each kept backup. Every path is POSIX-shell-quoted, so the lines paste as is. Only paths that exist are
  printed.
- The agent side is the optional interface `agent.HookInstaller` (`ConfigDirs`, `HookFile`, `EditHooks`,
  `InspectHooks`), beside T2's `HookCapturer`. `Agent` keeps the spec's methods (ADR-004), and the Claude Code
  adapter implements them on top of the same edit for callers that want one dir at a time (T7's `doctor --fix`).
  The neutral types `ConfigDir`, `HookEdit` and `HookState` live in `internal/agent/install.go`.
- `doctor.HooksStep` is the first step: REQ-CL-7 steps 1–3 (ADR-009), its uninstall, and a `Check` per real
  file (ok / warn / FAIL with evidence). T7's `doctor` prints it and adds the managed-settings overrides.

## Consequences
init, uninstall and doctor grow by appending steps, with no restructuring. A step reports, it does not print, so
the text layout is one function's concern, and T7 can render findings as JSON. T12 stamps REQ-CL-7/CL-9 once
every installer is in. The exit-2-on-refusal rule means a script that runs `init` on a machine with one broken
settings file sees a non-zero status even though the other files were installed. That is deliberate: the
operator has to look.

## Alternatives considered
- Extending `Agent` with dry-run and backup parameters: changes the spec's method set (REQ-AG-1, ADR-004).
- Exit 1 for an unparseable file (claude-readout's choice): REQ-CL-6 names "refused operation" as 2, and
  refusing a file beckon will not edit is exactly that.
- Stopping at the first refused file: leaves the remaining profiles uninstalled for no safety gain.

## Revisit trigger
A step needs an ordering other than install order / reverse install order, a step must run interactively, or T7
needs findings richer than `Finding{Check, Status, Evidence}`.

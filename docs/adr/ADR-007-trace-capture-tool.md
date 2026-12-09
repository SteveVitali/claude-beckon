# ADR-007: The trace-capture tool

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T2
- **Requirement ids:** REQ-TS-6, REQ-AR-4, REQ-A-18
- **Spec:** §13; research note 08 § Method

## Context
REQ-TS-6 commits the Phase 0 harness (a Python capture hook, a Python registry sampler, a bash runner and a
manual sanitising pass) as `tools/trace-capture/`. M2 records more fixtures with it (REQ-TS-1), so its output must
match the committed fixture format, and it must never touch the operator's `settings.json`.

## Decision
- One Go `main` under `tools/` (allowed by ADR-001's layout test, not shipped), stdlib plus internal packages:
  `hook` (the capture hook), `sample` (registry sampler), `run` (the `--settings` runner) and `sanitise`.
- `hook` reads ppid name and tty through `internal/proc` (no `ps` subprocess, unlike `capture.py`) and records only
  `CaptureEnv`: the product hook's keys, plus the research keys the Phase 0 traces held, never a credential key.
- `run` writes `<sandbox>/capture-settings.json` (never a file named `settings.json`) with one synchronous
  exec-form handler per documented event, and refuses a sandbox that is the home dir, under `~/.claude*` or under
  `-config-dir`, as given or after resolving symlinks. It drives headless scenarios; interactive ones are driven by
  hand with the same settings file.
- `sanitise` produces `events.jsonl` / `registry.jsonl` in the committed format (`dt` relative to the first event,
  home rewritten to `/Users/u`, env filtered to `CaptureEnv`). It **rejects** the whole fixture on any token-shaped
  string and writes nothing. It never redacts.

## Consequences
New fixtures come out of the same pipeline as the Phase 0 ones. A leak is fixed at its source and never silently
masked. A test keeps the committed fixtures inside the sanitiser's own rules.

## Alternatives considered
- Committing the Python spike as is: `capture.py` costs about 68 ms per event and shells out to `ps` on every one
  (note 10 F2).
- Redaction: it hides the leak and can leave half a token behind.

## Revisit trigger
A fixture needs a field the sanitiser drops, or Claude Code adds hook events the runner does not register.

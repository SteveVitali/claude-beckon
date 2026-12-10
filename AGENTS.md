# AGENTS.md — claude-beckon

claude-beckon (planned) watches every Claude Code session and posts native notifications, with click-to-focus to the
originating terminal, when a session needs input, finishes a turn, goes quiescent, has waited too long, or fails.
It also shows every session's true state at a glance. It joins the claude-readout / claude-hibernate / claude-as
family and is published on `SteveVitali/homebrew-tap`.

## Current phase: building. `orchestrate-build` SETUP done; the chain runs from `docs/build/LEDGER.md` (build worktree `~/claude-beckon-build`)

The repo holds planning memory only, in the `synthesize-spec` / `build-memory` layout:

| Path | Mode | What |
|---|---|---|
| `docs/brief.md` | frozen | The operator's original request, verbatim |
| `docs/research-ledger.md` | frozen | Planning ledger (DONE): theses, work rows, operator decisions (Q-1…Q-20), change log |
| `docs/research/NN_*.md` | frozen | Research notes in `docs/research/CONVENTIONS.md` finding format |
| `docs/design/` | frozen | Design notes (none yet) |
| `docs/claude-beckon-plan.md` | living | Plan draft 3 (pre-synthesis systems design sketch, Phase 0 folded in) |
| `testdata/traces/<scenario>/` | fixtures | Sanitised real hook + registry traces from Phase 0 (note 08); seed of the state engine's golden tests |
| `docs/claude-beckon-spec.md` | canonical | **The spec** v1.0 (153 REQ ids; §16 release scope; Appendix E review record). Start here |
| `docs/decomposition-prompt.md` | frozen | Hand-off: the `decompose-spec` run line, binding constraints, invariants |
| `docs/OUTLINE_TRACE.md` | living | Brief obligations → spec sections |

## Resuming

1. The planning ledger is frozen (`projectStatus: DONE`). Don't edit it; spec changes go through a spec amendment
   (decompose-spec's protocol), not the ledger.
2. Next step: `orchestrate-build ledger=docs/build/LEDGER.md` (SETUP, then each ticket via `implement-spec`), or by
   hand per `docs/tickets/00_MANIFEST.md`. GATE-G1 (MVP dogfood) stops the chain after T8.
3. Never relitigate a decided Q row or a ⚑ constraint. Nothing cited that was not read.

## Operator decisions so far (details in the Q register)
Own full stack (not native-first) · name claude-beckon · macOS first, Linux tier-2 · terminal-notifier 3.x for
delivery · Claude Code + agent-adapter seam · all four trigger families on by default · Go · resident daemon ·
Claude Code's built-in notifications stay on · headless sessions silent · banner at every Stop by default (Q-17,
configurable) · auto LaunchServices registration of terminal-notifier (Q-18) · no quiet hours (Q-19) · all Q rows decided and the spec
ratified.

## Environment notes
- `rg` is not installed on the operator's machine; use `grep`/`find`/`fd` in shell.
- iterm2.com rate-limits fetches (HTTP 429). Read the iTerm2 docs from `gnachman/iterm2-website`
  (`source/_includes/3.7/*.md`) via `gh api`.
- Operator's iTerm2 is 3.6.5 (Python API enabled); Claude Code 2.1.332–2.1.340 run concurrently; claude-as profile
  dirs `~/.claude-episteme*` host most sessions (their `settings.json` are symlinks to `~/.claude/settings.json`).
- Never edit the operator's live `settings.json` for experiments. Spikes use `claude --settings <file>` in a sandbox
  (`/private/tmp/beckon-spike/`: `capture.py`, `sampler.py`, `run.sh`; scratch, not committed). Use
  `CLAUDE_CONFIG_DIR=~/.claude-episteme` and `--model haiku` (the default account may be at its weekly limit).
- terminal-notifier 3.1 is installed, registered with LaunchServices and authorised on this Mac (note 14).
- Interactive Claude Code blocks a bare `sleep N` Bash call; use `for i in …; do …; sleep 5; done` in spikes.
- Every timestamp written to `docs/` comes from `date -u` at that moment, never an estimate.
- CI's lint runs the go.mod toolchain's gofmt (Go 1.23), which can disagree with a newer local gofmt on comment
  alignment: check with `$(GOTOOLCHAIN=go1.23.12 go env GOROOT)/bin/gofmt -l .` before pushing.

## Privacy (public repo)
`SteveVitali/claude-beckon` is public (ADR-020).
- Never commit the operator's real session titles, prompts about other work, private or unpublished project names,
  personal activity (e.g. which other app was frontmost), screenshots of the operator's screen, or any secret. That
  covers code, fixtures, docs, build records, commit messages and PR text.
- Write placeholders instead: `` `operator-session-A` ``, `` `other-project-A` ``, `` `other-work-prompt-A` `` in
  prose; `[operator session A]` inside the operator's quoted words; `` `(another app)` `` for activity; a
  syntax-valid form such as `operator-session-a` in fixtures.
- The private denylist lives at `~/.config/claude-beckon-dev/denylist` (0600, never committed). The repo's
  pre-commit and commit-msg hooks run the check (`tools/privacy-check.sh --install-hook`), and a worker runs
  `tools/privacy-check.sh --staged` itself before every commit. Exit 2 (no denylist) is never green. The hooks run a
  copy of the script: after changing it, re-run `--install-hook`.

## Build memory

This repo uses committed build memory (agent-skills `build-memory` v2). If you are running a
build ticket, read these first:

- **`docs/tickets/DEFERRALS.md` — read it first, every run.** It is the append-only ledger of
  owed work. If your ticket (or a landed prerequisite) unblocks an `OPEN` row, closing it is
  part of your run. Never delete a row; a deferral not in the file did not happen. *(Critical
  Gotcha: skipping this is how obligations silently vanish between sessions.)*
- **`docs/tickets/00_MANIFEST.md`** — the ticket chain: the authoritative order, the four
  build rules, the requirement-ID index. A human can drive the chain from it alone.
- **`docs/build/LEDGER.md`** — the machine state (`nextTicket`, `chainTip`, gate decisions).
  `orchestrate-build` and `drive-build.sh` parse it.
- **`docs/build/`** — the record of what happened: `runs/<ID>.md` (per-ticket run ledgers),
  `pr/<ID>.md` (PR bodies), `BUILD_INDEX.md` (one row per landed ticket), `readouts/` (gates).
- **`docs/adr/`** — decision records; `README.md` is generated (`build-memory adr-index`) —
  never hand-edit it.

Rules that hold across the build: contracts and history are **append-only** (amend by adding a
dated note or a new ADR, never by rewriting a landed file); PRs **stack** (each ticket forks
from the previous ticket's branch); a **gate is a pause, not a block**; **secrets never** enter
any ledger (record `provided: yes/no`); every date comes from `date -u`. Validate with
`bash <skills>/build-memory/scripts/check-build-memory.sh .`, and before a closeout commit with
`check-build-memory.sh . --staged` (history mode: protected records only gain lines, at their ends).

# AGENTS.md — claude-beckon

claude-beckon (planned) watches every Claude Code session and posts native notifications, with click-to-focus to the
originating terminal, when a session needs input, finishes a turn, goes quiescent, has waited too long, or fails.
It also shows every session's true state at a glance. It joins the claude-readout / claude-hibernate / claude-as
family and is published on `SteveVitali/homebrew-tap`.

## Current phase: spec ratified (canonical v1.0); next is `decompose-spec` (see `docs/decomposition-prompt.md`). No product code yet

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
2. Next step: run `decompose-spec` with the run line in `docs/decomposition-prompt.md`. Then `orchestrate-build`
   drives the tickets. The MVP (M1–M3) is a gate: dogfood it before M4.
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

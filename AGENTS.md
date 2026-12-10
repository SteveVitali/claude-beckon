# AGENTS.md — claude-beckon

## Purpose

claude-beckon watches every Claude Code session and posts native notifications, with click-to-focus to the
originating terminal, when a session needs input, finishes a turn, goes quiescent, has waited too long, or fails.
`claude-beckon status` shows every session's true state at a glance. It joins the claude-readout /
claude-hibernate / claude-as family and is published on `SteveVitali/homebrew-tap`.

## Status

- **Released: v1.0.0** (tag `v1.0.0` → commit 6d96121; GitHub release with four archives + `checksums.txt`;
  formula `SteveVitali/tap/claude-beckon`). The build chain (T1–T13, its inserts and tail rows) has landed; the machine
  state is `docs/build/LEDGER.md` (`CURRENT STATE`).
- **The spec is v1.1** (`docs/claude-beckon-spec.md`, GATE-ACCEPT amendments A-1…A-8). It is canonical: change
  it only through a spec amendment (decompose-spec's protocol, recorded in `docs/tickets/00_MANIFEST.md`).
- **Unreleased on main:** CAP.3's fixes, in `CHANGELOG.md` `## [Unreleased]`, ship as v1.0.1. The owed live checks
  `D-GA-1`…`D-GA-15` in `docs/tickets/DEFERRALS.md` are due before the v1.0.1 tag. `RELEASING.md` is the
  release process.

## Architecture

```
Claude Code ──hook stdin──▶ claude-beckon hook ──▶ spool/<unixnano>-<pid>.json
                                                          │
registry <cfg>/sessions/*.json, `claude agents --json` ──▶ daemon run (single writer)
                                                          ├─ state engine ─▶ state.json, events.log
                                                          ├─ policy ──────▶ notifier (terminal-notifier | osascript | D-Bus | notify-send)
                                                          └─ mutes.json, heartbeat, daemon.lock
banner click ─▶ claude-beckon focus --banner <key> ─▶ focus adapter (AppleScript, it2, tmux, wezterm, kitten, zed, code, attach)
status / watch / menubar ─▶ read state.json (daemon down: compute from the spool)
```

- The hook is the hot path: synchronous, abandons its work at a 40 ms internal deadline (50 ms budget), always
  exits 0, prints nothing. With the daemon down it starts a short-lived degraded-mode poster (`degraded.go`).
- The daemon is the only writer of `<state dir>/state.json` and `<state dir>/mutes.json`. The CLI reads them, or asks the daemon
  for a change with a command file in `spool/` (mute, unmute, snooze, seen, clear-banner; ADR-013).
- State dir: `${XDG_STATE_HOME:-~/.local/state}/claude-beckon/`; config:
  `${XDG_CONFIG_HOME:-~/.config}/claude-beckon/config.toml` (`internal/paths`).

## Key Files

Non-test Go lines, approximate.

| Path | Lines | Purpose |
|---|---|---|
| `cmd/claude-beckon/` | ~3.2k | The one shipped binary: every cobra command (`init`, `doctor`, `status`, `focus`, `daemon`, …) |
| `internal/agent/`, `internal/agent/claudecode/` | ~450, ~1.9k | Agent-adapter seam; the Claude Code adapter (hook payloads, registry, `claude agents`, settings install) |
| `internal/state/` | ~1.5k | The session state engine (spec §2): working, blocked, background, done, idle, error, exited |
| `internal/policy/` | ~1.0k | Which banners to post, replace, clear, digest and escalate (spec §5) |
| `internal/daemon/` | ~1.9k | The resident loop, lock, launchd/systemd service, health checks |
| `internal/notify/` | ~2.9k | Delivery adapters: terminal-notifier, osascript, D-Bus, notify-send (spec §6) |
| `internal/focus/` | ~1.9k | Terminal adapters and the degrade ladder: pane → app → nothing, never failing a click (spec §7) |
| `internal/presence/` | ~250 | Is the operator looking at that pane (frontmost app, current pane, idle, screen lock) |
| `internal/doctor/` | ~600 | The install/uninstall/check step framework behind `init`, `uninstall`, `doctor` |
| `internal/fileedit/` | ~600 | Safe edits of another program's files, Claude Code's settings file above all |
| `internal/config/` | ~650 | TOML config: defaults → file → environment → flags; validate; dump |
| `internal/hook/`, `internal/spool/` | ~150, ~450 | The hook hot path; the hook → daemon queue |
| `internal/ui/` | ~850 | Row rendering for `status`, `watch` and the menubar plugin |
| `internal/osa/`, `internal/proc/`, `internal/store/` | ~150, ~200, ~200 | AppleScript runner + injection-safe exec; process facts; the atomic state snapshot |
| `internal/shim/` | ~150 | Test harness: stand-ins for external programs that record their argv |
| `tools/trace-capture/` | ~550 | Dev tool (not shipped): records sanitised hook + registry traces into `testdata/traces/` |
| `testdata/traces/<scenario>/` | — | Golden traces of real sessions, replayed by `internal/state/golden_test.go` |
| `scripts/` | — | `release-check.sh` (snapshot rehearsal), `release-notes.sh`, `brew-smoke.sh` |
| `.goreleaser.yaml`, `install.sh` | — | Release archives + Homebrew formula; the checksum-verifying curl installer |

## Build & Test

```bash
go build ./...
go test -race ./...
go vet ./...
gofmt -l .                                    # CI uses the go.mod toolchain's gofmt (Go 1.23), see Gotcha 6
BECKON_HOOK_GATE=1 go test -p 1 -count=1 -run 'TestHookGate|TestHookNeverFails|TestRunEndsByTheDeadline|TestStatusLineGate' ./internal/hook/ ./cmd/claude-beckon/
shellcheck install.sh scripts/*.sh
scripts/release-check.sh                      # GoReleaser snapshot + the checks a release depends on (needs goreleaser)
tools/privacy-check.sh --tree                 # needs the private denylist; exit 2 = no denylist, never green
```

CI (`.github/workflows/ci.yml`) also runs the D-Bus/notify-send tests on Linux under `dbus-run-session` with
`BECKON_DBUS=1`, a Windows build, `go mod tidy` drift, gitleaks, and `brew` installs of the snapshot formula.

## Code Conventions

- **Dependencies:** cobra, go-toml/v2, `golang.org/x/sys`, `golang.org/x/term`; nothing else without an ADR
  (ADR-001, ADR-006).
- **No network:** no package of ours imports `net`, and the binary links no HTTP/RPC/mail/TLS client
  (`cmd/claude-beckon/deps_test.go`).
- **OS-specific code** sits behind build tags in the package that owns it, with a fallback file returning
  `platform.ErrUnsupported`, so the Windows build compiles.
- **External programs** run by absolute path with separate argv, no shell, data to AppleScript only through argv
  (`internal/osa`). Tests replace them with `internal/shim` stand-ins and assert the exact argv.
- **Exit codes** go through `cmd/claude-beckon/exit.go`: 0 ok, 1 operational failure, 2 usage or refused;
  `hook` and `focus` always exit 0 (ADR-002).
- **Decisions:** a deviation from the spec or a new owned decision gets an ADR in `docs/adr/` (template
  `_TEMPLATE.md`); regenerate the index with `bash <skills>/build-memory/scripts/adr-index.sh docs/adr`.

## Critical Gotchas

1. **Never touch the operator's live install.** No edits to the live `~/.claude/settings.json`, no `init`,
   `daemon stop`, `brew services` or banners on the operator's Mac unless the task says so. Experiments use
   `claude --settings <file>` in a sandbox.
2. **The repo is public (ADR-020).** See "Privacy" below; the commit hooks enforce it, never `--no-verify`.
3. **The hook must never slow or break a session.** No output, exit 0 on every path, work abandoned at the
   deadline. Any change under `internal/hook/` or `cmd/claude-beckon/hook.go` runs the hook gate above.
4. **Timing tests are load-sensitive.** ADR-030 measures them best-of-3 / median-of-3. Never relax a budget to
   get green; a flaky gate is a finding for its own ticket.
5. **The session registry is not a supported Claude Code interface.** Parse it tolerantly; a new field shape is
   a degrade, never a crash. Golden traces in `testdata/traces/` pin the real payloads.
6. **gofmt versions differ.** A newer local gofmt can disagree with CI's on comment alignment; check with
   `$(GOTOOLCHAIN=go1.23.12 go env GOROOT)/bin/gofmt -l .` before pushing.
7. **A tag push publishes nothing.** No workflow has a tag trigger; publishing is a manual step in
   `RELEASING.md` (ADR-026). Release notes come from `CHANGELOG.md` and are privacy-checked.
8. **One daemon per user.** `init`'s service (`com.claude-beckon.daemon` / `claude-beckon.service`) and
   `brew services` (`homebrew.mxcl.claude-beckon` / `homebrew.claude-beckon.service`) contend for `daemon.lock`;
   never run both on a test machine.

## Terminology

| Term | Meaning |
|---|---|
| session key | `<config dir>:<pid>:<start epoch s>`, the identity of a live session (`state.Key`) |
| banner key | `beckon.` + 12 hex of SHA-256(session key): the notification group and `focus --banner` argument |
| config dir / profile | a Claude Code config dir: `~/.claude`, or `~/.claude-<name>` (claude-as profiles) |
| background | the turn ended but shells, subagents or background tasks still run (not "waiting for you") |
| degraded mode | the daemon is down (heartbeat > 30 s old): the hook starts a detached `hook-post` child for a needs-input or done banner; `status` computes from the spool |
| attach tab | a terminal tab running `claude attach <job>` for a `claude --bg` session, reused on the next click |
| presence | the operator is looking at that pane: banners are held back, `done` is marked seen |
| owed leg | a live check not yet run, carried as an `OPEN` row in `docs/tickets/DEFERRALS.md` |

## Docs map

`docs/README.md` holds the modes. Living: `README.md`, `SKILL.md`, `RELEASING.md`, `CHANGELOG.md`,
`docs/CAPABILITIES.md`, `docs/OUTLINE_TRACE.md`. Canonical: `docs/claude-beckon-spec.md` (amend, don't edit).
Frozen planning record: `docs/brief.md`, `docs/research-ledger.md` (`projectStatus: DONE`; Q-1…Q-20),
`docs/research/`, `docs/decomposition-prompt.md`; `docs/claude-beckon-plan.md` is a superseded sketch.
Report-only: `docs/tickets/`, `docs/build/`, ADR bodies. Never relitigate a decided Q row or a ⚑ constraint.

## Operator decisions (details in the Q register)
Own full stack (not native-first) · name claude-beckon · macOS first, Linux tier-2 · terminal-notifier 3.x for
delivery · Claude Code + agent-adapter seam · all four trigger families on by default · Go · resident daemon ·
Claude Code's built-in notifications stay on · headless sessions silent · banner at every Stop by default (Q-17,
configurable) · auto LaunchServices registration of terminal-notifier (Q-18) · no quiet hours (Q-19) · MIT
licence (T13).

## Environment notes
- `rg` is not installed on the operator's machine; use `grep`/`find`/`fd` in shell.
- iterm2.com rate-limits fetches (HTTP 429). Read the iTerm2 docs from `gnachman/iterm2-website`
  (`source/_includes/3.7/*.md`) via `gh api`.
- Operator's iTerm2 is 3.6.5 (Python API enabled; no `it2`); several Claude Code versions run concurrently;
  claude-as profile dirs `~/.claude-episteme*` host most sessions (their settings files are symlinks to
  `~/.claude/settings.json`).
- Record fixtures with `go run ./tools/trace-capture run|sample|sanitise` (sandbox `/private/tmp/beckon-trace`,
  `--model haiku` by default); it registers its hook only through `claude --settings <sandbox file>`. Use
  `-config-dir ~/.claude-episteme` when the default account is at its weekly limit.
- terminal-notifier 3.1 is installed, registered with LaunchServices and authorised on this Mac (note 14).
- Interactive Claude Code blocks a bare `sleep N` Bash call; use `for i in …; do …; sleep 5; done` in spikes.
- Every timestamp written to `docs/` comes from `date -u` at that moment, never an estimate.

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
  build rules, the requirement-ID index, the spec amendment log. A human can drive the chain from it alone.
- **`docs/build/LEDGER.md`** — the machine state (`nextTicket`, `chainTip`, gate decisions).
  `orchestrate-build` and its driver script parse it.
- **`docs/build/`** — the record of what happened: `runs/<ID>.md` (per-ticket run ledgers),
  `pr/<ID>.md` (PR bodies), `BUILD_INDEX.md` (one row per landed ticket), `readouts/` (gates),
  `COVERAGE_MATRIX.csv` (every REQ id's verdict and layer).
- **`docs/adr/`** — decision records; `README.md` is generated (`build-memory adr-index`) —
  never hand-edit it.

Rules that hold across the build: contracts and history are **append-only** (amend by adding a
dated note or a new ADR, never by rewriting a landed file); PRs **stack** (each ticket forks
from the previous ticket's branch); a **gate is a pause, not a block**; **secrets never** enter
any ledger (record `provided: yes/no`); every date comes from `date -u`. The layout contract is
`<skills>/build-memory/layout.md` in agent-skills. Validate with
`bash <skills>/build-memory/scripts/check-build-memory.sh .`, and before a closeout commit with
`check-build-memory.sh . --staged` (history mode: protected records only gain lines, at their ends).

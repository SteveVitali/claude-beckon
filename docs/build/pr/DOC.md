# DOC — Docs refresh: human-facing docs and AGENTS.md match the shipped build

## Summary
This is the last tail row. It brings the human-facing docs and the agent docs in line with what the composed
build does and what v1.0.0 released. It changes no code.

- **refresh-repo-docs.** The detector reported nothing to fix: 0 broken references and 0 stale suspects. I still
  audited every claim in the living docs against the code, because the ticket asks for that. The audit found 2
  wrong claims, about 20 imprecise ones that a reader could act on, and the deferral ids that GATE-ACCEPT
  replaced.
- **agent-docs (refresh).** The root `AGENTS.md` still described the planning phase ("planning memory only", spec
  v1.0, next step SETUP), and the detector flagged 5 critical issues. I rewrote it for the released product. It
  now has 0 issues and keeps its "Build memory" section.

Ticket: `docs/tickets/19_DOC__docs-refresh.md`. Spec: `docs/claude-beckon-spec.md` v1.1.

## What changed
- **`README.md`**
  - Windows: `uninstall`, `unmute` and `snooze` also refuse with exit 2. The hook and `focus` exit 0. The old text
    put both in the exit-2 list. *(wrong)*
  - Exit codes: the hook and `focus` always exit 0.
  - How `init` finds config dirs: `$CLAUDE_CONFIG_DIR`, plus `~/.claude` when it exists; marked `<dir>-<name>`
    profiles beside either; and `sources.config_dirs`. It also posts one test banner on macOS (ADR-029).
  - `snooze --for` is documented.
  - `config edit` follows `--config` / `CLAUDE_BECKON_CONFIG` and writes a starter file when there is none.
  - The values `attach_terminal` takes. The background-session row now matches ADR-032 (waived for v1).
  - What `CLAUDE_BECKON_CONFIG_DIRS` and `CLAUDE_BECKON_NO_NOTIFY` do. The config example points at `config dump`
    for the keys it leaves out.
  - "Runs": the presence queries (`osascript`, `tmux list-clients`, `wezterm cli list-clients`, `kitten @ ls`),
    `claude agents --json`, and what `plutil` is for.
  - "Writes": `spool/` also carries the CLI's commands.
  - `uninstall` leaves Homebrew's service to `brew services stop`.
  - CI allows doctor's `notifier` FAIL on Linux runners.
- **`SKILL.md`**
  - `init` and `doctor --fix` can post a banner, so "ask before anything visible" now names them. *(wrong)*
  - The `doctor --json` and `status --json` shapes.
  - `doctor --fix` starts the daemon, and restarts it only when its heartbeat is stale.
  - `snooze --for`.
  - A refused config change shows in doctor's `config reload` row.
  - Headless rows are listed under their parent.
- **`RELEASING.md`**
  - The Windows binary runs `status`, `watch`, `config`, `doctor` and `version`, not just `status`. *(wrong)*
  - How `install.sh` resolves a release.
  - Only the host binary's version is checked.
  - The release footer.
  - The Actions path tests on Linux only.
  - What the smoke workflow runs: four runners, `brew test`, `init`, and the Linux `notifier` exception.
  - A checklist item: close the DEFERRALS rows due before the tag (v1.0.1: D-GA-1…D-GA-15).
- **`docs/CAPABILITIES.md`:** the rows name the deferrals that now carry each owed leg (D-GA-1…D-GA-14), with a
  dated "re-stated by DOC" note. The Ghostty/WezTerm/kitty attach tab is marked waived (ADR-032). No status
  changed.
- **`docs/README.md`:** spec v1.1, a `CAPABILITIES.md` row (living), and the source of the traces.
- **`AGENTS.md`:** rewritten, about 200 lines. It covers:
  - the sections: purpose, status, architecture, key files, build and test, conventions, critical gotchas,
    terminology, docs map;
  - the environment notes that are still true, with the spike scratch dir replaced by `tools/trace-capture`;
  - the privacy rules, unchanged;
  - the "Build memory" section, which carries the DEFERRALS-first Critical Gotcha and the append-only and
    stacked-PR rules.
- **`CLAUDE.md`:** the `@AGENTS.md` bridge (agent-docs §2.3).
- **Not changed:** `CHANGELOG.md` (its claims check out, its released 1.0.0 section is history, and no entry is
  invented). Also untouched, as report-only: the spec text, the frozen planning docs, `docs/tickets/`,
  `docs/build/` (except this run's own records) and the ADR bodies. `docs/adr/README.md` regenerates with no diff.

## Design decisions
- **Full audit despite an empty worklist.** The detector judges staleness by commit recency. The docs were last
  edited in CAP.3, alongside the code they cite (cbf2d59), so it flagged nothing. A claim-by-claim pass was the only way to meet AC3.
- **Runtime paths in AGENTS.md are written as `<state dir>/state.json` and `<skills>/…`.** The detector reads a
  bare backticked `state.json` as a missing repository file.
- **The Build memory section is the build-memory template, with one change.** "`drive-build.sh`" becomes "its
  driver script", because the detector flags the template's own `drive-build.sh` as a missing file. This is a
  tooling seam for agent-skills, reported below.

## Live state cited (AC4)
- **Production surface, read-only**, each probe one `gh` read with its sha256 in `docs/build/runs/DOC.md` E1:
  - **P1:** release v1.0.0, published 2026-12-10T19:02:35Z, with 4 archives + `checksums.txt`; the tag is on
    6d96121. Read 2026-12-10T21:25:37Z.
  - **P2:** tap formula v1.0.0, with the terminal-notifier dependency and both service labels pinned. Read
    2026-12-10T21:25:37Z.
  - **P3:** smoke run 48623638920, success on 6d96121. Read 2026-12-10T21:25:38Z.
- **The stack's CI**, from `ci-boundary.sh --ledger docs/build/LEDGER.md --stack --no-wait`: recorded in
  `docs/build/runs/DOC.md` E5 with its `read_at`.

## Verification
- `go build ./...` and `go vet ./...` pass.
- `gofmt -l .` is empty, with both the local and the go1.23.12 toolchain.
- `shellcheck install.sh scripts/*.sh` passes.
- `go test -race ./...` passes. This includes `TestReadmeNamesEveryInstalledArtifact`, the REQ-CL-10 invariant over
  the README.
- `tools/privacy-check.sh --tree` exits 0.
- Both detectors are clean (0 broken refs; agent-docs 0 issues).
- `check-build-memory.sh .` and `--staged` pass.

## Requirement ids
REQ-E-1 (Alternatives section kept), REQ-CL-10 (README "What it touches", superset kept and widened), REQ-TS-7 and
REQ-PR-9 (the capability matrix and the README's verified/documented-only marks). All of these are
re-verified, not newly implemented. DOC owns no id in the manifest index.

## Acceptance criteria → evidence
| AC | layer | status | evidence |
|---|---|---|---|
| refresh-repo-docs detector: 0 broken references | engineered | met | 92 docs, 0 broken, 0 stale (run ledger E2) |
| agent-docs detector: 0 critical; Build memory present | engineered | met | 1 doc, 0 issues (E2); `AGENTS.md` `## Build memory` |
| every changed claim verified against code | engineered | met | run ledger evidence report: each edit → file:line |
| live-read: CI stack read + production probes ≤ 24 h | live-executed (read-only) | met | E1 P1–P3 with sha256; E5 ci-boundary `read_at` |
| universal phase-gate AC | engineered | met | verification above; no ADR (no deviation); no deferral opened or closed; BUILD_INDEX + LEDGER in the closeout commit |

## Findings for the orchestrator
- **Tooling seam (agent-skills).** The build-memory `AGENTS-build-memory.md` template names `drive-build.sh` in
  backticks, and the agent-docs detector flags that as a missing file (critical) in every repo that uses the
  template.
- The published v1.0.0 formula's caveats still say Linux `init` cannot see Homebrew's unit. That was true for
  v1.0.0. The corrected caveat is already in `.goreleaser.yaml` for v1.0.1.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

# T13 — Release: GoReleaser, tap formula, install.sh, README, SKILL.md

- **Sequence:** 15 of 19 · **Phase:** M7 · **Kind:** ticket
- **Tag:** v1.0
- **base_branch:** current checkout
- **Depends on:** HUMAN-H1
- **Run:** `implement-spec spec=docs/tickets/15_T13__release.md`
- **Gate status:** none
- **Live stage:** operator-gated: after the operator tags v1.0.0, a clean-account `brew install` + `brew services start` + `doctor`
- **Production mutations:** tag v1.0.0 · GitHub release · tap commit — only on the operator words recorded under HUMAN-H1; rollback: delete the release/tag, revert the tap commit
- **Size budget:** 1500 changed lines excl. generated/fixtures

## Goal
Ship v1.0.0 the family way: GoReleaser artefacts and checksums, the tap formula with the terminal-notifier dependency and a `service` block, a checksum-verifying `install.sh`, README (Alternatives, What it touches, Uninstall, readout-segment recipe), SKILL.md, RELEASING.md and CHANGELOG, plus a CI release dry-run.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §14 in full
- `docs/claude-beckon-spec.md` §11.4 REQ-CL-10
- `docs/claude-beckon-spec.md` §1.4 REQ-E-1
- `docs/claude-beckon-spec.md` §12 REQ-PL-1
- `docs/claude-beckon-spec.md` §16 REQ-PR-9
- `docs/research/20_distribution.md`
- `~/claude-readout/{.goreleaser.yaml,install.sh,RELEASING.md,SKILL.md}` (models)
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. GoReleaser config (`brews:` with `dependencies: terminal-notifier (os: mac)`, `service:` running `daemon run`), darwin/linux × amd64/arm64 + checksums; Windows zip built, not published (REQ-F-1, REQ-F-6, REQ-PL-4)
2. `install.sh` verifying checksums; `go install` reports `dev` (REQ-PL-4)
3. README incl. Alternatives (iTerm2 3.7 native status, leading hook scripts) and What it touches; SKILL.md; RELEASING.md; CHANGELOG (REQ-E-1, REQ-CL-10, REQ-F-5)
4. CI: GoReleaser snapshot dry-run, shellcheck `install.sh` (REQ-TS-8)
5. macOS first-class verification pass and the v1.0.0 scope check (REQ-PL-1, REQ-PR-9)

## Out of scope
- publishing a Windows package
- flipping the repo public (operator decision, HUMAN-H1)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] `goreleaser release --snapshot --clean` passes in CI *(deterministic · layer: engineered)*
- [ ] after the operator tags v1.0.0: `brew install SteveVitali/tap/claude-beckon` installs, `brew services start claude-beckon` runs the daemon, `doctor` is green on a clean account *(agentic · layer: public)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-CL-10, REQ-E-1, REQ-F-1, REQ-F-5, REQ-F-6, REQ-PL-1, REQ-PL-4, REQ-PR-9, REQ-TS-8

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- Production mutations: the tag, the GitHub release and the tap commit happen only on the operator's explicit words (HUMAN-H1 records them).

> Amended 2026-12-10: A-4, A-5, spec v1.1 (manifest § Spec amendments applied; operator approval, LEDGER GATE DECISIONS 2026-12-10T21:17:22Z): REQ-F-9 now names the labels the formula pins with the service `name` DSL, `homebrew.mxcl.claude-beckon` (macOS) and `homebrew.claude-beckon` (Linux, `homebrew.claude-beckon.service`), which Appendix D reserves (ADR-026, ADR-027). REQ-CL-10 now reads "The README lists at least:" with the ADR-026 §7 superset (`launchctl`, `systemctl --user`, `notify-send`, … ; `dbus-ids.json`, Homebrew's service files).

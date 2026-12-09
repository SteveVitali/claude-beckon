# T1 — Scaffold, configuration and the agent-adapter seam

- **Sequence:** 1 of 19 · **Phase:** M1 · **Kind:** ticket
- **Tag:** mvp
- **base_branch:** current checkout
- **Depends on:** nothing
- **Run:** `implement-spec spec=docs/tickets/01_T1__scaffold-config-agent-seam.md live_verification=false`
- **Gate status:** none
- **Live stage:** offline-only
- **Production mutations:** none
- **Size budget:** 1600 changed lines excl. generated/fixtures

## Goal
Create the Go module, the cobra command tree with every v1 command registered (stubs where a later ticket owns the behaviour), XDG paths, the TOML configuration, the agent-neutral event and observation types with the `Agent` interface, CI, and the no-network dependency test. Later tickets fill in commands without restructuring.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §0.2, §1.3–§1.4
- `docs/claude-beckon-spec.md` §3.1 (components), §3.6 (agent seam)
- `docs/claude-beckon-spec.md` §9 (CLI surface), §10 (configuration)
- `docs/claude-beckon-spec.md` §12 REQ-PL-3
- `docs/claude-beckon-spec.md` §13 REQ-TS-8 (CI shape)
- `docs/claude-beckon-spec.md` §16 (milestones)
- Appendix D (reserved strings)
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. Go module `github.com/SteveVitali/claude-beckon` (go ≥ the version in the readout repo), layout `cmd/claude-beckon/` + `internal/…` as listed in Notes (REQ-AR-1)
2. cobra root with every command of §9 registered, `version [--json]`, `completion`, global `--config`/`--no-color`; stubs exit 2 with "not implemented in this build" until their ticket lands (REQ-CL-5)
3. exit-code convention 0 / 1 / 2 enforced by a shared helper (REQ-CL-6)
4. `internal/config`: TOML load with defaults equal to §10, precedence defaults → file → env (`CLAUDE_BECKON_*`) → flags, `config path|edit|validate|dump`, unknown keys reported not fatal (REQ-CF-1, REQ-CF-2)
5. `internal/agent`: agent-neutral `Event`/`Observation` types (§2.4 vocabulary) and the `Agent` interface; an empty `claudecode` package registered as the only agent (REQ-AG-1, REQ-AG-2)
6. Windows: build succeeds; platform-specific packages compile to no-ops reporting "unsupported platform" (REQ-PL-3)
7. CI (GitHub Actions): macOS + Linux unit tests blocking, Windows build-only, `go vet`, `gofmt -l`, and a deps test that fails if any package in the binary's graph is a network client (as in claude-readout) (REQ-F-4, REQ-PR-7, REQ-E-2)

## Out of scope
- hook behaviour (T2)
- settings.json writes (T3)
- state engine (T4)
- config hot-reload in the daemon (T6, REQ-CF-3)
- release tooling (T13)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] `go build ./...` succeeds for darwin/linux/windows × amd64/arm64 *(deterministic · layer: engineered)*
- [ ] `claude-beckon config dump` with no file prints exactly the §10 defaults; an env override and a flag each win over the file in tests *(deterministic · layer: engineered)*
- [ ] the deps test fails when a network package is imported (proven by a temporary negative test case in the same PR's test) *(deterministic · layer: engineered)*
- [ ] every §9 command is listed by `--help`; unimplemented ones exit 2 *(deterministic · layer: engineered)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-AG-1, REQ-AG-2, REQ-AR-1, REQ-CF-1, REQ-CF-2, REQ-CL-5, REQ-CL-6, REQ-E-2, REQ-F-4, REQ-PL-3, REQ-PR-7

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- Owns the package layout (a shared decision): `cmd/claude-beckon`, `internal/{agent,agent/claudecode,config,paths,spool,proc,state,store,daemon,policy,notify,focus,osa,presence,doctor,ui}`, `tools/trace-capture`. Later tickets add files inside these packages, never new top-level layouts, without an ADR.
- Owns the dependency policy: cobra + go-toml (as claude-readout); any further dependency needs an ADR in its ticket.
- Greenfield repo: no code anchors yet. The model is `~/claude-readout` (cmd/, internal/, `.github/workflows/ci.yml`, `cmd/claude-readout/deps_test.go`); re-confirm at build time.

# Run ledger — DOC · Docs refresh (human-facing, then agent-facing)

- **Spec:** docs/tickets/19_DOC__docs-refresh.md
- **Base:** stevenvitali/claude-beckon-capstone @ 103dfd6 (PR #20, GATE-ACCEPT records + spec v1.1, open at start). PR base `main`.
- **Branch:** stevenvitali/claude-beckon-docs
- **Config:** implement-spec, live_verification=false; autonomous=true; worktree /Users/stevenvitali/claude-beckon-build; Live stage none; Production mutations: none (read-only probes of the release surface only)
- **Harness:** claude-code/claude-opus-5-5[1m]/subagent
- **Skills:** agent-skills 7b8089f (/Users/stevenvitali/agent-skills-extstate-fix)
- **Started:** 2026-12-10T21:24:30Z
- **Closed:** 2026-12-10T21:38:09Z
- **ci:** pass #21@8da756f (brew-rehearsal (macOS) 48652797305; brew-rehearsal (Linux, brew services) 48652797305; brew-rehearsal (Linux, init first) 48652797305; test (macos-latest) 48652797305; test (ubuntu-latest) 48652797305; windows-build 48652797305; lint 48652797305; privacy 48652797305; release-rehearsal 48652797305)

## Deferrals read
I read `docs/tickets/DEFERRALS.md` before planning. The OPEN rows are D-GA-1…D-GA-15 (the owed live legs, trigger
"before the v1.0.1 tag", owner operator) plus rows that GATE-ACCEPT carried into them. DOC is a docs row with no
live stage. It closes none of them, because each needs a live run on hardware or a desktop that DOC may not use.
It opens none, because every owed item already has a row. The docs now name the D-GA rows (CAPABILITIES, RELEASING).

## Requirements
1. Invoke `refresh-repo-docs` and follow it completely, honoring `docs/README.md`'s mode table.
2. Invoke `agent-docs` (refresh mode) and follow it; the "Build memory" section generated from `docs/build/README.md`.
3. Correct README(s), living `docs/`, CHANGELOG, guides, examples against the composed build; verify every claim.
4. Refresh the AGENTS.md hierarchy with a "Build memory" section.
5. Out of scope: historical/frozen build memory (report-only), architectural decisions.

## Acceptance criteria
- AC1 refresh-repo-docs' detector reports no broken references after the run *(deterministic)*
- AC2 agent-docs' freshness detector reports 0 critical issues; "Build memory" section present *(deterministic)*
- AC3 every changed claim verified against the current code *(agentic)*
- AC4 *(live-read)* CI read of the stack (`ci-boundary.sh --stack --no-wait` + read_at) and a production probe record (id, date -u, result, sha256) ≤ 24 h old at the commit
- AC5 universal phase-gate AC (verification green, ids stamped, deferrals, ADRs, BUILD_INDEX + LEDGER, operating clauses)

## Plan
1. refresh-repo-docs: run the detector. It reported 0 broken refs and 0 stale suspects, so the worklist was empty.
   The ticket asks for every claim to be verified, so I ran a **full** claim-by-claim audit of the living docs
   (README, SKILL, RELEASING, CHANGELOG, docs/CAPABILITIES, docs/README, docs/OUTLINE_TRACE).
   - Three fresh-context verifier subagents read the docs against the code, report-only.
   - I re-read the code behind every finding before editing.
2. Fix with minimal diffs. Frozen and historical docs are report-only: the planning docs, the spec text,
   `docs/tickets/`, `docs/build/` and the ADR bodies. The CHANGELOG's released 1.0.0 section is history.
3. agent-docs refresh: rewrite the stale root AGENTS.md (the "planning only" phase). Keep the true environment
   notes, the privacy rules and the Build memory section (template from build-memory). Add the CLAUDE.md bridge.
4. Re-run both detectors. Run the repo's own checks (build, vet, gofmt at both toolchains, shellcheck,
   `go test -race ./...`, privacy-check) and regenerate the ADR index (no diff expected).

## Test matrix
DOC changes no code, so it adds no test. The README is guarded by the existing invariant test
`TestReadmeNamesEveryInstalledArtifact` (cmd/claude-beckon/dist_test.go, REQ-CL-10), which must stay green. DOC
adds no living-record pin (BM-TEST-01).

## Progress
- 2026-12-10T21:24:30Z started; branch cut from 103dfd6.
- Ran the detectors. refresh-repo-docs: 0/0. agent-docs: 5 critical, all from environment and tool names that
  read as file paths.
- Verifier subagents returned 2+2 wrong claims and about 20 imprecise ones; I checked each against the code.
- Edited README, SKILL, RELEASING, docs/CAPABILITIES, docs/README and AGENTS.md, and added CLAUDE.md.
- Detectors re-run: 0 broken refs; agent-docs 0 issues.

## Gap table
| item | required layer | achieved layer | status | evidence |
|---|---|---|---|---|
| AC1 refresh-repo-docs detector: no broken refs | engineered | engineered | met | `check-repo-docs-freshness.sh .`: 92 docs, 0 broken, 0 stale (E2) |
| AC2 agent-docs detector 0 critical; Build memory section present | engineered | engineered | met | `check-agent-docs-freshness.sh .`: 0 issues (E2); AGENTS.md `## Build memory` |
| AC3 every changed claim verified against code | engineered | engineered | met | E3 table: each edit → the code that proves it |
| AC4 live-read: CI stack read + prod probe ≤ 24 h | live-executed (read-only) | live-executed (read-only) | met | E1 (probes P1–P3, sha256) and E5 (ci-boundary stack read, read_at) |
| AC5 universal gate: verification green, ids stamped, deferrals, ADRs, BUILD_INDEX/LEDGER, clauses | engineered | engineered | met | E4 (build/vet/fmt/shellcheck/test/privacy); no ADR (no deviation, no owned decision); no deferral; closeout commit |
| In scope 1: human-facing docs corrected | engineered | engineered | met | README, SKILL, RELEASING, CAPABILITIES, docs/README diffs |
| In scope 2: AGENTS.md hierarchy + Build memory section | engineered | engineered | met | AGENTS.md rewritten; CLAUDE.md bridge |
| Out of scope: frozen/historical not rewritten | — | — | met | `git diff --stat` touches no file under docs/tickets, docs/build (but this run's own records), the spec, research, ADR bodies |
| Invariant: generated docs not hand-edited | — | — | met | `adr-index.sh docs/adr` regenerated → no diff |
| Clause: dates from the clock | — | — | met | every stamp here from `date -u` |
| Clause: harness in header | — | — | met | header `Harness:` |

## Evidence log
- **E1 production probes (read-only, `gh`, all exit 0):**
  - P1 `gh release view v1.0.0 --repo SteveVitali/claude-beckon --json …`, read 2026-12-10T21:25:37Z,
    sha256 183ec575d0d301179baa8759a031da072168c374f50ad76eedb3a53fc3e66eb3. Published 2026-12-10T19:02:35Z, not
    a draft or prerelease. Assets: checksums.txt plus the four darwin/linux amd64/arm64 tar.gz. The tag v1.0.0
    (annotated 61fbfbc) points at 6d96121 (`git ls-remote`).
  - P2 `gh api repos/SteveVitali/homebrew-tap/contents/Formula/claude-beckon.rb`, read 2026-12-10T21:25:37Z,
    sha256 a03a604f55d319397da75f4a0af42052e300e797639516a4466a9799b9a018ec. Blob 1baba02: version "1.0.0",
    `depends_on "terminal-notifier" if OS.mac?`, `service` name macos `homebrew.mxcl.claude-beckon` and linux
    `homebrew.claude-beckon`, runs `daemon run`. Last tap commit for the file: 0195a39 "claude-beckon v1.0.0".
  - P3 `gh run list --workflow smoke.yml --limit 3`, read 2026-12-10T21:25:38Z,
    sha256 16cb8a72f9eb471b870788293d891c648916eccc7848ec9cbf3806501f01da60. Run 48623638920
    (workflow_dispatch on 6d96121) completed with conclusion success.
  - Finding: the **published** formula's caveats still say Linux `init` cannot see Homebrew's unit. That is true of
    v1.0.0. `.goreleaser.yaml` on main already carries the corrected caveat for v1.0.1, so no docs change.
- **E2 detectors:**
  - `check-repo-docs-freshness.sh .`: 92 docs, 0 broken, 0 stale, before and after.
  - `check-agent-docs-freshness.sh .`: 5 critical before. After the first rewrite, 4 critical (runtime file names
    `state.json`, `settings.json`, and the agent-skills path `skills/build-memory/layout.md`). After those were
    written as `<state dir>/…` / `<skills>/…`, 0 issues.
- **E3 claim corrections (each re-read in code):** see the evidence report table.
- **E4 verification:** `go build ./...`, `go vet ./...` ok. `gofmt -l .` is empty with both the local and the
  go1.23.12 toolchain. `shellcheck install.sh scripts/*.sh` ok. `tools/privacy-check.sh --tree` exit 0.
  `adr-index.sh docs/adr`: no diff.
- **E5 stack CI reads (`ci-boundary.sh`, BM-CI-01):**
  - `--ledger docs/build/LEDGER.md --stack --no-wait`, read_at 2026-12-10T21:25:51Z. It resolved the chainTip
    PR #20@103dfd6 (GATE-ACCEPT records + spec v1.1): pending, with 8 of 9 checks pass or running.
  - The same read at 2026-12-10T21:34:09Z and `--pr 20 --stack --no-wait` at 2026-12-10T21:37:41Z: #20 is still
    pending on its single `privacy` check (run 48650878336). All its other 8 checks pass. Not this ticket's to fix
    or re-run.
  - `--pr 21 --stack` (bounded wait), read_at 2026-12-10T21:37:31Z: **pass** #21@8da756f, 9/9 checks, run
    48652797305. The stack walk is #21 alone: its base is `main`, which is not an open PR's head. #21's
    `privacy` job (gitleaks over the full history, which includes #20's commits) passed.
- **E4b tests:**
  - `go test -race ./...` passes in all 22 packages. This includes `TestReadmeNamesEveryInstalledArtifact`.
  - I ran the AGENTS.md hook-gate line (`BECKON_HOOK_GATE=1 …`) to check it works as written. The first run
    failed in `internal/hook` while the machine's load average was about 80; `cmd/claude-beckon` passed.
  - The re-run of `internal/hook` passed (3.7 s, load average 52).
  - DOC changes no code. This is the load sensitivity that ADR-030 and Gotcha 4 describe; I relaxed nothing.

## Evidence report
**Claim corrections, each re-read in the code before editing (E3):**

| doc | claim (before) | code that decides it | fix |
|---|---|---|---|
| README | Windows: hook and `focus` refuse with exit 2; `uninstall`/`unmute`/`snooze` unlisted | `cmd/claude-beckon/root.go:163,207-218` (native refuse; always-zero wins), annotations `hook.go:26`, `focus.go:46`, `mute.go:29,39,48`, `init.go:61`; `root_test.go:88-129` | list corrected |
| README | exit codes with no hook/focus exception | `root.go:32-35,216` | "The hook and `focus` always exit 0" |
| README | init's config-dir discovery | `internal/agent/claudecode/dirs.go:17-75,105-122` | rule restated; init posts one test banner (`internal/notify/bootstrap.go:51-70`, ADR-029) |
| README | `mute`/`snooze` row lacks `snooze --for` | `snooze --help` (built binary) | added |
| README | `config edit` opens only the XDG path | `cmd/claude-beckon/config.go:99-131`, `internal/paths` ConfigFile | `--config`/env file, starter file |
| README | `attach_terminal` values unstated; "not supported yet" | `internal/config/config.go:77`, `internal/focus/focus.go:240-260`, ADR-032 | values listed; row says the app only |
| README | config_dirs comment "~/.claude-* are found anyway" | `dirs.go:117-118` (marked dirs only) | "its profiles" |
| README | env vars unexplained | `internal/config/load.go:105-130` | `:`-separated replace; NO_NOTIFY any non-false |
| README | "Runs" omits presence queries, `claude agents`; plutil "for doctor and menubar" | `internal/focus/presence.go:15,143,177,227`, `internal/agent/claudecode/agents.go:55`, `internal/focus/doctor.go:88-121` | added / restated |
| README | `spool/` = the hook's | `internal/spool/command.go:14-27` | events + CLI commands |
| README | uninstall stops and removes "the daemon service" | `internal/daemon/service.go:217-235` | init's; Homebrew's left to `brew services stop` |
| README | CI `doctor` with no FAIL | `.github/workflows/ci.yml` brew-rehearsal matrix `--allow-fail notifier` | Linux exception stated |
| SKILL | only `notify --test` is visible | `bootstrap.go:66-68` (init posts), `cmd/claude-beckon/doctor.go:145-157` (fix on unauthorised) | init / doctor --fix named |
| SKILL | `doctor --json` = `{check,status,evidence}` | `doctor.go:50-57`, `internal/doctor/doctor.schema.json` | `{schema, checks, fixed}` |
| SKILL | `status --json` = session array | `cmd/claude-beckon/status.go:54-85` | `{schema, source, sessions}` |
| SKILL | `--fix` "restarts the daemon" | `doctor.go:160-192` | start; restart when stale; Linux Homebrew unit left |
| SKILL | `status --all` "indents" headless | `internal/ui/ui.go:105-145` | under its parent when shown |
| SKILL | every change applies | `internal/daemon/daemon.go:480-488`, `doctor.go:240-246` | refused file → `config reload` row |
| RELEASING | Windows binary runs `status` only | as README row 1 | five commands |
| RELEASING | install.sh reads the release via the API | `install.sh:14-20,90-108` | API only for latest |
| RELEASING | "the binaries report their version" | `scripts/release-check.sh:108-125` | host binary |
| RELEASING | empty body without `--release-notes` | `.goreleaser.yaml:93-95` footer | footer only |
| RELEASING | Actions re-runs the tests | `.github/workflows/release.yml:20,36-38` (ubuntu) | "(on Linux)" |
| RELEASING | smoke = install, services, doctor | `.github/workflows/smoke.yml:16-48`, `scripts/brew-smoke.sh:14-22,99` | four runners, version, brew test, init, Linux notifier exception |
| RELEASING | (gap) owed rows before the tag | GATE DECISIONS 2026-12-10T21:17:22Z, DEFERRALS D-GA-1…15 | checklist item |
| CAPABILITIES | D-T8-3, D-T9-4, D-T10-1…9, D-T11-1/2, D-T12-3, D-T10-10 | DEFERRALS D-GA-1…15 "DEFERRED-AGAIN of …"; D-T10-10 WONTFIX, ADR-032 | ids re-stated + dated note |
| docs/README | spec v1.0; no CAPABILITIES row; traces "Phase 0" | spec header v1.1; `testdata/traces/` I1–I7 from T9 | updated |
| AGENTS.md | "planning memory only", spec v1.0, next SETUP, spike scratch paths | probes E1; LEDGER; `tools/trace-capture/main.go:1-10`, `run.go:90-94` | rewritten |

**Checked, unchanged:**
- CHANGELOG `[Unreleased]`: `cmd/claude-beckon/daemon.go:224-248` (Linux `daemon status`),
  `internal/daemon/systemd.go:150-165`, and `service.go:185,276,365,380`.
- CHANGELOG `[1.0.0]` is released history, so it was not rewritten.
- `brew trust`: `brew help trust` on this machine (Homebrew 7.0.19).
- README "within 10 ms": `TestStatusLineGate` in the CI hook gate.
- README "What it touches" names: `TestReadmeNamesEveryInstalledArtifact`.

**Gap-analysis summary.** The detectors gave an empty worklist, so every correction came from the full audit. Two
results needed iteration:
- The first AGENTS.md draft re-triggered 4 detector criticals from runtime file names. They are now written as
  `<state dir>/…`.
- The build-memory template's `drive-build.sh` reference is a template-vs-detector seam. It is reported, not
  patched in agent-skills.

**Not run:** no live stage. `scripts/release-check.sh` was not run, because DOC changes no release input and CI's
`release-rehearsal` runs it on the PR.

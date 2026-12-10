# Run ledger — T8b · Scrub the operator's private text from the public tree, and guard against it coming back

- **Spec:** docs/tickets/09a_T8b__public-repo-scrub.md (process insert; authority LEDGER GATE DECISIONS 2026-12-10T08:35:54Z)
- **Base:** stevenvitali/claude-beckon-t8a-procstart @ 46da499c9156c53fc720b659a69d8f7ae7e2083f (the chainTip head that carries the contract; the contract's known-hit list was written at 7a67449, whose docs and fixtures are byte-identical to 46da499 for every listed file). PR base `main` (PR #10 merged).
- **Branch:** stevenvitali/claude-beckon-t8b-scrub
- **Config:** implement-spec full rigor; autonomous=true; worktree /Users/stevenvitali/claude-beckon-build; Live stage operator-machine local (two announced local writes, below), no sessions, no banners
- **Harness:** claude-code/claude-opus-5-5[1m]/subagent
- **Skills:** agent-skills 7b8089f (/Users/stevenvitali/agent-skills-extstate-fix)
- **Started:** 2026-12-10T08:53:40Z

> **Privacy rule for this file.** It holds no private text: hits are named by `file:line`, category and placeholder
> only; the denylist's contents and the real→placeholder mapping live outside the repo.

## Deferrals read
`docs/tickets/DEFERRALS.md` read 2026-12-10T08:53:40Z. No OPEN row is unblocked by T8b: D-T4-1…D-T4-6 and D-T7-4
are T9's; D-T8-3 waits on the operator's iTerm2 ≥ 3.7. Nothing to close here.

## Boundary reads
- LEDGER head (CURRENT STATE: nextTicket T8b, chainTip stevenvitali/claude-beckon-t8a-procstart, harness
  claude-code/claude-opus-5-5[1m]/subagent = this session; no switch). OPEN FINDINGS: the D-T4-1 tree-mode false
  positive (tooling seam, 2026-12-10). GATE DECISIONS rows 2026-12-10T08:34:53Z (HUMAN-H1 repo visibility: public),
  2026-12-10T08:35:54Z ("Forward scrub + guard (Recommended)") and 2026-12-10T08:53:15Z (tap token, T13's).
- build-memory `layout.md` § Modes and § History mode; `check-history.sh` classifier, `run_closed`, handlers.
- Baseline at 46da499 (2026-12-10T08:55Z): `go build ./...` and `go test ./...` green (Go 1.27.4 local).

## Local writes (announced before they happen; consent rule, contract "Live stage")
The operator's decision "Forward scrub + guard" authorises both. Nothing else outside the repo is written.
1. **The private denylist** `~/.config/claude-beckon-dev/denylist` (mode 0600, dir 0700), plus the real→placeholder
   mapping beside it (`~/.config/claude-beckon-dev/placeholders`, 0600). Never committed; contents never recorded.
2. **Two git hooks** (`pre-commit`, `commit-msg`, each marked as written by `tools/privacy-check.sh --install-hook`)
   and the script copy `beckon-privacy-check.sh`, in the shared hooks dir
   `/Users/stevenvitali/claude-beckon/.git/hooks` (`core.hooksPath` unset at every scope, read 2026-12-10T08:55Z).
   `git worktree list` at 2026-12-10T08:53:40Z — the hooks cover all three:
   - `/Users/stevenvitali/claude-beckon` (main checkout, `main`)
   - `/Users/stevenvitali/.pr-chain-merge/wt-cb` (pr-chain-merge, detached)
   - `/Users/stevenvitali/claude-beckon-build` (this worktree)
   No existing `pre-commit`/`commit-msg` hook (only `*.sample`).

## Requirements
- R1 inventory `docs/build/reports/T8b-redaction-inventory.md`: one row per hit from passes (a)–(j) with `#`,
  `file:line at base`, category, class (P/F/X/G), placeholder, disposition; a re-runnable Derivation section with no
  private string (private strings only via `-f <denylist>`); class-test result.
- R2 one placeholder scheme: prose code spans `operator-session-A` / `other-project-A` / `other-work-prompt-A`;
  `[operator session A]` inside operator verbatim quotes; `` `(another app)` `` for activity; fixtures a
  syntax-valid lowercase form; Claude Code suffixes ` (N)` / ` (Branch)` may stay; mapping only outside the repo.
- R3 class test per row in a throwaway clone (`check-build-memory.sh . --staged`); expected no P rows; OPEN FINDINGS
  line on the three run ledgers whose `Closed:` sits in a body section.
- R4 F/X redactions in one commit with nothing else; a dated one-line redaction note at the end of each changed doc;
  fixtures/Go take no note; `--staged` clean before it.
- R5 P commit only if P rows (expected: none → skipped, ADR-020 says so).
- R6a privacy rule in AGENTS.md (near Environment notes) and a `Project rule — privacy (public repo)` bullet at the
  end of the manifest's `## Operating rules`.
- R6b `tools/privacy-check.sh`: bash 3.2, `set -f`; denylist path/format/0600/outside the product config dir;
  patterns via a 0600 temp file and `-f`; modes `--tree`, `--staged`, `--text`, `--self-test`, `--install-hook`;
  paragraph-joined matching; output `path:line: denylist entry #k` only; exits 0/1/2.
- R6c the private denylist seeded from the inventory (full strings, 2–3-word title fragments, pass-(i) names), each
  entry matching zero public text at HEAD; entry count recorded here, never contents.
- R6d CI `privacy` job: `fetch-depth: 0`, gitleaks v8.30.1 (release tarball, sha256-checked), `gitleaks git
  --redact` over full history, then `--self-test`; no denylist in CI.
- R7 ADR-020 (authority, scope decisions, placeholders, class test + result, exception record or "none", guard +
  rejected alternatives, later redaction needs a new operator decision, revisit trigger), added after the last
  redaction, index regenerated.

## Acceptance criteria
- AC1 Inventory complete, Derivation + class-test result, `--text` on it exits 0 *(engineered)*
- AC2 Zero hits both ways: base export `--text` exits 1 with reported paths = in-scope rows' files; head `--tree`
  exits 0 and placeholders in place; PR-text export `--text` exits 0 *(engineered)*
- AC3 Validator: tree mode shows only the D-T4-1 false positive; `--staged` clean before every commit; `--range
  <fork>..HEAD` exits 0 *(engineered)*
- AC4 Guard works: (i) CI `privacy` job green; (ii) live pre-commit + commit-msg refusals, output index-only, `--tree`
  0 after removal; (iii) missing denylist → exit 2 for `--tree`/`--staged`; (iv) hooks from the main checkout on an
  empty index exit 0 *(live-executed)*
- AC5 Rules + ADR-020 + index *(engineered)*
- AC6 gitleaks re-run at the end over all refs and the PR-text export: 0 leaks or triaged *(engineered)*
- AC7 universal phase-gate AC *(agentic)*

## Plan
1. Inventory passes (a)–(j) into the scratchpad (private), then the committed inventory with placeholders only.
2. Denylist + mapping outside the repo (write 1).
3. `tools/privacy-check.sh` + CI job + rules; self-test on macOS bash 3.2; commit 1 (guard), `--staged` clean.
4. `--install-hook` (write 2); live demos (AC4 ii–iv).
5. Class test per row in a throwaway clone; redactions; commit 2 (redactions only).
6. Base-export / head / PR-text checks; gitleaks re-runs; inventory, ADR-020, index, PR body; commit 3; PR; CI;
   closeout commit 4.

## Test matrix
| AC | test | kind |
|---|---|---|
| AC4 (i) | `--self-test`: planted synthetic title → exit 1 for `--tree`, `--staged`, `--text`, incl. a line-wrapped variant, planted text absent from output; exit 0 after removal; exit 2 with no denylist, an empty-entry denylist, a non-0600 denylist | unit (script), CI |
| AC4 (ii) | live `git commit` refused by pre-commit (wrapped entry #1 in a scratch file) and by commit-msg | live |
| AC4 (iii) | `BECKON_PRIVACY_DENYLIST=<missing>` → `--tree`/`--staged` exit 2 | deterministic |
| AC4 (iv) | hook script from the shared hooks dir, cwd the main checkout, empty index → exit 0 | live |
| AC2 | base export exit 1 + path set; head `--tree` 0; PR export 0 | deterministic |
| AC3 | `check-build-memory.sh` tree / `--staged` / `--range` | deterministic |
| X rows | `go test -race ./...` green after the fixture string change | unit |

## Progress
- 2026-12-10T08:53:40Z branch created from 46da499; orient reads done.
- 2026-12-10T09:00:14Z write 1 done: the private denylist (0600, dir 0700) and the placeholder mapping (0600).
  Entry count and exclusions are recorded under "Denylist" below (never contents).
- 2026-12-10T09:05:00Z guard written: `tools/privacy-check.sh` (modes `--tree`, `--staged`, `--text`, `--self-test`,
  `--install-hook`), CI `privacy` job (gitleaks v8.30.1 release tarball, sha256
  551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb checked against the release's checksums file and a
  local download), `.gitleaks.toml`, AGENTS.md § Privacy, manifest `Project rule — privacy (public repo)`.
  - `--self-test`: 19 checks pass on macOS (bash 3.2.57, BSD awk) and in an `ubuntu:24.04` container (mawk 1.3.4).
  - Self-test mutations (scratch copies): no paragraph pass → 8 failures; output echoing the line → 5; mode check
    loosened → 1; empty-entry check removed → 1; `--staged` a no-op → 4; no whitespace collapse → 8. The
    existence-check removal is equivalent (the mode check still exits 2).
  - gitleaks triage (2026-12-10T09:03Z, `gitleaks git --redact --log-opts=--all`, 47 commits): 3 findings, all rule
    `generic-api-key` on beckon banner keys (`beckon.` + 12 hex, ADR-014), not credentials:
    `internal/notify/terminalnotifier_test.go` (commits bc3b432, 3bc26a4 — the latter only on a local wip branch)
    and `docs/build/reports/GATE-G1-live-evidence.md:37` (1479da2). Allowlisted in `.gitleaks.toml` by rule AND
    path AND the banner-key shape; a negative check (same key at another path, a random key at the same dir) is
    still flagged. After the allowlist: 0 leaks over all refs and over HEAD's history.

# T8b — Scrub the operator's private text from the public tree, and guard against it coming back

## Summary
An inserted process ticket (contract `docs/tickets/09a_T8b__public-repo-scrub.md`). The repo has been public since
2026-12-09T07:39:44Z. The leak audit found no credentials, but the tree held the operator's real session titles, a
private project's name and incidental personal activity. Under the operator's decision "Forward scrub + guard"
(LEDGER GATE DECISIONS 2026-12-10T08:35:54Z) this PR:
- **redacts** 15 in-scope strings in place with placeholders (7 docs, 1 fixture), each changed doc carrying a dated
  redaction note;
- **adds a guard**: `tools/privacy-check.sh` against a private denylist that never enters the repo, pre-commit and
  commit-msg hooks, a privacy rule in AGENTS.md and the manifest, and a CI `privacy` job (gitleaks v8.30.1 over the
  full history + the guard's self-test);
- **records** the scope, placeholder scheme, class test and guard in ADR-020.

This is a forward scrub: earlier commits keep the original text (no history rewrite, no force-push, no GitHub text
edited). The redaction diff necessarily shows the removed text; it is already public in history.

**REQ ids: none (process insert, ADR-020).** Serves cross-cutting invariant 9 for private non-secret text.

## What changed
- `tools/privacy-check.sh` (new; bash 3.2, `set -f`, macOS + ubuntu): `--tree`, `--staged`, `--text <file|dir>`,
  `--self-test`, `--install-hook`. Patterns reach `git grep` only through a 0600 temp file (`-f`). Each file is
  matched line by line and paragraph-joined (wrapped strings, markdown escapes). A hit prints only
  `path:line: denylist entry #k`. Exit 0 clean · 1 hit · 2 denylist missing/unreadable/not 0600/empty entry.
- `.github/workflows/ci.yml`: `privacy` job (`fetch-depth: 0`; gitleaks release tarball checked against its sha256;
  `gitleaks git --redact`; `--self-test`). `.gitleaks.toml`: default rules + one allowlist for the triaged
  banner-key false positives (`generic-api-key` on `beckon.<12 hex>`), scoped by rule AND path.
- `AGENTS.md` § Privacy (public repo); `docs/tickets/00_MANIFEST.md` operating rule "Project rule — privacy".
- Redactions (commit `c665ada`, nothing else in it): `docs/claude-beckon-plan.md`, `docs/research-ledger.md`,
  `docs/research/01_…`, `09_…`, `18_…`, `docs/build/reports/GATE-G1-live-evidence.md`, `docs/build/runs/T8a.md`,
  `internal/state/testdata/registry-bg-spare-6659.json` (the `name` field only).
- `docs/build/reports/T8b-redaction-inventory.md`: every hit by `file:line`, category, class, placeholder and
  disposition; kept classes with reasons; the class test; a re-runnable Derivation (no private string in it).
- `docs/adr/ADR-020` + regenerated index; run ledger `docs/build/runs/T8b.md`.

## Design decisions
- **Class test, not a path list:** each row's substitution staged alone in a throwaway clone and judged by
  `check-build-memory.sh --staged` → 0 violations for all 15 rows (positive control caught) → no history-protected
  rows, **no history-mode exception used**.
- **The denylist stays private** (`~/.config/claude-beckon-dev/denylist`, 0600); CI never sees it, so CI proves the
  script's logic, not its coverage. The hooks live in the shared hooks dir, so branches without `tools/` are
  covered. Rejected: a committed denylist, an Actions secret, generic title patterns, the history-policy `exempt`
  rule, a `memory_guard` hook (ADR-020).
- **Kept:** claude-as profile tokens, username/home paths, versions, usage remarks, machine-local ids, sandbox text
  (reasons in the contract and ADR-020).

## Verification
- **Base measured:** the fork point exported (`git archive 46da499`) → `privacy-check.sh --text` exit 1, 43 hit lines
  on 14 distinct lines in 8 files = exactly the files of inventory rows 1–15; every known hit reported.
- **Head:** `--tree` exit 0; every row's placeholder present at its line (`git show HEAD:<file>`).
- **PR text:** PRs #1–#10 exported (titles, bodies, comments, reviews) to the scratchpad → `--text` exit 0;
  `gitleaks dir --redact` 0 leaks.
- **Guard live (this worktree, hooks installed):** a staged file holding denylist entry #1 wrapped across two lines →
  pre-commit refused (exit 1); a commit message holding entry #1 → commit-msg refused (exit 1); output names only
  `path:line` and the entry index; after removal `--tree` exit 0. Missing denylist → `--tree`/`--staged` exit 2.
  From the main checkout (`main`, no `tools/`), empty index → the hook exits 0.
- **Self-test:** 23 checks on macOS (bash 3.2, BSD awk) and ubuntu 24.04 (mawk); 15 mutations of the script: 13
  caught, 2 equivalent (defensive fail-closed branches).
- **Validator:** `check-build-memory.sh --staged` 0 before every commit; `--range 46da499..HEAD` 0; tree mode shows
  only the known D-T4-1 false positive.
- **Product:** `go test -race ./...` green (the fixture change only renames a `name` value no test reads).
- **gitleaks:** 3 findings over all refs, all `generic-api-key` on banner keys (`beckon.<12 hex>`), triaged and
  allowlisted by rule AND path AND shape; 0 after. CI `privacy` job runs it over the full history.
- **Fresh-context review:** 1 major (git colour config could blind `--staged`), 5 minors, 4 nits; all fixed or
  documented (run ledger § Review triage).

## Acceptance criteria → evidence
| AC | layer | status | evidence |
|---|---|---|---|
| Inventory complete, Derivation, class test, `--text` 0 | engineered | met | `docs/build/reports/T8b-redaction-inventory.md` |
| Zero hits both ways (base 1 / head 0 / PR text 0) | engineered | met | run ledger E-base, E-head, E-prtext, E-rerun |
| Validator (tree, `--staged`, `--range`) | engineered | met | run ledger gap table AC3 |
| Guard works: CI privacy job; live hooks; missing denylist 2; main checkout 0 | live-executed | met (CI: this PR's `privacy` check) | run ledger E-guard, E-missing, E-main |
| Rules + ADR-020 + index | engineered | met | AGENTS.md § Privacy; manifest rule; `docs/adr/ADR-020-…` |
| gitleaks re-run at the end (all refs + PR text) | engineered | met | run ledger E-gitleaks |
| Universal phase-gate AC | agentic | met | run ledger, BUILD_INDEX, LEDGER |

Deviation: `--staged` uses `--diff-filter=ACMRT` (the contract says `ACMR`): a type change was a false negative
(ADR-020). No history-mode exception. Deferrals: none opened, none closed.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

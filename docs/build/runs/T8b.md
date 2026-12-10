# Run ledger — T8b · Scrub the operator's private text from the public tree, and guard against it coming back

- **Spec:** docs/tickets/09a_T8b__public-repo-scrub.md (process insert; authority LEDGER GATE DECISIONS 2026-12-10T08:35:54Z)
- **Base:** stevenvitali/claude-beckon-t8a-procstart @ 46da499c9156c53fc720b659a69d8f7ae7e2083f (the chainTip head that carries the contract; the contract's known-hit list was written at 7a67449, whose docs and fixtures are byte-identical to 46da499 for every listed file). PR base `main` (PR #10 merged).
- **Branch:** stevenvitali/claude-beckon-t8b-scrub
- **Config:** implement-spec full rigor; autonomous=true; worktree /Users/stevenvitali/claude-beckon-build; Live stage operator-machine local (two announced local writes, below), no sessions, no banners
- **Harness:** claude-code/claude-opus-5-5[1m]/subagent
- **Skills:** agent-skills 7b8089f (/Users/stevenvitali/agent-skills-extstate-fix)
- **Started:** 2026-12-10T08:53:40Z
- **Closed:** 2026-12-10T09:26:37Z — PR #11 (base main), code head c2291cc
- **ci:** pass #11@c2291cc (test (macos-latest) 48513946350; windows-build 48513946350; test (ubuntu-latest) 48513946350; lint 48513946350; privacy 48513946350)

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
- 2026-12-10T09:00Z (after the 09:00:14Z clock read) write 1 done: the private denylist (0600, dir 0700) and the placeholder mapping (0600).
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
- 2026-12-10T09:05:16Z commit 1 `1f4eba6` (guard, CI, rules, this ledger): `privacy-check.sh --staged` exit 0;
  `check-build-memory.sh . --staged` 0 violations.
- ≤ 2026-12-10T09:05:36Z write 2 done: `tools/privacy-check.sh --install-hook` → pre-commit, commit-msg and
  `beckon-privacy-check.sh` (byte-identical to `tools/privacy-check.sh` at 1f4eba6) in
  `/Users/stevenvitali/claude-beckon/.git/hooks`; `core.hooksPath` unset.
- ≤ 2026-12-10T09:08:58Z class test (throwaway clone at 1f4eba6, one row staged alone per run): 15/15 rows exit 0, 0
  violations → **no P rows**; positive control (one-character edit to a line of closed `T6.md`) → `append-only ·
  docs/build/runs/T6.md · 20 · append-only`. Deliverable 5 (P commit) skipped.
- 2026-12-10T09:08:58Z redactions applied (15 substitutions, 7 dated notes); `go test -race ./...` green;
  `--staged` 0 and `check-build-memory.sh . --staged` 0 violations; commit 2 `c665ada` (redactions only; the
  installed hooks ran and passed).
- 2026-12-10T09:10:44Z inventory written (`docs/build/reports/T8b-redaction-inventory.md`); `--text` on it exit 0.
- ≤ 2026-12-10T09:12:21Z fresh-context review dispatched (spec + diff + ledger only).

## Denylist
Seeded just after 2026-12-10T09:00:14Z from the inventory: **33 entries** (8 for the title family: the full title and 2–3-word
distinctive fragments, including the hyphenated form; 1 auto-generated title; 1 activity string; 14 private
repository names from pass (i); 9 unpublished project names from the home-dir listing). Not entered: 1
auto-generated title that equals a public Claude Code command name, 1 generic app name, and the other pass-(i)
names under the contract's rules. Every entry
matches zero public text at HEAD (`--tree` exit 0) and in the PR-text export (`--text` exit 0).

## Evidence log
- **E-guard (AC4 ii, live, this worktree, hooks installed):**
  - `awk '<print denylist entry #1 with its first space turned into a newline>' $DL > guard-demo.md; git add
    guard-demo.md; git commit -m "guard demo (pre-commit)"` → **exit 1**, refused by the pre-commit hook; output
    6 lines `guard-demo.md:<1|3>: denylist entry #<k>` (entries #1, #2, #7 at the paragraph start 1; #3, #4, #5 on
    line 3) + the one-line hint; no text. HEAD unchanged (1f4eba6). File unstaged and removed.
  - `git commit --allow-empty -F <msg file holding "demo " + entry #1>` → **exit 1**, refused by the commit-msg
    hook; output `…/worktrees/claude-beckon-build/COMMIT_EDITMSG:1: denylist entry #<1,2,3,4,5,7>`; no text. HEAD
    unchanged.
  - After removal and the redaction commit: `tools/privacy-check.sh --tree` → **exit 0**.
- **E-missing (AC4 iii):** `BECKON_PRIVACY_DENYLIST=/nonexistent/denylist` → `--tree` **exit 2**, `--staged` **exit 2**
  ("denylist missing or unreadable …").
- **E-main (AC4 iv):** cwd `/Users/stevenvitali/claude-beckon` (branch `main`, no `tools/`), index empty:
  `.git/hooks/pre-commit` → **exit 0**; `bash .git/hooks/beckon-privacy-check.sh --staged` → **exit 0**. Same in the
  pr-chain-merge worktree `/Users/stevenvitali/.pr-chain-merge/wt-cb` (read-only `--staged`, empty index) → exit 0.
- **E-base (AC2):** `git archive 46da499 | tar -x -C <scratch>`; `--text <scratch>` → **exit 1**; 43 hit lines on 14
  distinct lines in 8 files = the 8 files of inventory rows 1–15; each line maps to a row; every known hit of the
  contract's Load list reported.
- **E-head (AC2):** `--tree` → **exit 0**; `git show HEAD:<file> | sed -n <line>p` holds the row's placeholder for all
  15 rows.
- **E-prtext (AC2, pass h):** PRs #1–#10 exported (titles, bodies, issue comments, reviews, review comments: 41
  files; no comments or reviews exist) → `--text <export>` **exit 0**. No GitHub text hit → no stop-and-ask.
- **E-unit:** `go test -race ./...` green after the fixture change (before commit 2, ≤ 2026-12-10T09:08:58Z + the run); `--self-test` 19/19 on macOS
  and ubuntu 24.04; shellcheck: info-level notes only (SC2012 `ls -ld` for the mode, SC2015, SC2016 — intended).
- **E-rerun (final script, 2026-12-10T09:21:13Z, hooks refreshed by `--install-hook`, copy byte-identical):** base
  export exit 1 (43 lines / 14 distinct lines / 8 files, unchanged); head `--tree` 0; PR export 0; pre-commit demo
  exit 1 (6 index-only lines + hint); commit-msg demo exit 1 (7 lines, index-only); `--tree` after removal 0; main
  checkout pre-commit 0; missing denylist `--staged` 2, `--tree` 2. `--self-test` 23/23 on macOS and ubuntu 24.04.
- **E-mut2 (review fixes):** removing `--no-color` → 2 failures; `ACMRT`→`ACMR` → 2; no backslash strip → 8; no
  XDG check → 1; old continuation strip → 8; a hook that always exits 2 → 1; not reading the file → 9. The
  read-failure marker (`$TMP/failed`) is a defensive fail-closed branch no harness case reaches (mutation-equivalent).

## Review triage (fresh-context reviewer: spec + diff + ledger; report 2026-12-10, no private text in it)
| # | sev | finding | disposition |
|---|---|---|---|
| 1 | major | `color.grep=always`/`color.ui=always` made `--staged` (and the hook) miss a staged hit | fixed: `--no-color` on every `git grep` and the `git diff`; self-test case under `GIT_CONFIG_PARAMETERS` |
| 2 | minor | paragraph-pass read failures unchecked | fixed: `para_files` checks each reader and awk's status, exit 2 on failure |
| 3 | minor | `--diff-filter=ACMR` misses a type change (symlink → file) | fixed: `ACMRT` (deviation, ADR-020); self-test case |
| 4 | minor | continuation lines strip only `>`; `//`, `#`, `*`, `\|` wraps missed | fixed: strip leading `[ \t>#/*\|-]+`, trailing `[ \t\|]+`; an alnum-only join was rejected (it would make a fragment entry match public text) |
| 5 | minor | self-test gaps: no clean commit through the hooks, no line-number assertion, backslash/XDG untested | fixed: all four added (23 checks) |
| 6 | minor | wording in this ledger's Denylist section and inventory pass (i) | fixed (neutral counts) |
| 7 | nit | same-entry wrapped copy hidden while a line hit exists in the paragraph | documented (script comment, ADR-020) |
| 8 | nit | `--text` basename pathspec globbing | fixed: `:(literal)` |
| 9 | nit | hooks run a snapshot copy | documented (AGENTS.md, ADR-020); hooks re-installed after every change |
| 10 | nit | `curl` without retry | fixed: `--retry 3` |
| Q6 | — | profile tokens: keep (argument recorded in ADR-020) | kept |

## Gap table
| item | required layer | achieved layer | status | evidence |
|---|---|---|---|---|
| AC1 inventory | engineered | engineered | met | `docs/build/reports/T8b-redaction-inventory.md` (15 rows, K1–K12, class test, Derivation); `--text` exit 0 |
| AC2 zero hits both ways | engineered | engineered | met | E-base, E-head, E-prtext, E-rerun |
| AC3 validator | engineered | engineered | met | tree: only the D-T4-1 false positive; `--staged` 0 before commits 1, 2, 3 and the closeout; `--range 46da499..HEAD` 0 |
| AC4 guard | live-executed | live-executed | met (CI leg: see `ci:` at close) | E-guard, E-missing, E-main, E-rerun; CI `privacy` job on the PR |
| AC5 rules + ADR | engineered | engineered | met | AGENTS.md § Privacy; manifest rule; ADR-020 (all deliverable-7 items + Q6 + deviation); index regenerated |
| AC6 gitleaks at the end | engineered | engineered | met | E-gitleaks (closeout) |
| AC7 universal | agentic | agentic | met | this ledger; BUILD_INDEX/LEDGER at close |
| D1 inventory / D2 placeholders / D3 class test / D4 F+X commit / D5 P commit | engineered | engineered | met / met / met / met (`c665ada`) / n-a (no P rows) | inventory; ADR-020 |
| D6a–d rule, script, denylist, CI | engineered | engineered | met | commits 1f4eba6 + commit 3; Denylist section |
| D7 ADR-020 after the last redaction | engineered | engineered | met | commit 3 |
| Out of scope: no history rewrite, no force-push, no GitHub text edit, no product logic, no trace-capture/validator/agent-skills change | — | — | met | `git diff 46da499` touches only the listed files; `internal/` only the fixture's `name` |
| Invariants 1–8, 10 untouched; invariant 9 extended | — | — | met | no product code changed; `go test -race ./...` green |
| Operating clauses (clock, CI read, layers, no living pins, append-only, gate words verbatim, harness) | — | — | met | stamps from `date -u`; self-test asserts no living record |
| Size budget 400 | — | 400 | met | `git diff --numstat 46da499` over script, CI, `.gitleaks.toml`, AGENTS.md, manifest, ADR-020 = 400 |
- **E-ci (AC4 i):** PR #11 checks all pass at c2291cc (run 48513946350): the `privacy` job verified the gitleaks
  tarball's sha256, scanned 49 commits ("no leaks found"), then `--self-test` 23/23 on ubuntu.
- **E-gitleaks (AC6, final, 2026-12-10T09:26:23Z):** gitleaks 8.30.1. `gitleaks git --redact --log-opts=--all` over
  the repo after `git fetch` (60 commits on all refs) → 0 leaks (exit 0), with `.gitleaks.toml`'s one triaged
  allowlist (3 banner-key false positives, see 09:05:00Z entry). Fresh PR-text export (PRs #1–#11, 44 files) →
  `gitleaks dir --redact` 0 leaks; `privacy-check.sh --text` exit 0.

## Evidence report
- **PR:** https://github.com/SteveVitali/claude-beckon/pull/11 (base `main`); commits `1f4eba6` guard, `c665ada`
  redactions only, `c2291cc` inventory + ADR-020 + review fixes; closeout follows.
- **ACs:** AC1–AC7 met at their required layers (gap table); AC4 live-executed (hooks on this machine) + CI pass.
- **Gap analysis:** the review found a real false negative (git colour config blinding `--staged`) and a type-change
  miss; both closed with tests. A hyphenated variant of the title family (plan:345) was not in the contract's
  known-hit list and was found by pass (a).
- **Verification:** self-test 23/23 (macOS, ubuntu, CI); 15 mutations (13 caught, 2 equivalent); base export exit 1
  → head exit 0 → PR text exit 0; history mode 0 at every commit and over the range; `go test -race ./...` green.
- **Deviations:** `--diff-filter=ACMRT` instead of `ACMR` (ADR-020). No history-mode exception (no P rows). Script
  changes after the redaction commit landed in commit 3 (the contract's order put the guard first; the plan is
  revisable). Deferrals: none opened, none closed.
- **Not run:** nothing owed; the denylist's coverage is by construction only (inventory), which ADR-020 states.

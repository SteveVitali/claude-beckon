# T8b — Scrub the operator's private text from the public tree, and guard against it coming back

- **Sequence:** 9a of 21 · **Phase:** M4 · **Kind:** ticket
- **Tag:** inserted (operator decision: public-repo scrub) · docs + dev tooling only
- **base_branch:** current checkout
- **Depends on:** T8a (the chainTip); runs after GATE-G1 PASSED (LEDGER GATE DECISIONS 2026-12-10T08:30:16Z)
- **Run:** `implement-spec spec=docs/tickets/09a_T8b__public-repo-scrub.md`
- **Gate status:** none. Authority: LEDGER GATE DECISIONS 2026-12-10T08:35:54Z, HUMAN-H1 "scrub of the public repo", the operator's words "Forward scrub + guard (Recommended)". Nothing is asked of the operator, except in the stop cases under Notes.
- **Live stage:** operator-machine local, no sessions.
  - The worker writes one file outside the repo: the private denylist (deliverable 6c).
  - It installs two git hooks (pre-commit, commit-msg) into the hooks dir that this repository's worktrees share.
  - It reads PR text with `gh`, read-only.
  - No banners, no Claude Code sessions, no clicks, and no change to `~/.claude*`, `~/.config/claude-beckon/` or `~/.local/*`.
  - Announce both writes in the run ledger first, naming every worktree the hooks will cover (`git worktree list`).
- **Production mutations:** none. Editing GitHub PR titles, bodies or comments is **not** authorised. A hit in PR text is a stop-and-ask (Notes).
- **Size budget:** 400 changed lines, counting the guard script, the CI change, the rule text and the ADR. Not counted: in-place substitutions, the one-line redaction notes appended beside them, the inventory report and the build records (run ledger, PR body, LEDGER, BUILD_INDEX).

## Goal
`SteveVitali/claude-beckon` has been public since 2026-12-09T07:39:44Z. The orchestrator's leak audit (gitleaks over all refs and PR text) found no credentials. It did find personal, non-secret text the operator wants out of the current tree. At the head of this branch:
- no tracked file contains the in-scope private text;
- every changed record says so;
- the build-memory validator stays green;
- a guard stops a later worker from committing that text again.

This is a forward scrub. Old commits keep the text: no history rewrite and no force-push.

**This contract holds none of the private text, and nothing this ticket commits may hold it.** That covers the inventory, ADR, run ledger, PR body, commit messages, LEDGER entries and digests. Hits are named by `file:line` and category, never quoted.

## Load (read these — do not re-read others)
- `docs/tickets/DEFERRALS.md` (first, as every run).
- `docs/build/LEDGER.md`: the GATE DECISIONS rows dated 2026-12-10T08:34:53Z (HUMAN-H1 repo visibility) and 2026-12-10T08:35:54Z (the decision), and the OPEN FINDINGS line about the D-T4-1 tree false positive.
- In `/Users/stevenvitali/agent-skills-extstate-fix/skills/build-memory/` (or the agent-skills path the orchestrator passes):
  - `layout.md` § Modes and § History mode (BM-HIST-01);
  - `scripts/check-history.sh`: the per-file `case "$path"` classifier, `run_closed`, and the `ledger`, `runpr`, `readout`, `planning`, `contract`/`adr` and `jsonl` handlers.
- `AGENTS.md` (the doc that receives the rule); `docs/tickets/00_MANIFEST.md` § Operating rules and § Cross-cutting invariants (invariant 9).
- `.github/workflows/ci.yml`, `docs/adr/ADR-001-package-layout-and-dependency-policy.md` (`tools/` holds dev tools that don't ship), and `docs/adr/_TEMPLATE.md`.
- Known hits at base 7a67449. They are a starting point only: re-confirm each at build time and assume the list is incomplete.
  - `docs/claude-beckon-plan.md` 166 and 169–170: a real session title in a worked example; it is split across the 169/170 line break.
  - `docs/research-ledger.md` 133: row Q-1, a real session title inside the operator's verbatim quote.
  - `docs/research/01_claude-code-state-surfaces.md` 72 and 107: a real session title (pid note; tty/title listing).
  - `docs/research/09_quiescence-signal.md` 33: a fragment of that title.
  - `docs/research/18_editor-terminals.md` 13: another project's directory name, as a cwd.
  - `docs/build/reports/GATE-G1-live-evidence.md`:
    - 84: two real session titles in `status` output, with the title before the `[profile]` tag;
    - 102: a title fragment in a banner title;
    - 81: the operator's foreground non-terminal app, which is personal activity.
  - `docs/build/runs/T8a.md` 235: a real title in a banner title.
  - `internal/state/testdata/registry-bg-spare-6659.json` 1: a title fragment in the `name` field.

## Scope decisions (made here; rationale recorded in ADR-020)

**In scope (redacted):**
- titles or names of the operator's own Claude Code sessions, in full or as a distinctive fragment, in any form: prose, quotes, banner titles, `status`/tty/title listings, registry or `agents --json` `name` fields, fixtures;
- prompts or task text of the operator's sessions **about other work**;
- names of the operator's **private or unpublished** other projects, shown by a title, cwd, directory or repo name;
- the operator's non-terminal activity recorded incidentally (e.g. which other app was frontmost).

**The operator's own instructions to this project stay:** the brief, Q-register answers and GATE DECISIONS words. An in-scope string inside them is substituted in place as `[operator session A]`; the words around it stay verbatim.

**Out of scope (kept), with reasons:**
- **The claude-as profile tokens** (`episteme`, `episteme-2`, `episteme--dangerously`, `~/.claude-episteme*`) and the labels `personal`/`default`.
  - They are environment facts the build depends on: AGENTS.md and the manifest's live-check note name them.
  - There are several hundred tracked hits, and product tests and golden banners use `[episteme]` as their vocabulary.
  - Every commit since the first holds them, so removing them now hides nothing and churns tests and records.
  - If pass (i) shows a kept token also names one of the operator's private projects, it stays out of scope for these reasons. **Never write that link into any committed file.** Tell the operator in the worker's final report to the orchestrator (chat), not in a digest or ledger.
  - A fresh-context review may argue for another disposition; record the argument and its disposition in ADR-020.
- **macOS username and home paths.** The username is the public GitHub owner's and the branch prefix, already in every ref. Paths to the published sibling repos (`~/claude-readout`, `~/claude-hibernate`, `~/claude-as`) are public by the brief. A home-dir path naming a private or unpublished project **is** in scope, as that project's name.
- **Machine and tool versions** (macOS, iTerm2, Claude Code, terminal-notifier, Go): reproducibility facts cited by the spec, evidence and ADRs.
- **Usage-limit and account-state remarks, and agent usage figures:** weekly-limit replies, token counts in digests, Devin's auto-generated session names.
  - They explain why stub models were used, and the usage-limit rejection is a product scenario (traces `S0*`, D-T4-6).
  - The digest spend line is required telemetry (BM-DIGEST-01).
  - The operator does not author these strings.
- **Machine-local identifiers:** session UUIDs, job ids, pids, tty numbers. They mean nothing off this machine.
- **Sandbox spike text** the planning or build agents wrote themselves: `testdata/traces/*` prompts and names, `proj-*` and `s1-*` dirs, test prompts. It is synthetic. Classify each item in the inventory anyway.
- **Git history, commit messages, branch names, GitHub's cached views and PR edit history:** "no history rewrite".

## In scope — deliverables
1. **The inventory**, re-derived from scratch: `docs/build/reports/T8b-redaction-inventory.md`, holding no private text.
   - One row per hit, with these columns:
     - `#`
     - `file:line at base <sha>`
     - category: session title · title fragment · other-work prompt · other-project name · operator activity · out-of-scope class
     - class: P = history-protected · F = free · X = product fixture or test · G = GitHub text
     - placeholder
     - disposition: redacted · redacted-under-exception · kept: <scope reason>
   - A **Derivation** section lists every pass, re-runnable. No pass embeds a private string: those go only into the denylist and are read with `-f`.
   - Use `git grep` (on this machine `grep` is ugrep and `rg` is absent). At least these passes:
     - (a) the known title family, its fragments and its **variants**: across line breaks, markdown escapes, JSON `\uXXXX`, slug or hyphenated forms;
     - (b) every `name`, `title` or `summary` value in tracked JSON, JSONL, Go and docs;
     - (c) banner titles `[<profile>] …`;
     - (c′) `status` and list lines where a title comes before `[<profile>]`;
     - (d) terminal title and tty listings (`✳`, `◐`, `/dev/ttys…`);
     - (e) quoted strings near "session", "titled", "named" and "banner for";
     - (f) every `~/<dir>` and `/Users/<user>/<dir>` path, and every cwd value;
     - (g) the operator's verbatim words: Q rows, GATE DECISIONS answers, brief, readouts;
     - (h) every PR's title, body, comments and reviews (`gh pr list --state all` plus `gh api`), exported to the scratchpad and never committed;
     - (i) the operator's private or unpublished project names from deterministic sources: `gh repo list SteveVitali --visibility private --limit 500` and the directory names under `~`. Check them against the tree; they enter the denylist only.
     - (j) mentions of the operator's non-terminal apps or activity in evidence and run ledgers.
   - Auto-generated generic titles (derived from a slash command or a prompt) found in the operator's sessions are redacted. They enter the denylist only if they match zero public text.
2. **Placeholders**, one scheme across the tree: the same real string always gets the same placeholder.
   - Prose: a code span, `` `operator-session-A` ``, `` `other-project-A` ``, `` `other-work-prompt-A` ``. A bare `<…>` would vanish as an unknown HTML tag on GitHub.
   - Inside operator verbatim quotes: `[operator session A]`.
   - Operator activity: `` `(another app)` ``.
   - Claude Code's own suffixes such as ` (3)` may stay.
   - Code fixtures and tests: a form valid in that syntax, e.g. `operator-session-a`. Change the string only: no logic change, no relaxed assertion, `go test -race ./...` green.
   - The real→placeholder mapping lives only beside the private denylist, outside the repo.
3. **The class test.** History mode, not a path list, decides whether a row is protected.
   - Stage one row's substitution alone in a throwaway clone. If `check-build-memory.sh . --staged` then reports a violation, the row is P; otherwise it is F or X.
   - Expected at base: **no P rows.** T7, T8 and T8a put `Closed:` in a body section, not in the header before the first `##`, so `run_closed` treats them as open, and evidence reports and research notes are not judged in place.
   - Add an OPEN FINDINGS tooling line: those three run ledgers are unprotected by history mode because of where their `Closed:` stamp sits. The fix belongs in agent-skills or implement-spec's close template, not this repo.
4. **Redaction of F and X rows**, in one commit with nothing else in it.
   - Substitute in place, then append one line at the end of each changed doc, after any table: `> Redacted <date -u +%FT%TZ>: <n> item(s) replaced by placeholders under ADR-020 (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z); earlier commits keep the original text.`
   - Fixtures and Go files take no note; their inventory rows say why.
   - Convention-frozen files (`docs/research/*`, `docs/research-ledger.md`, `docs/brief.md`, `docs/decomposition-prompt.md`) and closed-by-convention run ledgers change only by these substitutions and the note, under the operator's decision.
   - `--staged` is clean before this commit.
5. **Only if the class test finds P rows**: one separate commit with just those substitutions and their notes.
   - Where each record's note goes:
     - closed run ledger or readout: at EOF;
     - LEDGER region: a PHASE LOG entry (the closeout entry may carry it);
     - executed contract: an `> Amended <date -u +%F>:` note;
     - landed ADR: **no note**, ADR-020 records it.
   - A LEDGER-head hit is not archived under `reports/ledger-archive/`, because that re-commits the text.
   - Expected `(check, rule)` per P class; the console `message` echoes removed text and is never recorded:

     | P class | expected violations per substitution |
     |---|---|
     | LEDGER append-only section | `append-only`/`append-only` at the base line, `append-position`/`append-position` at the head line |
     | LEDGER head | one `living-archived`/`living-archived` per file (first line only) |
     | executed contract / landed ADR | `frozen`/`frozen` at the base line, `frozen`/`append-position` at the head line unless it is the last line |
     | closed run ledger / BUILD_INDEX / digest / readout | `append-only`/`append-only` (readout: `append-only`/`readout`) at the base line |
     | DEFERRALS row | `row-annotate`/`rewritten` |
     | `docs/build/**/*.jsonl` | **stop and ask** (byte prefix; `build-trace.py` consumers) |

   - Run `--staged --json <scratch>/hist-P.json`. Every violation must sit in a P-row file at that row's base line, its replacement head line, or the per-file first line for `living-archived`, and every P row must be covered. Anything else is fixed, not excepted.
   - Record the sanitised list (`check · file · line · rule`, from the JSON) in three places:
     - (i) ADR-020;
     - (ii) the run ledger's `## History-mode exception`, with the sha;
     - (iii) the PHASE LOG `done` entry: `history-mode exception: <n> in <sha>, ADR-020 (runs/T8b.md § History-mode exception)`.
   - Ask the orchestrator to treat its `--range` result as matching that list: a PHASE LOG note citing ADR-020 rather than `blockedOn`, plus a line on GATE-ACCEPT's accepted-deviations list.
   - If there are no P rows (expected), skip this commit. ADR-020 then says "no history-mode exception used", and every `--staged` and the boundary `--range` check exit 0.
6. **The guard.**
   - **(a) A rule** in `AGENTS.md`, as a short new section near Environment notes:
     - never commit the operator's real session titles, other-work prompts, private project names, personal activity, screenshots of the operator's screen, or any secret;
     - use the placeholders;
     - the hooks run the check, and a worker runs `tools/privacy-check.sh --staged` itself before every commit.

     Add the same rule as a `Project rule — privacy (public repo)` bullet at the end of the manifest's `## Operating rules`. It may cite ADR-020 before the ADR lands.
   - **(b) `tools/privacy-check.sh`** (bash 3.2, `set -f`, no `stat -f`/GNU-only flags, so it runs on macOS and ubuntu).
     - **The denylist** is `${BECKON_PRIVACY_DENYLIST:-$HOME/.config/claude-beckon-dev/denylist}`.
       - Format: one fixed string per line, case-insensitive; `#` comments and blank lines ignored; `\r` and trailing whitespace stripped. An entry that trims to empty is an error.
       - The file must be 0600 and outside `~/.config/claude-beckon/`, the product's config dir: `uninstall` prints `rm -rf ~/.config/claude-beckon` for the operator to paste (`cmd/claude-beckon/init_test.go`).
       - Patterns go to `git grep` through a 0600 temp file with `-f`, never as `-e` on argv, where `ps` would show them.
     - **Modes:**
       - `--tree`: every tracked file.
       - `--staged`: paths from `git diff --cached --name-only --no-renames --diff-filter=ACMR -z`, read with `git grep --cached`.
       - `--text <file|dir>`: `git grep --no-index`.
       - `--self-test`.
       - `--install-hook`.
     - Every scan also checks each text file with its paragraphs joined and whitespace collapsed, so a title wrapped across lines matches. It reports the paragraph's start line.
     - **Output:** a hit prints only `path:line: denylist entry #k` (parsed from `-n -z` output). It never prints the matched text or a denylist line.
     - **Exit codes:** 0 clean · 1 hit · 2 denylist missing, unreadable, not 0600 or containing an empty entry. Exit 2 is never green.
     - **`--self-test`:**
       - `mktemp -d` with a cleanup trap, and its own git identity (`git -c user.name=… -c user.email=…`).
       - A synthetic planted title must give exit 1 for `--tree`, `--staged` and `--text`, including a variant wrapped across a line break, with the planted text absent from the output.
       - Exit 0 after removal; exit 2 with no denylist and with an empty-entry denylist.
     - **`--install-hook`:**
       - Read `core.hooksPath` with `git config --show-scope`. If it is set at global or system scope, **stop and ask**. A relative value resolves against the worktree root.
       - Otherwise target `$(git rev-parse --git-common-dir)/hooks`.
       - Copy the script there as `beckon-privacy-check.sh`, so the hooks work on branches that lack `tools/`: the main checkout, the pr-chain-merge and ci-sentinel worktrees.
       - Write a marked `pre-commit` (runs `--staged`) and `commit-msg` (runs `--text "$1"`). Refuse to overwrite a hook it did not write.
   - **(c) The private denylist**, seeded from the inventory:
     - each full in-scope string, plus 2–3-word distinctive fragments of each title;
     - the private project names from pass (i).
     - Each entry must match zero public text at HEAD.
     - Record the entry count in the run ledger, never the contents.
   - **(d) CI**: a new `privacy` job in `.github/workflows/ci.yml`.
     - `fetch-depth: 0`.
     - gitleaks pinned at **v8.30.1**, with no licence key or repo secret: `go install github.com/zricethezav/gitleaks/v8@v8.30.1`, or the release tarball checked against its sha256. It runs `gitleaks git --redact` over the full history.
     - Then `tools/privacy-check.sh --self-test`.
     - A `.gitleaks.toml` allowlist entry only for a triaged false positive, scoped by path and rule, with a reason comment.
     - CI never sees the denylist. ADR-020 says plainly that the self-test proves the script's logic, not its coverage.
   - **Rejected, recorded in ADR-020:**
     - a committed denylist: it publishes what it protects;
     - the denylist as an Actions secret: private text stored with GitHub, unavailable to fork PRs, matches echoed in logs;
     - generic committed "title" patterns: no reliable shape, false positives on test vocabulary;
     - the repo policy `exempt` rule: it is read from the working tree at check time, so a temporary entry fails the later boundary `--range`, and a lasting one unprotects a LEDGER section for good;
     - a `memory_guard` hook: it replaces the whole validator.

     Every commit in this build is authored on the operator's machine, so local hooks plus the worker's explicit check cover the real path.
7. **ADR-020 — redaction of operator-private text from the public tree** (`docs/adr/ADR-020-public-tree-redaction-and-privacy-guard.md`).
   - Contents:
     - the authority (the GATE DECISIONS row);
     - the scope decisions with reasons;
     - the placeholder scheme;
     - the class test and its result;
     - the exception record, or "no history-mode exception used";
     - the guard and the rejected alternatives;
     - a rule that a later redaction needs a new operator decision;
     - a revisit trigger: a guard hit in a later ticket, the denylist missing on a machine that commits, or the operator asking for a history rewrite.
   - **Add it in the closeout commit**, or in any commit after the last redaction, and regenerate the index (`build-memory adr-index`) there. A committed ADR is frozen, so it is written once, complete.

## Out of scope
- History rewrite (`filter-repo`, BFG), force-push, deleting refs, GitHub support cache purges, and editing PR text or its edit history.
- Product code and behaviour: nothing under `cmd/` or `internal/` beyond fixture or test string substitutions, and no spec change.
- T9's work, and the hook-test flakes in OPEN FINDINGS.
- The `tools/trace-capture` sanitiser. If it would pass a real `name` or prompt into a future fixture, add an OPEN FINDINGS line naming the owner; don't fix it here.
- The validator's D-T4-1 false positive, the `Closed:`-placement finding (deliverable 3), and any agent-skills change.
- Everything kept under Scope decisions.

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] **Inventory.** `docs/build/reports/T8b-redaction-inventory.md` lists every hit from passes (a)–(j), with a category, class, placeholder and disposition, plus a re-runnable Derivation section and the class-test result. `tools/privacy-check.sh --text` on it exits 0. *(agentic · layer: engineered)*
- [ ] **Zero hits, measured both ways.**
  - Base: export the branch's fork point (`git archive <fork sha> | tar -x -C <scratch>`). `--text <scratch>` exits 1. The set of reported paths equals the set of files with in-scope inventory rows. Every reported hit maps to an inventory row. Every known hit listed under Load is reported or dispositioned as kept, with a reason.
  - Head: `tools/privacy-check.sh --tree` exits 0, and each in-scope row's line holds its placeholder (`git show HEAD:<file>`).
  - PR text: `--text` over the fresh PR-text export exits 0. A hit there is a stop-and-ask, not a pass.
  - Record counts and paths, never text.

  *(deterministic · layer: engineered)*
- [ ] **Validator.**
  - `check-build-memory.sh .` (tree) shows no violation beyond the base's single D-T4-1 false positive.
  - `--staged` is clean before every commit. The one exception is a P commit, and only if the class test found P rows; its violations then match the inventory per the deliverable 5 table, recorded sanitised in ADR-020, the run ledger and the PHASE LOG.
  - With no P rows, `--range <fork sha>..HEAD` exits 0.

  *(deterministic · layer: engineered)*
- [ ] **The guard works.**
  - (i) CI's `privacy` job (gitleaks + `--self-test`) passes on this PR.
  - (ii) Live, in this worktree:
    - a scratch file holding denylist entry #1, wrapped across two lines, is staged, and `git commit` is refused by the installed pre-commit hook;
    - a commit message holding entry #1 is refused by the commit-msg hook;
    - both outputs name only `path:line`/the entry index;
    - the file is removed and `--tree` exits 0.
  - (iii) With `BECKON_PRIVACY_DENYLIST` at a missing file, `--tree` and `--staged` exit 2.
  - (iv) The hooks run from the main checkout `/Users/stevenvitali/claude-beckon` (on `main`, which has no `tools/`): `--staged` on an empty index there exits 0, not 127.
  - Commands and exit codes go in the run ledger, never the planted text.

  *(deterministic for i and iii; agentic for ii and iv · layer: live-executed)*
- [ ] **Rules and ADR.** AGENTS.md and the manifest's `## Operating rules` carry the privacy rule. ADR-020 exists with every item in deliverable 7, and the ADR index is regenerated. *(deterministic · layer: engineered)*
- [ ] **gitleaks re-run at the end.** `gitleaks git --redact --log-opts="--all"` over the repo and `gitleaks dir --redact` over the PR-text export report 0 leaks, or each finding is triaged in the run ledger and allowlisted by path and rule with its reason. Record counts and the gitleaks version. *(deterministic · layer: engineered)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
None. This is a process ticket. It serves cross-cutting invariant 9 (REQ-AR-4, owned by T2) in spirit and stamps no id; the manifest's index is unchanged. In the PR, write "REQ ids: none (process insert, ADR-020)".

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants`; the gap table has one row per invariant. Invariant 9 (no secrets anywhere) is the one this ticket extends to private non-secret text. Invariants 1–8 and 10 must stay untouched: no product code changes.

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.
- BM-HIST-01 holds: by the class test, the free-class edits are not judged in place, and a P commit happens only as the recorded exception in deliverable 5.
- BM-CLOCK-01 applies to every redaction note.
- The consent rule covers the two local writes (denylist, hooks): announce them in the run ledger first. The operator's decision authorises them as part of "+ guard".

## Notes
- **Branch:** `stevenvitali/claude-beckon-t8b-scrub`, forked from the chainTip `stevenvitali/claude-beckon-t8a-procstart` at the head that carries this contract.
- **PR base:** `main`, because PR #10 (T8a) is merged. The PR also carries the T8a closeout and GATE-G1 docs commits not yet on main. When T8b closes it becomes the chainTip, and the next row is T9.
- **Commit order:**
  1. the guard, the CI job and the rules (`--staged` clean); then install the hooks;
  2. the F/X redactions;
  3. P redactions, only if any;
  4. the inventory, ADR-020 with its index, and the closeout (`--staged` clean).

  The redaction diffs show the removed text in the PR. That is inherent and adds nothing: the same text is already public in history.
- **Stop and ask the operator** (through the orchestrator) only if:
  - (1) pass (h) finds a hit in PR text (editing GitHub is a production change this decision did not name);
  - (2) a P row sits in `docs/build/**/*.jsonl`, or P-commit violations don't match the table and can't be fixed;
  - (3) `core.hooksPath` is set at global or system scope;
  - (4) the class test finds more than about 10 P rows, so the exception would no longer be bounded. Re-plan rather than widen it.

  Note: `testdata/traces/**/*.jsonl` are product fixtures (class X), not byte-prefix records.
- Never paste raw validator, gitleaks or grep output into a committed file: each can echo the text being removed. Record counts, paths, lines and rule names.
- The plan is revisable.
- **Phase-4 review** (fresh context, 2026-12-10, verdict "clean after fixes"): 1 blocker, 8 majors and 6 minors, all applied.
  - The blocker: the class test replaced a path list after T8a.md turned out to be free (its `Closed:` stamp is in the body), so no exception is expected.
  - ADR-020 moved to the closeout, because a committed ADR is frozen.
  - The hooks are copied into the shared hooks dir and a commit-msg hook added.
  - Paragraph-joined matching plus fragments catch wrapped titles.
  - Pass (c′) and the evidence-line additions.
  - The kept-profile/private-project link stays uncommitted.
  - The prompt scope was narrowed so the operator's instructions to this project stay verbatim.
  - The base-export check prevents a vacuous zero-hits pass.
  - Code-span placeholders, because a bare `<…>` vanishes on GitHub.

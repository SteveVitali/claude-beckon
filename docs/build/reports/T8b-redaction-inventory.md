# T8b redaction inventory — operator-private text in the public tree

- **Ticket:** T8b (`docs/tickets/09a_T8b__public-repo-scrub.md`); decision: LEDGER GATE DECISIONS 2026-12-10T08:35:54Z;
  record: ADR-020.
- **Base:** `46da499` (the branch's fork point; for every listed file its content equals the contract's `7a67449`).
  **Redaction commit:** `c665ada`. **Derived:** 2026-12-10T09:10:44Z, from scratch (passes below).
- **This file holds no private text.** Hits are named by `file:line`, category and placeholder. The strings live only
  in the private denylist (`~/.config/claude-beckon-dev/denylist`, 0600) and the mapping beside it.

Columns: class P = history-protected · F = free · X = product fixture or test · G = GitHub text. Category: session
title · title fragment · other-work prompt · other-project name · operator activity · out-of-scope class.

## In-scope rows (redacted)

| # | file:line at base 46da499 | category | class | placeholder | disposition |
|---|---|---|---|---|---|
| 1 | `docs/claude-beckon-plan.md:166` | session title | F | `operator-session-A` (suffix ` (3)` kept) | redacted |
| 2 | `docs/claude-beckon-plan.md:169–170` (wrapped across the line break) | session title | F | `operator-session-A` | redacted |
| 3 | `docs/claude-beckon-plan.md:345` (hyphenated variant) | title fragment | F | `operator-session-A` | redacted |
| 4 | `docs/research-ledger.md:133` (Q-1, inside the operator's verbatim quote) | title fragment | F | `[operator session A]` | redacted (the quote's other words verbatim) |
| 5 | `docs/research/01_claude-code-state-surfaces.md:72` (pid note) | session title | F | `operator-session-A` | redacted |
| 6 | `docs/research/01_claude-code-state-surfaces.md:107` (tty/title listing, inside a code span) | session title | F | `operator-session-A` | redacted |
| 7 | `docs/research/09_quiescence-signal.md:33` | title fragment | F | `operator-session-A` | redacted |
| 8 | `docs/research/18_editor-terminals.md:13` (a cwd, inside a code span) | other-project name | F | `other-project-A` | redacted |
| 9 | `docs/build/reports/GATE-G1-live-evidence.md:81` | operator activity | F | `(another app)` | redacted |
| 10 | `docs/build/reports/GATE-G1-live-evidence.md:84` (first `status` example, title before `[profile]`) | session title (auto-generated) | F | `operator-session-B` (suffix ` (Branch)` kept) | redacted |
| 11 | `docs/build/reports/GATE-G1-live-evidence.md:84` (second `status` example) | session title (auto-generated) | F | `operator-session-C` (suffix kept) | redacted |
| 12 | `docs/build/reports/GATE-G1-live-evidence.md:102` (banner title) | title fragment | F | `operator-session-A` (suffix ` (5)` kept) | redacted |
| 13 | `docs/build/reports/GATE-G1-live-evidence.md:127` (two apps) | operator activity | F | `(another app)` | redacted |
| 14 | `docs/build/runs/T8a.md:235` (banner title) | session title | F | `operator-session-A` (suffix kept) | redacted |
| 15 | `internal/state/testdata/registry-bg-spare-6659.json:1` (`name` field) | title fragment | X | `operator-session-a` (suffix kept) | redacted; no note (JSON has no comment form); `TestLiveCase6659Replay` never reads `name`; `go test -race ./...` green |

Redaction notes: one dated line at the end of each of the seven changed docs (`> Redacted 2026-12-10T09:08:58Z: <n>
item(s) …`); the fixture takes none. Rows 10 and 11 are auto-generated titles (from a slash command and from a prompt);
row 11's string entered the denylist, row 10's did not, because it is also a public Claude Code command name (it
would match public text). Hits in GitHub text (class G): none (pass h).

## Out-of-scope classes (kept, with the contract's reasons)

| # | where (examples) | category | class | disposition |
|---|---|---|---|---|
| K1 | claude-as profile tokens and labels: hundreds of hits across docs, tests, golden banners, fixtures | out-of-scope class | F/X | kept: environment facts the build depends on; product test vocabulary; in every commit since the first |
| K2 | macOS username, `/Users/<user>/…` and `~/…` paths of this repo, its worktree, the skills checkout and the published sibling repos | out-of-scope class | F | kept: already in every ref and branch name; siblings public by the brief |
| K3 | macOS, iTerm2, Claude Code, terminal-notifier, Go versions | out-of-scope class | F | kept: reproducibility facts |
| K4 | weekly-limit replies, account-state remarks, digest spend lines, Devin's auto-generated session names (`docs/build/runs/*`, `docs/build/reports/digests/*`) | out-of-scope class | F | kept: explain stub models; product scenario (traces `S0*`); BM-DIGEST-01 telemetry; not operator-authored |
| K5 | session UUIDs, job ids, pids, ttys, iTerm2 window ids (e.g. the operator's window id in GATE-G1 evidence §4/§6) | out-of-scope class | F/X | kept: machine-local, meaningless off this machine |
| K6 | sandbox spike text: `testdata/traces/*` prompts, names and `proj-*` dirs; `s1-*` sandbox dirs; the spike title in `docs/research/12_title-and-osc-emission.md:13`; test prompts such as `say hi` | out-of-scope class | X/F | kept: synthetic, written by the planning/build agents in `/private/tmp` sandboxes |
| K7 | Go test vocabulary (`name`/`title` literals such as short task-like titles) in `*_test.go` | out-of-scope class | X | kept: synthetic test strings |
| K8 | the registry `needs` text quoted in `docs/research/09_quiescence-signal.md:44` | out-of-scope class | F | kept: from sandbox job `5d705e9a` (the `B1-bg` trace), generic assistant text |
| K9 | the macOS background-items notice dismissed at install time (`docs/build/reports/GATE-G1-live-evidence.md:115`) | out-of-scope class | F | kept: caused by beckon's own LaunchAgent install; product evidence, not incidental activity |
| K10 | machine load from the operator's concurrent builds (`docs/build/runs/T8.md:102`) | out-of-scope class | F | kept: explains a measured latency; names no project or app |
| K11 | the operator's own words to this project (brief, Q register, GATE DECISIONS answers, readouts) | out-of-scope class | F | kept verbatim; only row 4's in-scope string is substituted |
| K12 | git history, commit messages, branch names, GitHub's cached views and PR edit history | out-of-scope class | — | kept: no history rewrite; 8 files in earlier commits still hold denylisted text |

## Class test (deliverable 3)
Method: a throwaway clone of the branch at `1f4eba6`; per row, `git reset --hard`, apply that row's substitution alone,
`git add -A`, `check-build-memory.sh . --staged --json`. **Result: 15/15 rows exit 0 with 0 violations → no P rows**
(14 F, 1 X). Positive control: a one-character edit to a line of a run ledger closed in its header (`T6.md`) gives
`append-only · docs/build/runs/T6.md · 20 · append-only` (exit 1), so the test can see a P row. Why `T8a.md` is free:
its `Closed:` stamp sits in a body section, so `run_closed` treats it as open (the same holds for `T7.md` and
`T8.md`; LEDGER OPEN FINDINGS). Evidence reports and research notes are not judged in place.

## Measured both ways (AC2)
- **Base:** `git archive 46da499 | tar -x -C <scratch>`; `tools/privacy-check.sh --text <scratch>` → exit 1, 43 hit
  lines on 14 distinct lines in 8 files. The 8 reported paths are exactly the 8 files of rows 1–15; every reported
  line maps to a row (row 2 reports at 170; rows 10 and 11 share line 84). Every known hit listed in the contract's
  Load section is reported.
- **Head:** `tools/privacy-check.sh --tree` → exit 0; `git show HEAD:<file>` holds each row's placeholder on its line.
- **PR text:** fresh export of PRs #1–#10 (titles, bodies, issue comments, reviews, review comments; 41 files in the
  scratchpad, never committed) → `--text` exit 0.

## Derivation (re-runnable; no pass embeds a private string)
`DL=~/.config/claude-beckon-dev/denylist`. On this machine `grep` is ugrep and `rg` is absent; the passes use
`git grep`. Run at the base (`git checkout 46da499` or the `git archive` export).
- (a) title family, fragments and variants: `git grep -n -I -i -F -f "$DL"`; across line breaks and markdown escapes:
  `tools/privacy-check.sh --text <export>` (paragraph-joined pass); JSON escapes: `git grep -h -I -o -E
  '\\u[0-9a-fA-F]{4}' | sort | uniq -c` (only `<`, `>`, `—`, U+202E, U+FFFD, `é`); slug forms: `git grep -h -I -o -E
  -- '-Users-[A-Za-z0-9._-]+|-private-tmp-[A-Za-z0-9._-]+' | sort | uniq -c` (sandbox slugs only).
- (b) `name`/`title`/`summary`/`prompt`/`cwd` values: `git grep -h -I -o -E
  '"(name|title|summary|subtitle|message|prompt|cwd)"[[:space:]]*:[[:space:]]*"([^"\\]|\\.){0,120}"' -- '*.json'
  '*.jsonl' | sort | uniq -c`; Go: `git grep -h -I -o -E '(Name|Title|Summary|name|title|summary)[[:space:]]*[:=][[:space:]]*"[^"]{2,100}"' -- '*.go' | sort -u`.
- (c) banner titles: `git grep -n -I -E '\[(episteme[a-z0-9-]*|personal|default)\]' -- . ':!*.go' ':!testdata'`.
- (c′) `status`/list lines with a title before `[<profile>]`: the same grep, plus `git grep -n -I -E '[A-Za-z] \([0-9]\)|\(Branch\)'`.
- (d) terminal titles and tty listings: `git grep -n -I -E '✳ [A-Za-z/]|◐ [A-Za-z/]|/dev/ttys[0-9]+ \|' -- . ':!*.go'`.
- (e) quoted strings near session words: ``git grep -h -I -i -o -E '(session|titled|named|banner for|title|name)[^.]{0,40}("[^"]{3,80}"|`[^`]{3,80}`)' -- . ':!*.go' ':!testdata'``, deduplicated and read.
- (f) paths and cwds: `git grep -h -I -o -E '(~|/Users/[A-Za-z0-9._-]+|\$HOME)/[A-Za-z0-9._-]+' | sort | uniq -c`; `cwd`/`dir` values: ``git grep -h -I -o -i -E '(cwd|dir|project)[^a-z][^"`]{0,15}["`][^"`]{2,80}["`]'``.
- (g) the operator's words: `docs/brief.md` read whole; `grep -n '^| Q-' docs/research-ledger.md`; LEDGER GATE
  DECISIONS answers; `docs/build/readouts/*`.
- (h) GitHub text: `gh pr list --state all --json number`; per PR `gh api repos/SteveVitali/claude-beckon/pulls/<n>`
  (title, body), `…/issues/<n>/comments`, `…/pulls/<n>/reviews`, `…/pulls/<n>/comments` → scratchpad files; then
  `tools/privacy-check.sh --text <scratch dir>` and `gitleaks dir --redact <scratch dir>`.
- (i) private or unpublished project names: `gh repo list SteveVitali --visibility private --limit 500 --json name`
  and `ls -A ~` (non-dot names); each counted with `git grep -I -i -w -F -c -e <name>` (names read from those
  outputs, never typed into this file). In-scope hit: row 8; the other matches are generic words or kept classes.
  The distinctive names that match zero public text entered the denylist only.
- (j) non-terminal apps and activity: `git grep -n -I -i -E 'frontmost|front app|operator (was )?active|operator activity|[A-Z][a-z]+\.app'`
  plus a scratchpad list of common desktop-app names read with `-f` (not committed), read in evidence reports and
  run ledgers.

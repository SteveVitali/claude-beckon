# ADR-020: Redaction of operator-private text from the public tree, and the privacy guard

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T8b
- **Requirement ids:** none (process insert); extends invariant 9 (REQ-AR-4) to private non-secret text
- **Spec:** unchanged; contract `docs/tickets/09a_T8b__public-repo-scrub.md`

## Context
The repo has been public since 2026-12-09T07:39:44Z. The leak audit found no credentials, but the tree held the
operator's real session titles, a private project's name and incidental personal activity. Authority: the operator's
"Forward scrub + guard (Recommended)" (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z), after HUMAN-H1 (08:34:53Z).

## Decision
- **Forward scrub only.** History, commit messages, branches, GitHub caches and PR edit history keep the text.
- **Redacted:** the operator's session titles, whole or as distinctive fragments, in any form, auto-generated ones
  included; prompts about other work; private or unpublished project names; incidental non-terminal activity. The
  operator's own words to this project stay verbatim except an in-scope string inside them.
- **Kept:** claude-as profile tokens and labels (environment facts; product test vocabulary; in every commit);
  username and home paths (in every ref; siblings public); versions (reproducibility); usage and account remarks,
  digest spend lines, Devin's generated names (stub models, a product scenario, BM-DIGEST-01; not operator-authored);
  machine-local ids; sandbox spike text (synthetic). The fresh-context review argued to keep the profile tokens: they
  are already in every commit, the build's live checks depend on them, and a token alone says nothing about any
  other work, so the protected text is prose tying a token to other work, which the rule above already forbids.
  Disposition: kept.
- **Placeholders:** prose code spans `operator-session-A`, `other-project-A`, `other-work-prompt-A`;
  `[operator session A]` inside the operator's quotes; `` `(another app)` ``; `operator-session-a` in fixtures;
  Claude Code's suffixes (` (3)`, ` (Branch)`) stay. One real string, one placeholder; the mapping lives only beside
  the denylist.
- **Class test:** each row's substitution staged alone in a throwaway clone and judged by `check-build-memory.sh
  --staged`: 15 rows, 0 violations, **no P rows**; a positive control on a header-closed run ledger was caught. **No
  history-mode exception used.** Each changed doc has one dated note at its end; the fixture has none. Inventory:
  `docs/build/reports/T8b-redaction-inventory.md`.
- **Guard:** `tools/privacy-check.sh` matches the private denylist (`~/.config/claude-beckon-dev/denylist`, 0600,
  outside the product's config dir, never committed) line by line and paragraph-joined. It prints only `path:line:
  denylist entry #k` and exits 0 / 1 / 2, where a missing or bad denylist is never green. `--install-hook` writes
  pre-commit and commit-msg hooks plus a copy of the script into the shared hooks dir, so branches without `tools/`
  are covered. The hooks run that copy: re-run `--install-hook` after any change to the script. It stops on a
  global or system `core.hooksPath` and never overwrites a foreign hook. AGENTS.md and the manifest require
  `--staged` before every commit. CI's `privacy` job runs gitleaks v8.30.1 (sha256-pinned) over the full history,
  then `--self-test`. `.gitleaks.toml` allowlists only the triaged banner-key false positives, by rule AND path.
  **CI never sees the denylist: the self-test proves the logic, not the coverage.** Every commit is authored on the
  operator's machine, so the hooks and the worker's own check cover the real path.
- **Deviation:** `--staged` takes `--diff-filter=ACMRT`, not the contract's `ACMR`. Without `T`, a symlink replaced by
  a file holding denylisted text passed; the self-test covers it.
- **A later redaction needs a new operator decision.**

## Consequences
- The tree holds none of the denylisted text, but earlier commits do. The redaction diff shows the removed text,
  which history already holds.
- A machine without the denylist cannot commit through the hooks (exit 2), by design. The guard knows only what the
  denylist lists. While one line of a paragraph holds an entry, a wrapped copy of the same entry in that paragraph
  is reported only after the first is fixed.

## Alternatives considered
- A committed denylist: it publishes what it protects.
- The denylist as an Actions secret: private text stored with GitHub, unavailable to fork PRs, matches echoed in logs.
- Generic committed "title" patterns: titles have no reliable shape, and they give false positives on test vocabulary.
- The history-policy `exempt` rule: a temporary entry fails the later boundary `--range`, and a lasting one leaves a
  LEDGER section unprotected for good.
- A `memory_guard` hook: it replaces the whole validator.
- A history rewrite and force-push: not authorised.

## Revisit trigger
A guard hit in a later ticket; the denylist missing on a machine that commits here; or the operator asking for a
history rewrite.

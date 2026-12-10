# ADR-031: Release notes come from the CHANGELOG and pass the privacy check before publishing

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** CAP.3
- **Requirement ids:** REQ-F-6 (release), ADR-020 (public-tree privacy)
- **Spec:** §14

## Context
CAP.1 seam S11: GoReleaser built the GitHub release's notes from commit subjects, and nothing ran the privacy
check (ADR-020) on them. The repo is public. The pre-commit hook guards commits, but release notes are text that
never passes through a commit.

## Decision
- GoReleaser's changelog is disabled.
- `scripts/release-notes.sh <version>` prints the CHANGELOG section for that version. It fails when the section
  is missing or empty.
- `release.yml` writes the notes, runs `tools/privacy-check.sh --text` on them with the
  `BECKON_PRIVACY_DENYLIST` secret, fails when that secret is empty, and passes the notes to
  `goreleaser release --release-notes`.
- CI's release rehearsal extracts the newest released section on every PR.
- `TestReleaseNotesArePrivacyChecked` pins the step order and the script's behaviour.

## Consequences
- A release needs its CHANGELOG section written first. This was already the convention (Keep a Changelog).
- The check runs only where the secret is set: on the maintainer's machine through RELEASING.md, and in Actions.
  An Actions run without the secret fails rather than publishing unchecked.

## Alternatives considered
- **Keep the commit-subject changelog and check it.** Commit subjects are already checked at commit time, but the
  CHANGELOG is the reviewed, human-facing text.
- **Check in the tap.** Too late: the release would already be public.

## Revisit trigger
- Release notes start to include generated content, such as contributor lists.
- The privacy check gains a hosted mode that needs no secret.

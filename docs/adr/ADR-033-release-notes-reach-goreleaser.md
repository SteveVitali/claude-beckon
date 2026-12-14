# ADR-033: GoReleaser's changelog step stays on so --release-notes is published

- **Status:** Accepted
- **Date:** 2026-12-14
- **Ticket:** none (post-release fix, found at the v1.0.2 release)
- **Requirement ids:** REQ-F-6 (release), ADR-020 (public-tree privacy)
- **Spec:** §14

## Context
ADR-031 disabled GoReleaser's changelog (`changelog.disable: true`) so that commit subjects never reach a release,
and passed CHANGELOG's privacy-checked section with `goreleaser release --release-notes`. GoReleaser reads that file
only in its changelog step, and `disable: true` skips the whole step (`internal/pipe/changelog` `Skip`). The
published body was the release footer alone: v1.0.1's body is footer-only, and v1.0.2's came out the same way and
was set afterwards with `gh release edit`. A snapshot also skips the step, so the release rehearsal could not see it.

## Decision
This amends ADR-031's first bullet. Its other bullets stand.
- The changelog step stays on, with `use: git` and one include filter, `[^\x00-\x{10FFFF}]`: a character class
  that no text matches. With `--release-notes` the step publishes that file and builds nothing. Without it, the step
  builds a changelog with no entries, an empty `## Changelog` heading, and no commit subject.
- `TestReleaseNotesArePrivacyChecked` fails when `disable:` comes back or the filter matches a sample subject.
- RELEASING.md's verify step checks that the release body is the notes plus the footer.

## Consequences
- The notes reach the release on both publish paths (a maintainer's machine and `release.yml`).
- A publish without `--release-notes` shows an empty heading above the footer rather than nothing.
- Checked with GoReleaser 2.17.1 run for real (`--skip=publish,validate,announce`) at v1.0.2: with notes it logs
  `read 20 bytes file=<notes>`, and without notes `dist/CHANGELOG.md` is the single line `## Changelog`.

## Alternatives considered
- **A templated `disable` keyed to an environment variable set beside `--release-notes`:** a publish that forgets the
  variable drops the notes again, silently.
- **`gh release edit --notes-file` after every publish:** an extra manual step on the maintainer path, and
  `release.yml` would need a second write token step.
- **`use: github-native`:** GitHub's generated notes list PR titles, which no privacy check has read.

## Revisit trigger
- GoReleaser reads `--release-notes` outside the changelog step, or changes how `filters.include` matches.
- A GoReleaser major (v3) that changes the changelog configuration.

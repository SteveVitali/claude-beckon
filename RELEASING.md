# Releasing claude-beckon

Releases are built by [GoReleaser](https://goreleaser.com/) from a tag, and published by a maintainer: from a
clean checkout of the tag on their own machine, or with the `release` workflow started by hand. **A tag push
starts nothing** — no workflow has a tag trigger, so tagging and publishing can never race each other
(ADR-026).

## Versioning

Semver. The version is not stored in any file: GoReleaser stamps it from the tag (`-X main.version=…`, with the
commit and the commit date), and `claude-beckon version` prints all three. A `go install` build says `dev`.

## What a release publishes

- a GitHub release with four archives — `claude-beckon_<version>_{darwin,linux}_{amd64,arm64}.tar.gz`, each
  holding the binary, README.md, LICENSE and CHANGELOG.md — and `checksums.txt` over exactly those four;
- `Formula/claude-beckon.rb` in [SteveVitali/homebrew-tap](https://github.com/SteveVitali/homebrew-tap), generated
  by GoReleaser's `brews:` with the terminal-notifier dependency (macOS only) and the `service` block that
  `brew services` runs (`claude-beckon daemon run`);
- nothing for Windows: the two Windows zips are built into `dist/` and not uploaded (the Windows binary runs
  `status`, `watch`, `config`, `doctor` and `version` only).

`install.sh` resolves the latest release through GitHub's API (or takes `--version`), downloads it from the
release, and verifies the archive against `checksums.txt`; it needs no change per release.

## Checklist

1. **Green on main.** CI is green on the commit you will tag: macOS and Linux tests, the Windows build, lint, the
   privacy job, the release rehearsal and the brew rehearsal (the snapshot's formula installed with `brew`,
   `brew services start`, `doctor`, on macOS and Linux runners).

2. **Before tagging, on a Mac with the release in front of you:**
   - Claude Code versions in use changed since the last release? Re-record the golden traces
     (`tools/trace-capture`, `testdata/traces/`) and run the suite against them (spec §15.3).
   - Update `docs/CAPABILITIES.md`: each terminal row verified or documented-only, with its evidence (REQ-PR-9).
   - Close, or re-defer with the operator, the `docs/tickets/DEFERRALS.md` rows due before this tag (v1.1.0:
     the owed live checks D-V101-1…D-V101-15; v1.0.1 shipped without them by the operator's decision).
   - The Linux GNOME check (REQ-PL-2, once per release): on a GNOME desktop, a blocked session's banner appears,
     a second post replaces it, clicking it focuses the pane, and `notify --test` reports the click.

3. **Rehearse:**

   ```bash
   scripts/release-check.sh
   ```

   It runs `goreleaser release --snapshot --clean` (all six builds, the formula rendered into `dist/`, nothing
   published), then checks the archives, `checksums.txt`, that the host's binary reports its version and a `go install`
   build reports `dev`, the formula's dependency, service and digests, and that `install.sh` installs this build
   from a local directory and refuses a tampered or unlisted archive. CI runs it on every pull request.

4. **Finish the changelog.** Give the top section of `CHANGELOG.md` its version and date (`date -u +%F`), merge
   that to main, and wait for green. Write the release notes from it and check them for private text:

   ```bash
   scripts/release-notes.sh v1.2.3 > /tmp/notes.md
   tools/privacy-check.sh --text /tmp/notes.md
   ```

   GoReleaser's changelog step reads the `--release-notes` file; its own commit-subject changelog is filtered to
   nothing (`.goreleaser.yaml`, ADR-033), so a publish without `--release-notes` has only an empty `## Changelog`
   heading and the release footer as its body, never the commit subjects. A prerelease needs its own section too (`## [1.3.0-rc.1] — <date>`):
   `release-notes.sh` reads the exact version and fails without it, and so does the Actions path.

5. **Tag the merge commit on main** (annotated) and push the tag:

   ```bash
   git fetch origin
   git tag -a v1.2.3 -m "claude-beckon v1.2.3" <merge commit>
   git push origin v1.2.3
   ```

6. **Publish from a clean checkout of the tag:**

   ```bash
   git worktree add /tmp/beckon-v1.2.3 v1.2.3
   cd /tmp/beckon-v1.2.3
   ( GITHUB_TOKEN="$(gh auth token)" && HOMEBREW_TAP_TOKEN="$GITHUB_TOKEN" &&
     [ -n "$GITHUB_TOKEN" ] && export GITHUB_TOKEN HOMEBREW_TAP_TOKEN &&
     goreleaser release --clean --release-notes /tmp/notes.md )
   ```

   The token exists only in that subshell's environment: never echo it, never put it in a file, a log or a
   repository secret. The subshell stops if `gh auth token` gives nothing, because GoReleaser without
   `HOMEBREW_TAP_TOKEN` publishes the GitHub release and only renders the formula into `dist/`, silently. A prerelease tag (`v1.3.0-rc.1`) never moves the tap.

   *Or with Actions:* start the `release` workflow for the tag (Actions → release → Run workflow). It re-runs the
   tests on the tagged tree first (on Linux), then writes the notes with `scripts/release-notes.sh` and privacy-checks them;
   it needs the denylist as a `BECKON_PRIVACY_DENYLIST` secret and publishes nothing without it. For the tap it needs a `HOMEBREW_TAP_TOKEN` secret holding a fine-grained token
   with `contents: write` on `SteveVitali/homebrew-tap` only — never a broad personal token in this public
   repository's secrets. Without it, the formula is not pushed.

7. **Verify:**
   - the release has the four archives and `checksums.txt`, and the digests match (`shasum -a 256 -c`);
   - the release body is the notes and the footer (`gh release view v1.2.3 --json body --jq .body`), not the
     footer alone;
   - the tap has one new commit, `claude-beckon v1.2.3`, changing only `Formula/claude-beckon.rb`;
   - `sh install.sh --version v1.2.3 --prefix "$(mktemp -d)"` installs it and `version` reports `1.2.3`;
   - start the **post-release smoke** workflow with the version: on clean macOS (Apple silicon and Intel) and
     Linux runners it runs `brew install SteveVitali/tap/claude-beckon` (checking the version and `brew test`),
     `brew services start claude-beckon` and `doctor` with no FAIL (on Linux, `notifier` excepted), plus `init`
     (after `doctor` on macOS, before the service on one Linux row; `scripts/brew-smoke.sh`), and keeps their output
     as an artifact.

   Do not `brew install` or `brew services start` on a machine that already runs beckon from `init`: a second
   daemon is refused, but the two services fight over it.

## Rolling back

```bash
gh release delete v1.2.3 --yes --cleanup-tag   # the release and its tag
git -C <tap clone> revert <tap commit> && git -C <tap clone> push   # the formula
```

Record what happened in `CHANGELOG.md` and fix forward with a new patch version; never reuse a tag.

## The formula

`brews:` is deprecated in GoReleaser in favour of `homebrew_casks:`, and kept on purpose (so `goreleaser check`
exits 1 on a deprecation; do not make it a gate): a cask does not install
on Linuxbrew, quarantines unsigned binaries and has no `service` block. Deprecated options go only in a GoReleaser
major; revisit before v3. The formula installs prebuilt binaries, so it carries per-platform `url`/`sha256` pairs;
the tap's other formulae may build from source, and the two styles coexist. Its `service` pins the label
`homebrew.mxcl.claude-beckon` (Linux: `homebrew.claude-beckon`) with Homebrew's `name`: Homebrew's default became
`sh.brew.<formula>`, which `init`, `doctor` and the daemon do not recognise (ADR-026).

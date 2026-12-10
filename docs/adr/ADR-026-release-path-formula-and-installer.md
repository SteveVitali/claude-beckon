# ADR-026: The release path — a maintainer-run GoReleaser publish, no tag trigger, the formula's service, the installer

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** T13
- **Requirement ids:** REQ-F-1, REQ-F-5, REQ-F-6, REQ-F-9, REQ-PL-3, REQ-PL-4, REQ-TS-8, REQ-CL-10, REQ-E-1, REQ-PR-9
- **Spec:** §14, §11.4, §1.4, §12, §13 (REQ-TS-8), §16 (M7)

## Context
v1.0.0 needs a GitHub release, a Homebrew formula in `SteveVitali/homebrew-tap` and a checksum-verifying
`install.sh`, the family way (claude-readout's GoReleaser config is the model). Three facts shape it:
- The operator's tap credential is the `gh` keyring login of the maintainer's machine, to be used in process memory
  only and never stored as an Actions secret of this public repository (GATE DECISIONS 2026-12-10T08:53:15Z). So
  v1.0.0 is published by a local GoReleaser run, not by a tag-triggered workflow as in claude-readout.
- A tag-triggered `release.yml` would start a second release the moment the tag is pushed, racing the local one,
  and its tap step would fail without a secret.
- Homebrew changed its default service label to `sh.brew.<formula>` on 2026-09-02 (Homebrew commit 963b69f634,
  "services: default to canonical macOS service labels"; `service.rb` keeps `homebrew.mxcl.<formula>` only as the
  legacy name). The first CI brew rehearsal of this ticket showed it: `brew services start` ran the daemon as
  `sh.brew.claude-beckon`, which `doctor` did not recognise ("neither com.claude-beckon.daemon nor
  homebrew.mxcl.claude-beckon is loaded"), and `init` would have installed a second LaunchAgent beside it. REQ-F-9
  and Appendix D reserve `homebrew.mxcl.claude-beckon` (research note 20, written against the older default).
- The ticket asks for the clean-account check (`brew install` → `brew services start` → `doctor`) after the tag,
  and the operator's own Mac must not run it: it already runs beckon from `init`.

## Decision
1. **Two builds, one published.** `.goreleaser.yaml` builds `unix` (darwin, linux × amd64, arm64) and `windows`
   (amd64, arm64) from `./cmd/claude-beckon`, static (`CGO_ENABLED=0`, `-trimpath`), stamping `main.version`,
   `main.commit`, `main.date`; `version.go`'s defaults make a `go install` build say `dev`. `checksum.ids`,
   `release.ids` and `brews.ids` are `[unix]`: the Windows zips stay in `dist/` (REQ-PL-3, REQ-PL-4).
2. **The formula** is GoReleaser's `brews:` (deprecated, kept as claude-readout keeps it: casks do not install on
   Linuxbrew and have no `service`). It depends on `terminal-notifier` with `os: mac` and its `service` mirrors
   `init`'s LaunchAgent and **pins its label** with Homebrew's public `name` DSL — `name macos:
   "homebrew.mxcl.claude-beckon", linux: "homebrew.claude-beckon"` — so the label is the one REQ-F-9 reserves and
   init, doctor and the daemon recognise, whatever Homebrew's default is (a test ties it to `daemon.BrewLabel`);
   `run [opt_bin/"claude-beckon", "daemon", "run"]` (the `opt` path survives upgrades),
   `run_type :immediate`, `keep_alive successful_exit: false`, `PATH: std_service_path_env`, logs in
   `var/log/claude-beckon.log`. Caveats say to run `init` for the hooks and to run the daemon one way only. The tap
   token comes from `HOMEBREW_TAP_TOKEN` via `envOrDefault`; without it `skip_upload` is `true` (the formula is
   rendered, not pushed), with it `auto` (a prerelease never moves the tap).
3. **No tag trigger anywhere.** v1.0.0 is tagged on the merge commit on main and published from a clean worktree of
   the tag with `GITHUB_TOKEN="$(gh auth token)" HOMEBREW_TAP_TOKEN="$(gh auth token)" goreleaser release --clean
   --release-notes <CHANGELOG section>` (RELEASING.md). `release.yml` exists for later releases and is
   `workflow_dispatch` only, for an existing tag; it needs a tap-scoped `HOMEBREW_TAP_TOKEN` secret to push the
   formula and publishes the release without one. A test fails if any workflow gains a `tags:`/`release:` trigger,
   or if a publishing workflow has any trigger but `workflow_dispatch`.
4. **Rehearsals in CI** (REQ-TS-8): `release-rehearsal` runs shellcheck on `install.sh` and `scripts/*.sh`, then
   `scripts/release-check.sh` (GoReleaser snapshot, archives, `checksums.txt` = the four published archives,
   version stamping, `go install` → `dev`, the formula's dependency/service/digests, and `install.sh` installing the
   snapshot from `file://` URLs and refusing a tampered or unlisted archive). `brew-rehearsal` installs the
   snapshot's formula from a local tap on `macos-latest` and `ubuntu-latest`, starts it with `brew services`, waits
   for the daemon and runs `doctor` (`scripts/brew-smoke.sh`, which refuses to run outside CI or an explicitly
   throwaway machine). The post-release clean-account check is `smoke.yml` (`workflow_dispatch`), the same script
   against the published tap.
5. **The installer's environment is `BECKON_INSTALL_*`** (`VERSION`, `PREFIX`, `REPO`, `DOWNLOAD_BASE`,
   `LATEST_URL`), not `CLAUDE_BECKON_*`, which Appendix D and REQ-CF-2 reserve for the product's own settings.
6. **Licence: MIT**, the family's (claude-readout, claude-hibernate and claude-as are MIT, © Steve Vitali); the
   archives carry `LICENSE`, `README.md` and `CHANGELOG.md`. The spec names no licence.
7. **REQ-CL-10, met differently.** The spec's "runs" list omits programs the code does run: `launchctl`,
   `systemctl --user`, `notify-send`, `cursor`, `open`, `lsappinfo`, `ps`, `plutil`, `defaults`, and `$EDITOR` for
   `config edit`; its "writes" list omits the Linux state file `dbus-ids.json` and Homebrew's own service files. The
   README lists everything the code touches (an incomplete list would make the section untrue), and a test ties
   each written file and service name to the code's constants. The spec text is a reconciliation item (OPEN
   FINDINGS).

## Consequences
- A release needs a maintainer at a machine with `gh` logged in, or a tap-scoped secret set by the operator; nothing
  publishes by accident.
- The brew rehearsal costs a macOS and a Linux runner per pull request (a few minutes each); in exchange the M7 exit
  criterion's mechanics are known before the tag.
- On Linux, `init` cannot see Homebrew's systemd unit (`homebrew.claude-beckon.service` is not an Appendix D
  string); the README, the formula caveats and SKILL.md say to use one service. One daemon still runs either way
  (the lock).
- `brews:` will need replacing before GoReleaser v3.

## Alternatives considered
- **A tag-triggered `release.yml` with a repository secret** (claude-readout's way): the operator's decision keeps a
  broad credential out of this public repo's secrets, and a tag trigger would race the local publish.
- **A tag trigger that skips the tap without a token:** still publishes a second release (or fails on the existing
  one) when the tag is pushed.
- **Committing the formula to the tap by hand:** GoReleaser's `brews:` is what REQ-F-6 names, and it computes the
  digests from the artefacts it uploads.
- **`homebrew_casks:`:** macOS only, quarantines unsigned binaries, no `service` block.
- **`CLAUDE_BECKON_INSTALL_*` for the installer:** collides with the product's reserved prefix.
- **Teaching init, doctor and the daemon the `sh.brew.claude-beckon` label:** a change to Appendix D's reserved
  strings (spec-first rule, manifest invariant 10) and to code outside a release ticket; pinning the label in the
  formula keeps the spec's contract with one line, on every Homebrew version that has `name` (public API).

## Revisit trigger
Homebrew drops the explicit `name` DSL or the legacy labels; the operator sets a tap-scoped `HOMEBREW_TAP_TOKEN` secret and wants tag-driven releases; GoReleaser removes
`brews:` (v3); Homebrew changes its service names; a Windows package is to be published; or the spec's REQ-CL-10
list is reconciled.

## Amendment 2026-12-10T19:07:11Z — the v1.0.0 publish and the tap token form
Publishing v1.0.0 from the tag (6d96121) built, released and uploaded every asset, then GoReleaser stopped at the
tap: `template: failed to apply "{{ envOrDefault \"HOMEBREW_TAP_TOKEN\" \"\" }}": function "envOrDefault" not
defined`. GoReleaser applies a tap token with `ApplySingleEnvOnly`, which accepts exactly `{{ .Env.NAME }}`; a
snapshot never evaluates it, so the rehearsal could not catch it. The release was correct, so it was completed, not
rolled back: the formula GoReleaser had rendered into `dist/` was committed to the tap byte for byte (0195a39),
the direct tap commit the credential rule allows. The config now reads `token: "{{ .Env.HOMEBREW_TAP_TOKEN }}"`
(`skip_upload` still resolves to `true` without the variable, and GoReleaser checks it before the token), and
`TestTapTokenIsASingleEnvReference` holds the form. Run ledger T13 E7.

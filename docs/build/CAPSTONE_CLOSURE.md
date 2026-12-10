# Capstone closure — claude-beckon v1.0 (CAP.3)

- **Ticket:** `docs/tickets/17_CAP.3__capstone-closure.md`
- **Inputs:** `docs/build/CAPSTONE_GAP_ANALYSIS.md` and `docs/build/COVERAGE_MATRIX.csv` (CAP.1, PR #18)
- **Branch:** `stevenvitali/claude-beckon-capstone`, from `6ce7c7d` (merged into `main` as `ffed40f`)
- **Harness:** `claude-code/claude-opus-5-5[1m]/subagent` (worker effort high)
- **Written:** 2026-12-10T20:10:46Z (`date -u`)
- **Run ledger:** `docs/build/runs/CAP.3.md` (evidence log E1–E17; the independent review and its dispositions are in E15)

This file holds the list the operator signs at GATE-ACCEPT. No agent has signed it, and nothing in it quotes the
operator beyond ADR-025, which records the operator's words as received.

## 1. Headline

Recomputed from `COVERAGE_MATRIX.csv` after CAP.3's updates. There are 153 ids; 3 are `N/A-RATIONALE`, which leaves
150 judged.

| Verdict | Count |
|---|---|
| MET | 123 |
| MET-DIFFERENTLY | 8 |
| MET-ENGINEERED | 17 |
| PARTIAL | 1 (REQ-D-17) |
| WAIVED | 1 (REQ-TS-1, ADR-025) |
| N/A-RATIONALE | 3 (REQ-A-7, REQ-PO-11, REQ-F-7) |

- **Engineering closed** = MET + MET-DIFFERENTLY + MET-ENGINEERED = **148 / 150**. CAP.1's figure was 144 / 150.
- **Requirement satisfied** = MET + MET-DIFFERENTLY = **131 / 150**. CAP.1's figure was 128 / 150.
  - MET-ENGINEERED is never counted here: those 17 ids are built and tested, but each owes a leg named in list (b).
- **Highest layer reached: `public`.** v1.0.0 is published, the tap formula serves it, and `smoke.yml` passed
  against the published tap (§6 probes).
  - CAP.3's own fixes reach `fixture-verified` in tests and in CI.
  - They are **not released**, so none of them is public yet (§5).

### How the counts moved

| id | CAP.1 verdict | CAP.3 verdict | Why |
|---|---|---|---|
| REQ-CF-3 | PARTIAL | MET | The daemon re-wires `[notifier]`, `sources.config_dirs` and `[focus]` on reload (ADR-028) |
| REQ-CL-8 | PARTIAL | MET | On Linux, doctor recognises Homebrew's unit and never advises a second service (ADR-027) |
| REQ-PL-2 | PARTIAL | MET-ENGINEERED(D-T12-3) | `daemon status` reads the systemd unit (ADR-027). The manual GNOME check is still owed |
| REQ-CL-7 | PARTIAL | MET-DIFFERENTLY(ADR-029) | The step-6 test banner covers the terminal running init. Per-terminal Automation is doctor's |
| REQ-D-17 | PARTIAL | PARTIAL | Deferred by D-T10-10. The operator decides at GATE-ACCEPT (list (c), request R-1) |

## 2. Routed gaps and their outcomes

| Gap (CAP.1 routing) | Outcome | Evidence |
|---|---|---|
| REQ-PL-2 / S4: Linux `daemon status` printed "launchd is macOS only" | **Fixed.** It shows active with pid, active, installed but not active, or not installed | `serviceState` (`cmd/claude-beckon/daemon.go`); `TestLinuxDaemonStatus`; old code fails the test (runs/CAP.3) |
| REQ-CL-8 / S5: on Linux with `brew services`, doctor advised `init` (a second service) | **Fixed.** `daemon.IsUnit` plus the lock holder's cgroup unit name drive four behaviours: <ul><li>doctor OKs a foreign unit;</li><li>doctor warns when both units are present, or names the unit that last ran the daemon while that unit is still installed;</li><li>init and `doctor --fix` install and start no unit of their own beside it;</li><li>`daemon stop` and doctor's restart refuse with the `brew services` command</li></ul> | `TestSystemdForeignUnit`, `TestIsUnit`, `TestServiceUnitFromCgroup`, `TestLinuxDaemonStopUnderHomebrew`; CI Linux brew leg runs `--init-after` |
| S5 post-read: the Homebrew restart loop in the init-first case | **Decided (ADR-027).** Exit 2 stays (REQ-CL-6). <ul><li>Linux: a refused daemon exits in about 10 ms (runs/CAP.3), so systemd's default start limit (5 in 10 s at `RestartSec` 100 ms) ends the loop. CI's Linux init-first leg checks that `NRestarts` stops growing, and on PR #19 it observed `NRestarts=5`, then 5 again 15 s later (runs/CAP.3 E18).</li><li>macOS: launchd's 10 s retry with both labels loaded was already accepted (ADR-015). doctor's FAIL now names the remedy.</li></ul> An exit-0 alternative is offered as amendment A-9 | `scripts/brew-smoke.sh`; `TestServiceDefersToHomebrew` (remedy text) |
| REQ-CF-3 / S3: `[notifier]` and `config_dirs` not reloaded | **Fixed (ADR-028).** `[focus]` is re-wired too. The README and SKILL.md no longer say a restart is needed | `TestConfigReloadRewires` (6 assertions, including a `NO_NOTIFY` negative) |
| REQ-CL-7 / S12: step 6 covers one terminal | **Accepted as a deviation (ADR-029)**, MET-DIFFERENTLY. The compensating control is doctor's per-terminal `focus automation` rows. The spec text is amendment A-7 | ADR-029 |
| S2: degraded post → returning daemon, never composed | **Composed, and it found a product bug that is now fixed.** terminal-notifier lists times to the second, so the replayed block looked newer than its banner: the daemon cleared the banner and posted it again. `notify.Listed.Precision` fixes it (ADR-030) | `TestDegradedBannerAdoptedByReturningDaemon` (real hook binary, terminal-notifier shim, real `daemon run`): 2 posts on the old policy, 1 on the new; `TestReconcileAdoptsASecondPrecisionListing` |
| S11: no check runs the privacy check on release notes | **Added (ADR-031).** <ul><li>`release.yml` builds the notes from the CHANGELOG (`scripts/release-notes.sh`), runs `privacy-check.sh --text` (and fails without the denylist secret), then `goreleaser --release-notes`.</li><li>GoReleaser's own changelog is disabled.</li><li>CI's release rehearsal extracts the notes on every PR.</li></ul> | `TestReleaseNotesArePrivacyChecked` |
| S13: stale deferral pointers in `docs/CAPABILITIES.md` | **Fixed.** D-T9-2 → D-T9-4, D-T12-1 → D-T12-3 | `docs/CAPABILITIES.md` diff |
| S10 / REQ-UI-5: `TestStatusLineGate` load-sensitive | **Hardened, budget unchanged (ADR-030).** The heartbeat is refreshed outside the timed region | Injected 70 ms stall: the old test fails (`run 416: exit 0, ""`), the new one passes |
| S10 / REQ-TS-5: the two cmd integration tests | **Hardened (ADR-030).** Each hook delivery is verified by pid and a dropped event is re-run (logged); waits are bounded by time. Both T12 symptoms reproduce exactly by dropping one event. No test now measures the hook's drop rate at its real deadline under load (ADR-030 says so) | One injected drop: the old tests fail with the T12 E2 and E2b symptoms; the new ones pass and log the retry |
| S10 / REQ-A-23, A-24, TS-4: `TestRunEndsByTheDeadline`, `TestHookGate` | **Hardened, budgets unchanged (ADR-030).** <ul><li>`TestRunEndsByTheDeadline`: the best of 3 runs per case, and no run past a 1 s ceiling.</li><li>`TestHookGate`: the median of 3 rounds' p99.</li></ul> **For the operator:** the statistic changed, so a borderline p99 regression fails less often than before (ADR-030) | <ul><li>One stalled run or round: the old test fails (`write blocks` 63.8 ms > 50 ms; gate p99 15.96 ms > 10 ms) and the new one passes.</li><li>Stalls in two rounds, or a `Run` that waits once, fail the new test.</li></ul> |
| S1 (optional): replay the shim's `-execute` through `focus` | **Not done.** Each side is covered (`TestClickCommand`, `TestFocusBannerClick`) and the composition was clicked live at GATE-G1 | No new evidence. Recorded honestly as not run |
| S6: dual-owned files in the state dir | **Accepted** as CAP.1 routed it. The spec text is amendment A-8 | CAPSTONE_GAP_ANALYSIS §4 S6 |
| S9 / REQ-D-17 | **Deferred** by D-T10-10 (OPEN). The operator decides at GATE-ACCEPT | List (c), R-1 |

## 3. The list for signature (GATE-ACCEPT)

### (a) Accepted deviations: the MET-DIFFERENTLY rows

| id | ADR | What differs | Why it is sound | Compensating control |
|---|---|---|---|---|
| REQ-AR-2 | ADR-017 | `notify --test` posts directly, not through the daemon | It must work before the service exists (init step 5, doctor) | The test key namespace (`TestBannerKey`, a hash of `test:<key>`): `focus` resolves it and marks the session seen, and the daemon never matches it to a session's banner |
| REQ-PO-8 | ADR-021 | The storm guard counts a session's replacing banners once | A session replacing its own banner is one interruption, not several | The digest still fires on more than `storm_threshold` sessions; `TestStormGuard`, `TestStormCountsSessions` |
| REQ-C-10 | ADR-024 | AppArmor-confined notify-send (Ubuntu ≥ 26.04) has no actions | The confinement is the distribution's, not ours | Confinement is detected, banners post plainly, doctor prints the local override, and the daemon's own D-Bus path keeps actions |
| REQ-D-9 | ADR-018 | Attach reuse finds the client in the process table, not the registry's watched flag | The watched flag is also set by agent view, which has no attach client | Verified live (GATE-G1 §4); a second client is harmless |
| REQ-UI-2 | ADR-012 | `status --json` is an envelope `{schema, source, sessions}` | Consumers can tell daemon data from the fallback, and the schema can be versioned | The schema is pinned by tests and consumed by the menubar plugin |
| REQ-CL-7 | **ADR-029** (new) | The step-6 test banner covers the terminal running init only | Automation is granted per app pair, and the set of live terminals goes stale | doctor's per-terminal `focus automation` rows (REQ-D-12); macOS's own prompt at the first click |
| REQ-CL-10 | ADR-026 | The README lists a superset of the spec's "exactly" list | The spec's list missed what the shipped tool really runs and writes | `TestReadmeNamesEveryInstalledArtifact` |
| REQ-F-9 | ADR-026, **ADR-027** (new) | <ul><li>Homebrew's label is pinned with the `name` DSL.</li><li>On Linux, Homebrew's unit is recognised through the lock holder only while it runs (or by state.json's record).</li><li>The init-first restart loop is bounded by systemd's start limit (Linux) and launchd's throttle (macOS).</li></ul> | One daemon always runs (the lock); the refused daemon is visible as a failed unit | doctor names both services and the remedy; README and formula caveats; CI brew rehearsals (macOS init-after; Linux brew services `--init-after`; Linux init-first `NRestarts` check) |

### (b) Scoped-out owed legs: the MET-ENGINEERED rows

All of them are owned by the operator (Steve Vitali) and triggered at GATE-ACCEPT (the DEFERRALS rows hold the
exact wording). For each row, GATE-ACCEPT either does the leg or accepts it documented-only per REQ-PR-9.

| D-row | Requirement ids withheld at their required layer | Owed leg | Owner · trigger |
|---|---|---|---|
| D-T8-3 | REQ-B-3, and REQ-D-2 via D-CAP.1-2 | `it2 session focus` on iTerm2 ≥ 3.7 | operator · when iTerm2 reaches ≥ 3.7, checked at GATE-ACCEPT at the latest |
| D-T9-4 | REQ-D-6, REQ-D-7, REQ-D-18, REQ-D-19 | Presence suppression with the operator at the screen | operator · GATE-ACCEPT |
| D-T10-1 | REQ-D-3 | Ghostty ≥ 1.4 live | operator · GATE-ACCEPT (consent to install, or documented-only) |
| D-T10-2 | REQ-D-13 | tmux live | operator · GATE-ACCEPT (consent to install, or documented-only) |
| D-T10-3 | REQ-D-14 | WezTerm live | operator · GATE-ACCEPT (consent to install, or documented-only) |
| D-T10-4 | REQ-D-15 | kitty live | operator · GATE-ACCEPT (consent to install, or documented-only) |
| D-T10-5, D-T10-6, D-T10-7 | REQ-D-16 | VS Code, Cursor and Warp live (Zed is verified) | operator · GATE-ACCEPT (consent to install, or documented-only) |
| D-T10-8 | REQ-TS-7 | A click after sleep and after a reboot | operator · GATE-ACCEPT |
| D-T10-9 | REQ-TS-7, and REQ-D-4 via D-CAP.1-2 | A claude-as background attach | operator · GATE-ACCEPT |
| D-T11-1 | REQ-UI-6 | SwiftBar/xbar live | operator · GATE-ACCEPT (consent to install, or verified outside the app) |
| D-T11-2 | REQ-UI-4 | `watch` over a real SSH session | operator · GATE-ACCEPT |
| D-T12-3 | REQ-PL-2 | One manual GNOME check per release | operator · GATE-ACCEPT |
| D-CAP.1-2 | REQ-PR-3, REQ-D-2, REQ-D-4, REQ-TS-7 | The composed live legs carried by D-T8-3, D-T10-1…7 and D-T10-9 | operator · GATE-ACCEPT. DONE when the underlying rows are done; WONTFIX if accepted documented-only |
| D-CAP.1-1 | REQ-D-3, UI-6, C-10, PL-2, F-9, CL-10, D-4, CL-7 (spec text = shipped behaviour) | The spec amendments drafted in §4 | operator approves each amendment · GATE-ACCEPT |

D-CAP.1-1 and D-CAP.1-2 are capstone-scoped and OPEN. GATE-ACCEPT cannot pass while they stay OPEN, so the
operator closes them there: approve the amendments (D-CAP.1-1), and do or accept the live legs (D-CAP.1-2).

### (c) Waivers

- **Already granted:** REQ-TS-1's interactive usage-limit fixture (§15.1 #10). ADR-025 quotes the operator.
- **Requested here.** These are REQUESTS, not waivers: no operator words have been received for them.
  - **R-1 — REQ-D-17 (D-T10-10).**
    - What is built: `attach_terminal` accepts ghostty, wezterm and kitty, but no attach-tab mechanism exists for
      them (focus activates the app instead), and `auto` counts only iTerm2 and Terminal.app sessions.
    - Requested: waive those two clauses for v1. The alternative is to schedule them for a later release.
    - The operator's answer decides the row: WAIVED with a new ADR, or a scheduled DEFERRALS item.

No other waiver is requested. Every other owed leg sits in (b) with an owner and a trigger.

## 4. Drafted spec amendments (D-CAP.1-1)

Draft text for the decompose-spec amendment protocol, for operator approval at GATE-ACCEPT. Nothing below has
been applied to `docs/claude-beckon-spec.md`. D-CAP.1-1 stays OPEN until the operator approves each item, bumps
the spec version, and adds a line per change to `00_MANIFEST.md § Spec amendments applied`.

| # | Where | Replace | With | Source |
|---|---|---|---|---|
| A-1 | §7 table, Ghostty row; §15.2 | "version-gated (≥ 1.3)"; "Ghostty 1.3 focus" | "version-gated (≥ 1.4: terminals expose their tty from 1.4.0)"; "Ghostty 1.4 focus" | ADR-022 §3 |
| A-2 | REQ-UI-6; the §3.1 diagram | the plugin item's `focus --key <key>` (the CLI keeps `--key`, REQ-CL-4) | `focus --banner <banner key>` | ADR-023 §6 |
| A-3 | REQ-C-10 (and REQ-PL-2's Linux note) | "libnotify ≥ 0.7.10 for `notify-send` actions" | add: "An AppArmor-confined `notify-send` (Ubuntu ≥ 26.04) has no actions: beckon detects the confinement, posts without actions, and doctor prints the local override; the daemon's own D-Bus client keeps actions." | ADR-024 §4 |
| A-4 | REQ-F-9; Appendix D (LaunchAgent label / systemd unit row) | "Homebrew's generated `homebrew.mxcl.claude-beckon`"; the init-declines clause | <ul><li>"the formula pins `homebrew.mxcl.claude-beckon` (macOS) and `homebrew.claude-beckon` (Linux, `homebrew.claude-beckon.service`) with the service `name` DSL";</li><li>"on Linux, init and doctor recognise any unit named `*.claude-beckon.service` that holds the daemon lock, or that ran the last daemon";</li><li>Appendix D gains `homebrew.claude-beckon.service`</li></ul> | ADR-026, ADR-027 |
| A-5 | REQ-CL-10 | "The README lists exactly:" | "The README lists at least:" (plus the superset ADR-026 §7 names) | ADR-026 §7 |
| A-6 | REQ-D-4 | Terminal.app attach "in a new tab" | "in a new tab (iTerm2) or window (Terminal.app, which cannot script a new tab without Accessibility)" | ADR-018 |
| A-7 | REQ-CL-7 step 6 | "Pre-flight Automation for the terminals that host live sessions, by running `notify --test`." | "Post one `notify --test` banner for the terminal running `init`. doctor reports each other terminal's Automation state (REQ-D-12)." | ADR-029 |
| A-8 | §3.2 table | `events.log`: writer "daemon"; no `focus.json` row | `events.log`: writers "daemon; degraded-mode child (appends only)"; a row for `focus.json`: writer `focus`, "the last click's ladder and script results" | CAP.1 S6 (accepted) |
| A-9 (option, not required) | REQ-CL-6 | exit 2 = refused | Optionally add: "a daemon refused by the lock under a service manager exits 0, so the manager does not retry". ADR-027 keeps exit 2; choose this only to remove the restart loop entirely | ADR-027 Alternatives |

REQ-CF-3 needs **no** amendment: the shipped behaviour now matches its text (ADR-028). The MET-DIFFERENTLY rows
REQ-AR-2, REQ-PO-8, REQ-D-9 and REQ-UI-2 are not in D-CAP.1-1's scope. Their ADRs record them as readings of the
spec, and the operator may add them here at GATE-ACCEPT.

## 5. Release status: what is not released

v1.0.0 was published at 2026-12-10T19:02:35Z, on commit `6d96121` (tag object `61fbfbc`). CAP.3 did not tag,
release, or touch the tap. Its fixes land on `main` through this PR, under `CHANGELOG.md` `## [Unreleased]`. They
**ship only in a future v1.0.1**, and whether and when to cut it is the operator's decision. The unreleased fixes
are:

- Linux `daemon status` shows the systemd unit's state (REQ-PL-2).
- On Linux, `init`, doctor, `doctor --fix` and `daemon stop` recognise `homebrew.claude-beckon.service` (REQ-CL-8,
  REQ-F-9).
  - The published formula's caveat still says "On Linux it cannot see it". The next release's caveat (in
    `.goreleaser.yaml`) says init sees Homebrew's service while its daemon runs.
- doctor's macOS both-loaded FAIL names the remedy.
- The degraded banner is adopted without a second post (REQ-AR-10, seam S2).
- Live reload of `[notifier]` (the new adapter is checked, and so connected, at once), `sources.config_dirs` and
  `[focus]` (REQ-CF-3).
- Release notes come from the CHANGELOG and are privacy-checked (ADR-031). This takes effect on the next release
  run itself.

Test-only and docs-only changes (the hardened gates, the S13 pointers) need no release. `scripts/brew-smoke.sh`
checks the daemon's Homebrew unit name only for versions after 1.0.0, so `smoke.yml` still passes against the
published v1.0.0.

## 6. Live reads (read-only; production not mutated)

| id | Read at (`date -u`) | Command | Result | sha256 of the output |
|---|---|---|---|---|
| CI-STACK | 2026-12-10T20:10:05Z (`read_at`) | `ci-boundary.sh --ledger docs/build/LEDGER.md --stack --no-wait` | `ci: not-applicable (chainTip: no open PR at chainTip stevenvitali/claude-beckon-cap1)`. PR #18 is merged (main `ffed40f`, 2026-12-10T19:42:07Z) | — |
| P-REL | 2026-12-10T20:10:15Z | `gh release view v1.0.0 --repo SteveVitali/claude-beckon --json …` | Not draft, not prerelease, published 19:02:35Z; 5 assets (checksums.txt plus darwin/linux × amd64/arm64 tarballs) | `e0d9c0915f25ff1a3ee8a1174c56258bbc9ada263a96cc5d2e2eab930dd0f517` |
| P-TAP | 2026-12-10T20:10:15Z | `gh api repos/SteveVitali/homebrew-tap/contents/Formula/claude-beckon.rb` | blob `1baba02`, 2699 B; version 1.0.0; its 4 url sha256s equal the release asset digests; `name macos: "homebrew.mxcl.claude-beckon", linux: "homebrew.claude-beckon"` | `199e9535…` (metadata), body `b2245fa9e68456173f33f7880b56153b91db6ef188271c3d8f6341bd17d29a4f` |
| P-SMOKE | 2026-12-10T20:10:15Z | `gh run list --workflow smoke.yml --limit 1` | run 48623638920, workflow_dispatch on `6d96121`, completed **success** (created 19:03:49Z) | `c87134f6f9c3ec31e4bbfb35159ada1101efa4fb4c42564942a3c2684f66f62a` |
| P-TAG | 2026-12-10T20:10:17Z | `gh api …/git/ref/tags/v1.0.0` | tag object `61fbfbc` (unchanged: no tag was made) | `f00711650d206b0057bdbe195051e1de1809cec1cdf77a8eb6b979cccaafc099` |

The probe outputs were kept in the session's scratchpad (`cap3/probe/`) and are not committed. The hashes let a
re-read be compared.

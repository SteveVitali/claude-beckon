# Capstone gap analysis — claude-beckon v1.0 (CAP.1)

- **Ticket:** `docs/tickets/16_CAP.1__capstone-gap-analysis.md` (`gap_analysis=true live_verification=false`)
- **Spec:** `docs/claude-beckon-spec.md` v1.0 (153 requirement ids, `REQ-[A-Z]+-[0-9]+`)
- **Composed tree judged:** `stevenvitali/claude-beckon-t13-release` @ `1e2882f` (the chain tip; fully merged into
  `main` by PR #17 → `f254f4f`), against the pinned base `d6c4fed` (`git diff d6c4fed...1e2882f`: 331 files,
  +46,364 / −23)
- **Harness:** `claude-code/claude-opus-5-5[1m]/subagent` (worker effort high)
- **Written:** 2026-12-10T19:27:06Z (`date -u`), verdicts recorded before any run ledger was read (§7)
- **Matrix:** `docs/build/COVERAGE_MATRIX.csv` (one row per id; BM-VERDICT-01 verdicts; BM-STATUS-01 layers)

## 1. Method and commands

Verdicts come from the spec, the composed final tree (code, tests, workflows, README, SKILL.md,
docs/CAPABILITIES.md), the ADRs, `docs/tickets/DEFERRALS.md`, the GATE-G1 readout and the live production probes
of §3. The LEDGER head and its OPEN FINDINGS were read for state, and each finding was checked against the code
as a lead, not taken as a verdict. No `docs/build/runs/*`, `docs/build/pr/*` or `BUILD_INDEX.md` narrative was
read before the matrix was committed.

1. **Requirement list.** Every id in the spec (`grep -oE 'REQ-[A-Z]+-[0-9]+'`, 153), its section from
   Appendix A, its owner from `00_MANIFEST.md`'s index. The three reserved ids (REQ-A-7, REQ-F-7, REQ-PO-11) do
   not occur in any `.go` file (invariant 10).
2. **Code anchors.** Every occurrence of an id in code, workflows, README, SKILL.md and CAPABILITIES.md (925
   lines); every `Test*`/`Fuzz*` function (404) with its `file:line`. The matrix's `evidence` cells are those
   anchors; its `tests` cells name the test and where it is.
3. **Reading.** Each requirement read against the code that implements it, with the leads checked at their
   source: the daemon's `reload` (CF-3), the Linux service code and `daemon status` printer (PL-2, CL-8, F-9),
   notify-send's confinement handling (C-10), the README's "What it touches" (CL-10), the menubar renderer
   (UI-6), `newTab`/`MainTerminal` (D-4, D-17), init's step list and its test banner (CL-7), the integration and
   degraded-mode tests (TS-5, AR-10), the shim inventory (TS-3: all ten named programs).
4. **Tests run here** (sandbox HOMEs; the operator's install untouched), macOS 14.4 arm64, Go 1.27.4, load
   average ≈ 36–38 throughout:
   - `go test -count=1 ./...` → 22 packages `ok`, exit 0 (2026-12-10T19:15Z–19:17Z).
   - `go test -race -count=2 -run 'TestStatusLineGate|TestIntegrationFakeClaudeThroughHookIntoDaemon|TestDaemonProcessKillAndRestart' ./cmd/claude-beckon/`
     → `ok` (74.9 s), exit 0: the three load-sensitive tests of OPEN FINDINGS passed twice each under `-race`.
   - `BECKON_BUDGET_DURATION=10m go test -run '^TestDaemonResourceBudget$' -v ./cmd/claude-beckon/` → §2.3.
5. **Deterministic checks.** A checker (kept outside the tree) re-derives the ticket's deterministic ACs from the
   CSV, the spec, DEFERRALS.md and the ADRs: one row per id; BM-VERDICT-01 vocabulary; every MET /
   MET-DIFFERENTLY row has `path:line` evidence that exists; every MET-DIFFERENTLY ADR is Accepted and names the
   id; every MET-ENGINEERED row's `owed_legs` equals its verdict's D-ids and each is an OPEN/PARTIAL row naming
   the id; no MET row cites an open D-row and `achieved_domain ≥ required_domain`; the WAIVED ADR quotes the
   operator and has a `## Revisit trigger`. Result: **OK, all deterministic matrix ACs hold**. Mutating one
   row's owed leg to a row that does not name the id, or one MET row to an ADR that does not name it, is caught.

Layer ladder used for `required_domain`/`achieved_domain`: engineered < fixture-verified < staging-verified <
live-executed < public; `human-completed` for a human leg. A requirement whose spec AC hook is TS-7 (the manual
capability matrix), or whose milestone exit is "on the operator's machine", requires `live-executed`; a release
artefact requires `public`; the rest require `engineered` (BM-STATUS-01's reading of an untagged AC).

## 2. Roll-up

### 2.1 By verdict

| verdict | count |
|---|---|
| MET | 121 |
| MET-DIFFERENTLY | 7 (REQ-C-10 ADR-024, REQ-CL-10 ADR-026, REQ-F-9 ADR-026; after the run-ledger read, §9: REQ-AR-2 ADR-017, REQ-UI-2 ADR-012, REQ-PO-8 ADR-021, REQ-D-9 ADR-018) |
| MET-ENGINEERED | 16 |
| PARTIAL | 5 (REQ-D-17, REQ-CL-7, REQ-CL-8, REQ-CF-3, REQ-PL-2) |
| MISSING | 0 |
| AT-RISK-INTEGRATION | 0 |
| WAIVED | 1 (REQ-TS-1, ADR-025: §15.1 #10) |
| N/A-RATIONALE | 3 (the reserved REQ-A-7, REQ-F-7, REQ-PO-11) |
| **total** | **153** |

Of the 150 active ids:

- *engineering closed* = MET + MET-DIFFERENTLY + MET-ENGINEERED = **144 / 150**.
- *requirement satisfied* = MET + MET-DIFFERENTLY = **128 / 150**.

MET-ENGINEERED is not counted as MET. Highest layer reached: **public**, for the v1.0.0 release, the tap formula
and the smoke install (§3).

The pre-read matrix (commit `cf4dda4`) had MET 125 and MET-DIFFERENTLY 3. Both sums were the same then. §9 lists
the four re-verdicts the run-ledger read caused.

### 2.2 By family

| family | MET | MET-DIFFERENTLY | MET-ENGINEERED | PARTIAL | MISSING | AT-RISK-INTEGRATION | WAIVED | N/A-RATIONALE | total |
|---|---|---|---|---|---|---|---|---|---|
| PR | 8 | 0 | 1 | 0 | 0 | 0 | 0 | 0 | 9 |
| E | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 2 |
| ST | 11 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 11 |
| A | 26 | 0 | 0 | 0 | 0 | 0 | 0 | 1 | 27 |
| AR | 12 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 13 |
| AG | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 2 |
| PO | 12 | 1 | 0 | 0 | 0 | 0 | 0 | 1 | 14 |
| C | 11 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 12 |
| D | 7 | 1 | 11 | 1 | 0 | 0 | 0 | 0 | 20 |
| B | 2 | 0 | 1 | 0 | 0 | 0 | 0 | 0 | 3 |
| UI | 3 | 1 | 2 | 0 | 0 | 0 | 0 | 0 | 6 |
| CL | 7 | 1 | 0 | 2 | 0 | 0 | 0 | 0 | 10 |
| CF | 2 | 0 | 0 | 1 | 0 | 0 | 0 | 0 | 3 |
| F | 7 | 1 | 0 | 0 | 0 | 0 | 0 | 1 | 9 |
| PL | 3 | 0 | 0 | 1 | 0 | 0 | 0 | 0 | 4 |
| TS | 6 | 0 | 1 | 0 | 0 | 0 | 1 | 0 | 8 |
| **all** | **121** | **7** | **16** | **5** | **0** | **0** | **1** | **3** | **153** |

The MET-ENGINEERED rows and their owed legs, every one an OPEN row in DEFERRALS.md that names the id:

| id | owed legs | what has not happened |
|---|---|---|
| REQ-PR-3 | D-CAP.1-2 (carries D-T10-1…7) | clicks into Ghostty, tmux, WezTerm, kitty, VS Code, Cursor, Warp |
| REQ-D-2 | D-CAP.1-2 (carries D-T8-3) | the `it2` path on iTerm2 ≥ 3.7 |
| REQ-D-4 | D-CAP.1-2 (carries D-T10-9) | attach through `claude-as <profile>` |
| REQ-B-3 | D-T8-3 | `it2 session focus` on iTerm2 ≥ 3.7 |
| REQ-D-3 | D-T10-1 | Ghostty ≥ 1.4 (deviation from 1.3: ADR-022) |
| REQ-D-13 | D-T10-2 | tmux |
| REQ-D-14 | D-T10-3 | WezTerm |
| REQ-D-15 | D-T10-4 | kitty |
| REQ-D-16 | D-T10-5; D-T10-6; D-T10-7 | VS Code, Cursor, Warp (Zed verified live) |
| REQ-D-6, D-7, D-18, D-19 | D-T9-4 | presence with a person at the pane, a locked screen |
| REQ-UI-4 | D-T11-2 | `watch` over a real SSH session |
| REQ-UI-6 | D-T11-1 | the plugin inside SwiftBar/xbar (deviation `--banner`: ADR-023) |
| REQ-TS-7 | D-T10-8; D-T10-9; D-CAP.1-2 | the rows above, plus a click after sleep/reboot |

### 2.3 REQ-PR-6 (daemon budget), re-measured here

`BECKON_BUDGET_DURATION=10m go test -count=1 -timeout 25m -v -run '^TestDaemonResourceBudget$' ./cmd/claude-beckon/`
(started 2026-12-10T19:20:06Z, ended 2026-12-10T19:30:07Z, load average ≈ 29–36): `REQ-PR-6: 30 sessions, 400 events over
10m0s: CPU 0.664% steady, 0.670% whole run (daemon 1.906s + children 2.113s), peak RSS 16.0 MB, 187 banner posts` —
`--- PASS` (600.54 s). Under the < 1 % CPU and < 50 MB RSS budget at fixture-verified (real binary, throwaway HOME,
shimmed children); REQ-PR-6 is MET.

## 3. Live state cited (BM-TAIL-04)

**CI of the stack.** `ci-boundary.sh --ledger docs/build/LEDGER.md --stack --no-wait`, read_at
`2026-12-10T19:19:51Z` (record sha256 `3271c4637c4c9b11a3a3f89935eab2c84d300780b860c473ac83794fc41f7932`):
`ci: not-applicable (chainTip: no open PR at chainTip stevenvitali/claude-beckon-t13-release)`, stack `[]`. No
chain PR was open (`gh pr list --state open` → `[]`). This ticket's own PR is read at closeout (run ledger `ci:`).

**Production probes** (read-only, `gh` as the operator's logged-in account; sha256 is of the JSON as read):

| probe | what | `date -u` | result | sha256 |
|---|---|---|---|---|
| P1 | `gh release view v1.0.0 --repo SteveVitali/claude-beckon --json tagName,name,publishedAt,isDraft,isPrerelease,targetCommitish,url,assets,body` | 2026-12-10T19:19:04Z | v1.0.0 published 2026-12-10T19:02:35Z, not a draft; assets: `checksums.txt` + darwin/linux × amd64/arm64 tarballs, no Windows zip; tag → `6d96121` | `fbfdd338c233e454f3abe8cdff4f16ecf03f80fba3c9963ca9f46bd92434e80a` |
| P2 | `gh api repos/SteveVitali/homebrew-tap/contents/Formula/claude-beckon.rb` | 2026-12-10T19:19:05Z | GoReleaser formula 1.0.0; `depends_on "terminal-notifier" if OS.mac?`; `service` runs `claude-beckon daemon run` with `name macos: "homebrew.mxcl.claude-beckon", linux: "homebrew.claude-beckon"`; sha256s equal P1's asset digests | `a03a604f55d319397da75f4a0af42052e300e797639516a4466a9799b9a018ec` (decoded formula `b2245fa9e68456173f33f7880b56153b91db6ef188271c3d8f6341bd17d29a4f`) |
| P3 | `gh run list --repo SteveVitali/claude-beckon --workflow smoke.yml --limit 3` | 2026-12-10T19:19:05Z | run 48623638920 (`workflow_dispatch`, head `6d96121`) completed `success` 2026-12-10T19:06:33Z | `8b13dc0cf294eed456e8902fbe3cd0a179c3df62a3b82048e66b013d7dd167db` |
| P4 | `gh api 'repos/SteveVitali/homebrew-tap/commits?path=Formula/claude-beckon.rb&per_page=3'` | 2026-12-10T19:19:13Z | one commit `0195a39` "claude-beckon v1.0.0" 2026-12-10T19:03:09Z | `043453ff08ceb06ab425478aed46ea2ee1725694900597f9b8531296f288c016` |
| P5 | `gh run list --repo SteveVitali/claude-beckon --branch main --workflow ci.yml --limit 2` | 2026-12-10T19:20:02Z | `f254f4f` run 48625761551 `success`; `6d96121` run 48607408957 `success` | `469f923711830ad594172e1e19e6ed7790c78a3e22147bd1cf8499d9d00e35ee` |
| P6 | `tools/privacy-check.sh --text` over P1's release body (58 lines, sha256 `26dcd42d…a234ba511`) and P2's decoded formula, with the operator's local denylist | 2026-12-10T19:19:43Z | exit 0 and exit 0: no denylisted string in the published release notes or formula | (as P1/P2) |

Nothing in production was changed.

## 4. Seam hunt

What a per-ticket lens cannot see: seams between tickets, fields or files with two owners, cross-cutting ids
"subsumed by" another row, and composed paths never run green end to end.

| # | seam | tickets | finding | routing |
|---|---|---|---|---|
| S1 | hook → spool → daemon → engine → policy → notifier → click → focus | T2, T4, T6, T7, T8 | Hook → daemon → policy → notifier runs composed in `TestIntegrationFakeClaudeThroughHookIntoDaemon`: the real hook binary and the real `daemon run`, in process. It passed 3 of 3 here, 2 of them under `-race`. Its notifier is an in-process fake, not the shim binary the spec names (REQ-TS-5). Notifier → click → focus was composed live at GATE-G1, by real banner presses. No automated run spans from the posted `-execute` argv to `focus` landing. Each side has its own test (`TestClickCommand`, `TestFocusBannerClick`). | CAP.3 (optional verification add: replay the shim-recorded `-execute` through `focus` against an osascript shim) |
| S2 | degraded mode → daemon catch-up | T9, T7, T12 | Each side is tested: `TestDegradedModeEndToEnd` (the real binary posts through a terminal-notifier shim) and `TestDaemonAdoptsDegradedBanner` (the daemon adopts a banner from a fake notifier's list). Nothing has run the real `-list` output of a degraded post into a real daemon start. On Linux, duplicates are by design (ADR-024 Consequences: no list in the protocol). | CAP.3 (composed test: hook-post via shim, the shim's `-list` returns it, `daemon run` adopts without re-posting) |
| S3 | config reload vs keys added by later tickets | T6 vs T4/T7/T8/T10 | T6's `reload` re-applies its own keys: `[notify]` and the poll intervals. `[notifier]` (T7/T12) and `sources.config_dirs` (T3/T4) are not reloaded; `[focus]` needs no reload because `focus` loads the config per click. → REQ-CF-3 PARTIAL. | CAP.3 fix |
| S4 | Linux `daemon status` printer vs T12's systemd data | T6 vs T12 | T12 taught `Service.Labels()` the systemd unit (`internal/daemon/service.go:135`). T6's printer still overwrites every Linux state with "launchd is macOS only" (`cmd/claude-beckon/daemon.go:217`). On Linux, `daemon status` never shows the unit's real state. → REQ-PL-2 PARTIAL. | CAP.3 fix |
| S5 | init/uninstall across T3/T6/T7/T11/T12 and Homebrew's service | T3, T6, T7, T11, T12, T13 | The round trips are green on darwin and linux (`TestInitUninstallRoundTrip*`), and so are the CI brew rehearsals (macOS init-after defers; Linux init-first leaves one daemon). Gap: on Linux with `brew services`, doctor warns "claude-beckon.service is not installed; run `claude-beckon init`" (`internal/daemon/systemd.go:188`). That advice creates the double service the README and the formula caveats forbid. → REQ-CL-8 PARTIAL. ADR-026 accepted that init cannot see the Linux brew unit; it did not cover doctor's advice. *Post-read (runs/T13.md E5):* in the Linux init-first case Homebrew's unit keeps restarting the refused daemon (exit 2, no `RestartPreventExitStatus=2`). | CAP.3 fix (recognise a running daemon outside init's unit); the restart loop: CAP.3 decides (e.g. a lock refusal under a service manager exits without a retry) or accepts it with the README's warning |
| S6 | dual-owned files in the state dir | T6, T8, T9 | Spec §3.2 names the daemon as the only writer of `events.log`. The degraded-mode child also appends to it (`daemon.AppendEvent`, `cmd/claude-beckon/degraded.go:115`), and both may rotate it. `focus.json` is focus's own file, which §3.2 does not list. Neither is `state.json`/`mutes.json`, so REQ-AR-2 holds; the rotation race is benign (append-only lines, a lost line at worst). | accept (note it in the D-CAP.1-1 spec text) |
| S7 | the build tail itself | decompose-spec vs OPEN FINDINGS | Six OPEN FINDINGS route spec corrections to "REC" (Ghostty 1.4, `focus --banner`, AppArmor, the Homebrew label, REQ-CL-10's list, REQ-CF-3). This build's tail is `minimal`, which has no REC row, so those amendments had no landing ticket. | D-CAP.1-1 (opened) |
| S8 | cross-cutting ids subsumed by adapter rows | T8, T10 vs REQ-PR-3/D-2/D-4/TS-7 | The owed live legs are carried by per-adapter rows (D-T8-3, D-T10-1…7, D-T10-9). Those rows name only the adapter ids, so REQ-PR-3, REQ-D-2, REQ-D-4 and REQ-TS-7 had no row naming their owed legs. | D-CAP.1-2 (opened) |
| S9 | `auto` main terminal (T8) vs T10's terminals | T8, T10 | `MainTerminal` counts only iTerm2/Terminal.app sessions (`internal/focus/focus.go:248`). `newTab` opens tabs only there (`internal/focus/attach.go:42`). Ghostty/WezTerm/kitty as `attach_terminal` activate the app. → REQ-D-17 PARTIAL. | defer: D-T10-10 (existing; GATE-ACCEPT) |
| S10 | load-sensitive tests | T2, T5, T12 | `TestHookGate` and `TestRunEndsByTheDeadline` (T2), `TestStatusLineGate` (T5), and the two cmd integration tests (T12) are load-sensitive. The OPEN FINDINGS record them; no fix landed. All passed here at load ≈ 36, the three cmd tests twice under `-race`. A red on a busy runner would block a release PR for no product reason. | CAP.3 (harden the tests, never the budgets) |
| S11 | privacy guard vs the release pipeline | T8b, T13 | ~~GoReleaser's changelog (`use: git`) pulls every commit subject since the start of the repo into v1.0.0's notes.~~ *Corrected post-read (runs/T13.md E6–E7):* the release ran with `--release-notes` (CHANGELOG's 1.0.0 section, privacy-checked before the publish), so the git changelog config was not used. `RELEASING.md`'s `privacy-check --text` step is manual. P6 found the published notes and formula clean. No CI job checks release notes, and a future release run without `--release-notes` would fall back to every commit subject. | accept (manual checklist step; P6 evidence) |
| S12 | the spec's REQ-CL-7 step 6 vs `notify --test` | T7, T12 | One test banner, aimed at the terminal running `init`. The other terminals hosting live sessions get no pre-flight. → REQ-CL-7 PARTIAL. | accept as deviation (GATE-ACCEPT; CAP.3 writes the ADR) |
| S13 | docs drift across tickets | T9, T10, T13 | `docs/CAPABILITIES.md` §15.2 "Screen-lock detection" still points at D-T9-2 (WONTFIX, superseded by D-T9-4); its Linux section names D-T12-1 (superseded by D-T12-3). | DOC row |

## 5. Top gaps and routing

| # | id | verdict | gap | routing |
|---|---|---|---|---|
| 1 | REQ-PL-2 | PARTIAL | Linux `daemon status` prints "launchd is macOS only" for the systemd unit (S4); the GNOME check is owed (D-T12-3) | **CAP.3 fix** (printer); GNOME leg: GATE-ACCEPT |
| 2 | REQ-CL-8 | PARTIAL | Linux + `brew services`: doctor tells the user to run `init` (S5) | **CAP.3 fix** |
| 3 | REQ-CF-3 | PARTIAL | live reload covers `[notify]` and the poll intervals only (S3) | **CAP.3 fix**; if CAP.3 judges swapping the delivery adapter live unsafe: accept that part with an ADR and the D-CAP.1-1 amendment |
| 4 | REQ-D-17 | PARTIAL | no attach tab in Ghostty/WezTerm/kitty; `auto` counts only iTerm2/Terminal (S9) | **defer**: D-T10-10 (existing), GATE-ACCEPT decides |
| 5 | REQ-CL-7 | PARTIAL | step 6 pre-flights one terminal, not each hosting live sessions (S12) | **accept as deviation** at GATE-ACCEPT (ADR by CAP.3); doctor's per-terminal automation rows are the compensating control |
| 6 | REQ-C-10, REQ-CL-10, REQ-F-9; REQ-AR-2, REQ-UI-2, REQ-PO-8, REQ-D-9 | MET-DIFFERENTLY | AppArmor-confined notify-send (ADR-024); README's superset list (ADR-026 §7); pinned Homebrew label, Linux unit unseen (ADR-026); `notify --test` posts directly (ADR-017); `status --json` envelope (ADR-012); storm guard counts sessions (ADR-021); attach reuse by the process table (ADR-018) | **accept** at GATE-ACCEPT list (a); spec text via D-CAP.1-1 for the first three |
| 7 | REQ-D-3, REQ-UI-6, REQ-D-4 | MET-ENGINEERED | deviations in kind recorded in ADR-022 (Ghostty 1.4), ADR-023 (`--banner`), ADR-018 (Terminal.app window) behind owed live legs | GATE-ACCEPT (legs) + D-CAP.1-1 (spec text) |
| 8 | 16 MET-ENGINEERED rows | MET-ENGINEERED | live/human legs (table in §2.2) | GATE-ACCEPT list (b): owner operator, trigger GATE-ACCEPT |
| 9 | REQ-TS-1 | WAIVED(ADR-025) | §15.1 #10 interactive usage-limit fixture | waived; revisit trigger in ADR-025; GATE-ACCEPT list (c) records it |
| 10 | REQ-TS-4, REQ-TS-5, REQ-UI-5, REQ-A-23, REQ-A-24 | MET | load-sensitive tests (S10) | **CAP.3** test hardening (budgets unchanged) |
| 11 | REQ-AR-10 / S2, REQ-TS-5 / S1 | MET | composed paths covered side by side, not end to end | **CAP.3** verification adds |

## 6. Cross-cutting invariants (manifest § Cross-cutting invariants) re-checked

| # | invariant | verdict | evidence |
|---|---|---|---|
| 1 | the hook never harms a session | holds | REQ-A-2, A-23, A-24, CL-2 MET; CI hook gate green on main (P5); test load-sensitivity S10 |
| 2 | single writer | holds | REQ-AR-2, AR-11 MET; `events.log` second writer noted (S6), not a state file |
| 3 | injection safety | holds | REQ-AR-12 MET (`TestRunPassesDataOnlyAsArgv`, `TestArgsCarrySessionTextIntact`, click charset `ValidKey`) |
| 4 | settings.json safety | holds | REQ-A-8, A-9, F-2 MET |
| 5 | no network at runtime | holds | REQ-F-4, E-2, PR-7 MET (`TestNoNetworkAccess`, run by name in CI) |
| 6 | tolerant parsing; titles never a state source | holds | REQ-ST-6, A-26 MET |
| 7 | absolute paths; AppleScript timeouts | holds | REQ-C-7, D-12 MET |
| 8 | every installed artifact has uninstall + doctor | holds with one gap | round trips green; Linux `brew services` doctor advice (S5, REQ-CL-8) |
| 9 | no secrets in state, logs, fixtures, build memory | holds | REQ-AR-4 MET; gitleaks over full history in CI; P6 clean |
| 10 | reserved strings = Appendix D; reserved ids unimplemented | holds with a recorded exception | reserved ids absent from code; `homebrew.claude-beckon` (Linux brew unit) appears in the formula/README though not in Appendix D (ADR-026) → D-CAP.1-1 |

## 7. Independence

The verdicts of `COVERAGE_MATRIX.csv`, this document's §1–§6 and the D-CAP.1 rows were committed before any
`docs/build/runs/*`, `docs/build/pr/*` or `BUILD_INDEX.md` narrative was read:

- **Matrix commit:** `cf4dda480f005de57da1737ba8cffebd4856ba0b`, the first commit on
  `stevenvitali/claude-beckon-cap1`. Committer time 2026-12-10T19:30:29Z; pushed 19:30:34Z (`git ls-remote`).
- **That commit's matrix** has sha256 `57e3e5be332b7b41298f22974d5a21b82d9d27d8fbcd11318f2f1fcec7324147`.
- **First run-ledger read:** `ls docs/build/runs docs/build/pr` and `BUILD_INDEX.md`, at 2026-12-10T19:30:38Z
  (`date -u`).

Changes made after the read are only in §9, the §2 roll-ups recomputed from them, rows 6 of §5, and the S5/S11
cells of §4. Each is marked there; `git diff cf4dda4 -- docs/build/` shows them all.

## 8. Deferrals opened

- **D-CAP.1-1 (P)**: the spec amendments owed for shipped behaviour (S7). Owner: the operator (approver).
  Trigger: GATE-ACCEPT. CAP.3 drafts.
- **D-CAP.1-2 (H)**: the composed live legs of REQ-PR-3, REQ-D-2, REQ-D-4 and REQ-TS-7, carried by D-T8-3,
  D-T10-1…7 and D-T10-9 (S8). Owner: the operator. Trigger: GATE-ACCEPT.

None closed (CAP.1 closes nothing; CAP.3 owns closure).

## 9. Cross-check against the run ledgers (after the matrix commit)

Read after `cf4dda4`: `BUILD_INDEX.md`, and in `docs/build/runs/*.md` each ledger's gap table, its "Deviations"
lines, and the evidence entries for the leads above (T5, T6, T7, T8, T9, T13 in part). Findings:

1. **Confirmed.** These hold as recorded:
   - CF-3 (S3): T6's gap table marks its reload "met" at engineered, before later tickets added keys. That is the
     per-ticket lens the seam hunt is for.
   - PL-2's `daemon status` text (S4) and CL-8's Linux brew-unit advice (S5): T13 E4/E5 saw both in CI and left
     them as OPEN FINDINGS.
   - S2: T9 E2 ran degraded mode live, with no daemon, and posted twice. No returning daemon adopted those
     banners, so the adoption leg has still never run composed.
   - No per-ticket gap table records a partial or missed row. All five PARTIALs here are cross-ticket or late.
2. **Re-verdicted.** Four rows went MET → MET-DIFFERENTLY. Each deviation is recorded in an ADR that names the id,
   and each run ledger called it a deviation. CAP.1's pre-read pass took the ADRs' `Requirement ids` headers as
   coverage and missed these Decision-level deviations:
   - REQ-AR-2 (ADR-017, runs/T7.md): `notify --test` posts directly.
   - REQ-UI-2 (ADR-012, runs/T5.md): the `--json` envelope `{schema, source, sessions}`.
   - REQ-PO-8 (ADR-021, runs/T9.md): a session's replacing banners count once.
   - REQ-D-9 (ADR-018, runs/T8.md): attach reuse by the process table, not the registry's watched flag.

   An ADR-wide sweep for deviation wording (`deviat|literal reading|MET-DIFF|instead of`) found no others. Both
   sums are unchanged (128 satisfied, 144 engineering closed). The four go to the GATE-ACCEPT list (a).
3. **Annotated, verdict unchanged.**
   - REQ-D-18 reads HID idle and the lock through `ioreg` (the spec's fallback), not IOKit (ADR-001, ADR-021). It
     stays MET-ENGINEERED (D-T9-4).
   - S11's premise about the release notes was wrong (corrected in §4). S5 gains the Linux restart-loop
     observation.
4. **Not changed by the read:** the five PARTIALs, the 16 MET-ENGINEERED rows, the WAIVED row, D-CAP.1-1 and
   D-CAP.1-2.


# CAP.1 — Capstone gap analysis: coverage matrix and seam hunt

## Summary
An independent whole-build judgement of claude-beckon v1.0 against `docs/claude-beckon-spec.md` v1.0. Every one of
the spec's 153 requirement ids has one BM-VERDICT-01 verdict, judged from the composed final tree (chain tip
`1e2882f`, merged into `main` as `f254f4f`). A seam hunt looks for what no per-ticket gap analysis can see. Every
gap is routed to fix in CAP.3, accept as a deviation at GATE-ACCEPT, or defer with a DEFERRALS row. Nothing is
fixed here; CAP.3 does that.

**Independence.** The verdicts were committed (`cf4dda4`, 2026-12-10T19:30:29Z, pushed 19:30:34Z) before any
`docs/build/runs/*`, `pr/*` or `BUILD_INDEX.md` narrative was read. The first such read was at
2026-12-10T19:30:38Z. The read then caused four MET → MET-DIFFERENTLY re-verdicts, each recorded in
`CAPSTONE_GAP_ANALYSIS.md` §9. `git diff cf4dda4 -- docs/build/` shows every post-read change.

## What changed
- `docs/build/COVERAGE_MATRIX.csv` (new): one row per id, with exactly the ticket's columns, `path:line` and test
  evidence, owed legs, and BM-STATUS-01 layers.
- `docs/build/CAPSTONE_GAP_ANALYSIS.md` (new) has these sections:
  - method and commands;
  - roll-ups by verdict and by family, with the two sums;
  - the live-state citations;
  - the seam hunt (S1–S13);
  - top gaps with routing;
  - the cross-cutting invariants re-checked;
  - the independence record;
  - the post-read cross-check.
- `docs/tickets/DEFERRALS.md`: two rows appended, D-CAP.1-1 and D-CAP.1-2.
- `docs/build/runs/CAP.1.md`, this file; at close, the LEDGER, BUILD_INDEX and trace.

## Roll-up (150 active ids + 3 reserved)
| MET | MET-DIFFERENTLY | MET-ENGINEERED | PARTIAL | MISSING | AT-RISK-INTEGRATION | WAIVED | N/A-RATIONALE |
|---|---|---|---|---|---|---|---|
| 121 | 7 | 16 | 5 | 0 | 0 | 1 | 3 |

- *engineering closed* = MET + MET-DIFFERENTLY + MET-ENGINEERED = **144 / 150**
- *requirement satisfied* = MET + MET-DIFFERENTLY = **128 / 150**

MET-ENGINEERED is never counted as MET. The highest layer reached is **public** (v1.0.0, the tap formula, the
smoke install).

## Top gaps and routing
| id | verdict | gap | routing |
|---|---|---|---|
| REQ-PL-2 | PARTIAL | Linux `daemon status` prints "launchd is macOS only" for the systemd unit (`cmd/claude-beckon/daemon.go:217`); GNOME check owed (D-T12-3) | CAP.3 fix; GNOME: GATE-ACCEPT |
| REQ-CL-8 | PARTIAL | Linux + `brew services`: doctor advises `run claude-beckon init` (`internal/daemon/systemd.go:188`) — the double service the README forbids | CAP.3 fix |
| REQ-CF-3 | PARTIAL | live reload re-applies `[notify]` + poll intervals only (`internal/daemon/daemon.go:453`); `[notifier]`, `sources.config_dirs` need a restart | CAP.3 fix (else accept + ADR) |
| REQ-D-17 | PARTIAL | no attach tab in Ghostty/WezTerm/kitty; `auto` counts only iTerm2/Terminal.app | defer: D-T10-10 → GATE-ACCEPT |
| REQ-CL-7 | PARTIAL | init step 6 pre-flights only the terminal running `init` | accept as deviation (GATE-ACCEPT; CAP.3 writes the ADR) |
| 7 ids | MET-DIFFERENTLY | C-10 (ADR-024), CL-10 + F-9 (ADR-026), AR-2 (ADR-017), UI-2 (ADR-012), PO-8 (ADR-021), D-9 (ADR-018) | GATE-ACCEPT list (a); spec text via D-CAP.1-1 |
| 16 ids | MET-ENGINEERED | live/human legs: presence, uninstalled terminals, it2, SwiftBar, SSH, sleep/reboot click, claude-as attach | GATE-ACCEPT list (b) |
| REQ-TS-1 | WAIVED(ADR-025) | §15.1 #10 interactive usage-limit fixture | waived; revisit trigger in ADR-025 |
| REQ-TS-4/TS-5/UI-5/A-23/A-24 | MET | load-sensitive tests (OPEN FINDINGS) | CAP.3 test hardening, budgets unchanged |

## Seam hunt (headline)
- **S2, degraded → daemon catch-up.** Each side is tested, but nothing has run the real terminal-notifier `-list`
  of a degraded post into a returning daemon, either in tests or live. → CAP.3 composed test.
- **S3, config reload.** T6's reload never learned the later tickets' keys. → REQ-CF-3, CAP.3.
- **S4, Linux `daemon status`.** T12 taught `Labels()` systemd; T6's printer still says launchd. → REQ-PL-2, CAP.3.
- **S5, Linux + Homebrew.** Doctor's advice is wrong there, and in the init-first case Homebrew's unit keeps
  restarting the refused daemon. → CAP.3.
- **S7, no REC row.** Six OPEN FINDINGS route spec corrections to "REC", which the `minimal` tail does not have.
  → D-CAP.1-1.
- **S8, cross-cutting ids.** REQ-PR-3, D-2, D-4 and TS-7 had no D-row naming their owed live legs. → D-CAP.1-2.

## Verification
- `go test -count=1 ./...`: 22 packages ok (load ≈ 36).
- `go test -race -count=2` of `TestStatusLineGate`, `TestIntegrationFakeClaudeThroughHookIntoDaemon` and
  `TestDaemonProcessKillAndRestart`: ok.
- `BECKON_BUDGET_DURATION=10m TestDaemonResourceBudget`: CPU 0.664 %, peak RSS 16.0 MB, PASS (REQ-PR-6).
- A deterministic matrix checker (one row per id, vocabulary, evidence anchors exist, MET-DIFFERENTLY ADRs name
  the id, owed legs are OPEN rows naming the id, no MET on an open row, achieved ≥ required, WAIVED ADR quotes the
  operator): OK. Two mutations of the matrix were both caught.
- `check-build-memory.sh .` and `--staged`: no violations. `tools/privacy-check.sh --staged`: clean.

## Live state cited (BM-TAIL-04)
- `ci-boundary.sh --ledger docs/build/LEDGER.md --stack --no-wait`, read_at 2026-12-10T19:19:51Z: `ci:
  not-applicable (chainTip: no open PR …)`, stack `[]`.
- Production probes, all read-only (`date -u`, sha256 in `CAPSTONE_GAP_ANALYSIS.md` §3):
  - P1, the v1.0.0 release: 4 tarballs + checksums, no Windows zip.
  - P2, the tap formula: terminal-notifier on mac, the service with the pinned `name`.
  - P3, smoke run 48623638920: success.
  - P4, the tap commit `0195a39`.
  - P5, main CI on `f254f4f`: success.
  - P6, a privacy check of the release notes and the formula: clean.
- Production touched: none.

## Requirement ids
CAP.1 implements no requirement. It judges all 153 ids `REQ-[A-Z]+-[0-9]+` of spec v1.0; see the matrix.

## Acceptance criteria → evidence
| AC | layer | status | evidence |
|---|---|---|---|
| every id has exactly one row with a verdict | engineered | met | matrix checker: 153 rows = 153 spec ids |
| MET / MET-DIFFERENTLY cite path:line / test / ADR | engineered | met | checker: every anchor exists |
| MET-DIFFERENTLY names an existing ADR naming the id | engineered | met | checker: ADR-012/017/018/021/024/026 Accepted and name their ids |
| MET-ENGINEERED owed_legs = OPEN/PARTIAL D-rows naming the id | engineered | met | checker; D-CAP.1-2 added for PR-3/D-2/D-4/TS-7 |
| no MET on an open D-row; achieved ≥ required | engineered | met | checker |
| WAIVED names an accepted ADR quoting the operator with a revisit trigger | engineered | met | ADR-025 ("Waive it (Recommended)", `## Revisit trigger`) |
| verdicts recorded before any run ledger was read | engineered | met | `cf4dda4` 19:30:29Z < first read 19:30:38Z (§7) |
| live-read citations | live-executed (read-only) | met | §3: CI stack read + probes P1–P6, all within the hour of the commit |
| universal phase-gate AC | engineered | met | see the run ledger's gap table; CI read at close |

🤖 Generated with [Claude Code](https://claude.com/claude-code)

# claude-beckon manifest — the ticket chain

> **Committed contract record.** These ticket docs are a derived build artifact; they *cite*
> the spec and its requirement ids, they do not copy the design. This chain table is
> authoritative if it and a filename ever disagree.
> **Cite, don't copy — the spec amendment protocol.** To change a requirement: amend the
> source spec; bump its version / delta; ids are append-only; add a `## Spec amendments
> applied` line with before/after (or a pointer) and the approver; write an ADR when a design
> decision changes; then update the affected tickets' Load/AC lines.
> **Deferrals companion.** Acceptance criteria/deliverables a ticket cannot finish at
> implementation time are tracked in `DEFERRALS.md` in this directory — read it first every run.

companions: DEFERRALS.md, _TEMPLATE.md
req_id_pattern: REQ-[A-Z]+-[0-9]+

## How to build
Stacked-PR chain. Rules: (1) go in table order; (2) between tickets, stay on the previous
ticket's branch so PRs stack; (3) STOP at every GATE row until the operator reads it out —
never guessed past; (4) HUMAN rows are scheduled operator work (owner + date or trigger) —
start them when the table reaches them and never let a code ticket silently block on one. Run
line, per row: `implement-spec spec=docs/tickets/<file> <per-ticket flags>` (each contract's
`Run:` header gives the exact line). `orchestrate-build` drives this from `docs/build/LEDGER.md`;
a human can drive it by hand from this table alone.

## Human prerequisites
- **HUMAN-H1 — release prerequisites** (`14_HUMAN-H1__release-prerequisites.md`): owner operator (Steve Vitali);
  scheduled at trigger "T12 done"; blocks T13; withholds public release, tap formula, public repo.

## The chain

### Round 1 — 2026-12-09 · build claude-beckon v1.0 from spec v1.0 (MVP gate after T8)

| # | file | phase | kind | scope | gate |
|---|---|---|---|---|---|
| 1 | `01_T1__scaffold-config-agent-seam.md` | M1 | ticket | Scaffold, configuration and the agent-adapter seam | — |
| 2 | `02_T2__hook-and-spool.md` | M1 | ticket | The hook hot path, the spool and the trace-capture tool | — |
| 3 | `03_T3__init-uninstall-hooks.md` | M1 | ticket | Config-dir discovery and installing/removing beckon's hooks | — |
| 4 | `04_T4__state-engine.md` | M2 | ticket | Session state engine, registry and agents reconciliation, state.json | — |
| 5 | `05_T5__status-cli.md` | M2 | ticket | `status`, `--json`, `--all`, `--line`, `--ascii` | — |
| 6 | `06_T6__daemon-and-policy-core.md` | M3 | ticket | Daemon, command channel, service install and the policy core | — |
| 7 | `07_T7__terminal-notifier-and-doctor.md` | M3 | ticket | terminal-notifier delivery, notifier bootstrap, `notify --test` and `doctor` | — |
| 8 | `08_T8__focus-iterm2-terminal-attach.md` | M3 | ticket | `focus`: iTerm2, Terminal.app, background attach, and the AppleScript runner | — |
| 8a | `08a_T8a__procstart-liveness-fix.md` | M3 | ticket | Inserted (GATE-G1 finding): procStart reading + liveness-guarded start adoption; no false "Exited unexpectedly" for a live session | — |
| 9 | `09_GATE-G1__mvp-dogfood.md` | M3 | gate | MVP dogfood gate (REQ-PR-8) | STOP |
| 9a | `09a_T8b__public-repo-scrub.md` | M4 | ticket | Inserted (operator decision, public repo): forward scrub of the operator's private text from the tree + privacy guard (private denylist hooks, gitleaks in CI); no history rewrite | — |
| 10 | `10_T9__policy-presence-degraded.md` | M4 | ticket | Full notification policy, presence and seen, degraded mode, sleep/wake | — |
| 11 | `11_T10__terminal-adapters-breadth.md` | M4 | ticket | Ghostty, tmux, WezTerm, kitty and editor focus adapters; the capability matrix | — |
| 12 | `12_T11__watch-and-menubar.md` | M5 | ticket | `watch` TUI and the SwiftBar/xbar menubar plugin | — |
| 13 | `13_T12__linux-tier2.md` | M6 | ticket | Linux tier-2: D-Bus notifier, notify-send fallback, systemd unit | — |
| 14 | `14_HUMAN-H1__release-prerequisites.md` | M7 | human | Release prerequisites (tap token, visibility, tag authorisation) | — |
| 15 | `15_T13__release.md` | M7 | ticket | Release: GoReleaser, tap formula, install.sh, README, SKILL.md | — |
| 16 | `16_CAP.1__capstone-gap-analysis.md` | capstone | capstone | Capstone gap analysis (coverage matrix, seam hunt) | — |
| 17 | `17_CAP.3__capstone-closure.md` | capstone | capstone | Capstone closure + list for signature | — |
| 18 | `18_GATE-ACCEPT__sign-accepted-deviations.md` | capstone | gate | Operator signs accepted deviations | STOP |
| 19 | `19_DOC__docs-refresh.md` | docs | docs | Docs refresh (refresh-repo-docs, then agent-docs) | — |

### Round 2 — 2026-12-15 · Codex and Devin support (spec v1.2, A-10)

| # | file | phase | kind | scope | gate |
|---|---|---|---|---|---|
| 20 | `20_AG.1__agent-neutral-plumbing.md` | M8 | ticket | Shared hook file editor, `hook --agent`, agent-process identity, process-table background work and inferred subagents in the engine, the Devin guard on Claude Code's hook, `sources.agents`, agent titles | — |
| 21 | `21_AG.2__codex-adapter.md` | M8 | ticket | The `codex` adapter: parse, install/uninstall/inspect `hooks.json`, doctor (trust), golden traces | — |
| 22 | `22_AG.3__devin-adapter.md` | M8 | ticket | The `devin` adapter: parse, install into `config.json`, doctor, golden traces; README/CAPABILITIES/CHANGELOG; live sandbox check | — |

## Milestone gates
- **GATE-G1 — MVP dogfood** (after T8, before T9). Criterion quoted verbatim in `09_GATE-G1__mvp-dogfood.md`
  from spec §16 REQ-PR-8 and the M3 exit criterion; its thresholds are pre-registered there.
- **GATE-ACCEPT** (after CAP.3): the operator signs the accepted-deviations list (tail template).

## Phase gates & ownership notes
- M1–M3 (T1–T8) form the MVP; nothing from M4+ starts before GATE-G1 is dispositioned (REQ-PR-8).
- Shared decisions and their owners: package layout + dependency policy (T1); spool event schema (T2);
  `internal/proc` API: pid, start time, tty, ancestry (T2); init/uninstall/doctor step framework (T3); state
  vocabulary + `state.json` schema (T4); timer/clock abstraction, policy engine structure, command-file schema,
  notifier interface, banner key + click-command schema (T6); AppleScript runner + injection-safety helper (T8);
  presence-input interface (T9).
  A later ticket that needs to change one writes an ADR.
- Live checks run on the operator's machine (macOS 14.4, iTerm2 3.6.5, Claude Code 2.1.33x–2.1.34x, claude-as
  profiles under `~/.claude-episteme*`); T7, T8, T9, T10, T11 carry live ACs, so they're operator-gated.
- The Linux manual GNOME check (T12) and the release (T13) may close via DEFERRALS rows owned by the operator.

## Cross-cutting invariants
1. **The hook never harms a session:** synchronous exec form, 50 ms internal deadline, exit 0, no output, no tty
   (REQ-A-2, A-23, CL-2), and p99 ≤ 10 ms of in-process work (REQ-A-24).
2. **Single writer:** only the daemon writes `state.json` / `mutes.json` or posts banners, except degraded mode
   (REQ-AR-10) and `focus` removing its own banner; everything else uses the command channel (REQ-AR-2, AR-11).
3. **Injection safety:** no session-derived text in shell or AppleScript source; argv only; click commands carry
   only the quoted binary path and the banner key (REQ-AR-12).
4. **settings.json safety:** resolve symlinks, de-duplicate, atomic replace, back up once, touch only beckon's
   handlers (REQ-A-8, A-9, F-2).
5. **No network at runtime;** the deps test enforces it (REQ-E-2, F-4, PR-7).
6. **Tolerant parsing** of every Claude Code surface; degrade, never crash (REQ-ST-6). Title glyphs are never a
   state source (REQ-A-26).
7. **Absolute paths** for every executable in click and focus paths (REQ-C-7); every AppleScript call has a
   timeout (REQ-D-12).
8. **Every installed artifact has an uninstall step and a doctor check** in the same ticket that installs it
   (REQ-CL-7, CL-8, CL-9 framework from T3).
9. **No secrets anywhere in state, logs, fixtures or build memory** (REQ-AR-4); env capture is allowlist-only.
10. **Reserved strings are exactly spec Appendix D**; reserved requirement ids (REQ-A-7, REQ-F-7, REQ-PO-11) are
    never implemented or stamped.

## Operating rules (binding on every ticket)
- **Clock (BM-CLOCK-01).** Every date written is `date -u` at that moment (or the git/GitHub time of the event, source named); never later than the commit that records it.
- **CI (BM-CI-01).** PR checks are read at every ticket boundary and recorded; red, pending or unreadable → `blockedOn`; nothing stacks on red; a local-only result is "locally-green".
- **Status layers (BM-STATUS-01).** Every status names its layer (engineered · fixture-verified · staging-verified · live-executed · public · human-completed); MET only at the requirement's own layer.
- **Gate records (BM-GATE-05…09).** Operator words verbatim with `date -u` + channel; tentative words get a yes/no confirmation; no proxy signatures; agent-drafted text labelled and hash-confirmed; pre-authorizations list item ids, `expires:`, `voided-by:`.
- **Production (BM-PROD-01).** No production mutation outside a ticket whose `Production mutations:` header names it (scripted path, pre-state capture, rollback).
- **Tests (BM-TEST-01).** Tests assert invariants, never the current value of a living record; a failing pin is converted or deleted in its own commit, never relaxed.
- **Harness (BM-HARNESS-01).** Harness + model id in CURRENT STATE `harness:` and every run-ledger header; commits trailered; a switch only at a ticket boundary, on the operator's words, recorded.
- **Records (BM-HIST-01).** Protected records only gain lines, at their ends (`check-build-memory.sh --staged` before the closeout commit); corrections are new dated entries.
- **Reporting (BM-DIGEST-01).** Progress lines name the layer reached; an operator digest at every pause and at the project's cadence; stop and ask rather than proceed on red CI, a date not from the clock, tentative words or a harness change.
- **Project rule — never touch the operator's live Claude Code config for development.** Tests use a throwaway HOME; live checks use sandbox sessions (`claude --settings <file>`, cwd under `/private/tmp`, `CLAUDE_CONFIG_DIR` of the operator's choosing). Never edit `~/.claude*/settings.json`, never `kill` a session you didn't start.
- **Project rule — consent before visible or installing actions** on the operator's machine (opening windows/tabs, posting banners, `brew install`, granting permissions): announce first, and ask when not already authorised in the ledger.
- **Project rule — spec first.** A behaviour change goes through the spec amendment protocol (banner above), never straight into code.
- **Project rule — privacy (public repo).** Never commit the operator's real session titles, other-work prompts, private project names, personal activity, screenshots of the operator's screen or any secret; use the placeholders (`operator-session-A`, `other-project-A`, `other-work-prompt-A`, `(another app)`). The hooks run `tools/privacy-check.sh`, and a worker runs `tools/privacy-check.sh --staged` before every commit (ADR-020; AGENTS.md § Privacy).

## Out of scope
- Spec §1.3 non-goals: answering prompts or approving permissions from a notification; remote/SSH sessions;
  Windows adapters (build only); LLM-written banner text; in-tab status writing; the `terminal-osc` channel;
  replacing Claude Code's UI; managing or killing sessions.
- Quiet hours (REQ-PO-11 withdrawn, Q-19).
- Publishing to Scoop/winget; a notarized app; a native menubar app (SwiftBar/xbar plugin only).

## Requirement-ID → ticket index
Every active id maps to exactly one ticket; reserved ids (REQ-A-7, REQ-F-7, REQ-PO-11) map to none.

| id | ticket |
|---|---|
| REQ-PR-1 | T7 |
| REQ-PR-2 | T7 |
| REQ-PR-3 | T8 |
| REQ-PR-4 | T5 |
| REQ-PR-5 | T9 |
| REQ-PR-6 | T9 |
| REQ-PR-7 | T1 |
| REQ-PR-8 | T8 |
| REQ-PR-9 | T13 |
| REQ-E-1 | T13 |
| REQ-E-2 | T1 |
| REQ-ST-1 | T4 |
| REQ-ST-2 | T4 |
| REQ-ST-3 | T4 |
| REQ-ST-4 | T4 |
| REQ-ST-5 | T4 |
| REQ-ST-6 | T4 |
| REQ-ST-7 | T4 |
| REQ-ST-8 | T4 |
| REQ-ST-9 | T4 |
| REQ-ST-10 | T4 |
| REQ-ST-11 | T4 |
| REQ-A-1 | T4 |
| REQ-A-2 | T2 |
| REQ-A-3 | T4 |
| REQ-A-4 | T4 |
| REQ-A-5 | T4 |
| REQ-A-6 | T2 |
| REQ-A-8 | T3 |
| REQ-A-9 | T3 |
| REQ-A-10 | T4 |
| REQ-A-11 | T4 |
| REQ-A-12 | T4 |
| REQ-A-13 | T4 |
| REQ-A-14 | T4 |
| REQ-A-15 | T4 |
| REQ-A-16 | T4 |
| REQ-A-17 | T4 |
| REQ-A-18 | T4 |
| REQ-A-19 | T4 |
| REQ-A-20 | T4 |
| REQ-A-21 | T4 |
| REQ-A-22 | T4 |
| REQ-A-23 | T2 |
| REQ-A-24 | T2 |
| REQ-A-25 | T2 |
| REQ-A-26 | T4 |
| REQ-A-27 | T4 |
| REQ-B-1 | T5 |
| REQ-B-2 | T7 |
| REQ-B-3 | T8 |
| REQ-AR-1 | T1 |
| REQ-AR-2 | T6 |
| REQ-AR-3 | T4 |
| REQ-AR-4 | T2 |
| REQ-AR-5 | T6 |
| REQ-AR-6 | T4 |
| REQ-AR-7 | T6 |
| REQ-AR-8 | T9 |
| REQ-AR-9 | T6 |
| REQ-AR-10 | T9 |
| REQ-AR-11 | T6 |
| REQ-AR-12 | T8 |
| REQ-AR-13 | T4 |
| REQ-AG-1 | T1 |
| REQ-AG-2 | T1 |
| REQ-AG-3 | AG.2 |
| REQ-AG-4 | AG.3 |
| REQ-AG-5 | AG.1 |
| REQ-AG-6 | AG.1 |
| REQ-AG-7 | AG.1 |
| REQ-PO-1 | T6 |
| REQ-PO-2 | T6 |
| REQ-PO-3 | T9 |
| REQ-PO-4 | T9 |
| REQ-PO-5 | T6 |
| REQ-PO-6 | T6 |
| REQ-PO-7 | T6 |
| REQ-PO-8 | T9 |
| REQ-PO-9 | T9 |
| REQ-PO-10 | T9 |
| REQ-PO-12 | T9 |
| REQ-PO-13 | T6 |
| REQ-PO-14 | T6 |
| REQ-C-1 | T6 |
| REQ-C-2 | T6 |
| REQ-C-3 | T7 |
| REQ-C-4 | T7 |
| REQ-C-5 | T7 |
| REQ-C-6 | T7 |
| REQ-C-7 | T7 |
| REQ-C-8 | T7 |
| REQ-C-9 | T12 |
| REQ-C-10 | T12 |
| REQ-C-11 | T7 |
| REQ-C-12 | T7 |
| REQ-D-1 | T8 |
| REQ-D-2 | T8 |
| REQ-D-3 | T10 |
| REQ-D-4 | T8 |
| REQ-D-5 | T8 |
| REQ-D-6 | T9 |
| REQ-D-7 | T9 |
| REQ-D-8 | T2 |
| REQ-D-9 | T8 |
| REQ-D-10 | T6 |
| REQ-D-11 | T8 |
| REQ-D-12 | T8 |
| REQ-D-13 | T10 |
| REQ-D-14 | T10 |
| REQ-D-15 | T10 |
| REQ-D-16 | T10 |
| REQ-D-17 | T8 |
| REQ-D-18 | T9 |
| REQ-D-19 | T9 |
| REQ-D-20 | T9 |
| REQ-UI-1 | T5 |
| REQ-UI-2 | T5 |
| REQ-UI-3 | T5 |
| REQ-UI-4 | T11 |
| REQ-UI-5 | T5 |
| REQ-UI-6 | T11 |
| REQ-CL-1 | T3 |
| REQ-CL-2 | T2 |
| REQ-CL-3 | T2 |
| REQ-CL-4 | T8 |
| REQ-CL-5 | T1 |
| REQ-CL-6 | T1 |
| REQ-CL-7 | T12 |
| REQ-CL-8 | T7 |
| REQ-CL-9 | T12 |
| REQ-CL-10 | T13 |
| REQ-CF-1 | T1 |
| REQ-CF-2 | T1 |
| REQ-CF-3 | T6 |
| REQ-F-1 | T13 |
| REQ-F-2 | T3 |
| REQ-F-3 | T3 |
| REQ-F-4 | T1 |
| REQ-F-5 | T13 |
| REQ-F-6 | T13 |
| REQ-F-8 | T7 |
| REQ-F-9 | T6 |
| REQ-PL-1 | T13 |
| REQ-PL-2 | T12 |
| REQ-PL-3 | T1 |
| REQ-PL-4 | T13 |
| REQ-TS-1 | T4 |
| REQ-TS-2 | T9 |
| REQ-TS-3 | T7 |
| REQ-TS-4 | T2 |
| REQ-TS-5 | T6 |
| REQ-TS-6 | T2 |
| REQ-TS-7 | T10 |
| REQ-TS-8 | T13 |

## Spec amendments applied
(none yet)
- 2026-12-10 · A-1 · §7 table (REQ-D-3), §15.2 · Ghostty "version-gated (≥ 1.3)" / "Ghostty 1.3 focus" → "≥ 1.4: terminals expose their tty from 1.4.0" / "Ghostty 1.4 focus" · ADR-022 §3; text: `docs/build/CAPSTONE_CLOSURE.md` §4 · spec v1.1 · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z "Approve A-1…A-8"
- 2026-12-10 · A-2 · §8.4 REQ-UI-6, §3.1 diagram · menubar item / click `focus --key <key>` → `focus --banner <banner key>` (the CLI keeps `--key`, REQ-CL-4) · ADR-023 §6; text: `docs/build/CAPSTONE_CLOSURE.md` §4 · spec v1.1 · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z "Approve A-1…A-8"
- 2026-12-10 · A-3 · §6 REQ-C-10, §12 REQ-PL-2 · adds: an AppArmor-confined `notify-send` (Ubuntu ≥ 26.04) posts without actions, doctor prints the override, D-Bus keeps actions · ADR-024 §4; text: `docs/build/CAPSTONE_CLOSURE.md` §4 · spec v1.1 · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z "Approve A-1…A-8"
- 2026-12-10 · A-4 · §14 REQ-F-9, Appendix D · "Homebrew's generated `homebrew.mxcl.claude-beckon`" → the formula pins `homebrew.mxcl.claude-beckon` / `homebrew.claude-beckon` (`homebrew.claude-beckon.service`) with the `name` DSL; Linux init/doctor recognise `*.claude-beckon.service` holding the lock or that ran the last daemon; Appendix D gains `homebrew.claude-beckon.service` · ADR-026, ADR-027; text: `docs/build/CAPSTONE_CLOSURE.md` §4 · spec v1.1 · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z "Approve A-1…A-8"
- 2026-12-10 · A-5 · §11.4 REQ-CL-10 · "The README lists exactly:" → "The README lists at least:" plus the ADR-026 §7 superset · ADR-026 §7; text: `docs/build/CAPSTONE_CLOSURE.md` §4 · spec v1.1 · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z "Approve A-1…A-8"
- 2026-12-10 · A-6 · §7 table (REQ-D-4) · attach "in a new tab" → "in a new tab (iTerm2) or window (Terminal.app, which cannot script a new tab without Accessibility)" · ADR-018; text: `docs/build/CAPSTONE_CLOSURE.md` §4 · spec v1.1 · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z "Approve A-1…A-8"
- 2026-12-10 · A-7 · §11.1 REQ-CL-7 step 6 · "Pre-flight Automation for the terminals that host live sessions, by running `notify --test`" → "Post one `notify --test` banner for the terminal running `init`; doctor reports each other terminal's Automation state (REQ-D-12)" · ADR-029; text: `docs/build/CAPSTONE_CLOSURE.md` §4 · spec v1.1 · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z "Approve A-1…A-8"
- 2026-12-10 · A-8 · §3.2 table · `events.log` writer "daemon" → "daemon; degraded-mode child (appends only)"; new row `focus.json` (writer `focus`: the last click's ladder and script results) · CAP.1 S6 (accepted); text: `docs/build/CAPSTONE_CLOSURE.md` §4 · spec v1.1 · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z "Approve A-1…A-8"
- 2026-12-10 · A-9 (REQ-CL-6, exit 0 for a lock-refused daemon under a service manager) · not adopted; exit 2 stays (ADR-027) · approver: operator (Steve Vitali), LEDGER GATE DECISIONS 2026-12-10T21:17:22Z (A-1…A-8 only)
- 2026-12-15 · A-10 · §3.6 REQ-AG-1, REQ-AG-2 (reworded), new REQ-AG-3…REQ-AG-7; §4.1 note; §10 `sources.agents`; Appendix D hook handler; traceability rows · "v1 ships `claude-code` only" → `claude-code`, `codex`, `devin`, with background work for agents whose `Stop` does not report it · ADR-034 (sandboxed traces) · spec v1.2 · approver: operator (Steve Vitali), in session 2026-12-15T19:07:00Z: "I want devin and codex support as well", then "Research first", then "ok, proceed" after the research summary; tickets AG.1–AG.3 (Round 2)

## Decomposition decisions
- **Worker:** `headless · worker=devin/claude-opus-5-5[1m]/xhigh · window=1M · confirmed`. Operator, verbatim
  (2026-12-09T07:45:52Z, CLI question tool): "Devin CLI headless, Claude Opus 5.5 1M xhigh effort". Size target: working set
  ≤ ~350K tokens per ticket (soft ceiling; the headless worker can compact). No per-ticket effort overrides
  (all xhigh).
- **Split rationale:** one ticket per cohesive component along the spec's own milestone seams (§16). The state
  engine (T4) and the daemon + policy core (T6) are kept whole because each owns a shared vocabulary that
  splitting would fragment. Install steps, doctor checks and uninstall steps travel with the component that
  needs them (invariant 8) instead of a late "installer" ticket. Size budgets 800–2600 changed lines; the largest
  (T4, T6) still sit well under the ceiling, since the spec slices they load are §2 / §3 + §5.
- **Gate:** GATE-G1 after T8 enforces REQ-PR-8 (MVP dogfood) before M4.
- **Tail:** `tail=minimal` (CAP.1, CAP.3, GATE-ACCEPT, DOC), as the hand-off specified; there's no
  production surface for a REC row to read.
- **Phase-4 adversarial review** (fresh-context read-only agent, operator-authorised; findings P1–P12): no re-cut
  needed. Fixed: P1 tail references to CAP.2/REC rows removed (minimal tail); P2 owners declared for the banner
  key + click schema (T6), presence interface (T9), `internal/proc` (T2); P3 REQ-CL-7/CL-9 now stamped by T12, the
  last installer (T3 builds the framework, each installer extends it); P4 T10 adds presence queries for its
  adapters; P5 T8 adds focus-adapter doctor checks; P6/P7 forward-reference ACs reworded; P8 live stages corrected
  for T12/T13; P9 REQ-PR-8 annotated "satisfied at GATE-G1"; P10 T2's rebuild source named; P11 T4's fixture
  recording capped; P12 T11 restates REQ-PR-4.
- The plan is revisable at run time: `orchestrate-build` may split an overflowing ticket or merge trivial ones
  and write the change here (`## Plan extensions`).

## Plan extensions
(none yet)
- 2026-12-15 — **Round 2 added** (AG.1–AG.3) for spec amendment A-10 (Codex and Devin support, ADR-034). Cut along the seam: shared plumbing and the engine first, then one ticket per adapter; each adapter's install, doctor and traces travel with it (invariant 8). Size budgets 900 / 700 / 800 changed lines. Built in-session by the operator's coding agent (Devin CLI, Claude Opus 5.5 High) as stacked PRs from `stevenvitali/claude-beckon-a10-spec`, not by `orchestrate-build`; each ticket keeps its run ledger, BUILD_INDEX row and PR body under `docs/build/`.
- 2026-12-09 — worker effort for every ticket changed xhigh → **high** by the operator at SETUP ("…should use Claude Opus 5.5 1M high not xhigh effort", LEDGER GATE DECISIONS 2026-12-09T07:58:28Z); sizing unchanged (same window).
- 2026-12-10 — **inserted T8a** (`08a_T8a__procstart-liveness-fix.md`, Round 1, after T8 and before GATE-G1) by a scoped `decompose-spec mode=extend` (Phase 3 contract + Phase 4 fresh-context review). Why: GATE-G1's live dogfood found false "Exited unexpectedly" banners for a live pre-started background session (LEDGER OPEN FINDINGS 2026-12-10 "product bug"; evidence `docs/build/reports/GATE-G1-live-evidence.md` §9(b)). The operator's pre-authorization (LEDGER GATE DECISIONS 2026-12-10T07:03:35Z) makes GATE-G1's PASS wait on T8a landing CI-green, the reinstall and the re-checks. Size budget 400 changed Go lines; corrective stamps of REQ-AR-13, REQ-A-16, REQ-ST-6 (T4) and REQ-PO-6 (T6), index owners unchanged; branch `stevenvitali/claude-beckon-t8a-procstart`, PR base `main`.
- 2026-12-10 — **inserted T8b** (`09a_T8b__public-repo-scrub.md`, Round 1, after GATE-G1 and before T9) by a scoped `decompose-spec mode=extend` (Phase 3 contract + Phase 4 fresh-context review, verdict "clean after fixes": 1 blocker, 8 majors, 6 minors, all applied). Why: the repo is public (since 2026-12-09T07:39:44Z) and the operator chose "Forward scrub + guard" (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z): redact the operator's private session titles, other-work prompts and private project names from the current tree, add a guard; no history rewrite, no force-push. Filed as `09a_` (not `08b_`) so lexical order stays chain order behind the already-PASSED GATE-G1; the id T8b is kept. No REQ ids (process insert; ADR-020 to be written by the ticket); index owners unchanged. Size budget 400 changed lines excluding substitutions; branch `stevenvitali/claude-beckon-t8b-scrub`, PR base `main`.

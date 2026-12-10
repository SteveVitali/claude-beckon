<!--
  Template: docs/build/BUILD_INDEX.md (BM-INDEX-01). Header written by build-memory init;
  one row appended by implement-spec at each ticket close (D4) — never reconstructed later.
  landed = `date -u +%F` (BM-CLOCK-01). evidence points at runs/<ID>.md#evidence or pr/<ID>.md.
  live verification = the BM-STATUS-01 layer reached: live-executed | staging | fixture-only |
  engineered | n-a | gate-pending. Exactly the header's cells; a `|` inside a cell is `\|`.
  harness = <harness>/<model-id> (BM-HARNESS-01) — new tables only; an existing table is never
  re-headed (a new round may open `## Round <n>` with this header).
-->
# BUILD_INDEX — one row per landed chain row

| seq | ticket | kind | branch | PR | base | landed | ADRs | deferrals opened → closed | live verification (live-executed / staging / fixture-only / engineered / n-a / gate-pending) | evidence | harness |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | T1 | ticket | stevenvitali/claude-beckon-t1-scaffold | #1 | stevenvitali/claude-beckon@c6b7193 | 2026-12-09 | ADR-001, ADR-002, ADR-003, ADR-004 | none → none | engineered | runs/T1.md#evidence | devin/claude-opus-5-5[1m] |
| 2 | T2 | ticket | stevenvitali/claude-beckon-t2-hook-spool | #3 | stevenvitali/claude-beckon-t1-scaffold@42b5d9c | 2026-12-09 | ADR-005, ADR-006, ADR-007 | D-T2-1 → none | fixture-only | runs/T2.md#evidence | devin/claude-opus-5-5[1m] |
| 3 | T3 | ticket | stevenvitali/claude-beckon-t3-init-hooks | #4 | stevenvitali/claude-beckon-t2-hook-spool@7b4757a | 2026-12-09 | ADR-008, ADR-009 | none → none | engineered | runs/T3.md#evidence | devin/claude-opus-5-5[1m] |
| 4 | T4 | ticket | stevenvitali/claude-beckon-t4-state-engine | #5 | stevenvitali/claude-beckon-t3-init-hooks@23f93df | 2026-12-09 | ADR-010, ADR-011 | D-T4-1, D-T4-2, D-T4-3, D-T4-4, D-T4-5, D-T4-6, D-T4-7 → D-T2-1 | fixture-only | runs/T4.md#evidence | devin/claude-opus-5-5[1m] |
| 5 | T5 | ticket | stevenvitali/claude-beckon-t5-status-cli | #6 | stevenvitali/claude-beckon-t4-state-engine@28daf8e | 2026-12-09 | ADR-012 | none → none | fixture-only | runs/T5.md#evidence | devin/claude-opus-5-5[1m] |
| 6 | T6 | ticket | stevenvitali/claude-beckon-t6-daemon-policy | #7 | stevenvitali/claude-beckon-t5-status-cli@8f1ed48 | 2026-12-09 | ADR-013, ADR-014, ADR-015 | D-T6-1, D-T6-2 → D-T4-7 | fixture-only | runs/T6.md#evidence | devin/claude-opus-5-5[1m] |
| 7 | T7 | ticket | stevenvitali/claude-beckon-t7-notifier-doctor | #8 | stevenvitali/claude-beckon-t6-daemon-policy@12e6805 | 2026-12-10 | ADR-016, ADR-017 | D-T7-1, D-T7-2, D-T7-3, D-T7-4 → D-T6-2 | live-executed (sandbox; AC2 click engineered → D-T7-1) | runs/T7.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 8 | T8 | ticket | stevenvitali/claude-beckon-t8-focus | #9 | stevenvitali/claude-beckon-t7-notifier-doctor@dde5363 | 2026-12-10 | ADR-018 | D-T8-1, D-T8-2 → D-T7-2, D-T7-3 | live-executed (sandbox; clicks engineered → D-T8-1) | runs/T8.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 8a | T8a | ticket | stevenvitali/claude-beckon-t8a-procstart | #10 | stevenvitali/claude-beckon-t8-focus@e60b721 | 2026-12-10 | ADR-019 | none → none | live-executed (operator install, 35.8 min) | runs/T8a.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 9a | T8b | ticket | stevenvitali/claude-beckon-t8b-scrub | #11 | stevenvitali/claude-beckon-t8a-procstart@46da499 | 2026-12-10 | ADR-020 | none → none | live-executed (hooks on the operator machine; no sessions) | runs/T8b.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 10 | T9 | ticket | stevenvitali/claude-beckon-t9-policy | #12 | stevenvitali/claude-beckon-t8b-scrub@11e322f | 2026-12-10 | ADR-021 | D-T9-1, D-T9-2, D-T9-3 → D-T4-1, D-T4-2, D-T4-3, D-T4-4, D-T4-5, D-T4-6, D-T7-4 | live-executed (AC2 degraded post, sandbox; presence human leg → D-T9-2) | runs/T9.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 11 | T10 | ticket | stevenvitali/claude-beckon-t10-terminals | #13 | stevenvitali/claude-beckon-t9-policy@a8d82f4 | 2026-12-10 | ADR-022 | D-T10-1, D-T10-2, D-T10-3, D-T10-4, D-T10-5, D-T10-6, D-T10-7, D-T10-8, D-T10-9, D-T10-10 → none | live-executed (Zed 1.32 focus, sandbox projects; other terminals not installed → documented-only) | runs/T10.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 12 | T11 | ticket | stevenvitali/claude-beckon-t11-watch | #14 | stevenvitali/claude-beckon-t10-terminals@73c724f | 2026-12-10 | ADR-023 | D-T11-1, D-T11-2 → none | live-executed (watch in a pty: live state read-only, keys on a sandbox daemon + stub-model session; menubar script run outside the app → D-T11-1) | runs/T11.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 13 | T12 | ticket | stevenvitali/claude-beckon-t12-linux | #15 | stevenvitali/claude-beckon-t11-watch@0a187fc | 2026-12-10 | ADR-024 | D-T12-1, D-T12-2 → D-T9-1 | engineered (Linux CI: real dbus-daemon + libnotify 0.8.8 under dbus-run-session; ubuntu:24.04 container; GNOME check → D-T12-1) | runs/T12.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 15 | T13 | ticket | stevenvitali/claude-beckon-t13-release | #16 | stevenvitali/claude-beckon-t12-linux@3c40d24 | 2026-12-10 | ADR-026 | D-T13-1 → D-T12-2, D-T13-1 | live-executed (v1.0.0 published; brew install + brew services + doctor from the published tap on clean macOS arm64/amd64 and Linux runners, smoke.yml 48623638920) | runs/T13.md#evidence-log | claude-code/claude-opus-5-5[1m] |
| 16 | CAP.1 | capstone | stevenvitali/claude-beckon-cap1 | #18 | stevenvitali/claude-beckon-t13-release@1e2882f | 2026-12-10 | none | D-CAP.1-1, D-CAP.1-2 → none | engineered (analysis; production read by probes P1–P6 only) | pr/CAP.1.md | claude-code/claude-opus-5-5[1m] |

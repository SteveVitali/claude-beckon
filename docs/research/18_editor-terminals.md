# 18_editor-terminals — Zed, VS Code, Cursor integrated terminals

**Stream:** D
**Researched:** 2026-12-09
**Author:** devin (Phase 0)
**Ledger rows covered:** D6
**Confidence overall:** medium for Zed; low for VS Code/Cursor (not installed)

### F1 — The operator's Zed terminal session is identifiable, and Zed's CLI opens a project's window

**Claim:** The live claude session in Zed (pid 93286) has `TERM_PROGRAM=zed`, `TERM_PROGRAM_VERSION=1.31.0+stable…`,
`ZED_TERM=true`, `ZED_ENVIRONMENT=worktree-shell`, `__CFBundleIdentifier=dev.zed.Zed` and cwd
`~/other-project-A`. `zed --help` documents `zed path-to-your-project` ("Open your project in Zed"),
`-n` (new window) and `-a` (add to the current workspace). It documents no way to focus a terminal panel or a
specific terminal tab.
**Status:** VERIFIED (local env, CLI help); UNVERIFIED (that `zed <dir>` focuses the existing window rather than
opening another; not run, to avoid disturbing the operator's Zed windows)
**Evidence:** `ps eww -o command= -p 93286` (allowlisted keys only) and `lsof -d cwd`, ~06:55Z; `zed --help`.
**Retrieved:** 2026-12-09T06:51Z (fetched between 06:47Z and 06:51:50Z; per-fetch stamps not captured)
**Implication for the spec:** The Zed adapter runs `zed <project dir>` (the worktree root, i.e. the session's cwd
or its git toplevel) to raise that window. Granularity is window level; focusing the terminal panel is out of
scope. Verify "focuses rather than duplicates" in the capability matrix.
**Outline delta:** CONFIRMS plan §6.2 (Zed: window level).

### F2 — VS Code / Cursor: window level only without an extension

**Claim:** Prior art (syymza/claude-terminal-focus) needed a companion VS Code/Cursor extension to focus the exact
integrated terminal; without one, tools activate the app.
**Status:** PARTIALLY VERIFIED (prior-art README excerpt, note 05)
**Evidence:** note 05 F1.
**Retrieved:** 2026-12-09 (session window)
**Implication for the spec:** v1 handles VS Code and Cursor at app or window level (`code`/`cursor` CLI with the
project dir when present). A companion extension is out of scope for v1.
**Outline delta:** CONFIRMS plan §6.2.

## Spec requirements emitted
- REQ-D-16 Editor-terminal sessions (`TERM_PROGRAM` ∈ {zed, vscode} or the editor bundle id) focus at window level
  by opening the project dir with the editor's CLI, else app activate.

> Redacted 2026-12-10T09:08:58Z: 1 item(s) replaced by placeholders under ADR-020 (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z); earlier commits keep the original text.

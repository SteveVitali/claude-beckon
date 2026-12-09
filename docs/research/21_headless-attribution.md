# 21_headless-attribution — Can a headless session be linked to its parent?

**Stream:** A
**Researched:** 2026-12-09
**Author:** devin (spec synthesis, O1 pre-check)
**Ledger rows covered:** A9 (added during O1)
**Confidence overall:** medium

### F1 — On the operator's real workload, neither ancestry nor inherited env links the headless child to its parent

**Claim:** The live headless session (pid 38648, `entrypoint: sdk-cli`) descends `38648 claude ← 38577 bash ←
31215 bash ← 1 launchd`: the build driver was detached, so its ancestry never reaches the parent claude session.
Neither the child nor its driver carries `CLAUDE_PID` in its process environment (only `CLAUDE_CONFIG_DIR`).
**Status:** VERIFIED (local, one live case)
**Evidence:** `ps -o ppid=` walk and `ps eww -o command=` filtered to `CLAUDE_PID` /
`CLAUDE_CODE_SESSION_ID` / `CLAUDE_CODE_ENTRYPOINT` / `CLAUDE_CONFIG_DIR`, at 2026-12-09T06:59:53Z.
**Retrieved:** 2026-12-09T06:59:53Z
**Implication for the spec:** The confirmed Q-12 judgement ("attributed to their parent") is **best-effort**:
- Link when ancestry reaches a live claude session pid.
- Otherwise link when exactly one live session's in-flight background task `command` (from its last `Stop`)
  names the headless session's cwd or a path inside it.
- Otherwise leave it unattributed, shown only under `status --all`.

The parent's own state never depends on the link. The parent is `background` because of its own
`background_tasks` (note 09), which is what matters to the operator.
**Outline delta:** CORRECTS plan §13 item 4 (attribution is best-effort).

## Open questions
1. A headless child launched directly from a parent's Bash tool, without detaching: does ancestry hold? (Likely,
   with the parent's `zsh -c` in between; fixture in M2.)

## Spec requirements emitted
- REQ-A-27 Headless sessions are linked to a parent only by process ancestry or an unambiguous match against a
  parent's in-flight background task command; otherwise they stay unattributed. Parent state never depends on the
  link.

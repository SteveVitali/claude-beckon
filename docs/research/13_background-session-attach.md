# 13_background-session-attach — "Focus" for a background (supervisor) session

**Stream:** D
**Researched:** 2026-12-09
**Author:** devin (Phase 0 spike, with operator approval for visible tab actions)
**Ledger rows covered:** D7
**Confidence overall:** high

### F1 — A background session's hook environment carries a misleading terminal identity

**Claim:** In background job `5d705e9a` (started with `claude --bg` from this iTerm2 session, `w1t0p13`), hook
events carried `TERM_SESSION_ID=w1t0p5:D1D77A4D-…`, which is the iTerm2 tab that originally started the
supervisor, not the session's origin. There was no `ITERM_SESSION_ID` and no `TERM_PROGRAM`; the parent process
was `claude bg-spare` on a supervisor pty (`ttys025`). Reliable markers: `CLAUDE_JOB_DIR=<cfg>/jobs/<id>`,
`CLAUDE_CODE_SESSION_ATTENDED=0`, registry `kind: "bg"`, `jobId`.
**Status:** VERIFIED
**Evidence:** `testdata/traces/B1-bg/events.jsonl` (env of every event); `~/.claude-episteme/sessions/24599.json`
read ~06:11Z.
**Retrieved:** 2026-12-09T06:11Z
**Implication for the spec:** For `kind = bg`, beckon ignores terminal env and tty entirely. Its focus target is
"attach", resolved at click time.
**Outline delta:** EXTENDS plan §6.1.

### F2 — An attached background session is detectable: client process on a real tty + registry `unwatched` flips

**Claim:** After AppleScript opened a new iTerm2 tab running `CLAUDE_CONFIG_DIR=~/.claude-episteme claude attach
5d705e9a`, the process `claude attach 5d705e9a` ran on `/dev/ttys030` (the new tab's tty, a child of the tab's
`-zsh`). The bg session's registry record changed `unwatched: true` → `unwatched: null`. After the client was
stopped and the tab exited, `claude rm 5d705e9a` removed the session and its process.
**Status:** VERIFIED
**Evidence:** `ps -Ao pid,ppid,tty,command` (pid 6129 `…/claude attach 5d705e9a` on `ttys030`); registry reads
before/after; `claude rm` output `removed 5d705e9a`. The AppleScript `create tab with default profile` + `write
text` returned session id `8BFB0233-…` and tty `/dev/ttys030`.
**Retrieved:** 2026-12-09T06:12Z
**Implication for the spec:** The click on a bg-session banner resolves as follows (confirmed design Q-16):
1. If the registry says it's watched, find the `claude attach <jobId>` process (or an agent-view process that has
   it open), take its tty, and focus that tab with the normal terminal adapter.
2. Otherwise open a new tab in the main terminal and run `claude attach <jobId>` with the session's config dir.
   Use `claude-as <profile> attach <jobId>` when the dir is a claude-as profile, so its permission hook applies.
**Outline delta:** CONFIRMS Q-16 design; EXTENDS plan §6.2.

### F3 — agent-view `state` is a model judgement, not a mechanical one

**Claim:** After its last turn ended cleanly (nothing pending), job `5d705e9a` read `state: "blocked"`, `tempo:
"blocked"`, `needs: "Let me know when you'd like me to check the results."` in `jobs/<id>/state.json` and
`claude agents --json`. Claude Code's summariser judged the final message to need the user.
**Status:** VERIFIED
**Evidence:** `jq` of `~/.claude-episteme/jobs/5d705e9a/state.json` and `timeline.jsonl` ~06:13Z.
**Retrieved:** 2026-12-09T06:13Z
**Implication for the spec:** For bg sessions, the `needs` text is a good banner body ("Let me know when …"), and
`state` can label a finished bg turn as "waiting on you" versus "done". It's never used for timing: mechanical
transitions come from hooks. Reading `jobs/` directly is discouraged by the docs ("not a stable interface"), so read
it through `claude agents --json`.
**Outline delta:** EXTENDS plan §5 (content).

## Open questions
1. Agent view itself (`claude agents`) can have the session open in its peek panel. Is that detectable, and should
   a click focus agent view instead of opening a new tab? (Probably focus the agent-view tab when it's the only
   watcher.)
2. A killed attach client also left the tab on its shell. Confirm that detaching with `←` (the normal path) returns
   to agent view or the shell.

## Spec requirements emitted
- REQ-D-8 For `kind = bg`, terminal identity from the hook env is discarded.
- REQ-D-9 bg-session focus: focus the existing attach client's tab if the registry shows it watched; otherwise open
  `claude attach <jobId>` in a new tab of the main terminal, through `claude-as <profile>` when applicable.
- REQ-D-10 For bg sessions, agent-view `needs` text, read via `claude agents --json`, enriches banner content;
  agent-view `state` is never used for timing.

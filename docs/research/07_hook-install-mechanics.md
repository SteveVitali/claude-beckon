# 07_hook-install-mechanics — Installing beckon's hooks safely across config dirs

**Stream:** A
**Researched:** 2026-12-09
**Author:** devin (Phase 0, run in the planning session's context)
**Ledger rows covered:** A6
**Confidence overall:** high

### F1 — Hook edits hot-reload into running sessions; no restart needed

**Claim:** Claude Code watches settings files and applies edits, hooks included, to running sessions without a
restart. A direct edit fires `ConfigChange` (source `user_settings`).
**Status:** VERIFIED (documentation)
**Evidence:** https://code.claude.com/docs/en/settings ("When edits take effect": "applies most edits to the running
session without a restart, including edits to `permissions`, `hooks`…"); https://code.claude.com/docs/en/hooks
("Direct edits to hooks in settings files are normally picked up automatically by the file watcher"; ConfigChange
section).
**Retrieved:** 2026-12-09T05:58Z (approx.)
**Implication for the spec:** `init` takes effect on every live session immediately, which matters with 20+
sessions running. A session's state at install time is unknown until its next event, so the daemon must seed
state from the registry and `claude agents --json` at startup and after `init`, never assume `idle`.
**Outline delta:** EXTENDS plan §3.1/§3.2.

### F2 — Every claude-as profile on this machine links settings.json to ~/.claude

**Claim:** `~/.claude-episteme/settings.json`, `~/.claude-episteme-2/settings.json` and
`~/.claude-episteme--dangerously/settings.json` are all symlinks to `~/.claude/settings.json`, and each dir
carries the `.claude-as` marker. One install therefore covers every profile. "If you define the same handler in
more than one settings file, it runs once."
**Status:** VERIFIED (local + docs)
**Evidence:** `ls -la ~/.claude-*/settings.json` at ~05:57Z; https://code.claude.com/docs/en/hooks ("Hook handler
fields": same handler runs once).
**Retrieved:** 2026-12-09T05:57Z
**Implication for the spec:** `init` groups config dirs by the **resolved** settings path and writes each distinct
file once. It must resolve symlinks before its atomic write: an `os.replace` on the link path would turn
claude-as's shared link into a real file, the exact breakage `claude-as doctor` warns about. claude-hibernate
writes `$CLAUDE_DIR/settings.json` with `os.replace(tmp, path)`, which is safe only because that path is normally
the real file.
**Outline delta:** CORRECTS plan §7 `init` (it must be symlink-aware).

### F3 — Coexistence: hooks merge, and each tool must remove only its own handlers

**Claim:** Hook entries merge across files and handlers. claude-hibernate's installer scrubs only handlers whose
command contains `claude-hibernate` and leaves every other one. iTerm2's uninstaller leaves any hook that also
runs other programs. Hooks from settings also run inside subagents, where tool events carry `agent_id` and
`agent_type`.
**Status:** VERIFIED
**Evidence:** `~/claude-hibernate/scripts/claude-hibernate.sh` (python block, `MARK = "claude-hibernate"`, `scrub`);
iTerm2 `documentation-claude-code.md` (Uninstalling); hooks doc ("Hooks from settings files … also run inside
subagents … the input carries the `agent_id` and `agent_type`").
**Retrieved:** 2026-12-09T05:58Z (approx.)
**Implication for the spec:** beckon marks its handlers by an exact executable path plus first arg `hook` (exec
form). It scrubs only those, appending its own matcher groups and never editing someone else's. The state engine
must attribute `PreToolUse`/`PostToolUse` that carry `agent_id` to the subagent, not to the main thread. Otherwise
a subagent's Bash would make the parent look `working:shell` and get its timing wrong.
**Outline delta:** EXTENDS plan §4.

### F4 — Hooks can be switched off per run or globally; --bare skips them

**Claim:** `disableAllHooks: true` (any settings level, or `--settings '{"disableAllHooks": true}'` per run)
disables all non-managed hooks. `--bare` skips settings and plugin hooks. Managed `allowManagedHooksOnly` blocks
user hooks. Plugins can ship hooks too (`hooks/hooks.json`), as an alternative install channel.
**Status:** VERIFIED (documentation)
**Evidence:** hooks doc ("Disable or remove hooks", "Hook locations", `allowManagedHooksOnly`); `claude --help`
(`--bare … skip hooks`).
**Retrieved:** 2026-12-09T05:58Z (approx.)
**Implication for the spec:** Sessions with hooks off are still visible through the registry poll, so beckon
degrades to registry-only state for them (coarser: no `Stop` payload, no snippet). `doctor` reports
`disableAllHooks` / `allowManagedHooksOnly` when present. The settings.json channel stays the default, matching
the family. A plugin distribution is a possible later addition, not v1.
**Outline delta:** EXTENDS plan §3.

## Open questions
1. Does Claude Code ever rewrite `settings.json` in a way that drops unknown hook entries? (iTerm2's docs say it
   "occasionally rewrites ~/.claude/settings.json and can drop iTerm2's hook".) The daemon's periodic check (plan
   §3.2) covers it either way.

## Spec requirements emitted
- REQ-A-8 `init`/`uninstall` resolve each config dir's `settings.json` to its real path, de-duplicate by resolved
  path, and write the target with an atomic replace. They never replace a symlink with a file.
- REQ-A-9 beckon's handlers are recognised by exact executable path + `hook` arg; install/uninstall touch only those.
- REQ-A-10 At daemon start and after `init`, every live session's state is seeded from the registry and `claude
  agents --json` before any hook event arrives.
- REQ-A-11 Tool events carrying `agent_id` are attributed to the subagent, not the main thread.
- REQ-A-12 Sessions without hooks (`disableAllHooks`, `--bare`, managed-only) fall back to registry-only state;
  `doctor` names the cause.

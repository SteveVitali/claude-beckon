# claude-beckon — decomposition hand-off (frozen)

**Written:** 2026-12-09T07:36:15Z (synthesize-spec mode=ratify, ledger row O3)
**Spec:** `docs/claude-beckon-spec.md` v1.0, canonical 2026-12-09, ratified by the operator (Q-1…Q-20).

## Run line

```
decompose-spec spec=docs/claude-beckon-spec.md build_name=claude-beckon tickets_dir=docs/tickets tail=minimal granularity=balanced
```

`worker` and `dispatch_target` are left to decompose-spec's Phase 0 question. The operator has run both Claude Code
and Devin; ask, don't assume. `build-memory init` runs as part of seeding (committed mode under `docs/`).

## Binding constraints (carry into every ticket)
1. **⚑ Operator decisions** are final; the spec's Appendix B lists them. In short:
   - own full stack; Claude Code + agent seam; Go; macOS first, Linux tier-2; terminal-notifier 3.x;
   - resident daemon; Claude Code's built-in notifications untouched; headless sessions silent;
   - banner at every qualifying `Stop` (`background_stop = "always"`, configurable);
   - automatic LaunchServices registration; no quiet hours.
2. **Release scope (REQ-PR-8, REQ-PR-9, spec §16).** The MVP is M1–M3 and must be dogfooded on the operator's
   machine before any M4+ ticket starts. v1.0.0 = M1–M7. Order the chain so that the M3 exit criterion is a GATE row.
3. **Requirement ids.** `req_id_pattern: REQ-[A-Z]+-[0-9]+`, append-only. 153 ids are defined. `REQ-A-7`,
   `REQ-F-7` and `REQ-PO-11` are reserved (superseded or withdrawn) and must not be assigned to tickets. Every
   other id maps to at least one ticket (spec Appendix A lists § + AC hook; §16 lists milestone gating).
4. **Reserved strings** (spec Appendix D): binary `claude-beckon`; hook handler = absolute path + args
   `["hook"]`; service labels `com.claude-beckon.daemon` and `homebrew.mxcl.claude-beckon`; systemd unit
   `claude-beckon.service`; banner groups `beckon.<12 hex>`, `beckon.digest`, `beckon.health`; state dir
   `${XDG_STATE_HOME:-~/.local/state}/claude-beckon/`; config
   `${XDG_CONFIG_HOME:-~/.config}/claude-beckon/config.toml`; env prefix `CLAUDE_BECKON_*`; backup
   `settings.json.claude-beckon-backup`; command files `spool/cmd-<unixnano>-<pid>.json`.

## Cross-cutting invariants (every ticket's acceptance must preserve them)
- **The hook never harms a session:** synchronous exec form, 50 ms internal deadline, exit 0, no output, no tty
  (REQ-A-2, A-23, CL-2), and p99 ≤ 10 ms of in-process work (REQ-A-24, TS-4).
- **Single writer:** only the daemon writes `state.json` / `mutes.json` or posts banners. The exceptions are
  degraded mode (REQ-AR-10) and `focus` removing its own banner; everything else goes through the command channel
  (REQ-AR-2, AR-11).
- **Injection safety:** no session-derived text in shell or AppleScript source; argv only; click commands carry only
  the quoted binary path + banner key (REQ-AR-12).
- **settings.json safety:** resolve symlinks, de-duplicate, atomic replace, back up once, touch only beckon's handlers
  (REQ-A-8, A-9, F-2). Never edit the operator's live settings during development; tests use a throwaway HOME, and
  spikes use `claude --settings` (REQ-TS-5, TS-6).
- **No network at runtime;** a deps test enforces it (REQ-E-2, F-4).
- **Tolerant parsing** of every Claude Code surface; degrade, never crash (REQ-ST-6). Title glyphs are never a
  state source (REQ-A-26).
- **Absolute paths** for every executable in the click and focus paths (REQ-C-7). Every AppleScript call has a
  timeout (REQ-D-12).
- **Clock rule:** every timestamp written to build memory is `date -u` at the moment of writing.

## Pointers
- Research index: spec Appendix C; notes `docs/research/01–21`; fixtures `testdata/traces/` (seed of REQ-TS-1).
- Brief coverage: `docs/OUTLINE_TRACE.md` (OL-1…OL-11, all covered).
- Review record: spec Appendix E (R1–R20).
- Frozen planning ledger: `docs/research-ledger.md`.
- Spike harness to commit as `tools/trace-capture/` (REQ-TS-6): currently scratch in `/private/tmp/beckon-spike/`
  (`capture.py`, `sampler.py`, `run.sh`, `hookstub/main.go`).

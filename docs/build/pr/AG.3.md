## Summary

AG.3 of spec amendment A-10: the **Devin adapter**, the docs, and the **live check** of both new agents. Stacked on AG.2 (#30).

- **`internal/agent/devin`**:
  - Config dir `~/.config/devin`; process name `devin` (the `devin … acp` process).
  - Questions (`ask_user_question`) and plans (`exit_plan_mode`) block until answered.
  - A background `run_subagent` starts an inferred subagent, retired by the continuation `Stop` (10-minute valve).
  - Background shells come from the process poll.
  - Hooks are installed under `hooks` in `config.json`, next to your own; uninstall restores the file byte for byte.
- **Engine**: the process poll ignores children started within 5 s of the session process, such as MCP servers launched through `sh -c`.
- **Docs**: README Agents section, the new key, both new hook files and the `ps` poll; CAPABILITIES Agents table; CHANGELOG Unreleased.
- **Live check** (sandboxed sessions against a dev build's sandbox daemon, notifications off, your live install untouched). Every scenario behaved as specified:
  - Codex: a background shell and a background subagent each held `background` until the work ended, then "Finished · … · all background work done"; a denied approval went idle and its banner was removed.
  - Devin: the same for a background subagent and a background shell; "Needs your permission · exec" and "Asked you a question" were posted, then removed when answered.

Requirement ids: REQ-AG-4, REQ-AG-5 (Devin legs), REQ-AG-6, REQ-AG-7.

#### Test plan

- [x] `go test -race ./...`, vet, gofmt (Go 1.23.12), hook gate, `privacy-check --tree`
- [x] Devin parse, recorded-session replay, hooks round trip, critical; engine startup-helper test
- [x] Live sandbox check, Codex and Devin (`docs/build/runs/AG.3.md`)
- [ ] CI

Generated with [Devin](https://devin.ai)

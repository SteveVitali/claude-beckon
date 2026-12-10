# docs map

| Path | Mode | Purpose |
|---|---|---|
| `brief.md` | frozen | Original request (S0) |
| `research-ledger.md` | frozen (ratified) | Work list, operator decisions (Q-1…Q-20), change log |
| `research/` | frozen notes | Research findings 01–21 (`CONVENTIONS.md` defines the shape) |
| `design/` | frozen notes | Design findings (none; design lives in the spec) |
| `claude-beckon-spec.md` | canonical | **The spec** v1.1 (GATE-ACCEPT amendments A-1…A-8; amend, never rewrite) |
| `CAPABILITIES.md` | living | Terminal capability matrix (REQ-TS-7): verified vs documented-only, with evidence |
| `decomposition-prompt.md` | frozen | Hand-off to `decompose-spec` |
| `OUTLINE_TRACE.md` | living | Brief obligations → spec sections |
| `claude-beckon-plan.md` | historical sketch | Plan draft 3; superseded by the spec where they differ |
| `../testdata/traces/` | fixtures | Sanitised hook + registry traces (Phase 0, then `tools/trace-capture`); the state engine's golden tests |
| `decomposition-prompt.md` → `tickets/` | historical | Ticket contracts + `00_MANIFEST.md` (the chain) + `DEFERRALS.md` (append-only) |
| `build/` | historical | Build memory: `LEDGER.md` (machine state), `BUILD_INDEX.md`, runs, readouts |
| `adr/` | append-only (`README.md` generated) | Decision records |

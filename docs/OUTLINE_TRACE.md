# OUTLINE_TRACE — brief obligations → spec

Obligations extracted from `docs/brief.md` during synthesis (O1). Each must be discharged by a spec section or
consciously de-scoped at ratification (O3).

| OL | Obligation (from the brief) | Status | Discharged by |
|---|---|---|---|
| OL-1 | Notify when a Claude Code session finishes a response | covered | spec §5 (REQ-PO-2, REQ-PO-3) |
| OL-2 | Notify when interactive feedback is requested | covered | spec §5 (REQ-PO-1), §2.4 |
| OL-3 | Native macOS notification | covered | spec §6 |
| OL-4 | Click takes the user to the originating terminal session focus | covered | spec §7 |
| OL-5 | Ten or more sessions at once | covered | spec §5.2 (REQ-PO-8), REQ-PR-6 |
| OL-6 | Turns lasting 30 s / 30 min / 30 h+ | covered | spec §2.2, REQ-PO-4, REQ-AR-8 |
| OL-7 | At-a-glance running vs requesting input vs idle (inactive loop / no sub-agents / no shells) | covered | spec §2.3, §8 |
| OL-8 | Claude Code specific; possibly iTerm on Mac specific | covered | spec §1.2, §7 |
| OL-9 | Terminal-app-agnostic to the extent possible | covered | spec §7, §8.2, §12 |
| OL-10 | In the readout/hibernate/as family; published on the Homebrew tap | covered | spec §14 |
| OL-11 | Track research/design/synthesis in local structured memory + a meta-planning ledger | covered (process) | `docs/research-ledger.md`, `docs/research/` |

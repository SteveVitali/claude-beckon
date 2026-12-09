# T3 — Config-dir discovery and installing/removing beckon's hooks

- **Sequence:** 3 of 19 · **Phase:** M1 · **Kind:** ticket
- **Tag:** mvp
- **base_branch:** current checkout
- **Depends on:** T2
- **Run:** `implement-spec spec=docs/tickets/03_T3__init-uninstall-hooks.md live_verification=false`
- **Gate status:** none
- **Live stage:** offline-only
- **Production mutations:** none
- **Size budget:** 1100 changed lines excl. generated/fixtures

## Goal
Implement the hooks part of `init` / `uninstall`: discover config dirs (claude-as aware), resolve and de-duplicate their `settings.json` files, back up once, write exactly beckon's synchronous exec-form handlers, and remove only those. Later tickets extend `init` / `uninstall` for their own artifacts.

## Load (read these — do not re-read others)
- `docs/claude-beckon-spec.md` §4.1 (what init writes)
- `docs/claude-beckon-spec.md` §11.1, §11.3
- `docs/claude-beckon-spec.md` §2.1 REQ-F-3, REQ-ST-2
- `docs/research/07_hook-install-mechanics.md`
- `~/claude-hibernate/scripts/claude-hibernate.sh` (hooks install/scrub, config-dir discovery — model only)
- `docs/tickets/00_MANIFEST.md` § Cross-cutting invariants, § Operating rules; `docs/tickets/DEFERRALS.md`

## In scope — deliverables
1. config-dir discovery: `~/.claude`, sibling `~/.claude-<name>` (claude-as marker aware), `CLAUDE_CONFIG_DIR`, `sources.config_dirs`, `CLAUDE_BECKON_CONFIG_DIRS` (REQ-F-3)
2. resolve each `settings.json` to its real path, de-duplicate, atomic replace on the target; never replace a symlink with a file; refuse to touch an unparseable file (REQ-A-8)
3. handlers per §4.1 / REQ-CL-1 (events, matchers, `"timeout": 5`), identified by exact path + `hook`; install is idempotent; uninstall removes only those (REQ-CL-1, REQ-A-9)
4. `init [--dry-run] [--force]` steps 1–3 of REQ-CL-7 with the backup-once rule; `uninstall` removes handlers and prints the `cp`/`rm` lines (REQ-CL-9) (REQ-F-2; framework for REQ-CL-7/CL-9, which T12 stamps once every installer has extended it)

## Out of scope
- service install (T6)
- notifier bootstrap and `notify --test` (T7)
- menubar plugin removal (T11)
- systemd unit (T12)

## Acceptance criteria
<!-- layer: the BM-STATUS-01 word the AC must reach -->
- [ ] in a throwaway HOME (with a space in it) holding claude-as-style profile dirs whose `settings.json` are symlinks: `init` writes the real file once, every symlink survives, other keys are byte-for-byte unchanged, and a second `init` is a no-op *(deterministic · layer: engineered)*
- [ ] `uninstall` after `init` restores the handler set exactly; foreign handlers (e.g. claude-hibernate's `_hook-session-start`) are untouched *(deterministic · layer: engineered)*
- [ ] `init --dry-run` lists every change and writes nothing *(deterministic · layer: engineered)*
- [ ] verification green; every new behaviour has a test that fails if it is removed; requirement ids stamped in the PR; anything not automatically verifiable is a `DEFERRALS.md` row with its compensating control; ADRs written for every deviation and owned decision; `BUILD_INDEX.md` row and `LEDGER.md` advanced; operating clauses met — dates from the clock, PR checks read and recorded, AC layers stated, no living-record pins, protected records only appended, gate words verbatim, harness in the run-ledger header. *(agentic — the universal phase-gate AC)*

## Requirement IDs to satisfy and stamp in the PR
REQ-A-8, REQ-A-9, REQ-CL-1, REQ-F-2, REQ-F-3

## Cross-cutting invariants
- Cited from `docs/tickets/00_MANIFEST.md § Cross-cutting invariants` (every one applies; the gap table has one row per invariant).

## Operating clauses
- Cited from `docs/tickets/00_MANIFEST.md § Operating rules`; the gap table has one row per clause.

## Notes
- Owns the init/uninstall step framework. Each later ticket registers its own step (and its uninstall counterpart), so `init`/`uninstall` grow without restructuring.
- Never run against the operator's real `~/.claude` in tests; that is an operating rule.

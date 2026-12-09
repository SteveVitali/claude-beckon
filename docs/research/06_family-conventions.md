# 06_family-conventions — What claude-readout, claude-hibernate and claude-as establish

**Stream:** F
**Researched:** 2026-12-09
**Author:** devin (opening planning session)
**Ledger rows covered:** F1
**Confidence overall:** high (local repos read)

### F1 — Two implementation precedents: Go + GoReleaser (readout), single bash script + bats (hibernate, as)

**Claim:** claude-readout is Go 1.23 (cobra + go-toml), with `cmd/` + `internal/`. GoReleaser publishes 6 OS/arch
targets and writes the formula to `SteveVitali/homebrew-tap` (`brews:` with `HOMEBREW_TAP_TOKEN`). CI covers
Linux, macOS and Windows, plus a p99 < 10 ms render-budget gate and a deps test that fails if any package is a
network client. claude-hibernate (2,569 lines) and claude-as (982 lines) are single bash-3.2 scripts with bats
suites and shellcheck. Their formulas install the script from the tagged tarball, and the formula is copied into
the tap by hand (RELEASING.md).
**Status:** VERIFIED (local)
**Evidence:** `~/claude-readout/{go.mod,.goreleaser.yaml,README.md,Formula/claude-readout.rb}`;
`~/claude-hibernate/{scripts/claude-hibernate.sh,Formula/claude-hibernate.rb,docs/SPEC.md}`;
`~/claude-as/{bin/claude-as,RELEASING.md}`; `wc -l`.
**Retrieved:** 2026-12-09T04:35Z (approx.)
**Implication for the spec:** A portable core with a hot-path hook, a long-lived daemon and per-OS adapters fits
the readout precedent (Go + GoReleaser + tap). On macOS the formula declares
`depends_on "terminal-notifier"`.
**Outline delta:** CONFIRMS brief ("family … Homebrew tap").

### F2 — Shared UX contract across the family

**Claim:** Each tool has a `doctor` (evidence per check). Commands that touch Claude Code settings back up
`settings.json` once, are idempotent, preserve every other key, and have an `--uninstall`/`uninstall` that
refuses to remove what isn't theirs (readout `init`; hibernate `hooks install|uninstall|status`). State lives
under XDG paths (`~/.local/state/<tool>`, `~/.config/<tool>`, `~/.cache/<tool>`). Each README has "What it
touches", "Caveats", "Alternatives/Related" and "Uninstall" sections. The repo doubles as an agent skill
(`SKILL.md`; readout, hibernate). Releases have no telemetry and no network access at runtime.
**Status:** VERIFIED (local)
**Evidence:** `~/claude-readout/README.md` ("What it touches", "Uninstall", "Using as an Agent Skill");
`~/claude-hibernate/README.md` ("Commands", "State layout", "Uninstall"); `~/claude-as/README.md`.
**Retrieved:** 2026-12-09T04:35Z (approx.)
**Implication for the spec:** beckon adopts the same contract verbatim: `init`/`uninstall`/`doctor`, a backup-once
`settings.json` edit scoped to beckon's own hook entries, XDG paths, a "What it touches" README section and a
SKILL.md.
**Outline delta:** CONFIRMS.

### F3 — Multi-account awareness: config dirs are discovered, and claude-as profiles share settings.json

**Claim:** claude-hibernate reads every config dir (`$CLAUDE_CONFIG_DIR`, sibling `~/.claude-<name>` profile dirs,
`CLAUDE_HIBERNATE_CONFIG_DIRS`). claude-as profiles symlink `settings.json` (hooks included) to `~/.claude` and
export `CLAUDE_AS_PROFILE`. Background-session resume goes through `claude-as <name> --resume <id>`.
**Status:** VERIFIED (local)
**Evidence:** `~/claude-hibernate/README.md` ("How detection works", "Multiple accounts (claude-as)");
`~/claude-as/README.md` ("How it works" table: settings.json shared). Operator's machine has `~/.claude-episteme`,
`~/.claude-episteme-2`, `~/.claude-episteme--dangerously`; most live sessions are under `~/.claude-episteme`.
**Retrieved:** 2026-12-09T04:40Z (approx.)
**Implication for the spec:** One hook install in `~/.claude/settings.json` covers every claude-as profile.
`init` must detect profiles whose `settings.json` is not a link and install there too. The status view groups or
labels sessions by profile, and bg-session attach goes through claude-as when the dir is a claude-as profile.
**Outline delta:** EXTENDS brief.

## Open questions
1. Coexistence with claude-hibernate's SessionStart/SessionEnd hooks and the iTerm2 integration hook in the same
   `settings.json`. Could beckon's SessionStart record be shared with hibernate's `live/` records? (A6)
2. GoReleaser: can `brews:` emit `depends_on "terminal-notifier"` scoped to macOS, plus a `service do` block for
   `brew services`? (F2 follow-up row)

## Spec requirements emitted
- REQ-F-1 Go module `github.com/SteveVitali/claude-beckon`, cobra CLI, GoReleaser releases to the tap; formula
  depends on terminal-notifier on macOS.
- REQ-F-2 `init`/`uninstall`/`doctor` follow the family contract (backup-once, idempotent, scoped, refuses to
  remove foreign entries).
- REQ-F-3 Config-dir discovery matches claude-hibernate's, including claude-as awareness and an env override
  (`CLAUDE_BECKON_CONFIG_DIRS`).
- REQ-F-4 No network at runtime, enforced by a deps test as in claude-readout.
- REQ-F-5 Ships a SKILL.md so an agent can drive `doctor` / `init` / `status` conversationally.

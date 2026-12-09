# ADR-003: Configuration layering and validation

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T1
- **Requirement ids:** REQ-CF-1, REQ-CF-2
- **Spec:** §10

## Context
§10 fixes the keys, their defaults and the precedence chain, but not how a bad value, an unknown key or an
environment override behaves in detail. Those choices shape every later ticket that reads config.

## Decision
- One typed `config.Config`; every layer (file, environment, flags) is applied to a string-typed wire copy of the
  layer below and converted back by the same function, so all layers pass the same validation.
- A bad value costs only its key: the lower layer's value stays and an error names source and key. A file that
  will not parse costs only that layer. Unknown keys are warnings (strict decode pass), never fatal. `Load` never
  fails.
- Validation beyond §10's value sets: durations parse and are non-negative; `storm_window`, `registry_poll`,
  `agents_poll`, `applescript_timeout` and every escalation step are positive; escalation steps strictly
  increase (an empty ladder disables escalation); `storm_threshold` ≥ 1; `snippet_chars` in 1…1024 (state.json
  keeps ≤ 1 KB of the message, §3.2).
- Environment: an empty value counts as unset. `CLAUDE_BECKON_CONFIG_DIRS` (path-list separated) replaces
  `sources.config_dirs` (extra dirs, as claude-hibernate's equivalent). `CLAUDE_BECKON_NOTIFIER` sets
  `notifier.macos` or `notifier.linux` according to which set the value belongs to (the sets are disjoint).
  `CLAUDE_BECKON_NO_NOTIFY` disables posting unless it parses as false; it is not a file key and `dump` omits
  it. `CLAUDE_BECKON_CONFIG` and `CLAUDE_BECKON_STATE_DIR` are locations, resolved in `internal/paths`.
- Flags: `Options.Flags func(*Config)` is the top layer; a command sets the keys its own flags name. `--config`
  beats `CLAUDE_BECKON_CONFIG`.
- `config dump` prints §10's tables and keys in §10's order without comments; `config edit` writes §10's block
  verbatim as the starter file. A test holds the starter to the spec's §10 block, so a spec amendment that changes
  a default fails the build until the code follows.

## Consequences
A typo never silences notifications wholesale; `config validate` and (T7) `doctor` report it. T6's hot reload
(REQ-CF-3) can reuse `Load` and keep the last good config when the report has errors.

## Alternatives considered
- Decoding straight into typed durations: one bad duration would drop the whole file.
- go-toml's marshaller for `dump`: emits single-quoted strings, not §10's form.

## Revisit trigger
A spec amendment adds keys or changes the precedence, or an operator finds a bounds rule too strict.

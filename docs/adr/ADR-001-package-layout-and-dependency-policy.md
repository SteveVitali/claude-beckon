# ADR-001: Package layout and dependency policy

- **Status:** Accepted
- **Date:** 2026-12-09
- **Ticket:** T1
- **Requirement ids:** REQ-AR-1, REQ-PL-3, REQ-F-4
- **Spec:** §3.1, §12, §14; manifest § Phase gates & ownership notes

## Context
T1 owns two shared decisions the whole chain builds on: the package layout and the dependency policy. Later
tickets add files inside these packages; a new top-level layout or a new dependency needs an ADR.

## Decision
- Module `github.com/SteveVitali/claude-beckon`, `go 1.23` (claude-readout's minimum); CI installs the
  version `go.mod` names.
- One main package, `cmd/claude-beckon`; `tools/` is reserved for development tools (T2's
  `tools/trace-capture`), which are not shipped. A test (`layout_test.go`) fails on any other main package.
- `internal/{agent,agent/claudecode,config,paths,spool,proc,state,store,daemon,policy,notify,focus,osa,presence,doctor,ui}`
  as the ticket lists, each with a package doc naming its spec section and owning ticket, plus one addition:
  `internal/platform`, which says whether the hook, daemon and adapters run on this OS and holds the shared
  `ErrUnsupported` (REQ-PL-3). Code needing OS-specific system calls goes behind build tags in the package that
  owns it, with a fallback file returning `platform.ErrUnsupported`, so every target compiles.
- Dependencies: `spf13/cobra` v1.10.2 and `pelletier/go-toml/v2` v2.4.3, as claude-readout (plus their
  indirect `spf13/pflag` and `inconshreveable/mousetrap`). Nothing else.
- No package in the binary's graph may be a network client, and no package of ours may import anything
  network-capable (`cmd/claude-beckon/deps_test.go`, with a negative fixture under `testdata/netclient`).

## Consequences
The command tree and package set are fixed now, so T2–T13 add behaviour without moving code. `internal/platform`
is one more package than the ticket listed; it is small and avoids each adapter inventing its own "unsupported"
error. Empty packages compile to nothing until filled.

## Alternatives considered
- Putting the platform check in `internal/paths` or `cmd`: mixes concerns, and adapters (T7, T8, T12) need it
  below `cmd`.
- Per-package `unsupported.go` files from day one: there is no OS-specific code yet, so they would be empty.

## Revisit trigger
A ticket needs a dependency beyond cobra and go-toml, a second shipped binary, or a package outside this list.

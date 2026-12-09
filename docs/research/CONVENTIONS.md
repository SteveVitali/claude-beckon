# Research & design note conventions

Shape required of every note under `docs/research/` and `docs/design/` (from the build-memory template
BM-SYNTH-02). Notes are `NN_<slug>.md` and frozen once written: a correction is a new note or an appended
`## Correction <date -u>` section, never a silent edit.

## File header (required)

```
# <NN>_<slug> — <title>

**Stream:** <ledger stream id, e.g. A>
**Researched:** <date -u +%F>
**Author:** <agent id>
**Ledger rows covered:** <the ledger row ids this note answers>
**Confidence overall:** high | medium | low
```

## Finding format (required for every material claim)

```
### F<n> — <short claim>

**Claim:** <one sentence>
**Status:** VERIFIED | PARTIALLY VERIFIED | UNVERIFIED | CONTRADICTED | INACCESSIBLE
**Evidence:** <URL(s) actually fetched or command actually run, with what they said>
**Retrieved:** <date -u +%FT%TZ, at the fetch>
**Implication for the spec:** <what the design must do about it>
**Outline delta:** CONFIRMS | CORRECTS | EXTENDS | CONTRADICTS <brief §/question> — <detail>
```

## Rules
1. Nothing cited that was not read; every material claim carries a fetched-source URL (or a local command) + date.
2. Every note ends with `## Open questions` and `## Spec requirements emitted` (numbered, each id
   `REQ-<STREAM>-<n>`).
3. A note answers ledger rows; it does not restate the plan/spec.
4. Status is honest: `UNVERIFIED`/`INACCESSIBLE` is a valid outcome, not a gap to paper over.
5. Local observations of the operator's machine are evidence too — cite the command and the time it ran.
6. First-pass notes written during the opening planning session (2026-12-09) record fetch times as the session
   window `2026-12-09T04:30Z–05:20Z` where an exact per-fetch stamp was not captured; later notes stamp each fetch.

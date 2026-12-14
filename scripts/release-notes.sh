#!/bin/sh
# The release notes of one version: its section of CHANGELOG.md, without the heading (CAP.3, seam S11).
#
#   scripts/release-notes.sh <version> [changelog]
#
# <version> is the tag (v1.2.3) or the version (1.2.3). Prints the body of the `## [1.2.3]` section and exits 0;
# exits 1 when the changelog has no such section or it is empty. Every publish passes its output to
# `goreleaser release --release-notes` after `tools/privacy-check.sh --text` has read it (RELEASING.md,
# .github/workflows/release.yml): GoReleaser's own changelog is filtered to nothing, so no commit subject is ever published.
set -eu

[ $# -ge 1 ] && [ $# -le 2 ] || { echo "usage: scripts/release-notes.sh <version> [changelog]" >&2; exit 2; }
v="${1#v}"
file="${2:-CHANGELOG.md}"
[ -r "$file" ] || { echo "release-notes: cannot read $file" >&2; exit 1; }
notes="$(awk -v head="## [$v]" '
  index($0, "## [") == 1 { on = (index($0, head) == 1); next }
  index($0, "[" ) == 1 && index($0, "]: ") > 0 { next }
  on { print }' "$file")"
# drop leading and trailing blank lines
notes="$(printf '%s\n' "$notes" | awk 'NF { seen = 1 } seen' | awk '{ a[NR] = $0 } NF { last = NR } END { for (i = 1; i <= last; i++) print a[i] }')"
[ -n "$notes" ] || { echo "release-notes: $file has no section for $v" >&2; exit 1; }
printf '%s\n' "$notes"

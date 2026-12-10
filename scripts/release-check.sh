#!/bin/sh
# Rehearses the release without releasing anything (REQ-TS-8, ADR-026).
#
# Runs `goreleaser release --snapshot --clean`, then checks what a real release
# depends on: the four published archives and the two Windows zips that are built
# but not published (REQ-PL-3, REQ-PL-4), checksums.txt covering exactly the
# published four, binaries that carry their version (and a `go install` build that
# reports `dev`), the Homebrew formula's terminal-notifier dependency, service and
# digests (REQ-F-6), and install.sh installing this very build from a local
# directory — and refusing a download whose checksum does not match.
#
#   scripts/release-check.sh [--skip-build]
#
# Publishes nothing, tags nothing, and touches no repository but this one.
set -eu

root="$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$root"

dist="$root/dist"
skip_build=0
failures=0

case "${1:-}" in
  --skip-build) skip_build=1 ;;
  '') ;;
  *) echo "usage: scripts/release-check.sh [--skip-build]" >&2; exit 2 ;;
esac

ok() { printf '  ok    %s\n' "$*"; }
# A check that did not run is reported as skipped, never as passed.
skip() { printf '  skip  %s\n' "$*"; }
bad() { printf '  FAIL  %s\n' "$*" >&2; failures=$((failures + 1)); }
section() { printf '\n%s\n' "$*"; }
contains() { # file, literal string, label
  if grep -qF -- "$2" "$1"; then ok "$3"; else bad "$3 — not found in $(basename "$1"): $2"; fi
}
sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1
  else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT TERM

# --- 1. build ----------------------------------------------------------------

section "snapshot build"
if [ "$skip_build" -eq 1 ]; then
  skip "build (--skip-build); reusing $dist"
else
  command -v goreleaser >/dev/null 2>&1 ||
    { echo "goreleaser is required: https://goreleaser.com/install/" >&2; exit 2; }
  # --snapshot is what makes this rehearsal unable to publish a release, a tag
  # or a tap commit.
  goreleaser release --snapshot --clean >"$work/goreleaser.log" 2>&1 || {
    tail -40 "$work/goreleaser.log" >&2
    echo "goreleaser release --snapshot --clean failed" >&2
    exit 1
  }
  ok "goreleaser release --snapshot --clean"
fi

[ -d "$dist" ] || { echo "no $dist directory; run without --skip-build" >&2; exit 1; }
version="$(sed -n 's/.*"version":"\([^"]*\)".*/\1/p' "$dist/metadata.json" | head -n 1)"
[ -n "$version" ] || { echo "could not read the version from $dist/metadata.json" >&2; exit 1; }
ok "version $version"

# --- 2. archives -------------------------------------------------------------

published="darwin_amd64 darwin_arm64 linux_amd64 linux_arm64"
section "archives (REQ-PL-4: darwin/linux × amd64/arm64 published; REQ-PL-3: Windows built, not published)"
for t in $published; do
  f="claude-beckon_${version}_${t}.tar.gz"
  if [ ! -f "$dist/$f" ]; then bad "missing archive: $f"; continue; fi
  tar -tzf "$dist/$f" >"$work/listing"
  missing=""
  for member in claude-beckon README.md LICENSE CHANGELOG.md; do
    grep -qx "$member" "$work/listing" || missing="$missing $member"
  done
  if [ -z "$missing" ]; then ok "$f"; else bad "$f lacks:$missing"; fi
done
for a in amd64 arm64; do
  f="claude-beckon_${version}_windows_${a}.zip"
  if [ -f "$dist/$f" ]; then ok "$f (built)"; else bad "missing Windows zip: $f"; fi
done

# --- 3. checksums ------------------------------------------------------------

section "checksums.txt (exactly the published archives)"
sums="$dist/checksums.txt"
if [ -f "$sums" ]; then
  for t in $published; do
    f="claude-beckon_${version}_${t}.tar.gz"
    want="$(sed -n "s/^\([0-9a-f]\{64\}\)  $f\$/\1/p" "$sums")"
    if [ -z "$want" ]; then bad "not listed: $f"
    elif [ "$want" = "$(sha256 "$dist/$f")" ]; then ok "digest matches: $f"
    else bad "digest differs: $f"; fi
  done
  n="$(grep -c . "$sums")"
  if [ "$n" = 4 ]; then ok "4 entries, no Windows zip"; else bad "checksums.txt has $n entries, want the 4 published archives"; fi
else
  bad "missing $sums"
fi

# --- 4. version stamping -----------------------------------------------------

section "version stamping"
case "$(uname -s)" in Darwin) host_os=darwin ;; Linux) host_os=linux ;; *) host_os='' ;; esac
case "$(uname -m)" in x86_64 | amd64) host_arch=amd64 ;; arm64 | aarch64) host_arch=arm64 ;; *) host_arch='' ;; esac
host_bin=''
if [ -n "$host_os" ] && [ -n "$host_arch" ]; then
  host_bin="$(find "$dist" -maxdepth 2 -type f -name claude-beckon -path "*_${host_os}_${host_arch}*" | head -n 1)"
fi
if [ -n "$host_bin" ]; then
  out="$("$host_bin" version)"
  case "$out" in
    "claude-beckon $version "*) ok "release binary: $out" ;;
    # An -X target that no longer exists silently leaves "dev" behind.
    *) bad "release binary does not report $version: $out" ;;
  esac
else
  skip "no host-native binary for $(uname -s)/$(uname -m)"
fi
if command -v go >/dev/null 2>&1; then
  GOBIN="$work/gobin" CGO_ENABLED=0 go install ./cmd/claude-beckon
  out="$("$work/gobin/claude-beckon" version)"
  case "$out" in
    "claude-beckon dev "*) ok "go install build: $out" ;;
    *) bad "a go install build should report dev: $out" ;;
  esac
else
  skip "go not on PATH: the go install build was not checked"
fi

# --- 5. Homebrew formula -----------------------------------------------------

section "Homebrew formula (REQ-F-1, REQ-F-6, REQ-F-9)"
formula="$dist/homebrew/Formula/claude-beckon.rb"
if [ -f "$formula" ]; then
  contains "$formula" 'depends_on "terminal-notifier" if OS.mac?' "terminal-notifier dependency, macOS only"
  contains "$formula" 'service do' "service block"
  contains "$formula" 'name macos: "homebrew.mxcl.claude-beckon", linux: "homebrew.claude-beckon"' "the service label REQ-F-9 reserves, pinned"
  contains "$formula" 'run [opt_bin/"claude-beckon", "daemon", "run"]' "the service runs daemon run from opt_bin"
  contains "$formula" 'keep_alive successful_exit: false' "restarted after a failure, as init's agent is"
  contains "$formula" 'bin.install "claude-beckon"' "installs the binary"
  contains "$formula" "version \"$version\"" "formula version"
  for t in $published; do
    f="claude-beckon_${version}_${t}.tar.gz"
    digest="$(sed -n "s/^\([0-9a-f]\{64\}\)  $f\$/\1/p" "$sums" 2>/dev/null)"
    # The url line is followed by its sha256 line.
    got="$(awk -v f="/$f\"" 'index($0, f) { getline; gsub(/[^0-9a-f]/, "", $2); print $2; exit }' "$formula")"
    if [ -n "$digest" ] && [ "$got" = "$digest" ]; then ok "formula digest for $t"; else bad "formula digest for $t: '$got' vs checksums '$digest'"; fi
  done
  if grep -q windows "$formula"; then bad "the formula names a Windows archive"; else ok "no Windows archive in the formula"; fi
else
  bad "missing $formula"
fi

# --- 6. install.sh against this build ----------------------------------------

section "install.sh, served from a local directory"
if [ -z "$host_os" ] || [ -z "$host_arch" ]; then
  skip "install.sh: no published archive for $(uname -s)/$(uname -m)"
else
  srv="$work/srv/v$version"
  mkdir -p "$srv"
  archive="claude-beckon_${version}_${host_os}_${host_arch}.tar.gz"
  cp "$dist/$archive" "$sums" "$srv/"
  run_install() { # prefix, download base; the rest are install.sh arguments
    p="$1"; base="$2"; shift 2
    HOME="$work/home" BECKON_INSTALL_DOWNLOAD_BASE="$base" BECKON_INSTALL_LATEST_URL="file:///nonexistent" \
      sh "$root/install.sh" --version "v$version" --prefix "$p" "$@"
  }

  if run_install "$work/dry" "file://$work/srv" --dry-run >"$work/out" 2>&1 && [ ! -e "$work/dry" ]; then
    ok "--dry-run writes nothing"
  else
    bad "--dry-run: $(cat "$work/out")"
  fi

  if run_install "$work/bin" "file://$work/srv" >"$work/out" 2>&1 &&
    "$work/bin/claude-beckon" version | grep -q "^claude-beckon $version "; then
    ok "installs and verifies $archive: $("$work/bin/claude-beckon" version)"
  else
    bad "install: $(cat "$work/out")"
  fi

  # A tampered archive: its digest no longer matches checksums.txt.
  bogus="$work/bogus/v$version"
  mkdir -p "$bogus"
  cp "$sums" "$bogus/"
  printf 'not the release\n' >"$bogus/$archive"
  if run_install "$work/bin2" "file://$work/bogus" >"$work/out" 2>&1; then
    bad "install.sh accepted an archive whose checksum does not match"
  elif grep -q 'checksum mismatch' "$work/out" && [ ! -e "$work/bin2/claude-beckon" ]; then
    ok "refuses a checksum mismatch and installs nothing"
  else
    bad "tampered archive: unexpected failure: $(cat "$work/out")"
  fi

  # An archive checksums.txt does not list.
  unlisted="$work/unlisted/v$version"
  mkdir -p "$unlisted"
  cp "$dist/$archive" "$unlisted/"
  awk -v a="$archive" '$2 != a' "$sums" >"$unlisted/checksums.txt"
  if run_install "$work/bin3" "file://$work/unlisted" >"$work/out" 2>&1; then
    bad "install.sh accepted an archive checksums.txt does not list"
  elif grep -q 'is not listed in checksums.txt' "$work/out" && [ ! -e "$work/bin3/claude-beckon" ]; then
    ok "refuses an unlisted archive and installs nothing"
  else
    bad "unlisted archive: unexpected failure: $(cat "$work/out")"
  fi
fi

# --- result ------------------------------------------------------------------

echo ""
if [ "$failures" -eq 0 ]; then
  echo "release-check: all checks passed for $version"
else
  echo "release-check: $failures check(s) FAILED for $version" >&2
  exit 1
fi

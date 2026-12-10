#!/bin/sh
# Installer for claude-beckon. Works two ways:
#   - from a clone:  ./install.sh
#   - via curl:      curl -fsSL https://raw.githubusercontent.com/SteveVitali/claude-beckon/main/install.sh | sh
#
# Downloads the release archive for this OS and architecture, verifies it against
# the release's checksums.txt (REQ-PL-4) and installs the binary. It changes nothing
# else: `claude-beckon init` is the command that installs hooks and the daemon
# service, and it says what it will change first (`init --dry-run`). Run
# `./install.sh --help` for the options.

set -eu

REPO="${BECKON_INSTALL_REPO:-SteveVitali/claude-beckon}"
PREFIX="${BECKON_INSTALL_PREFIX:-$HOME/.local/bin}"
VERSION="${BECKON_INSTALL_VERSION:-}"
# Both URLs can be pointed elsewhere so that scripts/release-check.sh can run the
# whole download path against a local snapshot build (file:// URLs), offline.
DOWNLOAD_BASE="${BECKON_INSTALL_DOWNLOAD_BASE:-https://github.com/$REPO/releases/download}"
LATEST_URL="${BECKON_INSTALL_LATEST_URL:-https://api.github.com/repos/$REPO/releases/latest}"
DRY_RUN=0

die() {
  echo "claude-beckon install: $*" >&2
  exit 1
}

need() {
  command -v "$1" >/dev/null 2>&1 || die "$1 is required but was not found on PATH."
}

# Written out rather than read back from "$0": under `curl ... | sh` there is no
# script file to read.
usage() {
  cat <<'EOF'
claude-beckon installer

Usage:
  ./install.sh [--version <tag>] [--prefix <dir>] [--dry-run]
  curl -fsSL <raw-url>/install.sh | sh
  curl -fsSL <raw-url>/install.sh | sh -s -- --dry-run

Options:
  --version <tag>   install this release, e.g. v1.0.0 (default: the latest)
  --prefix <dir>    install into <dir> (default: ~/.local/bin)
  --dry-run         print the plan and exit without downloading or writing
  -h, --help        this message

Environment (each flag has one):
  BECKON_INSTALL_VERSION, BECKON_INSTALL_PREFIX, BECKON_INSTALL_REPO
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version) [ $# -ge 2 ] || die "--version needs a value."; VERSION="$2"; shift 2 ;;
    --version=*) VERSION="${1#--version=}"; shift ;;
    --prefix) [ $# -ge 2 ] || die "--prefix needs a value."; PREFIX="$2"; shift 2 ;;
    --prefix=*) PREFIX="${1#--prefix=}"; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown argument: $1 (try --help)" ;;
  esac
done

# --- platform ----------------------------------------------------------------
# The four published targets of .goreleaser.yaml (cmd/claude-beckon/dist_test.go
# asserts the two agree). The Windows build is not published.

uname_s="$(uname -s)"
uname_m="$(uname -m)"

case "$uname_s" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  MINGW* | MSYS* | CYGWIN* | Windows_NT)
    die "Windows builds are not published (on Windows, status, watch, config and doctor run;
the hook, the daemon and focus do not). Build it with:
  go install github.com/SteveVitali/claude-beckon/cmd/claude-beckon@latest" ;;
  *) die "unsupported operating system: $uname_s (supported: macOS, Linux)." ;;
esac

case "$uname_m" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) die "unsupported architecture: $uname_m (supported: x86_64/amd64, arm64/aarch64)." ;;
esac

# --- what we would install ---------------------------------------------------

if [ -n "$VERSION" ]; then
  # The tag carries a leading v; the archive names do not.
  tag="$VERSION"
  case "$tag" in v*) ;; *) tag="v$tag" ;; esac
  bare="${tag#v}"
elif [ "$DRY_RUN" -eq 1 ]; then
  tag='<latest>'
  bare='<latest>'
else
  need curl
  tag="$(curl -fsSL "$LATEST_URL" |
    sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1)"
  [ -n "$tag" ] || die "could not resolve the latest release from $LATEST_URL."
  bare="${tag#v}"
fi

archive="claude-beckon_${bare}_${os}_${arch}.tar.gz"
url="$DOWNLOAD_BASE/$tag/$archive"
target="$PREFIX/claude-beckon"

if [ "$DRY_RUN" -eq 1 ]; then
  echo "claude-beckon install plan"
  echo "  platform: $os/$arch"
  echo "  version:  $tag"
  echo "  archive:  $archive"
  echo "  url:      $url"
  echo "  install:  $target"
  echo "dry run: nothing was downloaded, and nothing was written."
  exit 0
fi

# --- install -----------------------------------------------------------------

need curl
need tar

if command -v sha256sum >/dev/null 2>&1; then
  sha_cmd="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
  sha_cmd="shasum -a 256"
else
  die "neither sha256sum nor shasum was found; cannot verify the download."
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' INT TERM

echo "Downloading $archive ($tag)..."
curl -fsSL "$url" -o "$tmp/$archive" || die "download failed: $url"

# Checksum verification is not optional: this puts an executable on PATH that
# Claude Code then runs on every hook event.
curl -fsSL "$DOWNLOAD_BASE/$tag/checksums.txt" -o "$tmp/checksums.txt" ||
  die "could not download checksums.txt for $tag."
# An exact match on the file name field: the name is data, never a pattern.
expected="$(awk -v a="$archive" '$2 == a && $1 ~ /^[0-9a-f]+$/ && length($1) == 64 { print $1; exit }' "$tmp/checksums.txt")"
[ -n "$expected" ] || die "$archive is not listed in checksums.txt for $tag."
# shellcheck disable=SC2086 # sha_cmd is a command plus its flags, deliberately split.
actual="$($sha_cmd "$tmp/$archive" | cut -d' ' -f1)"
[ "$expected" = "$actual" ] ||
  die "checksum mismatch for $archive: expected $expected, got $actual. Nothing was installed."

tar -xzf "$tmp/$archive" -C "$tmp" claude-beckon ||
  die "could not extract claude-beckon from $archive."

mkdir -p "$PREFIX"
upgrade=0
[ -e "$target" ] && upgrade=1
# Copy to a temporary name and rename, so a binary that hooks and the daemon are
# running is replaced atomically rather than truncated under them.
cp "$tmp/claude-beckon" "$target.new"
chmod 0755 "$target.new"
mv "$target.new" "$target"

echo "Installed: $target ($("$target" version 2>/dev/null || echo "$tag"))"

case ":$PATH:" in
  *":$PREFIX:"*) ;;
  *)
    echo ""
    echo "NOTE: $PREFIX is not on your PATH. Add this to your shell profile:"
    echo "  export PATH=\"$PREFIX:\$PATH\""
    ;;
esac

if [ "$upgrade" -eq 1 ]; then
  echo ""
  echo "NOTE: a running daemon keeps the old binary until it restarts:"
  echo "  claude-beckon daemon stop && claude-beckon daemon start"
fi

if [ "$os" = darwin ] && ! command -v terminal-notifier >/dev/null 2>&1; then
  echo ""
  echo "NOTE: terminal-notifier was not found. beckon posts clickable banners through it:"
  echo "  brew install terminal-notifier"
  echo "(without it, banners come from osascript and a click does not focus the session)"
fi

cat <<'EOF'

Next steps:
  claude-beckon init --dry-run   # see what init would change
  claude-beckon init             # hooks in every Claude Code config dir + the daemon service
  claude-beckon doctor           # check every part of the install
  claude-beckon notify --test    # a sample banner; clicking it runs the real focus path
EOF

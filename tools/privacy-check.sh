#!/usr/bin/env bash
# privacy-check.sh — keep the operator's private text out of this public repo (ADR-020).
#
# usage: tools/privacy-check.sh --tree | --staged | --text <file|dir> | --self-test | --install-hook
#   --tree          every tracked file (working tree)
#   --staged        the files staged for the next commit, as staged
#   --text PATH     a file or directory outside git's view (a commit message, an export)
#   --self-test     prove the script's logic against a synthetic denylist in a temp repo
#   --install-hook  install pre-commit (--staged) and commit-msg (--text) hooks in this repo's shared hooks dir
#
# The denylist is never committed: ${BECKON_PRIVACY_DENYLIST:-$HOME/.config/claude-beckon-dev/denylist}.
# One fixed string per line, matched case-insensitively; '#' comment lines and blank lines are ignored; '\r' and
# surrounding whitespace are stripped, and a line that trims to empty is an error. The file must be mode 0600 and
# outside the product's config dir (~/.config/claude-beckon/, which `uninstall` tells the operator to delete).
# Each file is matched line by line and again with its paragraphs joined (whitespace collapsed, markdown escapes
# and continuation '>' dropped), so a string wrapped across lines is found; that hit names the paragraph's first
# line. A hit prints only `path:line: denylist entry #k`, never the text, and patterns reach git grep through a
# 0600 temp file (-f), never argv.
# Exit: 0 clean · 1 hit · 2 denylist missing, unreadable, not 0600, empty entry or no entry, or a scan error.
# bash 3.2 and POSIX tools only (macOS and ubuntu).
set -f
umask 077
LC_ALL=C
export LC_ALL

DENY="${BECKON_PRIVACY_DENYLIST:-$HOME/.config/claude-beckon-dev/denylist}"
MARK="beckon-privacy-check hook: written by tools/privacy-check.sh --install-hook"
SEP="$(printf '\001')"
TMP=""
cleanup() { [ -n "$TMP" ] && rm -rf "$TMP"; }
trap cleanup EXIT
trap 'exit 2' HUP INT TERM
die() { echo "privacy-check: $*" >&2; exit 2; }

load_denylist() {
  [ -f "$DENY" ] && [ -r "$DENY" ] || die "denylist missing or unreadable: $DENY (ADR-020; never green without it)"
  case "$(ls -ld -- "$DENY" | awk '{print $1}')" in
    -rw-------|-rw-------[@.]) ;;
    *) die "denylist must be mode 0600: $DENY" ;;
  esac
  local dir c
  dir="$(cd "$(dirname -- "$DENY")" && pwd -P)/" || die "cannot resolve $DENY"
  for c in "$HOME/.config/claude-beckon" ${XDG_CONFIG_HOME:+"$XDG_CONFIG_HOME/claude-beckon"}; do
    [ -d "$c" ] && c="$(cd "$c" && pwd -P)"
    case "$dir" in "$c"/*) die "the denylist must live outside the product's config dir $c" ;; esac
  done
  TMP="$(mktemp -d "${TMPDIR:-/tmp}/privacy-check.XXXXXX")" || die "mktemp failed"
  awk -v pat="$TMP/pat" -v low="$TMP/low" -v norm="$TMP/norm" '
    { gsub(/\r/, "") }
    $0 == "" || /^[ \t]*#/ { next }
    { sub(/^[ \t]+/, ""); sub(/[ \t]+$/, "") }
    $0 == "" { bad = NR; exit }
    { n++; print > pat; s = tolower($0); print s > low; gsub(/[ \t]+/, " ", s); print s > norm }
    END { if (bad) { print "line " bad; exit 3 } if (!n) exit 4 }' "$DENY" > "$TMP/why"
  case $? in
    0) ;;
    3) die "denylist entry on $(cat "$TMP/why") is empty after trimming: $DENY" ;;
    *) die "denylist has no entry: $DENY" ;;
  esac
}

# line_pass <pathspec> <git grep command…> — one git grep per entry, so a hit names its entry; appends
# path SEP line SEP k to the hits.
line_pass() {
  local k=0 e rc spec="$1"
  shift
  while IFS= read -r e; do
    k=$((k + 1))
    printf '%s\n' "$e" > "$TMP/one"
    "$@" --no-color -I -i -F -n -z -f "$TMP/one" -- "$spec" | tr '\000' '\001' | awk -F"$SEP" -v k="$k" -v s="$SEP" '{print $1 s $2 s k}' >> "$TMP/hits"
    rc=${PIPESTATUS[0]}
    [ "$rc" -le 1 ] || die "git grep failed (exit $rc)"
  done < "$TMP/pat"
}

# para_pass — reads files framed by SEP F SEP <path> lines on stdin; reports an entry found only once a
# paragraph's lines are joined (a single-line hit is the line pass's; while one line of a paragraph holds an entry,
# a wrapped copy of the same entry in that paragraph shows only after the first is fixed).
para_pass() {
  awk -v low="$TMP/low" -v norm="$TMP/norm" -v s="$SEP" '
    BEGIN { while ((getline l < low) > 0) R[++n] = l; n = 0; while ((getline l < norm) > 0) E[++n] = l }
    function flush(   i, j, one) {
      for (i = 1; np && i <= n; i++) if (index(J, E[i])) {
        one = 0; for (j = 1; j <= np; j++) if (index(L[j], R[i])) { one = 1; break }
        if (!one) print F s ps s i
      }
      np = 0; J = ""
    }
    index($0, s "F" s) == 1 { flush(); F = substr($0, 4); ln = 0; next }
    { ln++; raw = tolower($0) }
    raw ~ /^[ \t\r]*$/ { flush(); next }
    { t = raw; if (np) sub(/^[ \t>#\/*|-]+/, "", t); sub(/[ \t|]+$/, "", t); gsub(/\\/, "", t); gsub(/[ \t\r]+/, " ", t); sub(/^ /, "", t); sub(/ $/, "", t)
      if (!np) ps = ln; L[++np] = raw; J = (np == 1 ? t : J " " t) }
    END { flush() }' >> "$TMP/hits"
}

# para_files <reader…> — frames each file named in $TMP/list for para_pass; any read failure is exit 2.
para_files() {
  : > "$TMP/failed"
  while IFS= read -r f; do
    printf '\n%sF%s%s\n' "$SEP" "$SEP" "$f"; "$@" "$f" || echo "$f" >> "$TMP/failed"
  done < "$TMP/list" | para_pass
  [ "${PIPESTATUS[1]}" = 0 ] && [ ! -s "$TMP/failed" ] || die "cannot read every file for the paragraph pass"
}
blob() { git cat-file blob ":0:$1"; }

# report [keep-list] — prints the hits (only paths in keep-list, NUL-separated, when given) and sets the exit.
report() {
  local n
  if [ -n "${1:-}" ]; then
    tr '\000' '\n' < "$1" | awk -F"$SEP" 'NR == FNR { K[$0] = 1; next } ($1 in K)' - "$TMP/hits" > "$TMP/kept"
  else cp "$TMP/hits" "$TMP/kept"; fi
  sort -t "$SEP" -k1,1 -k2,2n -k3,3n -u "$TMP/kept" | awk -F"$SEP" '{print $1 ":" $2 ": denylist entry #" $3}'
  n="$(wc -l < "$TMP/kept" | tr -d ' ')"
  [ "$n" = 0 ] && return 0
  echo "privacy-check: denylist hit(s) above; replace them with placeholders (AGENTS.md § Privacy, ADR-020)" >&2
  exit 1
}

scan_tree() {
  git rev-parse --show-toplevel > /dev/null 2>&1 || die "not inside a git work tree"
  cd "$(git rev-parse --show-toplevel)" || die "cannot enter the work tree"
  : > "$TMP/hits"
  line_pass . git grep
  git grep --no-color -I -l -z -e '^' > "$TMP/files" || [ $? = 1 ] || die "git grep failed"
  tr '\000' '\n' < "$TMP/files" > "$TMP/list"
  para_files cat --
  report
}

scan_staged() {
  git rev-parse --show-toplevel > /dev/null 2>&1 || die "not inside a git work tree"
  cd "$(git rev-parse --show-toplevel)" || die "cannot enter the work tree"
  : > "$TMP/hits"
  git diff --cached --no-color --name-only --no-renames --diff-filter=ACMRT -z > "$TMP/staged" || die "git diff failed"
  [ -s "$TMP/staged" ] || return 0
  line_pass . git grep --cached
  git grep --no-color --cached -I -l -z -e '^' > "$TMP/files" || [ $? = 1 ] || die "git grep failed"
  tr '\000' '\n' < "$TMP/files" > "$TMP/files.nl"
  tr '\000' '\n' < "$TMP/staged" | awk 'NR == FNR { K[$0] = 1; next } ($0 in K)' - "$TMP/files.nl" > "$TMP/list"
  para_files blob
  report "$TMP/staged"
}

scan_text() {
  local tgt="$1" base spec pre
  [ -e "$tgt" ] || die "no such file or directory: $tgt"
  if [ -d "$tgt" ]; then base="$tgt"; spec=.; else base="$(dirname -- "$tgt")"; spec=":(literal)$(basename -- "$tgt")"; fi
  pre="${base%/}/"
  cd "$base" || die "cannot enter $base"
  unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
  : > "$TMP/hits"
  line_pass "$spec" git grep --no-index --no-exclude-standard
  git grep --no-color --no-index --no-exclude-standard -I -l -z -e '^' -- "$spec" > "$TMP/files" || [ $? = 1 ] || die "git grep failed"
  tr '\000' '\n' < "$TMP/files" > "$TMP/list"
  para_files cat --
  awk -F"$SEP" -v p="$pre" -v s="$SEP" '{print p $1 s $2 s $3}' "$TMP/hits" > "$TMP/h2" && mv "$TMP/h2" "$TMP/hits"
  report
}

# self_test — a synthetic planted title must be found by every mode, wrapped or not, without echoing it.
self_test() {
  local st me title fails=0 checks=0
  st="$(mktemp -d "${TMPDIR:-/tmp}/privacy-selftest.XXXXXX")" || die "mktemp failed"
  TMP="$st"
  me="$(cd "$(dirname -- "$0")" && pwd -P)/$(basename -- "$0")"
  title="zephyr quokka lantern"
  printf '# synthetic self-test denylist\n\n%s\r\n' "$title" > "$st/deny"
  chmod 600 "$st/deny"
  g() { git -C "$st/repo" -c user.name=privacy-self-test -c user.email=self-test@invalid -c commit.gpgsign=false "$@"; }
  leaked() {
    if awk 'tolower($0) ~ /zephyr|quokka|lantern/ {f = 1} END {exit !f}' "$st/out"; then
      echo "self-test FAIL: $1 printed the planted text" >&2; fails=$((fails + 1))
    fi
  }
  run() {   # run <want> <mode…>
    local want="$1" got
    shift
    (cd "$st/repo" && BECKON_PRIVACY_DENYLIST="${DL:-$st/deny}" bash "$me" "$@") > "$st/out" 2>&1
    got=$?
    checks=$((checks + 1))
    if [ "$got" != "$want" ]; then echo "self-test FAIL: $* exited $got, want $want" >&2; fails=$((fails + 1)); fi
    leaked "$*"
    if [ "$want" = 1 ] && ! awk -v w="${AT:-}" '/^[^ ]+:[0-9]+: denylist entry #1$/ && index($0, w) {f = 1} END {exit !f}' "$st/out"; then
      echo "self-test FAIL: $* did not print path:line: denylist entry #1 ${AT:-}" >&2; fails=$((fails + 1))
    fi
  }
  git init -q "$st/repo" || die "git init failed"
  printf 'intro\n\nsee the Zephyr\n> Quo\\kka |\n// lantern note\n' > "$st/repo/wrapped.md"
  ln -s clean.md "$st/repo/link.md"
  printf 'plain\n' > "$st/repo/clean.md"
  g add wrapped.md clean.md link.md && g commit -q --no-verify -m planted || die "git commit failed"
  AT="wrapped.md:3:" run 1 --tree
  run 1 --text "$st/repo/wrapped.md"
  run 1 --text "$st/repo"
  printf 'one %s line\n' "ZEPHYR QUOKKA LANTERN" > "$st/repo/staged.md"
  g add staged.md
  run 1 --staged
  GIT_CONFIG_PARAMETERS="'color.ui=always' 'color.grep=always'" run 1 --staged
  g rm -q --cached staged.md && rm -f "$st/repo/staged.md"
  printf 'x\n' >> "$st/repo/wrapped.md" && g add wrapped.md
  run 1 --staged
  g rm -q -f wrapped.md && g commit -q --no-verify -m removed || die "git commit failed"
  rm -f "$st/repo/link.md" && printf 'zephyr quokka lantern\n' > "$st/repo/link.md" && g add link.md
  run 1 --staged
  g rm -q -f link.md && g commit -q --no-verify -m unlinked || die "git commit failed"
  run 0 --tree
  run 0 --staged
  run 0 --text "$st/repo"
  DL="$st/missing" run 2 --tree
  DL="$st/missing" run 2 --staged
  printf 'ok entry\n \t\n' > "$st/empty-entry" && chmod 600 "$st/empty-entry"
  DL="$st/empty-entry" run 2 --tree
  printf '# only a comment\n\n' > "$st/no-entry" && chmod 600 "$st/no-entry"
  DL="$st/no-entry" run 2 --tree
  cp "$st/deny" "$st/loose" && chmod 644 "$st/loose"
  DL="$st/loose" run 2 --tree
  mkdir -p "$st/home/.config/claude-beckon" && cp -p "$st/deny" "$st/home/.config/claude-beckon/deny"
  HOME="$st/home" DL="$st/home/.config/claude-beckon/deny" run 2 --tree
  XDG_CONFIG_HOME="$st/home/.config" DL="$st/home/.config/claude-beckon/deny" run 2 --tree
  # the hooks: a foreign hook is kept; a global core.hooksPath stops; installed hooks refuse a planted commit
  printf '#!/bin/sh\nexit 0\n' > "$st/repo/.git/hooks/pre-commit"
  run 2 --install-hook
  rm -f "$st/repo/.git/hooks/pre-commit"
  printf '[core]\n\thooksPath = /nowhere\n' > "$st/gitconfig"
  GIT_CONFIG_GLOBAL="$st/gitconfig" run 2 --install-hook
  run 0 --install-hook
  printf 'a zephyr quokka\nlantern\n' > "$st/repo/hook.md" && g add hook.md
  checks=$((checks + 1))
  if (cd "$st/repo" && BECKON_PRIVACY_DENYLIST="$st/deny" g commit -q -m hook) > "$st/out" 2>&1; then
    echo "self-test FAIL: the pre-commit hook let a planted file through" >&2; fails=$((fails + 1))
  fi
  leaked pre-commit
  g rm -q -f hook.md
  checks=$((checks + 1))
  if (cd "$st/repo" && BECKON_PRIVACY_DENYLIST="$st/deny" g commit -q --allow-empty -m "Zephyr Quokka Lantern") > "$st/out" 2>&1; then
    echo "self-test FAIL: the commit-msg hook let a planted message through" >&2; fails=$((fails + 1))
  fi
  leaked commit-msg
  checks=$((checks + 1))
  if ! (cd "$st/repo" && BECKON_PRIVACY_DENYLIST="$st/deny" g commit -q --allow-empty -m clean) > "$st/out" 2>&1; then
    echo "self-test FAIL: the hooks refused a clean commit" >&2; fails=$((fails + 1))
  fi
  [ "$fails" = 0 ] || { echo "privacy-check self-test: $fails failure(s) in $checks checks" >&2; exit 1; }
  echo "privacy-check self-test: $checks checks passed (this proves the logic, not the denylist's coverage)"
}

install_hook() {
  local top sc scope val hd h me
  top="$(git rev-parse --show-toplevel 2>/dev/null)" || die "not inside a git work tree"
  if sc="$(git config --show-scope --get core.hooksPath)"; then
    scope="${sc%%	*}"; val="${sc#*	}"
    case "$scope" in global|system) die "core.hooksPath is set at $scope scope ($val): stop and ask the operator" ;; esac
    case "$val" in /*) hd="$val" ;; *) hd="$top/$val" ;; esac
  else
    hd="$(git rev-parse --path-format=absolute --git-common-dir)/hooks" || die "cannot find the git common dir"
  fi
  mkdir -p "$hd" || die "cannot create $hd"
  for h in pre-commit commit-msg; do
    if [ -e "$hd/$h" ] && ! awk -v m="$MARK" 'index($0, m) {f = 1} END {exit !f}' "$hd/$h"; then
      die "$hd/$h exists and was not written by this script; not overwriting it"
    fi
  done
  me="$(cd "$(dirname -- "$0")" && pwd -P)/$(basename -- "$0")"
  if [ "$me" != "$hd/beckon-privacy-check.sh" ]; then
    cp "$me" "$hd/beckon-privacy-check.sh.new" && chmod 755 "$hd/beckon-privacy-check.sh.new" &&
      mv -f "$hd/beckon-privacy-check.sh.new" "$hd/beckon-privacy-check.sh" || die "cannot copy the script into $hd"
  fi
  printf '#!/bin/sh\n# %s\nexec bash "$(dirname "$0")/beckon-privacy-check.sh" --staged\n' "$MARK" > "$hd/pre-commit.new"
  printf '#!/bin/sh\n# %s\nexec bash "$(dirname "$0")/beckon-privacy-check.sh" --text "$1"\n' "$MARK" > "$hd/commit-msg.new"
  for h in pre-commit commit-msg; do
    chmod 755 "$hd/$h.new" && mv -f "$hd/$h.new" "$hd/$h" || die "cannot write $hd/$h"
  done
  echo "privacy-check: installed pre-commit and commit-msg hooks in $hd (they cover every worktree sharing it)"
}

case "${1:-}" in
  --tree) load_denylist; scan_tree ;;
  --staged) load_denylist; scan_staged ;;
  --text) [ -n "${2:-}" ] || die "--text needs a file or directory"; load_denylist; scan_text "$2" ;;
  --self-test) self_test ;;
  --install-hook) install_hook ;;
  *) awk 'NR > 1 && !/^#/ {exit} NR > 2 {sub(/^# ?/, ""); print}' "$0" >&2; exit 2 ;;
esac

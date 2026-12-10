#!/bin/sh
# The clean-account install check (spec §16 M7 exit criterion; ADR-026):
#   brew install <formula> → brew services start claude-beckon → doctor
# on a throwaway machine (a GitHub Actions runner). It installs a daemon, so it
# refuses to run anywhere else.
#
#   scripts/brew-smoke.sh [--local <dist dir>] [--expect-version <v>] [--init-first] [--doctor-must-pass]
#
#   --local DIST        install the formula of a snapshot build (scripts/release-check.sh),
#                       from a local tap whose URLs point at DIST's archives; default:
#                       SteveVitali/tap/claude-beckon, the published formula
#   --expect-version V  `claude-beckon version` must report V
#   --init-first        run `claude-beckon init` before `brew services start` (the
#                       order README's Linux warning is about: one daemon must remain)
#   --doctor-must-pass  exit 1 when doctor FAILs a check (otherwise it is reported)
#
# Prints every step's evidence; writes doctor.json and smoke.txt into $SMOKE_OUT
# (default ./smoke-out). Exit 1 when the install, the service or the daemon fails.
set -eu

die() { echo "brew-smoke: $*" >&2; exit 1; }

[ "${GITHUB_ACTIONS:-}" = true ] || [ "${BECKON_SMOKE_THROWAWAY:-}" = 1 ] ||
  die "refusing to run: this installs claude-beckon and starts its daemon; run it on a throwaway machine (GITHUB_ACTIONS=true or BECKON_SMOKE_THROWAWAY=1)"

local_dist=""
expect=""
init_first=0
must_pass=0
while [ $# -gt 0 ]; do
  case "$1" in
    --local) [ $# -ge 2 ] || die "--local needs a value"; local_dist="$2"; shift 2 ;;
    --expect-version) [ $# -ge 2 ] || die "--expect-version needs a value"; expect="$2"; shift 2 ;;
    --init-first) init_first=1; shift ;;
    --doctor-must-pass) must_pass=1; shift ;;
    *) die "unknown argument: $1" ;;
  esac
done

out_dir="${SMOKE_OUT:-$PWD/smoke-out}"
mkdir -p "$out_dir"
log="$out_dir/smoke.txt"
: >"$log"
say() { printf '%s\n' "$*" | tee -a "$log"; }
step() { say ""; say "== $*"; }

export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_INSTALL_CLEANUP=1 HOMEBREW_NO_ENV_HINTS=1 HOMEBREW_NO_ANALYTICS=1
command -v brew >/dev/null 2>&1 || die "brew is not on PATH"
os="$(uname -s)"
step "machine: $os $(uname -m), $(brew --version | head -n 1), user $(id -un), HOME $HOME"

formula="SteveVitali/tap/claude-beckon"
if [ -n "$local_dist" ]; then
  local_dist="$(CDPATH='' cd -- "$local_dist" && pwd)"
  src="$local_dist/homebrew/Formula/claude-beckon.rb"
  [ -f "$src" ] || die "no formula at $src"
  brew tap-new --no-git beckon-smoke/local >/dev/null
  tap_dir="$(brew --repository beckon-smoke/local)"
  # The snapshot formula points at release URLs that do not exist; serve the
  # same archives from DIST instead.
  sed "s|https://github.com/SteveVitali/claude-beckon/releases/download/[^\"]*/|file://$local_dist/|" "$src" \
    >"$tap_dir/Formula/claude-beckon.rb"
  formula="beckon-smoke/local/claude-beckon"
  step "local tap: $formula (archives from $local_dist)"
fi

step "brew install $formula"
brew install "$formula" 2>&1 | tee -a "$log"
bin="$(brew --prefix)/bin/claude-beckon"
[ -x "$bin" ] || die "brew install left no $bin"
if [ "$os" = Darwin ]; then
  [ -x "$(brew --prefix)/bin/terminal-notifier" ] || die "terminal-notifier was not installed with the formula"
  say "terminal-notifier: installed as a dependency"
fi

step "claude-beckon version"
v="$("$bin" version)"
say "$v"
if [ -n "$expect" ]; then
  case "$v" in "claude-beckon $expect "*) say "version: ok ($expect)" ;; *) die "version: want $expect" ;; esac
fi

if [ "$os" = Linux ] && ! systemctl --user show-environment >/dev/null 2>&1; then
  # Neither `brew services` nor init's unit can run without a user manager; a
  # skipped leg is reported as skipped, never as passed.
  say ""
  say "SKIP: no systemd user manager here (systemctl --user show-environment fails):"
  say "      brew services, the daemon and doctor were not checked"
  exit 0
fi

if [ "$init_first" -eq 1 ]; then
  step "claude-beckon init (before brew services)"
  # A Claude Code config dir for init to put its hooks in; a runner has none.
  mkdir -p "$HOME/.claude"
  [ -f "$HOME/.claude/settings.json" ] || printf '{}\n' >"$HOME/.claude/settings.json"
  CLAUDE_BECKON_NO_NOTIFY=1 "$bin" init 2>&1 | tee -a "$log" || say "init exited non-zero"
fi

step "brew services start claude-beckon"
if ! brew services start claude-beckon 2>&1 | tee -a "$log"; then
  die "brew services start failed"
fi

step "the daemon"
running=""
i=0
while [ $i -lt 30 ]; do
  if "$bin" daemon status --json 2>/dev/null | grep -q '"running": true'; then running=1; break; fi
  i=$((i + 1))
  sleep 1
done
"$bin" daemon status 2>&1 | tee -a "$log" || true
brew services list 2>&1 | tee -a "$log" || true
[ -n "$running" ] || die "no daemon was running 30 s after brew services start"
n="$(pgrep -f 'claude-beckon daemon run' | wc -l | tr -d ' ')"
say "daemon processes: $n"
[ "$n" = 1 ] || say "WARNING: $n daemon processes (want 1)"

step "claude-beckon doctor"
set +e
"$bin" doctor 2>&1 | tee -a "$log"
"$bin" doctor --json >"$out_dir/doctor.json" 2>/dev/null
rc=$?
set -e
fails="$(grep -c '"status": "FAIL"' "$out_dir/doctor.json" || true)"
if [ "$rc" -eq 0 ]; then
  say "doctor: green (exit 0, no FAIL)"
else
  say "doctor: exit $rc, $fails FAIL"
  [ "$must_pass" -eq 0 ] || die "doctor FAILed (--doctor-must-pass)"
fi

step "brew services stop claude-beckon"
brew services stop claude-beckon 2>&1 | tee -a "$log" || say "brew services stop exited non-zero"
say ""
say "brew-smoke: done"

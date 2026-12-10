#!/bin/sh
# The clean-account install check (spec §16 M7 exit criterion; ADR-026):
#   brew install <formula> → brew services start claude-beckon → doctor
# on a throwaway machine (a GitHub Actions runner). It installs a daemon, so it
# refuses to run anywhere else.
#
#   scripts/brew-smoke.sh [--local <dist dir>] [--expect-version <v>] [--init-first | --init-after]
#                         [--doctor-must-pass [--allow-fail <check>]...]
#
#   --local DIST        install the formula of a snapshot build (scripts/release-check.sh),
#                       from a local tap whose URLs point at DIST's archives; default:
#                       SteveVitali/tap/claude-beckon, the published formula
#   --expect-version V  `claude-beckon version` must report V
#   --init-first        run `claude-beckon init` before `brew services start` (the
#                       order README's Linux warning is about): one daemon must remain,
#                       run by init's claude-beckon.service
#   --init-after        after doctor, run `claude-beckon init`, which must see Homebrew's
#                       service and install no service of its own (REQ-F-9): no LaunchAgent
#                       on macOS, no claude-beckon.service on Linux (ADR-027)
#   --doctor-must-pass  exit 1 when doctor FAILs a check (otherwise it is reported)
#   --allow-fail CHECK  with --doctor-must-pass, a FAIL of this one doctor check is reported
#                       as an exception of the machine and not counted (e.g. `notifier` on
#                       a Linux runner, which has no desktop notification server)
#
# Prints every step's evidence; writes doctor.json and smoke.txt into $SMOKE_OUT
# (default ./smoke-out). Exit 1 when the install, the service, the daemon or the service
# that runs it is wrong.
set -eu

die() { echo "brew-smoke: $*" >&2; exit 1; }

[ "${GITHUB_ACTIONS:-}" = true ] || [ "${BECKON_SMOKE_THROWAWAY:-}" = 1 ] ||
  die "refusing to run: this installs claude-beckon and starts its daemon; run it on a throwaway machine (GITHUB_ACTIONS=true or BECKON_SMOKE_THROWAWAY=1)"

local_dist=""
expect=""
init_first=0
init_after=0
must_pass=0
allowed=""
while [ $# -gt 0 ]; do
  case "$1" in
    --local) [ $# -ge 2 ] || die "--local needs a value"; local_dist="$2"; shift 2 ;;
    --expect-version) [ $# -ge 2 ] || die "--expect-version needs a value"; expect="$2"; shift 2 ;;
    --init-first) init_first=1; shift ;;
    --init-after) init_after=1; shift ;;
    --doctor-must-pass) must_pass=1; shift ;;
    --allow-fail) [ $# -ge 2 ] || die "--allow-fail needs a value"; allowed="$allowed|$2|"; shift 2 ;;
    *) die "unknown argument: $1" ;;
  esac
done

out_dir="${SMOKE_OUT:-$PWD/smoke-out}"
mkdir -p "$out_dir"
log="$out_dir/smoke.txt"
: >"$log"
say() { printf '%s\n' "$*" | tee -a "$log"; }
step() { say ""; say "== $*"; }
# logged CMD...: run it, show and keep its output, and return its exit status
# (a pipe into tee would return tee's).
logged() {
  set +e
  "$@" >"$out_dir/last.txt" 2>&1
  status=$?
  set -e
  cat "$out_dir/last.txt" | tee -a "$log"
  return $status
}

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
logged brew install "$formula" || die "brew install $formula failed"
bin="$(brew --prefix)/bin/claude-beckon"
[ -x "$bin" ] || die "brew install left no $bin"
if [ "$os" = Darwin ]; then
  [ -x "$(brew --prefix)/bin/terminal-notifier" ] || die "terminal-notifier was not installed with the formula"
  say "terminal-notifier: installed as a dependency"
fi

step "brew test $formula (the formula's own test block)"
logged brew test "$formula" || die "brew test $formula failed"
if [ -z "$local_dist" ]; then
  step "brew audit $formula (advisory)"
  logged brew audit --formula "$formula" || say "brew audit: findings above (advisory, not a failure)"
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
  # In CI the workflow sets one up; a skip there means that setup broke.
  [ "${GITHUB_ACTIONS:-}" != true ] || die "no systemd user manager on this runner"
  exit 0
fi

if [ "$init_first" -eq 1 ]; then
  step "claude-beckon init (before brew services)"
  # A Claude Code config dir for init to put its hooks in; a runner has none.
  mkdir -p "$HOME/.claude"
  [ -f "$HOME/.claude/settings.json" ] || printf '{}\n' >"$HOME/.claude/settings.json"
  logged env CLAUDE_BECKON_NO_NOTIFY=1 "$bin" init || say "init exited non-zero"
  want_service="claude-beckon.service"
elif [ "$os" = Darwin ]; then
  want_service="homebrew.mxcl.claude-beckon"
else
  # the formula pins `name linux: "homebrew.claude-beckon"`; the daemon reads
  # its unit from its cgroup (ADR-027). v1.0.0 recorded init's unit only, so
  # a smoke of the published 1.0.0 checks one daemon, not the unit it names.
  case "$v" in
    "claude-beckon 1.0.0 "*) want_service="" ;;
    *) want_service="homebrew.claude-beckon.service" ;;
  esac
fi

step "brew services start claude-beckon"
logged brew services start claude-beckon || die "brew services start failed"

step "the daemon"
running=""
i=0
while [ $i -lt 30 ]; do
  if "$bin" daemon status --json 2>/dev/null | grep -q '"running": true'; then running=1; break; fi
  i=$((i + 1))
  sleep 1
done
logged "$bin" daemon status || true
logged brew services list || true
[ -n "$running" ] || die "no daemon was running 30 s after brew services start"
# Let a refused second daemon (exit 2, retried by its service) come and go first.
sleep 5
n="$(pgrep -f 'claude-beckon daemon run' | wc -l | tr -d ' ')"
say "daemon processes: $n"
[ "$n" = 1 ] || die "$n daemon processes running, want exactly 1"
if [ -n "$want_service" ]; then
  if "$bin" daemon status --json | grep -q "\"service\": \"$want_service\""; then
    say "the daemon runs under $want_service"
  else
    die "the daemon does not run under $want_service"
  fi
fi
if [ "$os" = Linux ] && [ "$init_first" -eq 1 ]; then
  # Homebrew's unit cannot say RestartPreventExitStatus=2: its refused daemon
  # (exit 2) is restarted on failure until systemd's start limit stops it. It
  # must stop, not retry for ever (ADR-027): the restart count is the same
  # 15 s apart.
  unit=homebrew.claude-beckon.service
  sleep 10
  logged systemctl --user show --property=ActiveState,SubState,Result,NRestarts "$unit" || true
  r1="$(systemctl --user show --property=NRestarts --value "$unit")"
  sleep 15
  logged systemctl --user show --property=ActiveState,SubState,Result,NRestarts "$unit" || true
  r2="$(systemctl --user show --property=NRestarts --value "$unit")"
  say "Homebrew's unit restarts: $r1, then $r2 15 s later"
  [ "$r1" = "$r2" ] || die "Homebrew's unit keeps restarting the refused daemon ($r1 → $r2)"
fi

step "claude-beckon doctor"
logged "$bin" doctor || true
set +e
"$bin" doctor --json >"$out_dir/doctor.json" 2>/dev/null
rc=$?
set -e
# Each FAIL's check name, one per line (doctor --json is indented one space per level).
sed -n '/"check": /{N;s/.*"check": "\([^"]*\)",[[:space:]]*"status": "FAIL".*/\1/p;}' "$out_dir/doctor.json" >"$out_dir/fails.txt"
fails="$(grep -c . "$out_dir/fails.txt" || true)"
counted=0
while IFS= read -r check; do
  case "$allowed" in
    *"|$check|"*) say "doctor FAIL allowed on this machine: $check" ;;
    *) say "doctor FAIL: $check"; counted=$((counted + 1)) ;;
  esac
done <"$out_dir/fails.txt"
if [ "$rc" -eq 0 ]; then
  say "doctor: green (exit 0, no FAIL)"
elif [ "$fails" -eq 0 ]; then
  die "doctor exited $rc without a FAIL in its report"
else
  say "doctor: exit $rc, $fails FAIL ($counted not allowed)"
  [ "$must_pass" -eq 0 ] || [ "$counted" -eq 0 ] || die "doctor FAILed (--doctor-must-pass)"
fi

if [ "$init_after" -eq 1 ]; then
  step "claude-beckon init (after brew services): no service of its own"
  mkdir -p "$HOME/.claude"
  [ -f "$HOME/.claude/settings.json" ] || printf '{}\n' >"$HOME/.claude/settings.json"
  logged env CLAUDE_BECKON_NO_NOTIFY=1 "$bin" init || say "init exited non-zero"
  if [ "$os" = Darwin ]; then
    agent="$HOME/Library/LaunchAgents/com.claude-beckon.daemon.plist"
    defer="Homebrew's service homebrew.mxcl.claude-beckon runs the daemon"
  else
    agent="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/claude-beckon.service"
    defer="homebrew.claude-beckon.service runs the daemon"
  fi
  [ ! -e "$agent" ] || die "init installed $agent beside Homebrew's service (REQ-F-9)"
  grep -q "$defer" "$out_dir/last.txt" || die "init did not say it defers to Homebrew's service"
  say "init: deferred to Homebrew's service, no service of its own written"
  step "claude-beckon doctor (after init)"
  logged "$bin" doctor || say "doctor exited non-zero"
fi

step "brew services stop claude-beckon"
logged brew services stop claude-beckon || say "brew services stop exited non-zero"
n="$(pgrep -f 'claude-beckon daemon run' | wc -l | tr -d ' ')"
say "daemon processes after the stop: $n"
say ""
say "brew-smoke: done"

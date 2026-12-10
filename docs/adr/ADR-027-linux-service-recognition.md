# ADR-027: Linux recognises Homebrew's systemd unit by the lock holder, and the init-first restart loop is bounded by systemd

- **Status:** Accepted
- **Date:** 2026-12-10
- **Ticket:** CAP.3
- **Requirement ids:** REQ-CL-8, REQ-F-9, REQ-PL-2, REQ-CL-6
- **Spec:** §11.2, §12, §14

## Context
CAP.1 (seams S4, S5) found three Linux faults. `daemon status` printed "launchd is macOS only" for the systemd unit
whatever its state. With `brew services start claude-beckon` running the daemon as `homebrew.claude-beckon.service`,
doctor's daemon-service row warned "claude-beckon.service is not installed; run `claude-beckon init`", which is the
double service that the README and the formula caveats forbid. `daemon stop` also could not stop that daemon.
ADR-026 accepted that init cannot see Homebrew's unit on Linux. Two facts make this fixable:

1. The daemon's lock holder records the service that started it (ADR-015).
2. On Linux, a daemon reads its own unit from `/proc/self/cgroup`.

Homebrew's generated unit (`Library/Homebrew/service.rb`) names itself `homebrew.<formula>.service`. Its
`keep_alive successful_exit: false` becomes `Restart=on-failure` with no `RestartSec`, and Homebrew offers no
`RestartPreventExitStatus`. Manifest invariant 10 keeps reserved strings to spec Appendix D, and
`homebrew.claude-beckon.service` is not in Appendix D.

## Decision
- **Recognition by pattern.** A unit is "ours" when its name is `claude-beckon.service` or ends in
  `.claude-beckon.service` (`daemon.IsUnit`); no Homebrew literal is added. The daemon records its cgroup's last
  path element when it matches, so the lock holder says `homebrew.claude-beckon.service`.
- **`daemon status` on Linux** reads the systemd unit: active with pid, active, installed but not active, or not
  installed (`serviceState`). Other OSes say they have no daemon service.
- **init** (and `doctor --fix`, which runs the same step) installs no `claude-beckon.service` in two cases. Its
  step reports "Skipped" and names the command to use instead. The two cases:
  - a foreign unit holds the lock;
  - the last daemon ran under a foreign unit whose unit file is still installed (`state.json` plus the file).
- **`doctor --fix`** starts nothing after such a Skipped step on Linux.
- **doctor**:
  - a foreign unit running the daemon is OK;
  - both units present is a warning that names both remedies;
  - no daemon running, where the last daemon ran under a foreign unit that is still installed, is a warning that
    advises restarting that unit, not running init. Once `brew services stop` has removed its unit file, the
    advice is init again;
  - the default "not installed" advice names `brew services start` as the alternative to init, "not both".
- **`daemon stop`** refuses with exit 2 (REQ-CL-6) and prints `brew services stop claude-beckon` first (a
  `systemctl` stop alone is undone at the next login), then the unit's `systemctl` command.
- **`Restart`** (doctor's fix for a stale heartbeat) refuses in the same way, with
  `brew services restart claude-beckon`.
- **The init-first + brew case keeps exit 2.** When init's unit runs first and `brew services start` is added, the
  Homebrew unit's daemon is refused and exits 2. `Restart=on-failure` restarts it until systemd's default start
  limit (5 starts in 10 s) marks the unit failed, so the loop is bounded. CI's Linux brew rehearsal now checks that
  the unit's `NRestarts` stops growing (`scripts/brew-smoke.sh`, init-first leg). On macOS, launchd's 10 s
  retry with both labels loaded was already accepted (ADR-015 Consequences). doctor's both-loaded FAIL now prints
  the remedy (`brew services stop claude-beckon`).

## Consequences
- Recognition depends on two things:
  - the foreign daemon running, or the last daemon's record in `state.json`;
  - for that record, the unit file still being installed.

  A Homebrew unit that was installed and never started is not seen; the "not installed" advice then names both
  paths. Smoke runs of the published v1.0.0 cannot check the unit name, because that binary recorded only init's
  unit. `scripts/brew-smoke.sh` checks it from the next release on.
- A refused daemon still exits non-zero, so `systemctl --user status` shows the Homebrew unit as failed after the
  start limit. That is the visible signal to remove one of the two services.
- The cgroup-name pattern would also match a hand-written `foo.claude-beckon.service`, which is deliberate: any
  unit that runs our binary is a service manager to defer to.

## Alternatives considered
- **Exit 0 when refused under a service manager.** This would stop both loops at once, but REQ-CL-6 defines exit 2
  as "refused", and a clean exit would hide the double service from systemd and launchd. It is offered as an
  amendment option in D-CAP.1-1, not taken here.
- **Add `homebrew.claude-beckon.service` to Appendix D and match it literally.** That needs a spec amendment, and
  the pattern covers it without one.
- **A `restart_delay` in the formula's service block.** This only slows the loop, and it changes the published
  formula, which is out of scope here (no tap change in CAP.3).

## Revisit trigger
- Homebrew's unit naming changes, so it no longer ends in `.claude-beckon.service`.
- systemd's default start limit changes.
- CI's init-first leg shows `NRestarts` still growing.
- D-CAP.1-1's amendment chooses exit 0 for a refused managed daemon.

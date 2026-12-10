# GATE-G1 live checks: evidence (gatherer, not signer)

- Gathered by: claude-code/claude-opus-5-5 sub-agent of the orchestrator. Run window 2026-12-10T06:23:41Z–06:40:07Z (`date -u`).
- Install under test: `~/.local/bin/claude-beckon` g1-dogfood-ae25ad2, daemon pid 88912 (launchd `com.claude-beckon.daemon`), the whole run. The daemon was **not** restarted.
- No repo file, readout, ledger, DEFERRALS row, `settings.json` or LaunchAgent was edited. Nothing was signed.
- Raw files in this folder: `actions.log` (every action I took, `date -u`), `press-*.txt` (AX press timings), `after-*.txt` (read-only window state polled every 0.1 s after a press), `nclog.txt` (unified log: NotificationCenter "displaying as banner" / "notificaiton clicked", terminal-notifier "User activated" / `command:` / `command output`), `doctor-1.txt` (06:24:05Z), `doctor-2.txt` (06:39Z), `status-1.txt` and `status-2.txt`.

## Model: local stub, not the real model
- `CLAUDE_CONFIG_DIR=~/.claude-episteme claude -p --model haiku` at 06:25:36Z returned "You've hit your weekly limit · resets Dec 15". The account is rate-limited.
- Interactive test sessions were real Claude Code 2.1.341 TUIs on the episteme profile, so the live hooks applied through the shared `settings.json`. Model calls went to a local stub on 127.0.0.1:47931 (`/private/tmp/beckon-g1/bin/stub.py`):
  - a `PERM<tag>` prompt answers with a Bash `touch` tool_use;
  - a `SLOW<n>` prompt waits n s and then answers.
- Sessions ran with `--settings /private/tmp/beckon-g1/bin/perm-settings.json` (`ask: Bash(touch:*)`) and `--permission-mode default`.
- Background-session test: the real account (no stub). The Claude Code bg service has no gateway env, so a stub bg job (57ec931f) crashed at once ("No LLM gateway"). The real-account bg session failed each turn with `rate_limit`, which gave real StopFailure → "Turn failed · rate_limit" banners.

## Layer of every click below
- Each click is an Accessibility `AXPress` on the real Notification Center banner (`System Events › process NotificationCenter › … AXNotificationCenterBanner`).
- macOS logged each one as `NotificationCenter … notificaiton clicked`. Then terminal-notifier (launchedByLS=1) logged `User activated notification` and ran the stored `'…/claude-beckon' focus --banner <key>`.
- So the click path from macOS to terminal-notifier to focus was **live-executed**. **It was not a human finger.**
- Banner previews are set to "never" (doctor warn), so the AX tree shows only "terminal-notifier / Notification". I picked my own banner this way:
  - exactly one banner was on screen;
  - `guard.py` confirmed that every daemon `post` in the previous 8 s belonged to my session (by key, or cwd under /private/tmp/beckon-g1);
  - for the `notify --test` banner, there had been no daemon post at all.
- Afterwards, terminal-notifier's `command:` log line confirmed the key of every banner pressed.

## 1. REQ-PR-1 needs-input ≤ 3 s: PASS (5 runs)
Times are hook event `at` → daemon `post` decision `t` → NotificationCenter "displaying as banner". The 2 s grace is included.

| run | session | PermissionRequest at | post t | on screen | hook→post | hook→on screen |
|---|---|---|---|---|---|---|
| 1 | iTerm2 s1 (69901) | 06:27:35.802 | 06:27:37.878 | 06:27:38.001 | 2.08 s | 2.20 s |
| 2 | iTerm2 s1 | 06:29:41.040 | 06:29:43.108 | 06:29:43.214 | 2.07 s | 2.17 s |
| 3 | iTerm2 s1 | 06:30:52.147 | 06:30:54.298 | 06:30:54.403 | 2.15 s | 2.26 s |
| 4 | Terminal s1-cd (19183) | 06:32:44.707 | 06:32:47.483 | 06:32:47.589 | 2.78 s | 2.88 s |
| 5 | iTerm2 s1 (window minimized) | 06:35:13.640 | 06:35:15.691 | 06:35:15.798 | 2.05 s | 2.16 s |

- Raw evidence: `{"change":{…69901…,"at":"2026-12-10T06:27:35.802112Z","from":"working","to":"blocked","block":"permission"…` and then `{"decision":{…"op":"post","banner":{"key":"beckon.f37516324bf4","kind":"blocked","title":"[episteme] s1-f8","subtitle":"Needs your permission · Bash",…},"t":"2026-12-10T06:27:37.877919Z"}`.
- The banner was on screen: the AX tree had a window holding an `AXNotificationCenterBanner` at 06:27:38.034 (`ax-perm1.txt`), and NC logged `displaying as banner` for every run.

## 2. REQ-PR-2 finished ≤ 3 s: PASS (4 runs, run 3 close to the limit)
`min_turn` is 30 s (spec §5.1 REQ-PO-2; `config dump`).

| run | turn | Stop at | post t | on screen | Stop→post | Stop→on screen |
|---|---|---|---|---|---|---|
| 1 | episode 69 s, mostly waiting on the permission prompt | 06:28:44.855 | 06:28:45.159 | 06:28:45.279 | 0.30 s | 0.42 s |
| 2 | episode 35 s, same | 06:30:16.434 | 06:30:17.108 | 06:30:17.213 | 0.67 s | 0.78 s |
| 3 | SLOW35 (a pure 35 s model turn) | 06:32:00.725 | 06:32:03.472 | 06:32:03.688 | 2.75 s | **2.96 s** |
| 4 | SLOW33 | 06:36:29.088 | 06:36:30.982 | 06:36:31.091 | 1.89 s | 2.00 s |

- Negative checks: episodes of 30.7 ms, 14.6 ms and 22 s were skipped (`"op":"skip","reason":"episode 30.692ms < min_turn"`).
- Outlier, run 3: the decision was made at 06:32:01.260 (0.53 s after Stop). The terminal-notifier child process then took 2.2 s to start: its first log line came at 01.983, CHECKIN at 02.390, the notification center was up at 02.857. This is exec latency under load (load average about 4.5; T8 saw XProtect stalls too). Run 4 (1.89 s) and the Terminal PR-1 run (2.78 s) show the same stall.

## 3. REQ-PR-3 click → exact pane ≤ 1.5 s
- **iTerm2: PASS, live-executed via AX press.**
  - Setup: own window W1 (id 49911), s1 in tab 1, plain shell in tab 2. Tab 2 was current and iTerm2 was not frontmost.
  - The AX press at 06:30:54.641 landed on focus.json `{"at":"2026-12-10T06:30:54.880469Z","adapter":"iterm2","level":"pane","steps":["iTerm2 selected session 2E8421A9-…"],"ms":101}`. That is 0.24 s from the press.
  - Then: iTerm2 frontmost true, front window 49911, current session 2E8421A9 (s1).
- **Terminal.app: FAIL on first click. Stopped per the brief because a TCC Automation prompt appeared.**
  - The AX press at 06:32:47.877 on s1-cd's banner (beckon.4a66e2dedc04) made tccd log `Prompting for access to indirect object Terminal by terminal-notifier` at 06:32:48.189.
  - The alert panel opened at 06:32:49.378 (UserNotificationCenter). Focus waited 5 s and degraded: `"Terminal AppleScript: osascript did not answer within 5s (-1712)","activated com.apple.Terminal"`, ms 5074.
  - The panel was dismissed by a mouse click at 06:32:57.903 that **I did not make** (most likely the operator). I could not read which button was pressed (TCC.db is not readable).
  - doctor now warns: `focus automation terminal: … (-1712) … Allow it in System Settings › Privacy & Security › Automation (terminal-notifier → Terminal …)`.
  - I did not re-run the test. The tab-by-tty path for Terminal.app is still only engineered (T8 E3 C2 0.326 s).

## 4. Background session, two clicks: PASS, live-executed via AX press
- Setup: bg session `say hi` (job 5c414f8b, key `…episteme:72988:…`), real account. Its turn failed with rate_limit, which posted beckon.a5b331f96100 "Turn failed · rate_limit" at 06:37:05.695. `attach_terminal` is auto, which resolves to iTerm2.
- Disclosure: just before each press my script ran `tell application "iTerm2" to select window id 49911`. That made **my** window iTerm2's current window, so the attach tab could not land in the operator's window 203.
- Press 1 at 06:37:06.107 → `"adapter":"attach","level":"tab","steps":["opened an attach tab in iterm2 on /dev/ttys031"],"ms":466`, record at 06:37:06.957, 0.85 s from the press. W1 went from 2 tabs to 3. The tab ran `claude attach 5c414f8b` (pid 74509) and showed the session.
- Second banner: "say hi again" typed into the attach tab, which failed again and posted at 06:37:32.573. Tab 1 was current before the press.
- Press 2 at 06:37:33.010 → `"level":"pane","steps":["attach client pid 74509 on /dev/ttys031","iTerm2 selected session on /dev/ttys031"],"ms":197`, 0.40 s from the press. Tab count stayed at 3, window count stayed at 2, current session was 51330BF2 (ttys031). **The second press reused the tab.**

## 5. Minimized window comes back: PASS, live-executed via AX press
- Setup: W1 minimized (`miniaturized` true), tab 2 current.
- Press at 06:35:16.155. By 06:35:16.324 W1 was no longer minimized. By 06:35:17.036 iTerm2 was frontmost, W1 was at index 1, and the current session was s1 (2E8421A9).
- focus.json: ms 680, record at 06:35:16.982, which is 0.83 s from the press.

## 6. D-T7-1 `notify --test`: PASS, live-executed via AX press (2 runs)
- Setup: `claude-beckon notify --test` typed in own W1 tab 2 (ttys026). It printed `clicking it runs: '/Users/stevenvitali/.local/bin/claude-beckon' focus --banner beckon.4cedc00e5f92`. Tab 1 was current before each press.
- Run 1: press at 06:33:57.857. The log shows `User activated notification` / `command: '/Users/stevenvitali/.local/bin/claude-beckon' focus --banner beckon.4cedc00e5f92` / `command output: test banner for the terminal on /dev/ttys026: pane (iterm2)` (226 ms).
- Run 2: press at 06:34:52.335. At 06:34:52.516 iTerm2 was frontmost, W1 at the front, tab 2 current (178 ms).
- Run 1's later "iTerm2 not frontmost" reading was operator activity: in run 2, 2.9 s after the press, the front app became iTerm2 window 203 and then `(another app)` (`after-test2.txt`).

## 7. REQ-PR-4 background wait never shown as waiting: PASS (read-only, real sessions)
- `status` at 06:24 and 06:39 shows real sessions as `◐ … shell running`. Examples: `operator-session-B (Branch) [personal] 1 shell running iTerm2 w1t0p11`, `operator-session-C (Branch) [default] 1 shell running bg c54bdb05`. None shows `▲` or `○`.
- events.log has real Stops with background tasks going to `background`. For example, 52213 at 06:22:48.625 (`"from":"working","to":"background","cause":"stop"`), 65216 at 06:23:17, and 37768 at 06:23:34. None went to blocked, done or idle.
- Caveat: no banner fired at those Stops. REQ-PO-3's background-stop banner is T9 scope.

## 8. D-T8-2: `focus it2` row
- doctor at 06:24:05Z and at 06:39Z: `info  focus it2: no it2 (iTerm2 ships it from 3.7; this is 3.6.5): focus uses AppleScript`.
- Proposed new trigger: "owner: operator; trigger: the operator's iTerm2 reaches ≥ 3.7. At each later gate (G2 onward), check that doctor's `focus it2` row reads `it2 at <path>`, then click one iTerm2 banner and see `it2` in `focus last`. Until then REQ-B-3 stands at engineered."

## 9. Findings from the first minutes of the install
**(a) Startup burst of 5 stale "Asked you a question" banners at 06:22:17. Spec-conformant; not blocking; worth an operator decision.**
- REQ-A-10 and REQ-AR-7 seed each session from the registry before notifying.
- REQ-ST-8 runs the grace timer from the record's `statusUpdatedAt`, so a block seeded days ago has already passed its 2 s grace.
- REQ-PO-1 has no minimum duration and no exemption for seeded states.
- REQ-C-8 only stops re-posting a banner that is already listed. On a first install nothing is listed, so all 5 posted.
- The spec's mitigation is REQ-PO-8, the storm guard (more than 4 within 10 s becomes one digest). It would have collapsed these 6 posts (5 blocked plus 1 error, all within 0.62 s) into one digest. It is T9 scope and not built yet.
- Expect more: once T9 adds escalation (REQ-PO-4: 10m, 30m, 2h from the first post), these stale blocks will re-post 3 more times. One of the 5 (37768) was a fresh block from 19 s before start, so it was legitimate.
- Suggested operator question: should a block seeded at start that is older than some limit post at all, or post once as a digest?

**(b) "Exited unexpectedly" banner for `[episteme] … operator-session-A (5)`, clicked at 06:22:20, which opened an attach tab: a bug, not REQ-D-5. My recommendation is that it blocks PASS.**
- The session is **alive**:
  - pid 6659 is `claude bg-spare …`, started Wed Dec 9 15:36:10 EST (20:36:10Z);
  - `claude agents --json` lists e3a92343 / pid 6659 as `busy` / `blocked`;
  - its registry record has `status: shell`.
- Root cause is in `internal/agent/claudecode/registry.go` `procStart()`, lines 190–205:
  - the registry's `procStart` is UTC (`Wed Dec 9 20:36:10 2026`);
  - when it is more than 1 h from `startedAt`, the function reinterprets it as local time if that lands within 1 h;
  - a bg-spare is pre-forked and claimed later. This one was claimed at `startedAt` 02:12:12Z, 5.6 h after spawn;
  - the local reading (01:36:10Z) lands 36 min from `startedAt`, so the function picks it. The key becomes `…:6659:1796866570`, 5 h wrong;
  - liveness (REQ-AR-13: pid plus start time) then fails, and the daemon logs `"from":"background","to":"error","cause":"crash"`, a false REQ-PO-6.
- Spare 5649 has the same procStart and is unaffected, because it was claimed 9.7 h after spawn and the local reading misses the 1 h window. In EST, the bug hits any spare claimed 4–6 h after it spawned.
- **It recurs.** The session went `exited` → `drop` at 06:32:21. At 06:32:49 it was rediscovered as `…:6659:0` (new key, start 0). At 06:32:51 it crashed again and **beckon.97a4d4a6fdff was posted again at 06:32:52.9**; it is still in `terminal-notifier -list`. Expect this about every 10.5 min while the session lives. (`…:6659:0` with start 0 is a second oddity.)
- The click was a real Notification Center click and not mine. NC logged `[7C25ABC8] notificaiton clicked` at 06:22:19.949, 0.95 s after `User clicked to delete notification com.apple.BTMNotificationAgent`. That is a human dismissing the "Background Items Added" notice and then clicking the beckon banner.
- What focus did: the session was `error`, kind `background` with a job id, so focus picked the attach adapter (`opened an attach tab in iterm2 on /dev/ttys005`, 451 ms). It did not take REQ-CL-4's "exited or dropped → activate the `attach_terminal` app" fallback.
  - Read literally, a crashed session has exited, so this deviates from REQ-CL-4. Here it was the useful action, because the session was alive.
  - The tab no longer exists. iTerm2 gave ttys005 to my new window at 06:27, with "Last login: Thu Dec 10 01:22:20 on ttys005". The registry still shows `unwatched: true` with `updatedAt` 02:12:13Z, so the attach never registered as a watcher.
  - Whether it exited by itself or the operator closed it is unknown. I did not touch it.

**(c) `init` test banner removed as `stale` at 06:22:31 when the daemon restarted: conformant with ADR-017; not blocking.**
- ADR-017 says: "The daemon's start-up reconciliation removes it as stale."
- It is implemented in `policy.Reconcile`: any listed banner that is not health, not the digest, and not a live session's banner is removed (REQ-AR-7, REQ-C-8).
- The spec itself is silent. The cost is minor: a test banner not yet clicked disappears on a restart. Re-run `notify --test` if needed.

## 10. Other observations
- **Two banners clicked by someone else:** 06:22:19.949 (finding b) and 06:27:39.533, my own run-1 banner, 1.5 s after it appeared. My read-only AX dump script was walking that banner's AX tree at that moment; it reads attributes only, and the operator was active (`(another app)`), so I attribute the click to the operator. That click landed on s1's pane in 79 ms.
- **First Terminal.app click raises an Automation prompt (terminal-notifier → Terminal).**
  - This is the §15.3 risk. The REQ-CL-7 step 6 pre-flight covers only terminals that host live sessions at `init`, and Terminal hosted none.
  - The first Terminal click therefore always costs about 5 s plus a modal prompt. Consider pre-flighting every installed terminal, or a doctor row before the first use.
- **Mixed time zones in events.log:** many `decision.at` values and some `change.at` values are local (`2026-12-10T01:32:01.260462-05:00`) while others are `Z`. Same class as T8's `Script.At` fix. The data is correct but the form is inconsistent.
- **Headless sessions stay silent:** my `claude -p` (52181) went working → error(failure) → exited with no post. No headless key appears among the 19 posts in events.log.
- **Harness artifact, not a beckon bug:** Terminal.app, launched by my osascript, inherited the orchestrator pane's environment (ITERM_SESSION_ID, CLAUDE_AS_PROFILE=personal, CLAUDE_CODE_*). The first Terminal session then showed as `[personal] … iTerm2 w1t0p13` in status. I re-ran it with those variables removed, and it showed `[episteme] … Terminal ttys028`. One robustness point: status prefers an inherited `ITERM_SESSION_ID`, and the profile follows `CLAUDE_AS_PROFILE` over the config dir.
- `daemon.log` stayed at 0 bytes. Spool backlog 0, no bad files. No duplicate banners other than finding (b)'s recurrence. No errors.

## Focus actions and banners I caused (UTC; all on my own windows)
- Windows:
  - 06:27:01 created iTerm2 W1 (49911);
  - 06:29:10 tab 2;
  - 06:31:25 Terminal.app launched by `do script`, two windows of mine (49936 default, 49937);
  - 06:32:43 Terminal `set index` of 49936.
- Tab selects in W1: 06:33:51, 06:34:46, 06:35:08 (plus minimize), 06:37:30.
- Press-driven focus:
  - 06:30:54.641 W1 tab 1;
  - 06:32:47.877 Terminal (degraded to activating the app);
  - 06:33:57.857 W1 tab 2;
  - 06:34:52.335 W1 tab 2;
  - 06:35:16.155 W1 restored from minimized, tab 1;
  - 06:37:06.107 W1 plus a new attach tab (W1 raised first);
  - 06:37:33.010 W1 tab 3 (W1 raised first).
- Plus the operator's click at 06:27:39.533, which focused W1 tab 1.
- I never typed into, focused or closed anything of the operator's.
- Banners caused: 13 in total.
  - s1 (69901): 8 (4 needs-input, 4 finished);
  - s1-cd (19183): 1 needs-input;
  - bg `say hi` (72988): 2 "Turn failed · rate_limit";
  - `notify --test` (beckon.4cedc00e5f92): 2;
  - iTerm2 may also have shown its own Claude Code alerts.
  - At 06:39 `terminal-notifier -list ALL` shows none of mine. Only the operator's 5 are listed: 4 from 06:22:17 and 97a4d4a6fdff from 06:32:52.

## Cleanup and what is left open
- Removed:
  - bg job 5c414f8b stopped and removed; failed job 57ec931f removed;
  - s1 and s1-cd exited with `/exit`, and their shells exited;
  - W1 closed on its own;
  - both Terminal windows closed and Terminal quit (I had launched it);
  - stub stopped (port 47931 free).
- Left behind:
  - `/private/tmp/beckon-g1/` (scripts, logs, `perm-a*` touch files);
  - in `~/.claude-episteme`: a trust entry for `/private/tmp/beckon-g1/s1`, plus history and transcripts for the test sessions (normal Claude Code use of that profile).
- I did not answer or alter the TCC prompt. Its outcome (Allow or Don't Allow for terminal-notifier → Terminal) is unknown.
- Still open: D-T8-1's Terminal.app leg (pending the Automation answer); finding (b)'s fix; the operator's working day plus "continue".
- Note: in `actions.log`, line B0 says "PERMbg1" but the prompt actually sent was "SLOW40 then wait". The P1 time printed as "35.3NZ" because macOS `date` has no `%N`; it was about 06:27:35Z.

> Redacted 2026-12-10T09:08:58Z: 5 item(s) replaced by placeholders under ADR-020 (LEDGER GATE DECISIONS 2026-12-10T08:35:54Z); earlier commits keep the original text.

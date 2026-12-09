# claude-beckon — brief (S0, frozen)

**Recorded:** 2026-12-09T05:20:32Z (date -u at writing)
**Source:** operator's opening request in the planning session, verbatim below.

---

> Would it be possible for you to create a simple CLI tool of some sort that makes it so that any time a claude code
> CLI session either finishes a response or requests interactive feedback, the user gets a native macos notification
> taking user to the originating terminal session focus? basically, I want to get notified when I should check up on
> my very long running agent sessions. I often have ten or more of them running at once, and individual turns can
> take anywhere from 30 seconds, 30 minutes, to even 30 hours or more, and I want to get notified when turns complete
> or interactive input is requested by the agent. Ideally my terminal sessions also have some easy way at a glance to
> see whether a session is running/in-progress versus requesting input versus waiting for normal user feedback with
> inactive agent loop / no sub-agents / no shells / etc. Does this make sense? We may need to tailor this
> specifically for Claude Code and possibly specifically for iTerm on Mac. But to the extent we can make it terminal-
> app-agnostic, the better. For inspiration, perhaps you can study my Github projects SteveVitali/claude-readout,
> SteveVitali/claude-hibernate, and SteveVitali/claude-as. It would be in that family of tools, also published on my
> Homebrew tap and so on.. Note that the three model repos live locally at ~/claude-readout, ~/claude-hibernate,
> ~/claude-as. Please do some careful thinking, design, deep research on the web or elsewhere as necessary, and so on,
> and come back to me with a plan. Raise any questions or judgement calls, preferences, steering guidance, or anything
> else you need from me proactively and interactively as you go, to ensure that we are on the same page about what is
> required, its requirements, and so on. At the end of this first interactive process I want to have a rough sketch of
> our systems design and implementation spec, or at least a very high-level sketch of the design and high-level plan,
> with corroboration and so on as you see fit. Keep track of research/design/synthesis/etc. in local structured memory
> inside our empty new repo in a new sub-folder of ~/ as well as a meta-planning ledger of sorts, if this is helpful.
> Open the initial plan markdown draft in zed when ready for review and pause

## Founding questions extracted

1. How do we learn, reliably and immediately, that a Claude Code session finished a turn or needs input?
2. How do we post a native notification whose click focuses the exact originating terminal tab or pane?
3. How do we show, at a glance, whether each session is working, needs input, or is idle? Here "working" must
   include sub-agents, shells and background work, and "idle" means a genuinely quiescent agent loop.
4. How do we scale to 10+ concurrent sessions, with turns lasting from 30 s to 30 h+?
5. How do we fit the claude-readout / claude-hibernate / claude-as family (Homebrew tap, doctor, no surprises)?

## Fixed constraints (⚑)

- ⚑ Claude Code CLI is the target agent.
- ⚑ macOS native notifications; click → focus originating terminal session.
- ⚑ Member of the SteveVitali tool family; published on `SteveVitali/homebrew-tap`.
- ⚑ As terminal-agnostic as possible; iTerm2 on macOS is the primary environment.

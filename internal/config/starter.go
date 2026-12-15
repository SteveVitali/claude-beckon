package config

// Starter is the file `config edit` writes when there is none: spec §10's
// block verbatim, every key at its default with the comments that explain it.
// TestStarterIsSpecSection10 holds it to the spec.
const Starter = `[notify]
blocked = true
blocked_grace = "2s"
turn_done = true
min_turn = "30s"
background_stop = "always"      # always | after_grace | never   (Q-17)
background_grace = "10m"
errors = true
crashes = true
escalate = ["10m", "30m", "2h"]
suppress_when_focused = true
storm_threshold = 4
storm_window = "10s"
background_sessions = true
snippet = true
snippet_chars = 140

[notify.sounds]
blocked = "Glass"
done = "default"
error = "Basso"

[notifier]
macos = "terminal-notifier"     # terminal-notifier | osascript
linux = "dbus"                  # dbus | notify-send
terminal_notifier_path = ""     # "" = auto-discover (REQ-F-8)

[focus]
attach_terminal = "auto"        # auto | iterm2 | terminal | ghostty | wezterm | kitty
applescript_timeout = "5s"

[sources]
agents = ["claude-code", "codex", "devin"]   # the agents beckon watches
config_dirs = []                # extra config dirs; ~/.claude and ~/.claude-* are auto-discovered
registry_poll = "2s"
agents_poll = "30s"

[status]
line_when_idle = ""             # text --line prints when nothing needs attention
`

// Package focus resolves a session to its terminal and brings the operator
// there (spec §7): the adapter for the session's terminal, degrading from the
// exact pane or tab to activating the application to doing nothing, never
// failing a click (REQ-D-1). T8 shipped iTerm2, Terminal.app, background-session
// attach and the GUI-ancestor fallback; T10 Ghostty, tmux, WezTerm, kitty and
// the editors' terminals, each with its presence input (docs/CAPABILITIES.md).
package focus

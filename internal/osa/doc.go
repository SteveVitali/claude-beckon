// Package osa runs static AppleScript with data passed only through argv and a
// timeout on every call (spec §7, REQ-AR-12, REQ-D-12), and holds the
// injection-safety helpers every external call goes through: programs run by
// absolute path with separate argv elements and no shell, and the one place a
// line must reach a shell (a new terminal tab) quotes every word (CommandLine).
// T8 owns it (ADR-018).
package osa

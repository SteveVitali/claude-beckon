package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/presence"
	"github.com/SteveVitali/claude-beckon/internal/shim"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// REQ-PO-10 / REQ-AR-11: mute, unmute and snooze name a session by name,
// pid or key and spool one command for the daemon, never writing mutes.json
// themselves (single writer, invariant 2).
func TestMuteCommands(t *testing.T) {
	r := newMacRig(t)
	now := r.g.clock()
	for _, c := range []struct {
		args []string
		cmd  string
		for_ time.Duration
		says string
	}{
		{[]string{"mute", "drive build", "--for", "2h"}, spool.CmdMute, 2 * time.Hour, "muted drive build until "},
		{[]string{"mute", "99"}, spool.CmdMute, 0, "muted drive build until you unmute it"},
		{[]string{"unmute", r.session.Banner}, spool.CmdUnmute, 0, "unmuted drive build"},
		{[]string{"snooze", "/c:99:1"}, spool.CmdSnooze, 0, "snoozed drive build until its state next changes"},
		{[]string{"snooze", "drive build", "--for", "30m"}, spool.CmdSnooze, 30 * time.Minute, "or "},
	} {
		dir := spool.Dir(r.stateDir)
		before, _ := spool.ListCommands(dir)
		res := r.run(c.args...)
		after, _ := spool.ListCommands(dir)
		if res.code != 0 || !strings.Contains(res.stdout, c.says) || len(after) != len(before)+1 {
			t.Fatalf("%v: %+v, %d commands", c.args, res, len(after))
		}
		got, err := spool.ReadCommand(after[len(after)-1])
		if err != nil || got.Cmd != c.cmd || got.Banner != r.session.Banner ||
			(c.for_ == 0) != (got.Until == nil) || c.for_ > 0 && !got.Until.Equal(now.Add(c.for_).UTC().Truncate(time.Nanosecond)) {
			t.Errorf("%v: command %+v %v", c.args, got, err)
		}
		os.Remove(after[len(after)-1].Path)
	}
	if _, err := os.Stat(r.stateDir + "/mutes.json"); err == nil {
		t.Error("the CLI wrote mutes.json")
	}
	for _, bad := range [][]string{{"mute"}, {"mute", "nobody"}, {"unmute", "a", "--for", "1h"}, {"mute", "99", "--for", "-1h"}} {
		if res := r.run(bad...); res.code == 0 {
			t.Errorf("%v: exit 0", bad)
		}
	}
}

// The daemon's presence check (REQ-D-6, REQ-D-18) as `daemon run` wires it:
// ioreg for HID idle and the lock, the terminal's own read-only AppleScript
// for its current pane — exact argv through shims (REQ-TS-3).
func TestDaemonPresenceWiring(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the ioreg presence inputs are macOS's (machine_other.go reads none)")
	}
	r := newMacRig(t)
	if o := r.g.daemonOptions(r.g.exe, io.Discard); o.Suppress != nil || o.Presence != nil {
		t.Fatal("presence without ioreg")
	}
	ior := shim.New(t, filepath.Dir(r.osa.Path), "ioreg")
	ior.Answer("-c", `    "HIDIdleTime" = 2000000000`, 0)
	ior.Answer("-n", `      "IOConsoleLocked" = No`, 0)
	r.g.mac.ioreg = ior.Path
	wez := shim.New(t, filepath.Dir(r.osa.Path), "wezterm")
	r.g.mac.apps = focus.Apps{Bins: map[string][]string{focus.WezTerm: {wez.Path}}}
	o := r.g.daemonOptions(r.g.exe, io.Discard)
	p, ok := o.Suppress.(*presence.Checker)
	if !ok || o.Presence != p {
		t.Fatalf("daemon run's presence: suppress %T, seen poll %T", o.Suppress, o.Presence)
	}
	s := state.Session{Key: "k", Kind: agent.Interactive, Terminal: &state.Terminal{TTY: "/dev/ttys004",
		Env: map[string]string{"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w0t0p0:" + paneUUID}}}
	r.osa.Answer("", "front\t"+paneUUID+"\t/dev/ttys004", 0)
	if !p.Suppress(s, time.Now()) {
		t.Error("the operator at this pane is not present")
	}
	if got := ior.Argvs(); len(got) != 2 || strings.Join(got[0], " ") != "-c IOHIDSystem -k HIDIdleTime -d 4" ||
		strings.Join(got[1], " ") != "-n Root -d 1 -k IOConsoleLocked" {
		t.Errorf("ioreg %q", got)
	}
	if got := r.osa.Argvs(); len(got) != 1 || !slices.Equal(got[0], osa.Argv(focus.ITermCurrent)) {
		t.Errorf("osascript %q", got)
	}
	// the other terminals' inputs get the programs this Mac has (T10)
	if name, _, id, ok := p.Locate(map[string]string{"WEZTERM_PANE": "4"}, ""); !ok || name != focus.WezTerm || id != "4" {
		t.Errorf("WezTerm presence input: %q %q %v", name, id, ok)
	}
}

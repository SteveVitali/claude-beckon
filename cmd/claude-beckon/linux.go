package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// Linux tier-2 (REQ-PL-2, REQ-C-9, REQ-C-10; ADR-024): the daemon posts over
// D-Bus and runs `focus --banner <key>` when a banner is clicked; degraded
// mode posts with notify-send; the daemon is a systemd user service; focus
// reaches tmux, WezTerm and kitty panes and raises no window.

// linuxTools are the programs beckon runs on Linux. Only osGlobals sets
// them, so no test posts a real banner or drives a real terminal.
type linuxTools struct {
	// notifySend are where notify-send is looked for; apparmor is the root
	// its AppArmor profile is read under ("/"; "" in tests: not read).
	notifySend []string
	apparmor   string
	// apps locate the focus adapters' programs (tmux, wezterm, kitten).
	apps focus.Apps
	// cgroup is this process's cgroup file, which names the systemd unit
	// running it.
	cgroup string
}

func osLinuxTools(home string) *linuxTools {
	return &linuxTools{notifySend: notify.NotifySendSearch, apparmor: "/", apps: focus.LinuxApps(home),
		cgroup: "/proc/self/cgroup"}
}

// systemctlPaths are where systemctl is looked for: it is run by absolute
// path (REQ-C-7).
var systemctlPaths = []string{"/usr/bin/systemctl", "/bin/systemctl"}

// osSystemctl runs the real systemctl.
func osSystemctl(args ...string) ([]byte, error) {
	for _, p := range systemctlPaths {
		if _, err := os.Stat(p); err == nil {
			return exec.Command(p, args...).CombinedOutput()
		}
	}
	return nil, errors.New("systemctl is not installed: run `claude-beckon daemon run` from your session instead")
}

// lookup reads the process environment the commands see.
func (g *globals) lookup(k string) (string, bool) { return paths.Lookup(g.env, k) }

// linuxDelivery is the adapter on Linux (REQ-C-9): D-Bus, or notify-send
// with notifier.linux = "notify-send". Neither has a click handler here: the
// daemon and notify --test give it theirs.
func (g *globals) linuxDelivery(cfg config.Config) notify.Notifier {
	if cfg.Notifier.Linux == "notify-send" {
		return &notify.NotifySend{Path: notify.DiscoverNotifySend(g.linux.notifySend), AppArmor: g.linux.apparmor}
	}
	return &notify.DBus{Addr: notify.SessionBus(g.lookup)}
}

// clickFocus is what a clicked Linux banner runs: `claude-beckon focus
// --banner <key>` by absolute path, argv only (REQ-C-3, REQ-AR-12), the way a
// terminal-notifier click runs it on macOS.
func (g *globals) clickFocus(exe string) func(key string) {
	if g.click != nil {
		return g.click
	}
	return func(key string) {
		if notify.ValidKey(key) {
			_ = exec.Command(exe, "focus", "--banner", key).Run()
		}
	}
}

// withClick gives a Linux adapter its click handler, and the daemon's D-Bus
// adapter the file that keeps its banner ids across restarts.
func withClick(n notify.Notifier, click func(string), idFile string) {
	switch a := n.(type) {
	case *notify.DBus:
		a.OnClick, a.IDFile = click, idFile
	case *notify.NotifySend:
		a.OnClick = click
	}
}

// degradedDelivery is the adapter hook-post posts through (REQ-AR-10): on
// Linux notify-send, whose waiting child hears the click (the D-Bus adapter
// needs the daemon); elsewhere the configured one.
func (g *globals) degradedDelivery(cfg config.Config, exe string) notify.Notifier {
	if g.notifier != nil || g.goos != "linux" {
		return g.delivery(cfg, exe)
	}
	if cfg.NoNotify || g.linux == nil {
		return notify.None{}
	}
	return &notify.NotifySend{Path: notify.DiscoverNotifySend(g.linux.notifySend), AppArmor: g.linux.apparmor,
		OnClick: g.clickFocus(exe),
		IDFile:  notify.IDFilePath(paths.StateDir(g.env, g.home)), Bus: notify.SessionBus(g.lookup)}
}

// linuxNotifierStep is the notifier's init/uninstall/doctor step on Linux.
func (g *globals) linuxNotifierStep(cfg config.Config) doctor.Step {
	s := notify.LinuxStep{Adapter: cfg.Notifier.Linux, Bus: notify.SessionBus(g.lookup),
		IDFile: notify.IDFilePath(paths.StateDir(g.env, g.home))}
	if g.linux != nil {
		s.NotifySend, s.AppArmor = notify.DiscoverNotifySend(g.linux.notifySend), g.linux.apparmor
	}
	return s
}

// serviceUnit is the systemd unit running this process, "" when none: the
// last path element of a cgroup line ("0::/user.slice/…/claude-beckon.service"),
// when it is a claude-beckon service — init's own unit, or another service
// manager's for the same binary (Homebrew's `brew services` unit on Linux),
// so the lock and doctor can name it (REQ-F-9, ADR-027). A daemon run by hand
// from a terminal sits in the terminal's scope or service: no unit.
func serviceUnit(cgroupFile string) string {
	b, err := os.ReadFile(cgroupFile)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if i := strings.LastIndexByte(line, '/'); i >= 0 && daemon.IsUnit(line[i+1:]) {
			return line[i+1:]
		}
	}
	return ""
}

// linuxNotifyTest is notify --test on Linux: it posts the sample banner, then
// waits for the click and runs the focus a real banner's click runs.
func (g *globals) linuxNotifyTest(out io.Writer, cfg config.Config, exe string, kind notify.Kind) error {
	n := g.delivery(cfg, exe)
	t, err := g.testBanner(cfg, n, kind, exe)
	if err != nil {
		return err
	}
	clicked := make(chan string, 1)
	withClick(n, func(k string) {
		select {
		case clicked <- k:
		default:
		}
	}, "")
	via := "the test notifier"
	switch a := n.(type) {
	case *notify.DBus:
		via = "D-Bus (" + notify.NotifyName + ")"
		defer a.Close()
	case *notify.NotifySend:
		via = "notify-send"
	}
	if err := n.Post(t.banner); err != nil {
		return err
	}
	fmt.Fprintln(out, "posted a test banner through "+via)
	if c, ok := n.(notify.Checker); ok {
		if p := c.Check(); p != "" {
			fmt.Fprintln(out, "  "+p)
			return errors.New("the test banner cannot bring you back to this terminal")
		}
	}
	fmt.Fprintf(out, "  click it within %s: it runs %s\n", testWait, t.click)
	select {
	case k := <-clicked:
		fmt.Fprintln(out, "  clicked: bringing you to "+t.target)
		g.clickFocus(exe)(k)
	case <-time.After(testWait):
		fmt.Fprintln(out, "  not clicked within "+testWait.String()+"; the daemon's banners are clicked the same way")
	}
	return nil
}

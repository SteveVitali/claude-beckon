package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/agent/claudecode"
	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/proc"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// macTools are the macOS programs beckon runs to post. Only osGlobals sets
// them, so no test can post a real banner or register a real bundle.
type macTools struct {
	// search is where terminal-notifier is looked for (REQ-F-8).
	search     []string
	osascript  string
	lsregister string
	// iterm2 is iTerm2's Info.plist, for doctor (REQ-B-2).
	iterm2 string
	// open, ps and apps are what focus runs and reads (T8); agentOpts
	// configure the agent that builds a background session's attach command.
	open, ps  string
	apps      focus.Apps
	agentOpts []claudecode.Option
	// ioreg reads HID idle and the screen lock for the daemon's presence
	// check (T9); "" leaves presence off.
	ioreg string
	// appDirs are where SwiftBar and xbar are looked for, and defaults reads
	// SwiftBar's plugin folder (T11, REQ-UI-6).
	appDirs  []string
	defaults string
}

// testWait is how long `notify --test` waits for terminal-notifier: long
// enough for the operator to answer macOS's permission prompt.
var testWait = 60 * time.Second

const notifyLong = "notify --test posts a sample banner as the daemon would, through the configured\n" +
	"notifier. Clicking it runs the same `claude-beckon focus --banner …` command a real\n" +
	"banner runs, aimed at the session in this terminal, so it checks the whole click\n" +
	"path. The first post through terminal-notifier makes macOS ask whether it may\n" +
	"post notifications: answer the prompt, and this waits for you."

func newNotifyCmd(g *globals) *cobra.Command {
	var test bool
	var kind string
	cmd := &cobra.Command{
		Use:         "notify",
		Short:       "Post a sample banner whose click runs the real focus path",
		Long:        notifyLong,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{annotNative: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !test {
				return usageErrorf("notify needs --test")
			}
			if !slices.Contains([]string{"blocked", "done", "error"}, kind) {
				return usageErrorf("--kind %q: want blocked, done or error", kind)
			}
			return g.runNotifyTest(cmd.OutOrStdout(), notify.Kind(kind))
		},
	}
	cmd.Flags().BoolVar(&test, "test", false, "post a test banner for the current terminal session")
	cmd.Flags().StringVar(&kind, "kind", "blocked", "the banner to post: blocked, done or error")
	return cmd
}

// terminalNotifier is the discovered terminal-notifier, nil when there is
// none (or no macOS tools in this process).
func (g *globals) terminalNotifier(cfg config.Config, exe string) *notify.TerminalNotifier {
	if g.mac == nil || g.goos != "darwin" {
		return nil
	}
	p := notify.Discover(cfg.Notifier.TerminalNotifierPath, g.mac.search)
	if p == "" {
		return nil
	}
	return &notify.TerminalNotifier{Path: p, Exe: exe}
}

// delivery is the adapter the daemon and notify --test post through
// (REQ-C-1): terminal-notifier with the osascript fallback, or osascript
// alone when notifier.macos says so; on Linux D-Bus, or notify-send
// (linuxDelivery). Nothing posts elsewhere, with CLAUDE_BECKON_NO_NOTIFY, or
// in a test without tools.
func (g *globals) delivery(cfg config.Config, exe string) notify.Notifier {
	switch {
	case g.notifier != nil:
		return g.notifier
	case cfg.NoNotify:
		return notify.None{}
	case g.goos == "linux" && g.linux != nil:
		return g.linuxDelivery(cfg)
	case g.mac == nil || g.goos != "darwin":
		return notify.None{}
	case cfg.Notifier.MacOS == "osascript":
		return notify.Osascript{Path: g.mac.osascript}
	}
	return notify.NewMac(g.terminalNotifier(cfg, exe), notify.Osascript{Path: g.mac.osascript}, cfg.Notifier.TerminalNotifierPath)
}

// bootstrapStep is init's notifier step (REQ-CL-7 steps 5–6, REQ-C-5).
func (g *globals) bootstrapStep(cfg config.Config, exe string) notify.Bootstrap {
	s := notify.Bootstrap{GOOS: g.goos, Adapter: cfg.Notifier.MacOS, TN: g.terminalNotifier(cfg, exe),
		Configured: cfg.Notifier.TerminalNotifierPath}
	if g.mac != nil {
		s.LS = notify.LaunchServices{Path: g.mac.lsregister}
		s.Test = func(dry bool) doctor.Action {
			if dry {
				return doctor.Action{Outcome: doctor.Changed, Text: "would post a test banner (notify --test)"}
			}
			t, err := g.postTest(cfg, exe, notify.KindBlocked)
			switch {
			case err != nil:
				return doctor.Action{Outcome: doctor.Failed, Text: "test banner: " + err.Error()}
			case !t.finished:
				// Nothing is known to be posted yet: not a change.
				return doctor.Action{Outcome: doctor.Info, Text: t.summary(), Details: t.details()}
			}
			return doctor.Action{Outcome: doctor.Changed, Text: t.summary(), Details: t.details()}
		}
	} else {
		s.TN = nil
	}
	return s
}

// testPost is what one notify --test did.
type testPost struct {
	banner   notify.Banner
	click    string
	target   string
	via      string
	finished bool
	problem  string
}

func (t testPost) summary() string {
	if !t.finished {
		return "terminal-notifier is still waiting: macOS is asking whether it may post notifications; allow it"
	}
	return "posted a test banner through " + t.via
}

func (t testPost) details() []string {
	out := []string{"clicking it runs: " + t.click, "which brings you to " + t.target}
	if t.problem != "" {
		out = append(out, t.problem)
	}
	return out
}

func (g *globals) runNotifyTest(out io.Writer, kind notify.Kind) error {
	cfg, _ := g.loadConfig()
	exe, err := g.executable()
	if err != nil {
		return err
	}
	if g.goos == "linux" {
		return g.linuxNotifyTest(out, cfg, exe, kind)
	}
	t, err := g.postTest(cfg, exe, kind)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, t.summary())
	for _, d := range t.details() {
		fmt.Fprintln(out, "  "+d)
	}
	switch {
	case t.problem != "":
		return errors.New("the test banner cannot bring you back to this terminal")
	case !t.finished:
		return errors.New("the test banner is not confirmed: answer macOS's prompt, then run `claude-beckon notify --test` again")
	}
	return nil
}

// postTest posts the test banner for the session in this terminal: the live
// session this process runs under, else the one on this tty. Its key is the
// session's test key (state.TestBannerKey), so the click resolves to the
// session without replacing the session's own banner.
func (g *globals) postTest(cfg config.Config, exe string, kind notify.Kind) (testPost, error) {
	n := g.delivery(cfg, exe)
	t, err := g.testBanner(cfg, n, kind, exe)
	if err != nil {
		return t, err
	}
	b := t.banner
	t.via, t.finished = "osascript", true
	switch a := n.(type) {
	case *notify.Mac:
		t.via, t.finished, err = a.PostWaiting(b, testWait)
		if p := a.Fallback(); p != "" {
			t.problem = p
		}
	default:
		err = n.Post(b)
		if _, osa := n.(notify.Osascript); osa {
			t.problem = "notifier.macos is osascript: its banners have no click action"
		}
	}
	return t, err
}

// testBanner is the test banner for the session in this terminal, to be
// posted through n, and where its click leads.
func (g *globals) testBanner(cfg config.Config, n notify.Notifier, kind notify.Kind, exe string) (testPost, error) {
	if _, none := n.(notify.None); none {
		if cfg.NoNotify {
			return testPost{}, refused(errors.New("posting is switched off (CLAUDE_BECKON_NO_NOTIFY)"))
		}
		return testPost{}, refused(fmt.Errorf("no notifier on %s in this build", g.goos))
	}
	s, tty := g.currentSession(cfg)
	b := notify.Banner{Kind: kind, Title: "claude-beckon test", Sound: soundFor(cfg, kind),
		Subtitle: map[notify.Kind]string{notify.KindBlocked: "Needs your permission · Bash",
			notify.KindDone: "Finished · 1m 05s", notify.KindError: "Turn failed · rate_limit"}[kind]}
	t := testPost{target: "this terminal"}
	switch {
	case s != nil:
		b.Key = state.TestBannerKey(s.Key)
		t.target = "session " + sessionLabel(*s)
	case tty != "":
		b.Key = state.TestBannerKey("tty:" + tty)
	default:
		b.Key = state.TestBannerKey(fmt.Sprintf("pid:%d", os.Getppid()))
	}
	b.Body = "A test banner from claude-beckon. Click it to come back to " + t.target + "."
	t.banner = b
	t.click, _ = notify.ClickCommand(exe, b.Key)
	return t, nil
}

func soundFor(cfg config.Config, kind notify.Kind) string {
	switch kind {
	case notify.KindBlocked:
		return cfg.Notify.Sounds.Blocked
	case notify.KindDone:
		return cfg.Notify.Sounds.Done
	}
	return cfg.Notify.Sounds.Error
}

// currentSession is the live session this process runs under (an ancestor
// is its agent process), else the one whose terminal is this process's tty.
func (g *globals) currentSession(cfg config.Config) (*state.Session, string) {
	self := g.self
	if self == nil {
		self = func() ([]int, string) {
			var pids []int
			for _, p := range proc.Ancestry(os.Getpid()) {
				pids = append(pids, p.PID)
			}
			p, _ := proc.Lookup(os.Getpid())
			return pids, p.TTY
		}
	}
	pids, tty := self()
	v, err := g.loadView(cfg)
	if err != nil {
		return nil, tty
	}
	var byTTY *state.Session
	for i := range v.sessions {
		s := &v.sessions[i]
		if s.State == state.Exited {
			continue
		}
		if slices.Contains(pids, s.PID) {
			return s, tty
		}
		if tty != "" && s.Terminal != nil && s.Terminal.TTY == tty && byTTY == nil {
			byTTY = s
		}
	}
	return byTTY, tty
}

func sessionLabel(s state.Session) string {
	switch {
	case s.Name != "":
		return s.Name
	case s.Cwd != "":
		return filepath.Base(s.Cwd)
	}
	return fmt.Sprintf("pid %d", s.PID)
}

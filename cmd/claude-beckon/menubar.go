package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/store"
	"github.com/SteveVitali/claude-beckon/internal/ui"
)

// The menubar plugin (REQ-UI-6, ADR-023): `menubar install` writes
// ui.PluginName into SwiftBar's or xbar's plugin folder, `menubar uninstall`
// removes it, and the plugin step registered in installSteps lets init
// refresh an installed plugin, uninstall remove it (REQ-CL-9) and doctor
// report the apps and the plugin (REQ-CL-8). beckon never installs SwiftBar
// or xbar itself.

// DefaultsPath reads SwiftBar's plugin folder from its preferences.
const DefaultsPath = "/usr/bin/defaults"

// swiftbarDomain is SwiftBar's preferences domain (its bundle id).
const swiftbarDomain = "com.ameba.SwiftBar"

func newMenubarCmd(g *globals) *cobra.Command {
	menubar := group("menubar", "Install or remove the SwiftBar/xbar menubar plugin")
	var app string
	install := &cobra.Command{
		Use:   "install",
		Short: "Write the plugin into the menubar app's plugin folder",
		Long: "install writes " + ui.PluginName + " into SwiftBar's or xbar's plugin folder. The bar shows\n" +
			"how many sessions are blocked, failed, done, working and in the background; the\n" +
			"menu lists every session, and clicking one runs `claude-beckon focus --banner`\n" +
			"for it, as a banner click does. beckon never installs SwiftBar or xbar itself.",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{annotNative: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runMenubar(cmd.OutOrStdout(), app, doctor.Install)
		},
	}
	install.Flags().StringVar(&app, "app", "", "swiftbar or xbar (default: the one installed)")
	uninstall := &cobra.Command{
		Use:         "uninstall",
		Short:       "Remove the plugin",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{annotNative: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runMenubar(cmd.OutOrStdout(), "", doctor.Uninstall)
		},
	}
	render := &cobra.Command{
		Use:    "render",
		Short:  "Print the plugin's menu from `status --json` on stdin (the plugin runs it)",
		Args:   cobra.NoArgs,
		Hidden: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runMenubarRender(cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
	menubar.AddCommand(install, uninstall, render)
	return menubar
}

// menubarApp is one app that runs menubar plugins.
type menubarApp struct {
	name, title string
	// bundle is the installed application, "" when it is not installed.
	bundle string
	// dir is its plugin folder; "" when unknown, and why says why.
	dir, why string
}

// menubarApps are SwiftBar and xbar as this Mac has them; none off macOS.
func (g *globals) menubarApps() []menubarApp {
	if g.mac == nil || g.goos != "darwin" {
		return nil
	}
	find := func(name string) string {
		for _, d := range g.mac.appDirs {
			if p := filepath.Join(d, name+".app"); exists(p) {
				return p
			}
		}
		return ""
	}
	sb := menubarApp{name: "swiftbar", title: "SwiftBar", bundle: find("SwiftBar")}
	sb.dir, sb.why = g.swiftbarDir()
	xb := menubarApp{name: "xbar", title: "xbar", bundle: find("xbar"),
		dir: filepath.Join(g.home, "Library", "Application Support", "xbar", "plugins")}
	return []menubarApp{sb, xb}
}

// swiftbarDir is the plugin folder SwiftBar asks for at its first start.
func (g *globals) swiftbarDir() (dir, why string) {
	const unset = "SwiftBar has no plugin folder yet: open SwiftBar once and choose one"
	if g.mac.defaults == "" {
		return "", unset
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, g.mac.defaults, "read", swiftbarDomain, "PluginDirectory").Output()
	dir = strings.TrimSpace(string(out))
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		dir = filepath.Join(g.home, rest)
	}
	if err != nil || !filepath.IsAbs(dir) {
		return "", unset
	}
	return filepath.Clean(dir), ""
}

func (g *globals) runMenubar(out io.Writer, app string, mode doctor.Mode) error {
	if g.goos != "darwin" {
		return refused(errors.New("SwiftBar and xbar are macOS apps; `claude-beckon watch` works here"))
	}
	if app != "" && app != "swiftbar" && app != "xbar" {
		return usageErrorf("--app %q: want swiftbar or xbar", app)
	}
	exe, err := g.executable()
	if err != nil {
		return err
	}
	step := g.menubarStep(exe).(menubarStep)
	if mode == doctor.Install {
		chosen, err := pickApp(step.apps, app)
		if err != nil {
			return err
		}
		step.apps, step.create = []menubarApp{chosen}, true
	}
	rep := doctor.Run([]doctor.Step{step}, mode, doctor.Options{})
	rep.Write(out)
	switch rep.Worst() {
	case doctor.Failed:
		return errors.New("the plugin could not be changed; see above")
	case doctor.Refused:
		return refused(errors.New("the plugin was left alone; see above"))
	}
	return nil
}

// pickApp is the app `menubar install` writes to: --app's, else the one
// installed.
func pickApp(apps []menubarApp, want string) (menubarApp, error) {
	var installed []menubarApp
	for _, a := range apps {
		if a.bundle != "" && (want == "" || a.name == want) {
			installed = append(installed, a)
		}
	}
	switch {
	case len(installed) == 0 && want != "":
		return menubarApp{}, fmt.Errorf("%s is not installed; beckon never installs it", want)
	case len(installed) == 0:
		return menubarApp{}, errors.New("neither SwiftBar nor xbar is installed; beckon never installs them " +
			"(`claude-beckon watch` and `status` show the same rows)")
	case len(installed) > 1:
		return menubarApp{}, usageErrorf("both SwiftBar and xbar are installed: choose one with --app")
	case installed[0].dir == "":
		return menubarApp{}, errors.New(installed[0].why)
	}
	return installed[0], nil
}

// menubarStep is the plugin's install step (ADR-008). `menubar install`
// writes a missing plugin (create); init only refreshes one already in
// place, so an upgrade that moves the executable keeps the plugin working.
type menubarStep struct {
	exe string
	// stateDir is the state dir the plugin must name ("" for the default).
	stateDir string
	apps     []menubarApp
	create   bool
}

// script is the plugin's text.
func (s menubarStep) script() string {
	dir := ""
	if s.stateDir != "" {
		dir = doctor.ShellQuote(s.stateDir)
	}
	return ui.Plugin(doctor.ShellQuote(s.exe), dir)
}

func (menubarStep) Name() string { return "menubar plugin" }

// pluginState is what is at a plugin path.
type pluginState int

const (
	pluginAbsent pluginState = iota
	pluginCurrent
	pluginStale   // beckon's, for another executable or version
	pluginForeign // not beckon's
)

func (s menubarStep) state(path string) pluginState {
	b, err := os.ReadFile(path)
	switch {
	case err != nil:
		return pluginAbsent
	case string(b) == s.script():
		return pluginCurrent
	case bytes.Contains(b, []byte("\n"+ui.PluginMarker+"\n")):
		return pluginStale
	}
	return pluginForeign
}

func (s menubarStep) Install(o doctor.Options) doctor.Result {
	var r doctor.Result
	add := func(out doctor.Outcome, text string) {
		r.Actions = append(r.Actions, doctor.Action{Outcome: out, Text: text})
	}
	for _, a := range s.apps {
		if a.dir == "" {
			continue
		}
		p := filepath.Join(a.dir, ui.PluginName)
		st := s.state(p)
		switch {
		case st == pluginAbsent && !s.create:
			continue
		case st == pluginForeign:
			add(doctor.Refused, p+": not beckon's plugin; left alone")
			continue
		case !ui.PluginSafe(s.exe):
			add(doctor.Refused, fmt.Sprintf("%s: the executable path %q cannot go into a %s menu item", p, s.exe, a.title))
			continue
		case st == pluginCurrent && !o.Force:
			add(doctor.Unchanged, p+": up to date")
			continue
		}
		verb := map[pluginState]string{pluginAbsent: "wrote", pluginStale: "updated", pluginCurrent: "rewrote"}[st]
		if !o.DryRun {
			if err := writePlugin(p, s.script()); err != nil {
				add(doctor.Failed, p+": "+err.Error())
				continue
			}
		}
		add(doctor.Changed, fmt.Sprintf("%s: %s (%s shows it within seconds)", p, verb, a.title))
	}
	if len(r.Actions) == 0 {
		add(doctor.Info, "not installed (optional): `claude-beckon menubar install` adds it to SwiftBar or xbar")
	}
	return r
}

// writePlugin replaces path through a hidden temp file beside it, which
// neither app loads as a plugin.
func writePlugin(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".claude-beckon-*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o755) // the app runs it
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func (s menubarStep) Uninstall(o doctor.Options) doctor.Result {
	var r doctor.Result
	for _, a := range s.apps {
		if a.dir == "" {
			continue
		}
		p := filepath.Join(a.dir, ui.PluginName)
		act := doctor.Action{Outcome: doctor.Changed, Text: p + ": removed"}
		switch s.state(p) {
		case pluginAbsent:
			continue
		case pluginForeign:
			act = doctor.Action{Outcome: doctor.Skipped, Text: p + ": not beckon's plugin; left alone"}
		default:
			if !o.DryRun {
				if err := os.Remove(p); err != nil {
					act = doctor.Action{Outcome: doctor.Failed, Text: p + ": " + err.Error()}
				}
			}
		}
		r.Actions = append(r.Actions, act)
	}
	if len(r.Actions) == 0 {
		r.Actions = append(r.Actions, doctor.Action{Outcome: doctor.Unchanged, Text: "no plugin installed"})
	}
	return r
}

// Check is REQ-CL-8's SwiftBar/xbar presence, and the plugin's state.
func (s menubarStep) Check() []doctor.Finding {
	var out []doctor.Finding
	for _, a := range s.apps {
		p := filepath.Join(a.dir, ui.PluginName)
		st := pluginAbsent
		if a.dir != "" {
			st = s.state(p)
		}
		if a.bundle == "" && st == pluginAbsent {
			continue
		}
		app := doctor.Finding{Check: "menubar app", Status: doctor.OK, Evidence: a.title + " at " + a.bundle}
		if a.bundle == "" {
			app = doctor.Finding{Check: "menubar app", Status: doctor.Warn,
				Evidence: a.title + " is not installed, but its plugin folder holds " + ui.PluginName}
		} else if a.dir == "" {
			app.Evidence += "; " + a.why
		}
		out = append(out, app)
		plugin := map[pluginState]doctor.Finding{
			pluginAbsent:  {Status: doctor.Note, Evidence: "not installed: `claude-beckon menubar install` adds it"},
			pluginCurrent: {Status: doctor.OK, Evidence: p},
			pluginStale: {Status: doctor.Warn,
				Evidence: p + " runs another executable or version: run `claude-beckon menubar install`"},
			pluginForeign: {Status: doctor.Warn, Evidence: p + " is not beckon's plugin"},
		}[st]
		if a.dir != "" {
			plugin.Check = "menubar plugin (" + a.title + ")"
			out = append(out, plugin)
		}
	}
	if len(out) == 0 && len(s.apps) > 0 {
		out = append(out, doctor.Finding{Check: "menubar app", Status: doctor.Note,
			Evidence: "neither SwiftBar nor xbar is installed (optional; beckon never installs them)"})
	}
	return out
}

func (g *globals) menubarStep(exe string) doctor.Step {
	s := menubarStep{exe: exe, apps: g.menubarApps()}
	_, a := paths.Lookup(g.env, paths.EnvStateDir)
	_, b := paths.Lookup(g.env, "XDG_STATE_HOME")
	if a || b {
		s.stateDir = paths.StateDir(g.env, g.home)
	}
	return s
}

// runMenubarRender prints the plugin's menu from `status --json` on in;
// anything else (status failed) prints the failure menu. SwiftBar names
// itself in the plugin's environment (SWIFTBAR=1); xbar does not.
func (g *globals) runMenubarRender(in io.Reader, out io.Writer) error {
	o := ui.MenubarOpts{}
	if exe, err := g.executable(); err == nil && ui.PluginSafe(exe) {
		o.Exe = exe
	}
	if v, _ := paths.Lookup(g.env, "SWIFTBAR"); v != "" {
		o.SwiftBar = true
	}
	var st statusJSON
	b, err := io.ReadAll(io.LimitReader(in, 64<<20))
	if err == nil {
		err = json.Unmarshal(b, &st)
	}
	if err != nil || st.Schema != store.Schema {
		_, err = io.WriteString(out, ui.MenubarFailed(o))
		return err
	}
	o.Computed = st.Source == "computed"
	_, err = io.WriteString(out, ui.Menubar(st.Sessions, o, g.clock()))
	return err
}

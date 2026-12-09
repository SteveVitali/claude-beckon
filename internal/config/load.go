package config

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// Environment overrides (REQ-CF-2). CLAUDE_BECKON_CONFIG and
// CLAUDE_BECKON_STATE_DIR are locations and live in package paths.
const (
	EnvConfigDirs = "CLAUDE_BECKON_CONFIG_DIRS"
	EnvNotifier   = "CLAUDE_BECKON_NOTIFIER"
	EnvNoNotify   = "CLAUDE_BECKON_NO_NOTIFY"
)

// Source names for problems that do not come from a file.
const (
	SourceEnv   = "environment"
	SourceFlags = "flags"
)

// Options is everything Load reads from the outside world, so tests never
// touch the developer's real environment, home or config.
type Options struct {
	// Env reads the environment; nil is the process environment.
	Env paths.Env
	// Home is the home directory for the XDG fallback; "" asks the OS.
	Home string
	// Path is the --config flag.
	Path string
	// Flags is the flag layer: it sets the keys its command's flags name.
	Flags func(*Config)
}

// Report says where the configuration came from and what was wrong with it.
type Report struct {
	Path     string
	Exists   bool
	Problems Problems
}

// Load applies defaults → file → environment → flags (REQ-CF-2). It never
// fails: a file that cannot be read or parsed costs only that layer, a bad
// value costs only that key, and both are reported.
func Load(o Options) (Config, Report) {
	rep := Report{Path: paths.ConfigFile(o.Env, o.Home, o.Path)}
	var ps Problems

	c := Defaults()
	if w, exists, ok := readFile(rep.Path, c, &ps); exists {
		rep.Exists = true
		if ok {
			c = fromWire(w, c, rep.Path, &ps)
		}
	}
	c = envLayer(o.Env, c, &ps)
	if o.Flags != nil {
		next := c.clone()
		o.Flags(&next)
		noNotify := next.NoNotify
		c = fromWire(toWire(next), c, SourceFlags, &ps)
		c.NoNotify = noNotify
	}
	rep.Problems = ps
	return c, rep
}

// readFile decodes the config file over base. It decodes twice: strictly, to
// warn about keys this build does not know, and leniently, to take the rest —
// a file written for a newer version must still load (REQ-CF-1).
func readFile(path string, base Config, ps *Problems) (w wire, exists, ok bool) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return w, false, false
	}
	if err != nil {
		ps.errorf(path, "", "cannot be read: %v", err)
		return w, true, false
	}

	var strict wire
	var missing *toml.StrictMissingError
	if err := toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&strict); errors.As(err, &missing) {
		for _, e := range missing.Errors {
			ps.warnf(path, strings.Join(e.Key(), "."), "unknown key; ignored")
		}
	}

	w = toWire(base)
	if err := toml.Unmarshal(b, &w); err != nil {
		ps.errorf(path, "", "is not valid configuration TOML, so none of it is used: %v", err)
		return w, true, false
	}
	return w, true, true
}

func envLayer(env paths.Env, base Config, ps *Problems) Config {
	w := toWire(base)
	if v, ok := paths.Lookup(env, EnvConfigDirs); ok {
		w.Sources.ConfigDirs = slices.DeleteFunc(filepath.SplitList(v), func(s string) bool { return s == "" })
	}
	if v, ok := paths.Lookup(env, EnvNotifier); ok {
		// The two platforms' notifier names are disjoint, so the value
		// itself says which key it sets.
		switch {
		case slices.Contains(MacOSNotifiers, v):
			w.Notifier.MacOS = v
		case slices.Contains(LinuxNotifiers, v):
			w.Notifier.Linux = v
		default:
			ps.errorf(SourceEnv, EnvNotifier, "%q is not one of %s", v, quoteAll(append(slices.Clone(MacOSNotifiers), LinuxNotifiers...)))
		}
	}
	c := fromWire(w, base, SourceEnv, ps)
	if v, ok := paths.Lookup(env, EnvNoNotify); ok {
		// Set means "don't post" unless it is explicitly false: a typo here
		// must not post banners during a demo.
		off, err := strconv.ParseBool(v)
		c.NoNotify = err != nil || off
	}
	return c
}

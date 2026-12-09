package claudecode

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// claudeAsMarker is the file claude-as keeps in each of its profile dirs.
const claudeAsMarker = ".claude-as"

// ConfigDirs discovers Claude Code's config dirs the way claude-hibernate
// does (REQ-F-3): $CLAUDE_CONFIG_DIR, else ~/.claude, as the primary dir;
// ~/.claude as well when it exists; every sibling profile dir <dir>-<name>
// of either that holds a claude-as marker, a sessions/ or a projects/ dir;
// then the configured extra dirs (sources.config_dirs, or
// CLAUDE_BECKON_CONFIG_DIRS, which overrides it per REQ-CF-2). A dir is
// listed once, at its first finding. A path that is not absolute after "~"
// expansion is listed as not existing, so it is reported and never used.
func (a *Adapter) ConfigDirs() ([]agent.ConfigDir, error) {
	home := a.homeDir()
	if home == "" {
		return nil, errors.New("no home directory; set HOME")
	}
	var out []agent.ConfigDir
	index := map[string]int{}
	add := func(path, origin string, primary bool) {
		path = expandHome(path, home)
		usable := filepath.IsAbs(path)
		if usable {
			path = filepath.Clean(path)
		}
		if i, ok := index[path]; ok {
			out[i].Primary = out[i].Primary || primary && usable
			return
		}
		d := agent.ConfigDir{Path: path, Origin: origin, Primary: primary && usable}
		if usable {
			if b := filepath.Base(path); b == ".claude" || strings.HasPrefix(b, ".claude-") {
				d.Profile = profileOf(path) // REQ-ST-2's two patterns only
			}
			d.Exists = isDir(path)
			d.Marked = isFile(filepath.Join(path, claudeAsMarker))
		}
		index[path] = len(out)
		out = append(out, d)
	}

	def := filepath.Join(home, ".claude")
	envDir, hasEnv := paths.Lookup(a.env, envConfigDir)
	if hasEnv && !filepath.IsAbs(expandHome(envDir, home)) {
		add(envDir, agent.OriginEnv, false)
		hasEnv = false
	} else if hasEnv {
		add(envDir, agent.OriginEnv, true)
	}
	if !hasEnv || isDir(def) {
		add(def, agent.OriginDefault, !hasEnv)
	}
	bases := []string{def}
	if hasEnv {
		bases = append(bases, filepath.Clean(expandHome(envDir, home)))
	}
	for _, base := range bases {
		for _, s := range siblings(base) {
			add(s, agent.OriginProfile, false)
		}
	}
	for _, d := range a.extraDirs {
		if strings.TrimSpace(d) != "" {
			add(d, agent.OriginConfig, false)
		}
	}
	return out, nil
}

// DiscoverConfigDirs lists the config dirs beckon installs into: every
// discovered dir that exists, plus the primary one (REQ-AG-1).
func (a *Adapter) DiscoverConfigDirs() ([]string, error) {
	dirs, err := a.ConfigDirs()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range dirs {
		if d.Exists || d.Primary {
			out = append(out, d.Path)
		}
	}
	return out, nil
}

// siblings are the profile dirs <base>-<name> beside base, sorted. The
// directory is listed rather than globbed, so a home path holding glob
// metacharacters cannot change what matches.
func siblings(base string) []string {
	parent, prefix := filepath.Dir(base), filepath.Base(base)+"-"
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || len(name) == len(prefix) {
			continue
		}
		p := filepath.Join(parent, name)
		if !isDir(p) {
			continue
		}
		if isFile(filepath.Join(p, claudeAsMarker)) || isDir(filepath.Join(p, "sessions")) ||
			isDir(filepath.Join(p, "projects")) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// expandHome expands a leading "~" — a path a shell did not expand, as in a
// config file or a quoted variable.
func expandHome(p, home string) string {
	if p == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return p
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

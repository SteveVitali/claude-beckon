// Package paths resolves where claude-beckon keeps its files (spec §3.2, §10,
// Appendix D). Every function takes the environment and home directory as
// arguments so tests never read the developer's real ones.
package paths

import (
	"os"
	"path/filepath"
)

// Env reads one environment variable, reporting whether it is set.
type Env func(key string) (string, bool)

// OSEnv is the process environment.
func OSEnv(key string) (string, bool) { return os.LookupEnv(key) }

// Environment overrides for the two locations (REQ-CF-1, REQ-CF-2).
const (
	EnvConfig   = "CLAUDE_BECKON_CONFIG"
	EnvStateDir = "CLAUDE_BECKON_STATE_DIR"
)

// App is the directory name under the XDG bases.
const App = "claude-beckon"

// BackupSuffix names the copy of another program's file that beckon keeps
// beside it the first time it edits it (Appendix D:
// settings.json.claude-beckon-backup).
const BackupSuffix = ".claude-beckon-backup"

// Lookup returns the variable's value, treating set-but-empty as unset: an
// empty override is far more often a shell accident than a request for "".
func Lookup(env Env, key string) (string, bool) {
	if env == nil {
		env = OSEnv
	}
	v, ok := env(key)
	return v, ok && v != ""
}

// ConfigFile is the config file to read: the --config flag, then
// CLAUDE_BECKON_CONFIG, then ${XDG_CONFIG_HOME:-~/.config}/claude-beckon/config.toml.
func ConfigFile(env Env, home, flag string) string {
	if flag != "" {
		return flag
	}
	if p, ok := Lookup(env, EnvConfig); ok {
		return p
	}
	return filepath.Join(xdg(env, home, "XDG_CONFIG_HOME", ".config"), App, "config.toml")
}

// StateDir is CLAUDE_BECKON_STATE_DIR, else ${XDG_STATE_HOME:-~/.local/state}/claude-beckon.
func StateDir(env Env, home string) string {
	if p, ok := Lookup(env, EnvStateDir); ok {
		return p
	}
	return filepath.Join(xdg(env, home, "XDG_STATE_HOME", filepath.Join(".local", "state")), App)
}

// xdg applies the XDG rule: the variable when it is set to an absolute path,
// else the fallback under home. A relative XDG value is invalid by the spec
// and is ignored rather than resolved against an arbitrary working directory.
func xdg(env Env, home, key, fallback string) string {
	if v, ok := Lookup(env, key); ok && filepath.IsAbs(v) {
		return v
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, fallback)
}

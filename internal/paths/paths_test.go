package paths

import (
	"path/filepath"
	"testing"
)

func mapEnv(m map[string]string) Env {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestConfigFile(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "u")
	abs := filepath.Join(string(filepath.Separator), "x")
	cases := []struct {
		name string
		env  map[string]string
		flag string
		want string
	}{
		{"default", nil, "", filepath.Join(home, ".config", "claude-beckon", "config.toml")},
		{"xdg", map[string]string{"XDG_CONFIG_HOME": abs}, "", filepath.Join(abs, "claude-beckon", "config.toml")},
		{"relative xdg ignored", map[string]string{"XDG_CONFIG_HOME": "rel"}, "", filepath.Join(home, ".config", "claude-beckon", "config.toml")},
		{"env override", map[string]string{EnvConfig: "/e.toml", "XDG_CONFIG_HOME": abs}, "", "/e.toml"},
		{"empty env is unset", map[string]string{EnvConfig: ""}, "", filepath.Join(home, ".config", "claude-beckon", "config.toml")},
		{"flag beats env", map[string]string{EnvConfig: "/e.toml"}, "/f.toml", "/f.toml"},
	}
	for _, c := range cases {
		if got := ConfigFile(mapEnv(c.env), home, c.flag); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStateDir(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "u")
	abs := filepath.Join(string(filepath.Separator), "s")
	if got, want := StateDir(mapEnv(nil), home), filepath.Join(home, ".local", "state", "claude-beckon"); got != want {
		t.Errorf("default: got %q, want %q", got, want)
	}
	if got, want := StateDir(mapEnv(map[string]string{"XDG_STATE_HOME": abs}), home), filepath.Join(abs, "claude-beckon"); got != want {
		t.Errorf("xdg: got %q, want %q", got, want)
	}
	if got := StateDir(mapEnv(map[string]string{EnvStateDir: "/d", "XDG_STATE_HOME": abs}), home); got != "/d" {
		t.Errorf("override: got %q", got)
	}
}

package agent

// ConfigDir is one agent config dir found on this machine (REQ-F-3).
type ConfigDir struct {
	// Path is the directory, absolute and clean.
	Path string
	// Origin says why it was found: OriginDefault, OriginEnv,
	// OriginProfile or OriginConfig.
	Origin string
	// Profile is the profile name the dir's name gives (REQ-ST-2: ~/.claude
	// is "default", ~/.claude-<name> is <name>); empty for any other name.
	Profile string
	// Marked reports the agent's profile-manager marker (claude-as's
	// `.claude-as`) in the dir.
	Marked bool
	// Exists reports that the directory is there now.
	Exists bool
	// Primary marks the dir the agent uses when nothing says otherwise.
	// init installs into it even before it exists; every other dir is
	// installed into only when it exists.
	Primary bool
}

// Why a config dir was found.
const (
	OriginDefault = "default"     // the agent's default dir (~/.claude)
	OriginEnv     = "environment" // the agent's own env override (CLAUDE_CONFIG_DIR)
	OriginProfile = "profile"     // a sibling profile dir (~/.claude-<name>)
	OriginConfig  = "config"      // sources.config_dirs / CLAUDE_BECKON_CONFIG_DIRS
)

// HookEdit is one computed change to an agent's hook file. Its event lists
// name the agent's hook events.
type HookEdit struct {
	// Out is the file's new contents.
	Out []byte
	// Added, Updated and Removed name the events whose beckon handler was
	// added, rewritten, or removed.
	Added, Updated, Removed []string
}

// Changed reports whether the edit changes the file.
func (e HookEdit) Changed() bool { return len(e.Added)+len(e.Updated)+len(e.Removed) > 0 }

// HookState is what a hook file holds of beckon's handlers.
type HookState struct {
	// Installed names the events with exactly beckon's handler; Missing
	// those without one; Differs those whose beckon handler is not the one
	// init writes (an older version's, or edited by hand).
	Installed, Missing, Differs []string
	// Extra names events outside beckon's set that hold a beckon handler.
	Extra []string
	// Others are executables of handlers that look like beckon's
	// (claude-beckon + hook) but are not this binary: they are never
	// touched, only reported.
	Others []string
	// Disabled reports that the file switches the agent's hooks off.
	Disabled bool
}

// Complete reports whether every beckon handler is in place and exact.
func (s HookState) Complete() bool {
	return len(s.Missing) == 0 && len(s.Differs) == 0 && len(s.Extra) == 0
}

// Empty reports whether the file holds no beckon handler at all.
func (s HookState) Empty() bool {
	return len(s.Installed) == 0 && len(s.Differs) == 0 && len(s.Extra) == 0
}

// HookNoter is implemented by an installer whose agent needs a step from the
// operator before the handlers run (Codex's hook trust, REQ-AG-3); init and
// doctor print the note under the agent's hook file.
type HookNoter interface {
	HookNote() string
}

// HookInstaller is the install-side half of an adapter, used by init,
// uninstall and doctor (T3, ADR-008). It is separate from Agent, whose method
// set is the spec's (REQ-AG-1, ADR-004): the step framework needs the edit
// as data — to de-duplicate files shared by several config dirs, to show it
// under --dry-run and to back the file up — before anything is written.
type HookInstaller interface {
	// ConfigDirs lists the agent's config dirs with why each was found.
	ConfigDirs() ([]ConfigDir, error)
	// HookFile is the file in config dir dir that holds the agent's hooks.
	HookFile(dir string) string
	// EditHooks computes src with beckon's handlers for executable exe
	// installed (install) or removed, touching nothing else. force rewrites
	// handlers that are already exactly in place. An error means the file
	// is one it will not edit.
	EditHooks(src []byte, exe string, install, force bool) (HookEdit, error)
	// InspectHooks reports which of beckon's handlers for exe src holds.
	InspectHooks(src []byte, exe string) (HookState, error)
}

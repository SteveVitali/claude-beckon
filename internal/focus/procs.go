package focus

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/osa"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// PSPath is the ps that lists processes with their full command lines.
const PSPath = "/bin/ps"

// Proc is one process as ps lists it.
type Proc struct {
	PID, PPID int
	// TTY is the controlling terminal's path ("" for none).
	TTY string
	// Args is the command line, its words joined by spaces.
	Args string
}

// PS lists every process through ps (argv only, bounded by timeout).
func PS(path string, timeout time.Duration) ([]Proc, error) {
	out, err := osa.Exec(path, timeout, "-A", "-ww", "-o", "pid=,ppid=,tty=,args=")
	if err != nil {
		return nil, err
	}
	return ParsePS(out), nil
}

// ParsePS reads `ps -o pid=,ppid=,tty=,args=` output; lines it cannot read
// are skipped.
func ParsePS(out string) []Proc {
	var ps []Proc
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		p := Proc{PID: pid, PPID: ppid}
		if tty := f[2]; !strings.HasPrefix(tty, "?") && tty != "-" {
			p.TTY = "/dev/" + tty
		}
		// args is the rest of the line after the third field, as printed.
		rest := line
		for i := 0; i < 3; i++ {
			rest = strings.TrimLeft(rest, " \t")
			j := strings.IndexAny(rest, " \t")
			if j < 0 {
				break
			}
			rest = rest[j:]
		}
		p.Args = strings.TrimLeft(rest, " \t")
		ps = append(ps, p)
	}
	return ps
}

// processes lists the processes once per Focus run.
func (f *Focuser) processes() []Proc {
	if !f.listed && f.Procs != nil {
		f.procs, _ = f.Procs()
		f.listed = true
	}
	return f.procs
}

// appMarker is where a macOS application's executables live.
const appMarker = ".app/Contents/MacOS/"

// iTermServer is the path part of iTerm2's session server
// (~/Library/Application Support/iTerm2/iTermServer-<version>), the parent
// of its shells; iTermApp names the application it serves.
// argStart is an option argument on a command line: " -" then not a space.
var argStart = regexp.MustCompile(` -[^ ]`)

const (
	iTermServer = "/iTerm2/iTermServer-"
	iTermApp    = "/Applications/iTerm.app"
)

// appBundle is the outermost application bundle a command line's program
// runs from: the marker must be in the program's path, not an argument
// (a path may hold spaces, and " - " as in "Visual Studio Code -
// Insiders.app"; an argument follows " -x" or " /").
func appBundle(args string) (string, bool) {
	i := strings.Index(args, appMarker)
	if !strings.HasPrefix(args, "/") || i < 0 {
		return "", false
	}
	if pre := args[:i]; argStart.MatchString(pre) || strings.Contains(pre, " /") {
		return "", false
	}
	// the outermost bundle: a helper app inside one is not what the
	// operator sees
	return args[:strings.Index(args, ".app/")+len(".app")], true
}

// host is the terminal or editor an adapter drives that runs pid, else the
// path of the first application bundle above it (the GUI ancestor), else "".
func (f *Focuser) host(pid int) (term, app string) {
	app = guiAncestor(f.processes(), pid)
	return hostApps[filepath.Base(app)], app
}

// hostApps are the application bundles whose adapters need no environment:
// a tty, or the working directory, finds the session.
var hostApps = map[string]string{"iTerm.app": ITerm2, "Terminal.app": Terminal, "Ghostty.app": Ghostty,
	"Zed.app": Zed, "Visual Studio Code.app": VSCode, "Cursor.app": Cursor, "Grok Build.app": Cursor}

// hosted focuses the tab on tty in the terminal application above pid: by
// the tty where its adapter can, else that application. False when no
// application is found.
func (f *Focuser) hosted(r *Result, pid int, tty string) bool {
	switch term, app := f.host(pid); term {
	case ITerm2:
		f.iterm2(r, "", tty)
	case Terminal:
		f.terminal(r, tty)
	case Ghostty:
		f.ghostty(r, tty)
	default:
		if app == "" {
			r.step("no terminal application found above pid %d", pid)
			return false
		}
		f.activateApp(r, app)
	}
	return true
}

// guiAncestor walks from pid up the parent chain to the first process run
// from an application bundle and returns the bundle's path.
func guiAncestor(ps []Proc, pid int) string {
	byPID := make(map[int]Proc, len(ps))
	for _, p := range ps {
		byPID[p.PID] = p
	}
	for i := 0; i < 64 && pid > 1; i++ {
		p, ok := byPID[pid]
		if !ok {
			return ""
		}
		if strings.Contains(p.Args, iTermServer) {
			// iTerm2's session server, reparented to launchd once
			// iTerm2 restarts
			return iTermApp
		}
		if bundle, ok := appBundle(p.Args); ok {
			return bundle
		}
		pid = p.PPID
	}
	return ""
}

// attachClient is a running `claude attach <job>` (or `claude-as <profile>
// attach <job>`) on a terminal: the background session's attach tab
// (note 13 F2). The newest one wins.
func attachClient(ps []Proc, job string) (Proc, bool) {
	var best Proc
	found := false
	for _, p := range ps {
		if p.TTY == "" || !attaches(p.Args, job) {
			continue
		}
		if !found || p.PID > best.PID {
			best, found = p, true
		}
	}
	return best, found
}

// attaches reports whether a command line is a claude program attaching to
// job: claude (or claude-as <profile>, or either run by an interpreter),
// then its options, then `attach <job>`. claude-as execs claude with
// --settings <file> in front, so options and their values are skipped.
func attaches(args, job string) bool {
	w := strings.Fields(args)
	if len(w) > 0 && interpreters[filepath.Base(w[0])] {
		w = w[1:]
	}
	if len(w) == 0 {
		return false
	}
	switch filepath.Base(w[0]) {
	case "claude":
		w = w[1:]
	case "claude-as":
		if len(w) < 2 {
			return false
		}
		w = w[2:]
	default:
		return false
	}
	for i := 0; i < len(w); i++ {
		switch {
		case valueFlags[w[i]]:
			i++
		case strings.HasPrefix(w[i], "-"):
		default:
			return w[i] == "attach" && i+1 < len(w) && w[i+1] == job
		}
	}
	return false
}

// interpreters run claude-as (a bash script) or claude (node, for an npm
// install) as their first argument.
var interpreters = map[string]bool{"bash": true, "sh": true, "zsh": true, "node": true, "env": true}

// valueFlags are the claude options before a subcommand that take a value.
var valueFlags = map[string]bool{"--settings": true, "--setting-sources": true, "--model": true,
	"--mcp-config": true, "--add-dir": true, "--agent": true, "--permission-mode": true}

// TestTerminal resolves the key `notify --test` posts for a terminal with no
// session (ADR-017): "test:tty:<tty>", else "test:pid:<the shell's pid>". It
// returns what matched and the terminal as an interactive target, or "" and
// nil.
func (f *Focuser) TestTerminal(key string) (string, *Target) {
	for _, p := range f.processes() {
		switch {
		case p.TTY != "" && state.TestBannerKey("tty:"+p.TTY) == key:
			return "test banner for the terminal on " + p.TTY, &Target{Kind: agent.Interactive, PID: p.PID, TTY: p.TTY}
		case state.TestBannerKey("pid:"+strconv.Itoa(p.PID)) == key:
			return "test banner for the terminal of pid " + strconv.Itoa(p.PID),
				&Target{Kind: agent.Interactive, PID: p.PID, TTY: p.TTY}
		}
	}
	return "", nil
}

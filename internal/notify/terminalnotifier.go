package notify

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/paths"
)

// Waits on terminal-notifier (REQ-C-11): a post returns in about 0.11 s
// (note 14 F2) and the daemon waits at most PostWait for it; the queries
// (-list, -remove, -diagnose, -version) get QueryTimeout.
const (
	PostWait     = 2 * time.Second
	QueryTimeout = 10 * time.Second
)

// MinTerminalNotifier is the oldest major version beckon posts with: 3.0
// moved to UserNotifications and kept click actions; 2.x clicks break on
// current macOS (note 03 F1, F2).
const MinTerminalNotifier = 3

// exitNotAuthorized is terminal-notifier's exit status when notifications
// are not allowed for it (3.x TNExitNotAuthorized).
const exitNotAuthorized = 3

// ErrNotAuthorized: macOS does not let terminal-notifier post.
var ErrNotAuthorized = errors.New("terminal-notifier is not allowed to post notifications")

// TerminalNotifier is the macOS delivery adapter (REQ-C-1, REQ-C-11): one
// replaceable banner per key (-group), cleared with -remove and listed with
// -list, whose click runs `claude-beckon focus --banner <key>` (REQ-C-3).
type TerminalNotifier struct {
	// Path is terminal-notifier's absolute path (REQ-F-8).
	Path string
	// Exe is claude-beckon's absolute path, which the click runs.
	Exe string
}

// literal passes text to terminal-notifier as itself. It reads its options
// through NSUserDefaults, which parses a value as a property list (a value
// opening with a quote, '(', '{' or '<' loses its shape, and one opening
// with '-' is taken for the next option) and drops one leading backslash
// from every value. A leading backslash therefore makes every value arrive
// exactly as given, whatever it holds (REQ-AR-12).
func literal(s string) string { return `\` + s }

// Args is the argv of a post (REQ-C-11): -title, -subtitle, -message, -group
// <key>, -sound (omitted when silent) and -execute with the click command.
// terminal-notifier posts nothing without a message, so a banner without a
// body uses its subtitle as the message.
func (t *TerminalNotifier) Args(b Banner) ([]string, error) {
	click, ok := ClickCommand(t.Exe, b.Key)
	if !ok {
		return nil, fmt.Errorf("no click command for banner %q from %q", b.Key, t.Exe)
	}
	msg, sub := b.Body, b.Subtitle
	if msg == "" {
		msg, sub = sub, ""
	}
	if msg == "" {
		msg = b.Title
	}
	args := []string{"-title", literal(b.Title)}
	if sub != "" {
		args = append(args, "-subtitle", literal(sub))
	}
	args = append(args, "-message", literal(msg), "-group", b.Key)
	if b.Sound != "" {
		args = append(args, "-sound", literal(b.Sound))
	}
	return append(args, "-execute", literal(click)), nil
}

// Post shows b, replacing the banner with its key, waiting at most PostWait.
func (t *TerminalNotifier) Post(b Banner) error {
	_, err := t.PostWaiting(b, PostWait)
	return err
}

// PostWaiting posts b and waits at most wait. finished is false when
// terminal-notifier was still running then — macOS asking the operator for
// permission keeps it waiting — and it is left to finish (fire-and-forget).
func (t *TerminalNotifier) PostWaiting(b Banner, wait time.Duration) (finished bool, err error) {
	args, err := t.Args(b)
	if err != nil {
		return false, err
	}
	r, err := run(t.Path, wait, 0, args...)
	switch {
	case err != nil:
		return false, err
	case !r.done:
		return false, nil
	case r.code == exitNotAuthorized:
		return true, fmt.Errorf("%w: %s", ErrNotAuthorized, r.msg())
	case r.code != 0:
		return true, fmt.Errorf("terminal-notifier exited %d: %s", r.code, r.msg())
	}
	return true, nil
}

// Remove takes the banner with this key away (-remove).
func (t *TerminalNotifier) Remove(key string) error {
	r, err := run(t.Path, QueryTimeout, QueryTimeout, "-remove", key)
	if err == nil && r.code != 0 {
		err = fmt.Errorf("terminal-notifier -remove exited %d: %s", r.code, r.msg())
	}
	return err
}

// List reports beckon's banners terminal-notifier shows (-list ALL), for the
// daemon's reconciliation at start (REQ-C-8). Other programs' banners are
// left out.
func (t *TerminalNotifier) List() ([]Listed, error) {
	r, err := run(t.Path, QueryTimeout, QueryTimeout, "-list", "ALL")
	if err != nil {
		return nil, err
	}
	if r.code != 0 {
		return nil, fmt.Errorf("terminal-notifier -list exited %d: %s", r.code, r.msg())
	}
	return ParseList(r.stdout), nil
}

// ParseList reads -list output: a header, then one tab-separated row per
// banner — group, title, subtitle, message, delivered at — with tabs and
// line breaks inside fields turned into spaces. A banner posted without a
// subtitle carries its subtitle as the message (Args).
func ParseList(out string) []Listed {
	var ls []Listed
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 5 || !ValidKey(f[0]) {
			continue
		}
		at, _ := time.Parse("2006-01-02 15:04:05 -0700", f[4])
		sub := f[2]
		if sub == "" {
			sub = f[3]
		}
		ls = append(ls, Listed{Key: f[0], Subtitle: sub, At: at.UTC(), Precision: time.Second})
	}
	return ls
}

// Version is terminal-notifier's version (-version: "terminal-notifier
// 3.1.0.").
func (t *TerminalNotifier) Version() (string, error) {
	r, err := run(t.Path, QueryTimeout, QueryTimeout, "-version")
	if err != nil {
		return "", err
	}
	f := strings.Fields(r.stdout)
	if r.code != 0 || len(f) < 2 {
		return "", fmt.Errorf("terminal-notifier -version: exit %d: %q", r.code, r.msg())
	}
	return strings.TrimSuffix(f[len(f)-1], "."), nil
}

// AtLeast reports whether version's major number is at least major.
func AtLeast(version string, major int) bool {
	n, err := strconv.Atoi(strings.SplitN(version, ".", 2)[0])
	return err == nil && n >= major
}

// Diagnosis is what terminal-notifier -diagnose reports (REQ-C-4, REQ-C-6).
type Diagnosis struct {
	Version    string
	BundleID   string
	BundlePath string
	// Fields holds every "name value" line, e.g. "authorization" →
	// "authorized", "alert style" → "banners", "previews" → "when unlocked".
	Fields map[string]string
	// Problems are the "Problems found" items, one string each.
	Problems []string
}

// Authorization is "authorized", "provisional", "denied", "not requested
// yet" or "" when the report had none.
func (d Diagnosis) Authorization() string { return d.Fields["authorization"] }

// Authorized reports whether terminal-notifier may post.
func (d Diagnosis) Authorized() bool {
	return d.Authorization() == "authorized" || d.Authorization() == "provisional"
}

// Diagnose runs terminal-notifier -diagnose. It exits 3 when not authorised;
// the report is read either way.
func (t *TerminalNotifier) Diagnose() (Diagnosis, error) {
	r, err := run(t.Path, QueryTimeout, QueryTimeout, "-diagnose")
	if err != nil {
		return Diagnosis{}, err
	}
	d := ParseDiagnosis(r.stdout)
	if d.Authorization() == "" {
		return d, fmt.Errorf("terminal-notifier -diagnose gave no report (exit %d): %q", r.code, r.msg())
	}
	return d, nil
}

// diagnoseColumn is where -diagnose's values start: two spaces of indent and
// a name padded to 20.
const diagnoseColumn = 22

// ParseDiagnosis reads -diagnose output (terminal-notifier 3.1).
func ParseDiagnosis(out string) Diagnosis {
	d := Diagnosis{Fields: map[string]string{}}
	problems := false
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
		case strings.HasPrefix(line, "terminal-notifier "):
			d.Version = strings.TrimPrefix(line, "terminal-notifier ")
		case trimmed == "Problems found:":
			problems = true
		case problems && strings.HasPrefix(trimmed, "- "):
			d.Problems = append(d.Problems, strings.TrimPrefix(trimmed, "- "))
		case problems && len(d.Problems) > 0:
			d.Problems[len(d.Problems)-1] += " " + trimmed
		case strings.HasPrefix(line, "  ") && len(line) > diagnoseColumn:
			// "  <name padded to 20> <value>"; a name may hold a space
			// ("alert style", "notification centre").
			d.Fields[strings.TrimSpace(line[:diagnoseColumn])] = strings.TrimSpace(line[diagnoseColumn:])
		}
	}
	d.BundleID, d.BundlePath = d.Fields["bundle id"], d.Fields["bundle path"]
	return d
}

// Bundle is the terminal-notifier.app behind path: the one -diagnose names,
// else the bundle path resolves into (…/terminal-notifier.app/Contents/MacOS/
// terminal-notifier), else Homebrew's layout, where bin/terminal-notifier is a
// script beside the versioned terminal-notifier.app.
func Bundle(path, diagnosed string) string {
	if diagnosed != "" {
		return diagnosed
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	if i := strings.Index(real, ".app/Contents/MacOS/"); i >= 0 {
		return real[:i+len(".app")]
	}
	app := filepath.Join(filepath.Dir(filepath.Dir(real)), "terminal-notifier.app")
	if fi, err := os.Stat(app); err == nil && fi.IsDir() {
		return app
	}
	return ""
}

// SearchPath is where terminal-notifier is looked for (REQ-F-8): Homebrew's
// prefix ($HOMEBREW_PREFIX, then the Apple-silicon and Intel defaults), then
// the app bundle in ~/Applications and /Applications.
func SearchPath(home string, env paths.Env) []string {
	var out []string
	if p, ok := paths.Lookup(env, "HOMEBREW_PREFIX"); ok && filepath.IsAbs(p) {
		out = append(out, filepath.Join(p, "bin", "terminal-notifier"))
	}
	inApp := filepath.Join("terminal-notifier.app", "Contents", "MacOS", "terminal-notifier")
	out = append(out, "/opt/homebrew/bin/terminal-notifier", "/usr/local/bin/terminal-notifier")
	if home != "" {
		out = append(out, filepath.Join(home, "Applications", inApp))
	}
	return append(out, filepath.Join("/Applications", inApp))
}

// Discover is the terminal-notifier to run: the configured path
// (notifier.terminal_notifier_path) when one is set, else the first
// executable on search. "" when there is none.
func Discover(configured string, search []string) string {
	if configured != "" {
		search = []string{configured}
	}
	for _, p := range search {
		if fi, err := os.Stat(p); err == nil && filepath.IsAbs(p) && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

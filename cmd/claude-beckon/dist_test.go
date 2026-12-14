package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/daemon"
	"github.com/SteveVitali/claude-beckon/internal/focus"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/paths"
	"github.com/SteveVitali/claude-beckon/internal/store"
	"github.com/SteveVitali/claude-beckon/internal/ui"
)

// The distribution artefacts — .goreleaser.yaml, install.sh, the workflows and
// the README — must tell the same story as the code (T13, ADR-026). These are
// Go tests so they run on every OS without goreleaser; what needs a real build
// is scripts/release-check.sh, which CI runs too.

func repoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// yamlBlock is one top-level block of a hand-written YAML file (no YAML
// dependency for a few lookups, ADR-001).
func yamlBlock(t *testing.T, src, key string) string {
	t.Helper()
	start := strings.Index(src, "\n"+key+":")
	if start < 0 {
		t.Fatalf("no top-level %q block", key)
	}
	block := src[start+1:]
	if i := regexp.MustCompile(`(?m)^[a-z_]+:`).FindStringIndex(block[len(key)+1:]); i != nil {
		block = block[:len(key)+1+i[0]]
	}
	return block
}

// items splits a block into its `- ` list items at the given indent.
func items(block, indent string) []string {
	parts := strings.Split(block, "\n"+indent+"- ")
	return parts[1:]
}

func field(t *testing.T, item, key string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(key) + `:\s*(.*)$`).FindStringSubmatch(item)
	if m == nil {
		t.Fatalf("no %q in:\n%s", key, item)
	}
	return strings.TrimSpace(m[1])
}

func list(t *testing.T, item, key string) []string {
	t.Helper()
	v := field(t, item, key)
	if !strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]") {
		t.Fatalf("%s is not an inline list: %s", key, v)
	}
	var out []string
	for _, f := range strings.Split(strings.Trim(v, "[]"), ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// REQ-PL-4 / REQ-PL-3: darwin and linux × amd64 and arm64 are published
// (archived, checksummed, uploaded, in the formula); Windows is built and
// archived but nothing publishes it.
func TestReleasePublishesDarwinLinuxAndBuildsWindows(t *testing.T) {
	cfg := repoFile(t, ".goreleaser.yaml")
	builds := map[string]string{}
	for _, b := range items(yamlBlock(t, cfg, "builds"), "  ") {
		builds[field(t, b, "id")] = b
	}
	unix, win := builds["unix"], builds["windows"]
	if unix == "" || win == "" {
		t.Fatalf("want builds unix and windows, have %v", builds)
	}
	if g, a := list(t, unix, "goos"), list(t, unix, "goarch"); !slices.Equal(g, []string{"darwin", "linux"}) || !slices.Equal(a, []string{"amd64", "arm64"}) {
		t.Errorf("published build: goos %v goarch %v", g, a)
	}
	if g := list(t, win, "goos"); !slices.Equal(g, []string{"windows"}) {
		t.Errorf("windows build: goos %v", g)
	}
	for _, b := range []string{unix, win} {
		if field(t, b, "main") != "./cmd/claude-beckon" || !strings.Contains(b, "CGO_ENABLED=0") || !strings.Contains(b, "-trimpath") {
			t.Errorf("a build is not the static, trimmed ./cmd/claude-beckon (REQ-AR-1):\n%s", b)
		}
	}
	for _, key := range []string{"checksum", "release"} {
		if ids := list(t, yamlBlock(t, cfg, key), "ids"); !slices.Equal(ids, []string{"unix"}) {
			t.Errorf("%s ids %v: only the unix archives may be published", key, ids)
		}
	}
	brews := items(yamlBlock(t, cfg, "brews"), "  ")
	if len(brews) != 1 || !slices.Equal(list(t, brews[0], "ids"), []string{"unix"}) {
		t.Errorf("want one formula over the unix archives")
	}
}

// `go install` reports dev (REQ-PL-4): the release stamps version.go's
// variables, so every -X target must exist and the defaults must stay.
func TestLdflagsStampVersionGoVariables(t *testing.T) {
	cfg := repoFile(t, ".goreleaser.yaml")
	src := repoFile(t, "cmd/claude-beckon/version.go")
	for _, b := range items(yamlBlock(t, cfg, "builds"), "  ") {
		var stamped []string
		for _, m := range regexp.MustCompile(`-X main\.(\w+)=`).FindAllStringSubmatch(b, -1) {
			stamped = append(stamped, m[1])
			if !regexp.MustCompile(`(?m)^\s*` + m[1] + `\s*=`).MatchString(src) {
				t.Errorf("-X main.%s names no variable in version.go: the release would report dev", m[1])
			}
		}
		slices.Sort(stamped)
		if !slices.Equal(stamped, []string{"commit", "date", "version"}) {
			t.Errorf("build %s stamps %v, want version, commit and date", field(t, b, "id"), stamped)
		}
	}
	if version != "dev" {
		t.Errorf("an unstamped build reports %q, want dev", version)
	}
}

// The tap token is applied by GoReleaser's ApplySingleEnvOnly, which accepts
// one `{{ .Env.NAME }}` and nothing else; a snapshot never evaluates it, so
// only this check catches another form before a release does (v1.0.0 did).
func TestTapTokenIsASingleEnvReference(t *testing.T) {
	m := regexp.MustCompile(`(?m)^\s+token:\s*["']?(.*?)["']?\s*$`).FindAllStringSubmatch(repoFile(t, ".goreleaser.yaml"), -1)
	if len(m) == 0 {
		t.Fatal("no tap token in .goreleaser.yaml")
	}
	for _, tok := range m {
		if !regexp.MustCompile(`^\{\{\s*\.Env\.[A-Za-z0-9_]+\s*\}\}$`).MatchString(tok[1]) {
			t.Errorf("token %q is not a single {{ .Env.NAME }}: GoReleaser refuses it at publish time", tok[1])
		}
	}
}

// REQ-F-1, REQ-F-6, REQ-F-9: the formula depends on terminal-notifier on macOS
// only and runs `claude-beckon daemon run` as a service restarted after a
// failure, as init's LaunchAgent is.
func TestFormulaDependencyAndService(t *testing.T) {
	brew := yamlBlock(t, repoFile(t, ".goreleaser.yaml"), "brews")
	if !regexp.MustCompile(`(?m)^\s+- name: terminal-notifier\n\s+os: mac$`).MatchString(brew) {
		t.Errorf("brews: no `terminal-notifier` dependency with `os: mac`")
	}
	for _, want := range []string{
		`run [opt_bin/"claude-beckon", "daemon", "run"]`,
		"keep_alive successful_exit: false",
		"owner: SteveVitali", "name: homebrew-tap", "directory: Formula",
	} {
		if !strings.Contains(brew, want) {
			t.Errorf("brews lacks %q", want)
		}
	}
	// Homebrew's default label is sh.brew.<formula> now; the formula pins the
	// one init, doctor and the daemon recognise (REQ-F-9, Appendix D).
	if want := `name macos: "` + daemon.BrewLabel + `"`; !strings.Contains(brew, want) {
		t.Errorf("brews: the service does not pin its label: want %s", want)
	}
	plist := string(daemon.Service{Exe: "/x"}.Plist())
	if !strings.Contains(plist, "<key>SuccessfulExit</key>\n\t\t<false/>") {
		t.Errorf("init's LaunchAgent no longer restarts on failure only; the formula's service mirrors it")
	}
}

// install.sh installs what GoReleaser publishes: the same four platforms,
// the same archive name, verified against checksums.txt.
func TestInstallScriptMatchesRelease(t *testing.T) {
	sh := repoFile(t, "install.sh")
	cfg := repoFile(t, ".goreleaser.yaml")
	if !strings.Contains(cfg, `name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"`) ||
		!strings.Contains(sh, `archive="claude-beckon_${bare}_${os}_${arch}.tar.gz"`) {
		t.Errorf("install.sh's archive name and GoReleaser's name_template disagree")
	}
	for _, want := range []string{"Darwin) os=darwin ;;", "Linux) os=linux ;;", "x86_64 | amd64) arch=amd64 ;;", "arm64 | aarch64) arch=arm64 ;;",
		`"$DOWNLOAD_BASE/$tag/checksums.txt"`, `[ "$expected" = "$actual" ]`, "is not listed in checksums.txt"} {
		if !strings.Contains(sh, want) {
			t.Errorf("install.sh lacks %q", want)
		}
	}
	// The installer's variables are its own: CLAUDE_BECKON_* is the product's
	// environment (Appendix D, REQ-CF-2).
	if strings.Contains(sh, "CLAUDE_BECKON_") {
		t.Errorf("install.sh reads a CLAUDE_BECKON_* variable")
	}
}

// ADR-026: a tag push starts no workflow, so it cannot race a release
// published from a maintainer's machine; CI rehearses the release on every PR.
func TestWorkflowsRehearseAndNeverReleaseOnATag(t *testing.T) {
	dir := filepath.Join("..", "..", ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		src := repoFile(t, ".github/workflows/"+e.Name())
		if regexp.MustCompile(`(?m)^on:[ \t]*\S`).MatchString(src) {
			t.Errorf("%s: write `on:` as a block, so its triggers can be checked", e.Name())
			continue
		}
		on := yamlBlock(t, src, "on")
		keys := map[string]string{}
		for _, m := range regexp.MustCompile(`(?m)^  ([a-z_]+):(.*)$`).FindAllStringSubmatch(on, -1) {
			keys[m[1]] = m[2]
		}
		// A tag push fires `push` without a branches filter, `create` and `release`.
		_, create := keys["create"]
		_, release := keys["release"]
		if create || release || regexp.MustCompile(`(?m)^\s+tags(-ignore)?:`).MatchString(on) {
			t.Errorf("%s is triggered by a tag or a release", e.Name())
		}
		if _, ok := keys["push"]; ok && !regexp.MustCompile(`(?m)^    branches:`).MatchString(on) {
			t.Errorf("%s runs on every push, tags included: give `push` a branches filter", e.Name())
		}
		// A workflow that publishes (goreleaser release without --snapshot) is started by hand only.
		publishes := regexp.MustCompile(`args: release(\s|$)`).MatchString(src)
		for _, line := range strings.Split(src, "\n") {
			if strings.Contains(line, "goreleaser release") && !strings.Contains(line, "--snapshot") {
				publishes = true
			}
		}
		if _, manual := keys["workflow_dispatch"]; publishes && (!manual || len(keys) != 1) {
			t.Errorf("%s publishes a release and is not workflow_dispatch only: %v", e.Name(), keys)
		}
	}
	ci := repoFile(t, ".github/workflows/ci.yml")
	for _, want := range []string{"shellcheck install.sh scripts/*.sh", "run: scripts/release-check.sh", "scripts/brew-smoke.sh --local dist"} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml lacks %q (REQ-TS-8)", want)
		}
	}
}

// CAP.3 seam S11: no publish carries text the privacy check has not read.
// GoReleaser's commit-subject changelog is filtered to nothing, its changelog
// step stays on because it is what reads --release-notes (ADR-033), the release
// workflow passes CHANGELOG's section as --release-notes only after
// privacy-check.sh --text has read that same file, and scripts/release-notes.sh
// extracts the section.
func TestReleaseNotesArePrivacyChecked(t *testing.T) {
	gr := yamlBlock(t, repoFile(t, ".goreleaser.yaml"), "changelog")
	if strings.Contains(gr, "disable:") {
		t.Errorf(".goreleaser.yaml changelog is disabled, which drops --release-notes:\n%s", gr)
	}
	m := regexp.MustCompile(`(?m)^  use: git\n  filters:\n    include:\n      - '([^'\n]+)'\n$`).FindStringSubmatch(gr)
	if m == nil {
		t.Fatalf(".goreleaser.yaml changelog has not exactly one include filter:\n%s", gr)
	}
	none := regexp.MustCompile(m[1]) // GoReleaser's filters are Go regexps
	for _, s := range []string{"", "fix(focus): a subject", "release: v1.0.2 changelog", "\xff\xfe", "\U0010FFFF", "\x00"} {
		if none.MatchString(s) {
			t.Errorf("the changelog filter %q matches %q: commit subjects would be published", m[1], s)
		}
	}
	wf := repoFile(t, ".github/workflows/release.yml")
	notes := strings.Index(wf, `scripts/release-notes.sh "$TAG" > "$RUNNER_TEMP/notes.md"`)
	check := strings.Index(wf, `tools/privacy-check.sh --text "$RUNNER_TEMP/notes.md"`)
	publish := strings.Index(wf, "args: release --clean --release-notes ${{ runner.temp }}/notes.md")
	if notes < 0 || check < notes || publish < check {
		t.Errorf("release.yml must write the notes, privacy-check them, then publish them (at %d, %d, %d)", notes, check, publish)
	}
	if !strings.Contains(wf, `if [ -z "$DENYLIST" ]; then`) {
		t.Error("release.yml publishes without the denylist")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh to run scripts/release-notes.sh")
	}
	dir := t.TempDir()
	cl := filepath.Join(dir, "CHANGELOG.md")
	os.WriteFile(cl, []byte("# Changelog\n\n## [Unreleased]\n\n- next\n\n## [1.2.3] — 2026-12-10\n\nFirst.\n\n### Fixed\n\n- a\n\n## [1.2.2]\n\n- old\n\n[1.2.3]: https://example.invalid\n"), 0o600)
	out, err := exec.Command("sh", filepath.Join("..", "..", "scripts", "release-notes.sh"), "v1.2.3", cl).Output()
	if err != nil || string(out) != "First.\n\n### Fixed\n\n- a\n" {
		t.Errorf("release-notes v1.2.3: %v %q", err, out)
	}
	if err := exec.Command("sh", filepath.Join("..", "..", "scripts", "release-notes.sh"), "v9.9.9", cl).Run(); err == nil {
		t.Error("release-notes for a version with no section succeeded")
	}
}

// REQ-CL-10 (and D-T12-2): the README's "What it touches" names every file and
// service init, the daemon and the menubar install, by the names the code uses.
func TestReadmeNamesEveryInstalledArtifact(t *testing.T) {
	readme := repoFile(t, "README.md")
	i := strings.Index(readme, "\n## What it touches\n")
	if i < 0 {
		t.Fatal("README has no What it touches section")
	}
	section := readme[i+1:]
	if j := strings.Index(section[3:], "\n## "); j >= 0 {
		section = section[:j+3]
	}
	for _, name := range []string{
		paths.BackupSuffix, "settings.json",
		daemon.Label + ".plist", daemon.BrewLabel, daemon.Unit, "systemd/user/",
		paths.App + "/", store.FileName, store.MutesName, store.HeartbeatName, "spool/",
		daemon.LockName, daemon.LogName, daemon.EventsLogName, focus.RecordFile, notify.IDFileName,
		ui.PluginName, "LaunchServices",
		"terminal-notifier", "osascript", "lsregister", "ioreg", "launchctl", "systemctl --user", "notify-send",
		"`it2`", "`tmux`", "`wezterm`", "`kitten`", "`zed`", "`code`", "`claude attach`", "`claude-as`",
		"sessions/*.json", "claude agents --json", "process table", "hook payloads",
		"No network", "No telemetry", "No Claude Code setting other than its hooks",
	} {
		if !strings.Contains(section, name) {
			t.Errorf("What it touches does not name %q", name)
		}
	}
}

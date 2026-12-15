package policy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// Banner content (§5.3, REQ-PO-13). Every field is local data (REQ-E-2),
// cleaned of control characters and bounded.

// titleChars bounds the title; the body is notify.snippet_chars.
const titleChars = 80

func (p *Policy) content(s state.Session, kind notify.Kind, subtitle string) notify.Banner {
	return notify.Banner{Key: s.Banner, Kind: kind, Title: p.title(s), Subtitle: clean(subtitle), Body: p.body(s, kind),
		Sound: p.sound(kind)}
}

// sound is a kind's notify.sounds entry (REQ-PO-12): an escalation uses the
// blocked sound; "" is silent.
func (p *Policy) sound(kind notify.Kind) string {
	switch snd := p.opt.Notify.Sounds; kind {
	case notify.KindBlocked:
		return snd.Blocked
	case notify.KindDone:
		return snd.Done
	case notify.KindError:
		return snd.Error
	}
	return ""
}

// title is the session name, else the cwd leaf with its git branch, prefixed
// [profile] for a profile other than the default.
func (p *Policy) title(s state.Session) string {
	t := s.Name
	if t == "" && s.Cwd != "" {
		t = filepath.Base(s.Cwd)
		if b := p.opt.Branch(s.Cwd); b != "" {
			t += " (" + b + ")"
		}
	}
	if t == "" {
		t = s.Banner
	}
	if s.Profile != "" && s.Profile != "default" {
		t = "[" + s.Profile + "] " + t
	}
	return truncate(clean(s.AgentTag()+t), titleChars)
}

// body is, for a block, the command or question it waits on; otherwise the
// start of the agent's last reply, or agent view's summary of what a
// background session needs (REQ-D-10). Empty with notify.snippet off.
func (p *Policy) body(s state.Session, kind notify.Kind) string {
	n := p.opt.Notify
	if !n.Snippet {
		return ""
	}
	text := s.LastMessage
	switch {
	case kind == notify.KindBlocked && s.Block != nil && s.Block.Detail != "":
		text = s.Block.Detail
	case s.Kind == agent.Background && s.Needs != "":
		text = s.Needs
	}
	return truncate(clean(text), n.SnippetChars)
}

// blockedPhrase is the needs-input subtitle for each block kind.
func blockedPhrase(b *state.Block) string {
	switch b.Kind {
	case agent.BlockPermission:
		if b.Tool != "" {
			return "Needs your permission · " + b.Tool
		}
		return "Needs your permission"
	case agent.BlockQuestion:
		return "Asked you a question"
	case agent.BlockPlan:
		return "Plan ready for approval"
	case agent.BlockElicitation:
		return "Needs input (MCP)"
	case agent.BlockAuth:
		return "Needs you to sign in"
	}
	return "Needs your input"
}

// finished is the done subtitle: the episode's length, and whether it waited
// for background work (REQ-PO-2, REQ-A-21).
func finished(c state.Change) string {
	s := "Finished · " + Duration(c.Episode)
	if c.AfterBackground {
		s += " · all background work done"
	}
	return s
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown error"
	}
	return s
}

// Duration is a banner's length: 45s, 12m, 5h 02m, 2d 03h.
func Duration(d time.Duration) string {
	switch s := int64(max(d, 0) / time.Second); {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	case s < 86400:
		return fmt.Sprintf("%dh %02dm", s/3600, s%3600/60)
	default:
		return fmt.Sprintf("%dd %02dh", s/86400, s%86400/3600)
	}
}

// clean folds line breaks to spaces and drops other control and format
// characters and invalid UTF-8.
func clean(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || r == '\r':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func truncate(s string, n int) string {
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// GitBranch names the branch checked out in the git work tree holding dir,
// from .git/HEAD alone: no git process runs. A detached HEAD, or no
// repository, is "".
func GitBranch(dir string) string {
	for i := 0; i < 32 && dir != "" && filepath.IsAbs(dir); i++ {
		g := filepath.Join(dir, ".git")
		if fi, err := os.Stat(g); err == nil {
			head := filepath.Join(g, "HEAD")
			if !fi.IsDir() { // a worktree or submodule: "gitdir: <path>"
				b, err := os.ReadFile(g)
				rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
				if err != nil || !ok {
					return ""
				}
				if !filepath.IsAbs(rest) {
					rest = filepath.Join(dir, rest)
				}
				head = filepath.Join(rest, "HEAD")
			}
			b, err := os.ReadFile(head)
			if err != nil {
				return ""
			}
			ref, _ := strings.CutPrefix(strings.TrimSpace(string(b)), "ref: refs/heads/")
			if ref == strings.TrimSpace(string(b)) {
				return ""
			}
			return ref
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

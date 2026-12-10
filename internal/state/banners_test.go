package state_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/config"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/policy"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// REQ-TS-1's second half (D-T4-7): every golden fixture also asserts the
// banners the policy posts, with the default configuration, a fake clock (the
// replay's) and a fake notifier. Each banner is "kind: subtitle". Headless
// sessions never post (REQ-PO-1, Q-12); an interrupted turn never posts
// (REQ-A-15); a finished banner needs an episode of min_turn (REQ-PO-2).
var goldenBanners = map[string][]string{
	"S0-usage-limit":            nil,
	"S0b-usage-limit-sync":      nil,
	"S1-plain-turn":             nil,
	"S1b-plain-turn-sync":       nil,
	"S2-foreground-shell":       nil,
	"S3-subagent":               nil,
	"S4-stopfailure":            nil,
	"P1-parallel-tools":         nil,
	"P2-resume-compact":         nil,
	"P3-background-subagent":    nil,
	"P4-failed-background-task": nil,
	"P5-headless-child":         nil,
	"I2-crash":                  {"error: Exited unexpectedly"},
	// T9's interactive fixtures (D-T4-1…D-T4-5). The elicitation's banner
	// is first the registry's question, then, once elicitation_dialog names
	// the block, replaced by the MCP one. The crons and monitor turns are
	// under min_turn, so they post nothing.
	"I3-plan-approval":          {"blocked: Plan ready for approval"},
	"I4-mcp-elicitation":        {"blocked: Asked you a question", "blocked: Needs input (MCP)"},
	"I5-loop-crons":             nil,
	"I6-monitor":                nil,
	"I7-stopfailure-rate-limit": {"error: Turn failed · rate_limit"},
	// A background session posts like an interactive one (REQ-PO-9); its
	// turn ended with the shell in flight after 2 min (REQ-PO-3, T9).
	"B1-bg": {"blocked: Needs your permission · Bash", "done: Turn ended · 1 shell still running · 2m",
		"done: Finished · 2m · all background work done"},
	// AC1: the permission after its grace, finished for the two episodes of
	// min_turn or more (I2 32 s, I5 44 s; not I1 1 s, I3 22 s, I4 3 s and
	// 28 s), the question, and nothing for the interrupted turn (I7).
	"I1-interactive": {
		"blocked: Needs your permission · Bash",
		"done: Finished · 32s",
		"blocked: Asked you a question",
		"done: Finished · 44s · all background work done",
	},
}

func replayBanners(t *testing.T, dir string, cfg config.Notify) (*notify.Fake, []notify.Call) {
	t.Helper()
	var now time.Time
	fake := &notify.Fake{Now: func() time.Time { return now }}
	var p *policy.Policy
	state.ReplaySteps(t, dir, func(at time.Time, cs []state.Change, e *state.Engine) {
		now = at
		if p == nil {
			p = policy.New(policy.Options{Notify: cfg, Notifier: fake, Branch: func(string) string { return "" },
				Seen: func(k string, at time.Time) []state.Change { return e.Seen(k, at, state.SeenPresence) }}, nil)
		}
		p.Handle(cs, e.Session, now)
		p.Tick(e.Session, now)
	})
	return fake, fake.Calls()
}

func bannerList(f *notify.Fake) []string {
	var out []string
	for _, b := range f.Posts() {
		out = append(out, string(b.Kind)+": "+b.Subtitle)
	}
	return out
}

func TestGoldenTraceBanners(t *testing.T) {
	dirs, _ := filepath.Glob(filepath.Join(state.TracesDir, "*", "events.jsonl"))
	for _, f := range dirs {
		name := filepath.Base(filepath.Dir(f))
		t.Run(name, func(t *testing.T) {
			want, ok := goldenBanners[name]
			if !ok {
				t.Fatalf("fixture %s has no expected banners", name)
			}
			fake, calls := replayBanners(t, filepath.Dir(f), config.Defaults().Notify)
			if got := bannerList(fake); strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("banners\n got: %q\nwant: %q", got, want)
				for _, c := range calls {
					t.Logf("%s %s %+v", c.At.Format("15:04:05.000"), c.Op, c.Banner)
				}
			}
		})
	}
}

// AC1 in detail: what each I1 banner carries, when it goes, and that the
// interrupted turn (I7, from dt 371.5) posts nothing whatever min_turn is.
func TestGoldenI1Banners(t *testing.T) {
	dir := filepath.Join(state.TracesDir, "I1-interactive")
	_, calls := replayBanners(t, dir, config.Defaults().Notify)
	var got []string
	for _, c := range calls {
		if c.Op == "post" {
			got = append(got, "post "+c.Banner.Title+" | "+c.Banner.Subtitle+" | "+c.Banner.Body)
		} else {
			got = append(got, "remove")
		}
	}
	want := []string{
		"post [episteme] proj-69 | Needs your permission · Bash | touch perm-test.txt",
		"remove", // granted: working again (REQ-C-2)
		"post [episteme] proj-69 | Finished · 32s | Done. The file `perm-test.txt` has been created.",
		"remove", // the next prompt saw it (REQ-ST-7)
		"post [episteme] proj-69 | Asked you a question | Do you prefer tea or coffee?",
		"remove",
		"post [episteme] proj-69 | Finished · 44s · all background work done | The background task completed successfully (exit code 0). It finished printing dates and \"bgdone\".",
		"remove", // the I7 prompt
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("I1 calls\n got: %q\nwant: %q", got, want)
	}
	// With min_turn 0 every Stop-closed episode finishes, I5's Stop with
	// its shell in flight posts "Turn ended" too (REQ-PO-3), and still
	// nothing posts for I7: its turn was closed by the registry, not by a Stop.
	cfg := config.Defaults().Notify
	cfg.MinTurn = 0
	fake, _ := replayBanners(t, dir, cfg)
	var dones int
	for _, b := range fake.Posts() {
		if b.Kind == notify.KindDone && strings.HasPrefix(b.Subtitle, "Finished") {
			dones++
		}
	}
	if n := len(fake.Posts()); dones != 6 || n != 9 {
		t.Errorf("min_turn 0: %d finished of %d banners, want 6 (I1, I2, I3, I4 twice, I5) and I5's turn-ended of 9, none for I7: %q",
			dones, n, bannerList(fake))
	}
}

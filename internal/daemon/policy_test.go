package daemon

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
	"github.com/SteveVitali/claude-beckon/internal/notify"
	"github.com/SteveVitali/claude-beckon/internal/presence"
	"github.com/SteveVitali/claude-beckon/internal/spool"
	"github.com/SteveVitali/claude-beckon/internal/state"
)

// i1Until runs I1 through upTo and returns the index of the next step.
func (r *rig) i1Until(d *Daemon, evs []traceEvent, steps []tstep, upTo time.Duration) int {
	cut := 0
	for i, s := range steps {
		if s.at.Sub(t0) > upTo {
			cut = i
			break
		}
	}
	r.run(d, evs, steps[:cut], 0, nil)
	return cut
}

// REQ-PO-10 through the command channel: a mute silences every banner of the
// session while its state still moves; a snooze silences the state it was
// asked in and ends at the session's next state change.
func TestMuteAndSnooze(t *testing.T) {
	evs := readTrace(t, "I1-interactive")
	steps := timeline(evs)

	r := newRig(t)
	d := r.open()
	cut := r.i1Until(d, evs, steps, 2*time.Second)
	key := r.snapshot().Sessions[0].Banner
	spool.WriteCommand(spool.Dir(r.stateDir), spool.Command{Cmd: spool.CmdMute, Banner: key}, r.now, 5)
	r.run(d, evs, steps, cut, nil)
	d.Close()
	if p := posts(r.fake); len(p) != 0 {
		t.Errorf("muted: posts %q", p)
	}
	if s := r.snapshot().Sessions[0]; s.State == state.Working || s.State == "" {
		t.Errorf("muted session state %s: it must still move", s.State)
	}

	// Snoozed while blocked on the permission (dt 34.7): that banner is
	// skipped; the answer ends the snooze, and the rest post.
	r = newRig(t)
	d = r.open()
	defer d.Close()
	cut = r.i1Until(d, evs, steps, 35*time.Second)
	s := r.snapshot().Sessions[0]
	if s.State != state.Blocked {
		t.Fatalf("at the snooze: %s", s.State)
	}
	spool.WriteCommand(spool.Dir(r.stateDir), spool.Command{Cmd: spool.CmdSnooze, Banner: s.Banner}, r.now, 5)
	r.run(d, evs, steps, cut, nil)
	if got := strings.Join(posts(r.fake), "|"); got != strings.Join(i1Banners[1:], "|") {
		t.Errorf("snoozed: posts %q, want %q", got, i1Banners[1:])
	}
	if m := d.mutes.Mutes; len(m) != 0 {
		t.Errorf("the snooze outlived the state change: %+v", m)
	}
}

// REQ-AR-8: a wall-clock jump over 30 s is a wake: a full reconciliation
// (every registry and every dir's agent listing, liveness, the notifier's
// list) before any banner, and the banners deferred across it meet the
// storm guard together, as one digest.
func TestWakeReconcilesThenDigests(t *testing.T) {
	r := newRig(t)
	var dirs, calls []string
	for _, n := range []string{"a", "b"} {
		dirs = append(dirs, filepath.Join(r.home, n))
		os.MkdirAll(dirs[len(dirs)-1], 0o700)
	}
	la := &listerAgent{dirs: dirs, calls: &calls}
	for i := range 5 {
		la.obs = append(la.obs, agent.Observation{Agent: "fake", Source: agent.FromRegistry,
			Session:     agent.SessionRef{ConfigDir: dirs[0], PID: 70 + i, Start: t0.Add(-time.Hour)},
			SessionKind: agent.Interactive, Status: agent.StatusBusy, UpdatedAt: t0.Add(-time.Minute), Name: fmt.Sprint("s", i)})
	}
	r.extra = []agent.Agent{la}
	d := r.open()
	defer d.Close()
	r.now = r.now.Add(time.Second)
	r.step(d)
	calls = calls[:0]
	// Asleep for 20 min; meanwhile every session came to wait on the operator.
	for i := range la.obs {
		la.obs[i].Status, la.obs[i].Block, la.obs[i].UpdatedAt = agent.StatusWaiting, agent.BlockPermission, t0.Add(5*time.Minute)
	}
	r.now = t0.Add(20 * time.Minute)
	r.step(d)
	if len(calls) != 2 {
		t.Errorf("wake listed %v, want every dir at once", calls)
	}
	if got := posts(r.fake); len(got) != 1 || got[0] != "blocked: 5 waiting" {
		t.Errorf("posts %q, want one digest", got)
	}
	b, _ := os.ReadFile(filepath.Join(r.stateDir, EventsLogName))
	if !bytes.Contains(b, []byte(`"kind":"wake"`)) {
		t.Error("the wake is not in events.log")
	}
	// A step a second later is not a wake.
	calls = calls[:0]
	r.now = r.now.Add(time.Second)
	r.step(d)
	if len(calls) > 1 {
		t.Errorf("a normal step listed %v", calls)
	}
}

// looker answers the seen poll from a fixed set of keys and records what it
// was asked.
type looker struct {
	mu    sync.Mutex
	keys  []string
	asked [][]string
}

func (l *looker) Looking(ss []state.Session, _ time.Time) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var asked []string
	for _, s := range ss {
		asked = append(asked, s.Name)
	}
	l.asked = append(l.asked, asked)
	return l.keys
}

// REQ-D-7 / REQ-D-19: the seen poll asks, at most every presence.SeenEvery
// (REQ-D-7: at least 5 s) and off the
// loop, about done, error and bannered blocked sessions; a session the
// operator looks at is seen (done → idle) and its banner goes.
func TestSeenPoll(t *testing.T) {
	r := newRig(t)
	evs := readTrace(t, "I1-interactive")
	steps := timeline(evs)
	lk := &looker{}
	o := r.options()
	o.Presence = lk
	d, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.Start(context.Background())
	cut := r.i1Until(d, evs, steps, 70*time.Second) // through the first finished banner
	s := r.snapshot().Sessions[0]
	if s.State != state.Done || len(r.fake.Posts()) != 2 {
		t.Fatalf("before: %s, posts %q", s.State, posts(r.fake))
	}
	lk.mu.Lock()
	lk.keys = []string{s.Key}
	lk.mu.Unlock()
	for i := 0; i < 20 && r.snapshot().Sessions[0].State == state.Done; i++ {
		r.now = steps[cut].at.Add(time.Duration(i) * time.Second)
		r.step(d)
		time.Sleep(10 * time.Millisecond) // the poll answers off the loop
	}
	if s := r.snapshot().Sessions[0]; s.State != state.Idle || !s.Seen {
		t.Errorf("after the poll: %s seen=%v", s.State, s.Seen)
	}
	if c := r.fake.Calls(); c[len(c)-1].Op != "remove" {
		t.Errorf("banner not removed: %+v", c[len(c)-1])
	}
	lk.mu.Lock()
	defer lk.mu.Unlock()
	if len(lk.asked) == 0 || len(lk.asked) > 1+int(90*time.Second/presence.SeenEvery) {
		t.Errorf("asked %d times over 90 s", len(lk.asked))
	}
	if presence.SeenEvery < 5*time.Second {
		t.Errorf("seen poll every %v: REQ-D-7 allows no less than 5 s", presence.SeenEvery)
	}
}

// Every time events.log carries is UTC, whatever zone the clock and the
// registry read in (OPEN FINDINGS 2026-12-10).
func TestEventsLogIsUTC(t *testing.T) {
	r := newRig(t)
	est := time.FixedZone("EST", -5*3600)
	o := r.options()
	o.Now = func() time.Time { return r.now.In(est) }
	d, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.Start(context.Background())
	evs := readTrace(t, "I1-interactive")
	r.run(d, evs, timeline(evs), 0, nil)
	b, _ := os.ReadFile(filepath.Join(r.stateDir, EventsLogName))
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 1<<20)
	n := 0
	for sc.Scan() {
		var line map[string]json.RawMessage
		json.Unmarshal(sc.Bytes(), &line)
		for _, k := range []string{"change", "decision"} {
			var v struct {
				At string `json:"at"`
			}
			if raw, ok := line[k]; ok && json.Unmarshal(raw, &v) == nil && v.At != "" {
				n++
				if !strings.HasSuffix(v.At, "Z") {
					t.Fatalf("%s at %s is not UTC", k, v.At)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no change or decision logged")
	}
}

// REQ-AR-10's last clause: the daemon reconciles degraded mode's banners
// when it returns. While it was down the hook's child posted I1's permission
// banner; the daemon, started after, adopts it from the notifier's list
// instead of posting it again, takes it away when the permission is
// answered, and posts the rest of I1's banners as usual.
func TestDaemonAdoptsDegradedBanner(t *testing.T) {
	evs := readTrace(t, "I1-interactive")
	steps := timeline(evs)
	r := newRig(t)
	cut := 0
	for i, s := range steps {
		if s.at.Sub(t0) > 35*time.Second {
			cut = i
			break
		}
		r.now = s.at
		for _, n := range s.events {
			r.spool(evs[n], n)
		}
	}
	key := state.BannerKey(state.Key(filepath.Join(r.home, ".claude-episteme"), 57990, t0.Add(-10*time.Second)))
	r.fake.Post(notify.Banner{Key: key, Kind: notify.KindBlocked, Title: "[episteme] proj", Subtitle: "Needs your permission · Bash"})
	r.now = steps[cut].at
	d := r.open()
	defer d.Close()
	if s := r.snapshot().Sessions; len(s) != 1 || s[0].Banner != key || s[0].State != state.Blocked {
		t.Fatalf("sessions %+v, want one blocked with banner %s", s, key)
	}
	r.run(d, evs, steps, cut, nil)
	if got := strings.Join(posts(r.fake), "|"); got != strings.Join(i1Banners, "|") {
		t.Errorf("posts %q, want the degraded one then %q", got, i1Banners[1:])
	}
	calls := r.fake.Calls()
	if len(calls) < 2 || calls[1].Op != "remove" || calls[1].Banner.Key != key {
		t.Errorf("the adopted banner was not taken away at the answer: %+v", calls)
	}
}

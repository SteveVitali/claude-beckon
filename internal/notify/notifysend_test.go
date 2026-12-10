package notify

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
	"github.com/SteveVitali/claude-beckon/internal/shim"
)

// newNotifySendShim is a notify-send that reports version.
func newNotifySendShim(t *testing.T, version string) *shim.Shim {
	t.Helper()
	s := shim.New(t, "", "notify-send")
	s.Answer("--version", version, 0)
	return s
}

const firstNotifySendArg = "--app-name=" + AppName

// REQ-C-10: with libnotify ≥ 0.7.10 a banner carries the default action and
// notify-send waits to print it; the click runs OnClick with the key.
func TestNotifySendClick(t *testing.T) {
	s := newNotifySendShim(t, "notify-send 0.8.3\n")
	s.Answer(firstNotifySendArg, "default\n", 0)
	var got clicks
	n := &NotifySend{Path: s.Path, OnClick: got.on}
	b := Banner{Key: keyA, Title: "-n beckon", Subtitle: "Needs your permission · Bash", Body: "a <b> & c", Sound: "bell"}
	if err := n.Post(b); err != nil {
		t.Fatal(err)
	}
	n.Wait()
	want := []string{firstNotifySendArg, "--urgency=normal", "--hint=string:sound-name:bell",
		"--action=default=Open session", "--wait", "--", "-n beckon", "Needs your permission · Bash\na &lt;b&gt; &amp; c"}
	if calls := s.CallsOf(firstNotifySendArg); len(calls) != 1 || !reflect.DeepEqual(calls[0], want) {
		t.Errorf("argv:\n got %q\nwant %q", calls, want)
	}
	if k := got.got(); !reflect.DeepEqual(k, []string{keyA}) {
		t.Errorf("clicks: %v", k)
	}
	if n.Check() != "" {
		t.Errorf("Check: %q", n.Check())
	}
	// libnotify ≥ 0.8 replaces the daemon's banner for the key, when the
	// kept ids are the running server's
	srv := newNotifServer(t, "actions")
	addr := srv.serveSocket()
	idFile := filepath.Join(t.TempDir(), IDFileName)
	d := &DBus{Addr: addr, IDFile: idFile}
	if err := d.Post(Banner{Key: keyA, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	d.Close()
	r := &NotifySend{Path: s.Path, IDFile: idFile, Bus: addr}
	r.Post(Banner{Key: keyA, Title: "t", Subtitle: "s"})
	r.Post(Banner{Key: keyB, Title: "t", Subtitle: "s"})
	calls := s.CallsOf(firstNotifySendArg)
	if a := calls[len(calls)-2]; !slices.Contains(a, "--replace-id=41") {
		t.Errorf("degraded post over the daemon's banner: %q", a)
	}
	if a := calls[len(calls)-1]; slices.ContainsFunc(a, func(x string) bool { return strings.HasPrefix(x, "--replace-id") }) {
		t.Errorf("a key the daemon has no banner for: %q", a)
	}
	// closed without a click: no focus
	s.Answer(firstNotifySendArg, "", 0)
	n.Post(Banner{Key: keyB, Title: "t", Subtitle: "s"})
	n.Wait()
	if k := got.got(); len(k) != 1 {
		t.Errorf("a banner closed unclicked ran the click: %v", k)
	}
}

// Before 0.7.10 there are no actions: a plain banner, and Check says so.
func TestNotifySendOldAndFailing(t *testing.T) {
	s := newNotifySendShim(t, "notify-send 0.7.9\n")
	var got clicks
	n := &NotifySend{Path: s.Path, OnClick: got.on}
	if err := n.Post(Banner{Key: keyA, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	want := []string{firstNotifySendArg, "--urgency=normal", "--hint=boolean:suppress-sound:true", "--", "t", "s"}
	if calls := s.CallsOf(firstNotifySendArg); len(calls) != 1 || !reflect.DeepEqual(calls[0], want) {
		t.Errorf("argv: %q", calls)
	}
	if n.Check() != ProblemOldNotifySend {
		t.Errorf("Check: %q", n.Check())
	}
	// no OnClick: never --action, whatever the version
	s2 := newNotifySendShim(t, "notify-send 0.8.3\n")
	if err := (&NotifySend{Path: s2.Path}).Post(Banner{Key: keyA, Title: "t"}); err != nil {
		t.Fatal(err)
	}
	if a := strings.Join(s2.CallsOf(firstNotifySendArg)[0], " "); strings.Contains(a, "--action") {
		t.Errorf("a banner without a click handler: %s", a)
	}
	// no server: notify-send fails at once, with or without actions
	for _, v := range []string{"0.7.9", "0.8.3"} {
		f := newNotifySendShim(t, "notify-send "+v+"\n")
		f.Answer(firstNotifySendArg, "", 1)
		f.Stderr(firstNotifySendArg, "GDBus.Error: no server")
		err := (&NotifySend{Path: f.Path, OnClick: got.on}).Post(Banner{Key: keyA, Title: "t"})
		if err == nil || !strings.Contains(err.Error(), "no server") {
			t.Errorf("%s: a failing notify-send: %v", v, err)
		}
	}
	// a server without actions: notify-send shows the banner plainly, then exits 1
	f := newNotifySendShim(t, "notify-send 0.8.3\n")
	f.Answer(firstNotifySendArg, "", 1)
	f.Stderr(firstNotifySendArg, "Actions are not supported by this notifications server. Displaying non-interactively.")
	if err := (&NotifySend{Path: f.Path, OnClick: got.on}).Post(Banner{Key: keyA, Title: "t"}); err != nil {
		t.Errorf("a banner shown without its action: %v", err)
	}
	if err := (&NotifySend{Path: "notify-send"}).Post(Banner{Key: keyA}); err == nil {
		t.Error("ran notify-send by a relative path")
	}
	if v := (&NotifySend{Path: "/nonexistent/notify-send"}).Version(); v != "" {
		t.Errorf("version of a missing notify-send: %q", v)
	}
}

// AppArmor's notify-send profile (enforced by Ubuntu 26.04) lets it call only
// GetServerInformation and Notify: it cannot see the server's actions, so a
// confined notify-send posts plainly and doctor says why, with the local
// override that lifts it.
func TestNotifySendConfined(t *testing.T) {
	s := newNotifySendShim(t, "notify-send 0.8.8\n")
	root := t.TempDir()
	write := func(rel, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
		os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644)
	}
	confine := func() {
		write("sys/module/apparmor/parameters/enabled", "Y\n")
		write("etc/apparmor.d/notify-send", "profile notify-send "+s.Path+" {\n  dbus (send)\n    bus=session\n"+
			"    member={GetServerInformation,Notify},\n}\n")
		os.Remove(filepath.Join(root, "etc/apparmor.d/local/notify-send"))
	}
	confine()
	var got clicks
	n := &NotifySend{Path: s.Path, OnClick: got.on, AppArmor: root}
	if !n.Confined() || n.Actions() || n.Check() != ProblemConfinedNotifySend {
		t.Errorf("confined: %v, actions %v, Check %q", n.Confined(), n.Actions(), n.Check())
	}
	if err := n.Post(Banner{Key: keyA, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	if a := s.CallsOf(firstNotifySendArg); len(a) != 1 || slices.Contains(a[0], "--wait") {
		t.Errorf("a confined notify-send was asked for an action: %q", a)
	}
	ls := LinuxStep{Adapter: "notify-send", NotifySend: s.Path, AppArmor: root}
	if fs := ls.Check(); fs[0].Status != doctor.Warn || !strings.Contains(fs[0].Evidence, "/etc/apparmor.d/local/notify-send") {
		t.Errorf("doctor: %+v", fs)
	}
	for name, setup := range map[string]func(){
		"a local override allows GetCapabilities": func() {
			write("etc/apparmor.d/local/notify-send", "dbus (send) bus=session member=GetCapabilities,\n")
		},
		"the profile attaches to another path": func() {
			write("etc/apparmor.d/notify-send", "profile notify-send /usr/bin/notify-send {\n}\n")
		},
		"AppArmor is off": func() { write("sys/module/apparmor/parameters/enabled", "N\n") },
	} {
		confine()
		setup()
		if n := (&NotifySend{Path: s.Path, AppArmor: root}); n.Confined() || !n.Actions() {
			t.Errorf("%s: confined", name)
		}
	}
	if (&NotifySend{Path: s.Path}).Confined() {
		t.Error("AppArmor not looked for, yet confined")
	}
}

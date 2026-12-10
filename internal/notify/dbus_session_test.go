package notify

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

// sessionBus is the real session bus these tests need: BECKON_DBUS=1 makes
// them mandatory (Linux CI runs them under dbus-run-session); without it they
// are skipped.
func sessionBus(t *testing.T) string {
	t.Helper()
	if os.Getenv("BECKON_DBUS") != "1" {
		t.Skip("BECKON_DBUS=1 runs the session-bus tests (Linux CI: dbus-run-session)")
	}
	addr := SessionBus(func(k string) (string, bool) { v, ok := os.LookupEnv(k); return v, ok })
	if addr == "" {
		t.Fatal("BECKON_DBUS=1 but there is no session bus (DBUS_SESSION_BUS_ADDRESS)")
	}
	return addr
}

// serveBus registers s as org.freedesktop.Notifications on the bus at addr.
func (s *notifServer) serveBus(addr string) {
	s.t.Helper()
	s.name = "" // the bus sets each message's sender
	var held sync.Mutex
	var c *busConn
	held.Lock()
	c, err := openBus(addr, func(m *message) { held.Lock(); cc := c; held.Unlock(); s.serve(cc, m) })
	held.Unlock()
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { c.Close() })
	// DBUS_NAME_FLAG_DO_NOT_QUEUE; 1 = DBUS_REQUEST_NAME_REPLY_PRIMARY_OWNER
	body, err := c.call(busName, busPath, busIface, "RequestName", "su", NotifyName, uint32(4))
	if err != nil || len(body) != 1 || body[0] != uint32(1) {
		s.t.Fatalf("RequestName %s: %v %v (another notification server owns it?)", NotifyName, body, err)
	}
	s.mu.Lock()
	s.conn = c
	s.mu.Unlock()
}

// AC1 (REQ-C-9, REQ-PL-2): the adapter against a real session bus — the bus
// routes Notify to the server and its replies back, broadcasts ActionInvoked
// to the adapter's match rule, and sets every sender, so a click forged by
// another client is told from the server's.
func TestDBusSessionBus(t *testing.T) {
	addr := sessionBus(t)
	srv := newNotifServer(t, "actions", "body", "body-markup")
	srv.serveBus(addr)
	var got clicks
	d := &DBus{Addr: addr, OnClick: got.on, IDFile: t.TempDir() + "/" + IDFileName}
	defer d.Close()
	if info, err := d.ServerInfo(); err != nil || info[0] != "fake-server" {
		t.Fatalf("ServerInfo over the bus: %v, %v", info, err)
	}
	b := Banner{Key: keyA, Title: "beckon", Subtitle: "Needs your permission · Bash", Sound: "bell"}
	for range 2 {
		if err := d.Post(b); err != nil {
			t.Fatal(err)
		}
	}
	ns := srv.notifies()
	if len(ns) != 2 || ns[0][1] != uint32(0) || ns[1][1] != uint32(41) || !reflect.DeepEqual(ns[0][5], []any{ClickAction, ClickLabel}) {
		t.Fatalf("Notify over the bus: %v", ns)
	}
	if err := d.Post(Banner{Key: keyB, Title: "beckon", Subtitle: "Finished"}); err != nil { // id 42
		t.Fatal(err)
	}
	forger, err := openBus(addr, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer forger.Close()
	if _, err := forger.send(&message{typ: msgSignal, path: notifyPath, iface: notifyIface, member: "ActionInvoked",
		sig: "us", body: []any{uint32(42), ClickAction}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := forger.call(busName, busPath, busIface, "GetId", ""); err != nil { // the bus has routed it
		t.Fatal(err)
	}
	srv.signal("ActionInvoked", "us", uint32(41), ClickAction)
	eventually(t, "the click over the bus", func() bool { return len(got.got()) > 0 })
	if _, err := d.ServerInfo(); err != nil { // a round trip after the server's signal
		t.Fatal(err)
	}
	if k := got.got(); !reflect.DeepEqual(k, []string{keyA}) {
		t.Errorf("clicks: %v (the forged click on %s must not count)", k, keyB)
	}
	if err := d.Remove(keyA); err != nil {
		t.Fatal(err)
	}
	if cs := srv.bodies("CloseNotification"); len(cs) != 1 || cs[0][0] != uint32(41) {
		t.Errorf("CloseNotification over the bus: %v", cs)
	}
	srv.signal("NotificationClosed", "uu", uint32(41), uint32(2))
	if err := d.Post(b); err != nil {
		t.Fatal(err)
	}
	if ns := srv.notifies(); ns[3][1] != uint32(0) {
		t.Errorf("replaces_id after the banner closed: %v", ns[3][1])
	}
}

// REQ-C-10 against the real libnotify: notify-send ≥ 0.7.10 calls Notify with
// the default action and prints it when the server invokes it.
func TestNotifySendSessionBus(t *testing.T) {
	addr := sessionBus(t)
	path := DiscoverNotifySend(NotifySendSearch)
	if path == "" {
		t.Fatal("BECKON_DBUS=1 but notify-send is not installed (libnotify-bin)")
	}
	srv := newNotifServer(t, "actions", "body", "body-markup")
	srv.serveBus(addr)
	defer func(w time.Duration) { NotifySendWait = w }(NotifySendWait)
	NotifySendWait = 20 * time.Second
	var got clicks
	// the installed notify-send as the system confines it: Ubuntu 26.04
	// enforces AppArmor's profile, which denies GetCapabilities, so it can
	// only post plainly — Confined says so, and the post is still shown
	sys := &NotifySend{Path: path, OnClick: got.on, AppArmor: "/"}
	t.Logf("notify-send %s at %s, AppArmor-confined %v", sys.Version(), path, sys.Confined())
	if sys.Confined() {
		if sys.Actions() || sys.Check() != ProblemConfinedNotifySend {
			t.Errorf("confined notify-send: actions %v, Check %q", sys.Actions(), sys.Check())
		}
		if err := sys.Post(Banner{Key: keyA, Title: "beckon", Subtitle: "plain"}); err != nil {
			t.Fatal(err)
		}
		eventually(t, "the confined notify-send's Notify", func() bool { return len(srv.notifies()) == 1 })
		if a := srv.notifies()[0][5].([]any); len(a) != 0 {
			t.Errorf("confined notify-send's actions: %v", a)
		}
		// the same libnotify, unconfined (the profile attaches by path):
		// the action path below
		path = filepath.Join(t.TempDir(), "notify-send")
		b, err := os.ReadFile(sys.Path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	n := &NotifySend{Path: path, OnClick: got.on, AppArmor: "/"}
	if !n.Actions() {
		t.Fatalf("notify-send %q at %s has no actions; CI's libnotify is ≥ 0.7.10", n.Version(), path)
	}
	base := len(srv.notifies())
	if err := n.Post(Banner{Key: keyA, Title: "beckon", Subtitle: "Finished · 1m", Body: "a & b"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "notify-send's Notify", func() bool { return len(srv.notifies()) == base+1 })
	call := srv.notifies()[base]
	actions, _ := call[5].([]any)
	if call[0] != AppName || call[3] != "beckon" || call[4] != "Finished · 1m\na &amp; b" ||
		!slices.Contains(actions, any(ClickAction)) {
		t.Errorf("notify-send's Notify: %#v", call)
	}
	srv.signal("ActionInvoked", "us", srv.nextID, ClickAction)
	n.Wait()
	if k := got.got(); !reflect.DeepEqual(k, []string{keyA}) {
		t.Errorf("clicks through notify-send: %v", k)
	}
	// degraded mode over the daemon's banner: --replace-id (libnotify ≥ 0.8)
	// with the id the daemon kept, checked against the bus's guid and the
	// server's name
	if !doctor.VersionAtLeast(n.Version(), NotifySendReplace) {
		t.Skipf("notify-send %s has no --replace-id", n.Version())
	}
	idFile := t.TempDir() + "/" + IDFileName
	d := &DBus{Addr: addr, IDFile: idFile}
	defer d.Close()
	if err := d.Post(Banner{Key: keyB, Title: "beckon", Subtitle: "Needs your permission"}); err != nil {
		t.Fatal(err)
	}
	id := ReadIDs(idFile)[keyB]
	r := &NotifySend{Path: path, IDFile: idFile, Bus: addr}
	if err := r.Post(Banner{Key: keyB, Title: "beckon", Subtitle: "Needs your permission"}); err != nil {
		t.Fatal(err)
	}
	ns := srv.notifies()
	if last := ns[len(ns)-1]; last[0] != AppName || last[1] != id {
		t.Errorf("notify-send's replaces_id %v, want the daemon's %d", last[1], id)
	}
}

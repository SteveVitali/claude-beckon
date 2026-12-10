package notify

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

// notifServer is a stand-in org.freedesktop.Notifications: it records every
// call and answers as a server does. It serves one peer-to-peer connection
// on a unix socket (it is the bus too: Hello, AddMatch), or registers on a
// real session bus (TestDBusSessionBus).
type notifServer struct {
	t       *testing.T
	name    string // the sender its replies and signals carry ("" on a real bus: the bus sets it)
	guid    string // the bus guid it gives in SASL OK (peer-to-peer only)
	capsSig string // GetCapabilities' reply signature: "as", or a broken server's
	hang    string // a method it never answers
	caps    []string
	mu      sync.Mutex
	conn    *busConn
	calls   []*message
	nextID  uint32
}

func newNotifServer(t *testing.T, caps ...string) *notifServer {
	return &notifServer{t: t, name: ":1.0", guid: "0123456789abcdef0123456789abcdef", capsSig: "as", caps: caps,
		nextID: 40}
}

// serveSocket listens on a fresh unix socket and serves the first peer,
// running the server side of SASL EXTERNAL. It returns the bus address.
func (s *notifServer) serveSocket() string {
	s.t.Helper()
	dir, err := os.MkdirTemp("/tmp", "bk") // a short path: sun_path is 104 bytes on macOS
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "bus")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(c)
			nul, _ := r.ReadByte()
			line, _ := r.ReadString('\n')
			if nul != 0 || !strings.HasPrefix(line, "AUTH EXTERNAL ") {
				io.WriteString(c, "REJECTED EXTERNAL\r\n")
				c.Close()
				continue
			}
			io.WriteString(c, "OK "+s.guid+"\r\n")
			if begin, _ := r.ReadString('\n'); begin != "BEGIN\r\n" {
				c.Close()
				continue
			}
			var held sync.Mutex // the handler waits for its connection
			var bc *busConn
			held.Lock()
			bc = newConn(c, r, func(m *message) { held.Lock(); cc := bc; held.Unlock(); s.serve(cc, m) })
			held.Unlock()
			s.mu.Lock()
			s.conn = bc
			s.mu.Unlock()
		}
	}()
	return "unix:path=" + sock
}

// serve answers one call.
func (s *notifServer) serve(c *busConn, m *message) {
	if m.typ != msgCall {
		return
	}
	s.mu.Lock()
	s.calls = append(s.calls, m)
	s.mu.Unlock()
	if m.member == s.hang {
		return
	}
	reply := &message{typ: msgReturn, replySerial: m.serial, dest: m.sender, sender: s.name, flags: flagNoReply}
	switch m.member {
	case "Hello":
		reply.sig, reply.body = "s", []any{":1.7"}
	case "AddMatch":
	case "GetNameOwner": // peer-to-peer: the server is the bus, and owns the name
		reply.sig, reply.body = "s", []any{s.name}
	case "Notify":
		id, _ := m.body[1].(uint32)
		if id == 0 {
			s.mu.Lock()
			s.nextID++
			id = s.nextID
			s.mu.Unlock()
		}
		reply.sig, reply.body = "u", []any{id}
	case "CloseNotification":
		go func() { // the peer may have hung up already (uninstall's CloseIDs)
			_ = s.send(s.name, notifyPath, notifyIface, "NotificationClosed", "uu", m.body[0], uint32(3))
		}()
	case "GetCapabilities":
		reply.sig, reply.body = s.capsSig, []any{s.caps}
		if s.capsSig != "as" {
			reply.body = []any{strings.Join(s.caps, ",")}
		}
	case "GetServerInformation":
		reply.sig, reply.body = "ssss", []any{"fake-server", "beckon-tests", "1.0", "1.2"}
	default:
		reply = &message{typ: msgError, replySerial: m.serial, dest: m.sender, sender: s.name,
			errName: "org.freedesktop.DBus.Error.UnknownMethod", sig: "s", body: []any{"no " + m.member}}
	}
	if _, err := c.send(reply, nil); err != nil {
		s.t.Errorf("reply to %s: %v", m.member, err)
	}
}

// signal emits a Notifications signal from the server.
func (s *notifServer) signal(member, sig string, body ...any) {
	s.signalFrom(s.name, member, sig, body...)
}

// signalFrom emits it with another sender.
func (s *notifServer) signalFrom(sender, member, sig string, body ...any) {
	s.emit(sender, notifyPath, notifyIface, member, sig, body...)
}

// emit sends any signal on the server's connection.
func (s *notifServer) emit(sender, path, iface, member, sig string, body ...any) {
	if err := s.send(sender, path, iface, member, sig, body...); err != nil {
		s.t.Errorf("signal %s: %v", member, err)
	}
}

// send sends a signal on the server's connection.
func (s *notifServer) send(sender, path, iface, member, sig string, body ...any) error {
	s.mu.Lock()
	c := s.conn
	s.mu.Unlock()
	m := &message{typ: msgSignal, path: path, iface: iface, member: member, sender: sender, sig: sig, body: body}
	_, err := c.send(m, nil)
	return err
}

// notifies are the Notify calls' bodies, oldest first.
func (s *notifServer) notifies() [][]any { return s.bodies("Notify") }

func (s *notifServer) bodies(member string) [][]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out [][]any
	for _, m := range s.calls {
		if m.member == member {
			out = append(out, m.body)
		}
	}
	return out
}

// eventually polls cond for up to 5 s.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// clicks records OnClick's keys.
type clicks struct {
	mu   sync.Mutex
	keys []string
}

func (c *clicks) on(key string) { c.mu.Lock(); c.keys = append(c.keys, key); c.mu.Unlock() }
func (c *clicks) got() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.keys...)
}

const keyA, keyB = "beckon.0123456789ab", "beckon.ba9876543210"

func TestDBusWireRoundTrip(t *testing.T) {
	m := &message{typ: msgCall, flags: flagNoReply, path: notifyPath, iface: notifyIface, member: "Notify",
		dest: NotifyName, sender: ":1.9", replySerial: 7, sig: "susssasa{sv}i(yb)ava{su}",
		body: []any{"app", uint32(3), "", "Title ünïcode", "body\nline", []string{"default", "Open"},
			map[string]Variant{"urgency": {"y", byte(1)}, "sound-name": {"s", "bell"}, "x": {"as", []string{"a", "b"}}},
			int32(-1), []any{byte(9), true}, []any{Variant{"u", uint32(5)}, Variant{"s", "x"}},
			[]any{[]any{"k", uint32(2)}}}}
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		b, err := m.marshalIn(order, 42)
		if err != nil {
			t.Fatal(err)
		}
		got, err := readMessage(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%v: %v", order, err)
		}
		want := []any{"app", uint32(3), "", "Title ünïcode", "body\nline", []any{"default", "Open"},
			[]any{[]any{"sound-name", Variant{"s", "bell"}}, []any{"urgency", Variant{"y", byte(1)}},
				[]any{"x", Variant{"as", []any{"a", "b"}}}},
			int32(-1), []any{byte(9), true}, []any{Variant{"u", uint32(5)}, Variant{"s", "x"}},
			[]any{[]any{"k", uint32(2)}}}
		if got.serial != 42 || got.typ != msgCall || got.flags != flagNoReply || got.path != notifyPath ||
			got.iface != notifyIface || got.member != "Notify" || got.dest != NotifyName || got.sender != ":1.9" ||
			got.replySerial != 7 || got.sig != m.sig || !reflect.DeepEqual(got.body, want) {
			t.Errorf("%v: round trip:\n got %+v\nwant %+v", order, got, want)
		}
	}
	// a body that does not match its signature is not sent
	for _, bad := range []*message{
		{typ: msgCall, sig: "s", body: []any{uint32(1)}},
		{typ: msgCall, sig: "su", body: []any{"x"}},
		{typ: msgCall, sig: "s", body: []any{"nul\x00inside"}},
		{typ: msgCall, sig: "s", body: []any{"bad \xff utf-8"}}, // the bus would drop the connection
		{typ: msgCall, sig: "a{sv}", body: []any{map[string]Variant{"k": {"(", 1}}}},
		{typ: msgCall, sig: "(", body: []any{nil}},
	} {
		if _, err := bad.marshal(1); err == nil {
			t.Errorf("marshalled %+v", bad)
		}
	}
}

func TestDBusWireRejects(t *testing.T) {
	good, err := (&message{typ: msgSignal, path: notifyPath, iface: notifyIface, member: "ActionInvoked",
		sig: "us", body: []any{uint32(1), "default"}}).marshal(1)
	if err != nil {
		t.Fatal(err)
	}
	cut := func(n int) []byte { return good[:n] }
	set := func(i int, v byte) []byte { b := bytes.Clone(good); b[i] = v; return b }
	huge := bytes.Clone(good)
	binary.LittleEndian.PutUint32(huge[4:], maxMessage)
	cases := map[string][]byte{
		"empty": nil, "short header": cut(10), "truncated body": cut(len(good) - 1),
		"byte order": set(0, 'x'), "version": set(3, 2), "too long": huge,
		"string length": func() []byte { // the body's string claims more than there is
			b := bytes.Clone(good)
			binary.LittleEndian.PutUint32(b[len(b)-12:], 1000)
			return b
		}(),
	}
	for name, b := range cases {
		if _, err := readMessage(bytes.NewReader(b)); err == nil {
			t.Errorf("%s: read a bad message", name)
		}
	}
	for _, sig := range []string{"(", "()", "a", "{s}", "z", "(s}"} {
		if _, err := types(sig); err == nil {
			t.Errorf("signature %q accepted", sig)
		}
	}
	if m, err := readMessage(bytes.NewReader(good)); err != nil || m.body[1] != "default" {
		t.Errorf("good message: %+v, %v", m, err)
	}
}

func TestBusSocket(t *testing.T) {
	for addr, want := range map[string]string{
		"unix:path=/run/user/1000/bus":                      "/run/user/1000/bus",
		"unix:path=/tmp/a%20b,guid=00ff":                    "/tmp/a b",
		"unix:abstract=/tmp/dbus-XYZ,guid=1":                "@/tmp/dbus-XYZ",
		"tcp:host=localhost,port=1;unix:path=/run/bus":      "/run/bus",
		"unix:guid=1,path=/run/user/7/bus":                  "/run/user/7/bus",
		"nonce-tcp:host=a;unix:abstract=x;unix:path=/never": "@x",
	} {
		if got, err := BusSocket(addr); err != nil || got != want {
			t.Errorf("BusSocket(%q) = %q, %v; want %q", addr, got, err, want)
		}
	}
	for _, addr := range []string{"", "tcp:host=example.com,port=4000", "unix:tmpdir=/tmp", "unixexec:path=/bin/sh",
		"unix:path=%zz"} {
		if got, err := BusSocket(addr); err == nil {
			t.Errorf("BusSocket(%q) = %q, want an error", addr, got)
		} else if strings.HasPrefix(addr, "tcp") && !errors.Is(err, ErrNetworkBus) {
			t.Errorf("BusSocket(%q): %v, want ErrNetworkBus", addr, err)
		}
	}
	env := func(m map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
	}
	if got := SessionBus(env(map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=/a", "XDG_RUNTIME_DIR": "/r"})); got != "unix:path=/a" {
		t.Errorf("SessionBus with the address: %q", got)
	}
	if got := SessionBus(env(map[string]string{"XDG_RUNTIME_DIR": "/run/user/5/"})); got != "unix:path=/run/user/5/bus" {
		t.Errorf("SessionBus from XDG_RUNTIME_DIR: %q", got)
	}
	if got := SessionBus(env(nil)); got != "" {
		t.Errorf("SessionBus with nothing: %q", got)
	}
}

// REQ-C-9: Notify with the default action and replaces_id per key, the
// server's ActionInvoked runs the click with the banner's key, a foreign
// sender's is ignored, NotificationClosed forgets the id, Remove closes, and
// the ids survive a restart through IDFile.
func TestDBusAdapter(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unix sockets")
	}
	srv := newNotifServer(t, "actions", "body", "body-markup")
	addr := srv.serveSocket()
	var got clicks
	idFile := filepath.Join(t.TempDir(), IDFileName)
	d := &DBus{Addr: addr, OnClick: got.on, IDFile: idFile}
	defer d.Close()
	b := Banner{Key: keyA, Kind: KindBlocked, Title: "beckon <proj>", Subtitle: "Needs your permission · Bash",
		Body: `rm -rf "a & b" <x>`, Sound: "bell"}
	if err := d.Post(b); err != nil {
		t.Fatal(err)
	}
	b.Subtitle = "Finished · 2m"
	b.Sound = ""
	if err := d.Post(b); err != nil {
		t.Fatal(err)
	}
	if err := d.Post(Banner{Key: keyB, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	ns := srv.notifies()
	if len(ns) != 3 {
		t.Fatalf("Notify calls: %d", len(ns))
	}
	want0 := []any{AppName, uint32(0), "", "beckon <proj>", "Needs your permission · Bash\nrm -rf \"a &amp; b\" &lt;x&gt;",
		[]any{ClickAction, ClickLabel}, []any{[]any{"sound-name", Variant{"s", "bell"}}, []any{"urgency", Variant{"y", byte(1)}}},
		int32(-1)}
	if !reflect.DeepEqual(ns[0], want0) {
		t.Errorf("first Notify:\n got %#v\nwant %#v", ns[0], want0)
	}
	if ns[1][1] != uint32(41) || ns[2][1] != uint32(0) {
		t.Errorf("replaces_id: same key %v (want 41), other key %v (want 0)", ns[1][1], ns[2][1])
	}
	if h := ns[1][6].([]any); !reflect.DeepEqual(h[0], []any{"suppress-sound", Variant{"b", true}}) {
		t.Errorf("a silent banner's hints: %v", h)
	}
	// a click from someone else on the bus is not the server's
	srv.signalFrom(":1.66", "ActionInvoked", "us", uint32(41), ClickAction)
	srv.signal("ActionInvoked", "us", uint32(41), "other-action")
	srv.signal("ActionInvoked", "us", uint32(999), ClickAction)
	srv.signal("ActionInvoked", "us", uint32(41), ClickAction)
	eventually(t, "the click", func() bool { return len(got.got()) > 0 })
	time.Sleep(50 * time.Millisecond)
	if k := got.got(); !reflect.DeepEqual(k, []string{keyA}) {
		t.Errorf("clicks: %v, want only %s", k, keyA)
	}
	// the operator dismissed B: the next post is a new banner
	srv.signal("NotificationClosed", "uu", uint32(42), uint32(2))
	eventually(t, "the close", func() bool { _, ok := ReadIDs(idFile)[keyB]; return !ok })
	if err := d.Post(Banner{Key: keyB, Title: "t", Subtitle: "again"}); err != nil {
		t.Fatal(err)
	}
	if ns := srv.notifies(); ns[3][1] != uint32(0) {
		t.Errorf("replaces_id after NotificationClosed: %v", ns[3][1])
	}
	// a restarted daemon replaces in place
	d.Close()
	d2 := &DBus{Addr: addr, IDFile: idFile}
	defer d2.Close()
	if err := d2.Post(Banner{Key: keyA, Title: "t", Subtitle: "after restart"}); err != nil {
		t.Fatal(err)
	}
	ns = srv.notifies()
	if last := ns[len(ns)-1]; last[1] != uint32(41) || len(last[5].([]any)) != 0 {
		t.Errorf("after a restart: replaces_id %v (want 41), actions %v (none without OnClick)", last[1], last[5])
	}
	if err := d2.Remove(keyA); err != nil {
		t.Fatal(err)
	}
	if cs := srv.bodies("CloseNotification"); len(cs) != 1 || cs[0][0] != uint32(41) {
		t.Errorf("CloseNotification calls: %v", cs)
	}
	if _, ok := ReadIDs(idFile)[keyA]; ok {
		t.Error("a removed banner's id is still kept")
	}
	if err := d2.Remove("beckon.ffffffffffff"); err != nil {
		t.Errorf("removing a key never posted: %v", err)
	}
	if l, err := d2.List(); l != nil || err != nil {
		t.Errorf("List: %v, %v", l, err)
	}
	if err := d2.Post(Banner{Key: "../etc", Title: "t"}); err == nil {
		t.Error("posted an invalid key")
	}
	if p := d.Check(); p != "" {
		t.Errorf("Check with actions: %q", p)
	}
	// a restarted daemon hears only the server, before it has posted anything
	var got3 clicks
	d3 := &DBus{Addr: addr, OnClick: got3.on, IDFile: idFile}
	defer d3.Close()
	if err := d3.Post(Banner{Key: keyB, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	idB := ReadIDs(idFile)[keyB]
	d4 := &DBus{Addr: addr, OnClick: got3.on, IDFile: idFile}
	defer d4.Close()
	if _, err := d4.Capabilities(); err != nil {
		t.Fatal(err)
	}
	srv.signalFrom(":1.66", "ActionInvoked", "us", idB, ClickAction)
	srv.signal("ActionInvoked", "us", idB, ClickAction)
	eventually(t, "the server's click", func() bool { return len(got3.got()) > 0 })
	time.Sleep(50 * time.Millisecond)
	if k := got3.got(); !reflect.DeepEqual(k, []string{keyB}) {
		t.Errorf("clicks before any post: %v, want only the server's %s", k, keyB)
	}
	// another process owns the notification name now: the ids are gone with
	// the old server, and its signals no longer count
	srv.emit(busName, busPath, busIface, "NameOwnerChanged", "sss", NotifyName, ":1.0", ":1.5")
	eventually(t, "the ids to go", func() bool { return len(ReadIDs(idFile)) == 0 })
	if err := d4.Post(Banner{Key: keyB, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	idB = ReadIDs(idFile)[keyB]
	srv.signal("ActionInvoked", "us", idB, ClickAction) // from :1.0, the old owner
	time.Sleep(50 * time.Millisecond)
	if k := got3.got(); len(k) != 1 {
		t.Errorf("a click from the old server after the name moved: %v", k)
	}
	srv.signalFrom(":1.5", "ActionInvoked", "us", idB, ClickAction)
	eventually(t, "the new owner's click", func() bool { return len(got3.got()) == 2 })
	// no server owns the name: no signal counts
	srv.emit(busName, busPath, busIface, "NameOwnerChanged", "sss", NotifyName, ":1.5", "")
	eventually(t, "the ids to go", func() bool { return len(ReadIDs(idFile)) == 0 })
	if err := d4.Post(Banner{Key: keyB, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	srv.signalFrom(":1.66", "ActionInvoked", "us", ReadIDs(idFile)[keyB], ClickAction)
	time.Sleep(50 * time.Millisecond)
	if k := got3.got(); len(k) != 2 {
		t.Errorf("a click while no server owns the name: %v", k)
	}
}

// Session text that is not UTF-8 is repaired, never sent as is; macOS sound
// names become a freedesktop theme sound.
func TestDBusArgsText(t *testing.T) {
	a := (&DBus{}).Args(Banner{Key: keyA, Title: "t\xff", Subtitle: "s\xfe", Sound: "Glass"}, 0, false, false)
	if a[3] != "t\uFFFD" || a[4] != "s\uFFFD" {
		t.Errorf("title %q, body %q", a[3], a[4])
	}
	if h := a[6].(map[string]Variant); h["sound-name"] != (Variant{"s", "message-new-instant"}) {
		t.Errorf("hints %v", h)
	}
	if SoundName("bell") != "bell" || SoundName("Submarine") != "message-new-instant" {
		t.Error("SoundName")
	}
}

// The kept ids are the server's: another bus (a new login) or another
// server on the same bus never gets them as replaces_id, nor are they closed
// there — they would be another application's notifications.
func TestDBusIDsBelongToTheirServer(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unix sockets")
	}
	idFile := filepath.Join(t.TempDir(), IDFileName)
	first := newNotifServer(t, "actions")
	d := &DBus{Addr: first.serveSocket(), IDFile: idFile}
	if err := d.Post(Banner{Key: keyA, Title: "t", Subtitle: "s"}); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if ReadIDs(idFile)[keyA] != 41 {
		t.Fatalf("ids: %v", ReadIDs(idFile))
	}
	newBus := newNotifServer(t, "actions")
	newBus.guid = "fedcba9876543210fedcba9876543210"
	newServer := newNotifServer(t, "actions")
	newServer.name = ":1.9"
	for name, srv := range map[string]*notifServer{"another bus": newBus, "another server": newServer} {
		addr := srv.serveSocket()
		if ids, err := LiveIDs(addr, idFile); err != nil || len(ids) != 0 {
			t.Errorf("%s: live ids %v, %v", name, ids, err)
		}
		if closed, err := CloseIDs(addr, idFile); err != nil || len(closed) != 0 || len(srv.bodies("CloseNotification")) != 0 {
			t.Errorf("%s: closed %v, %v", name, closed, err)
		}
		d := &DBus{Addr: addr, IDFile: filepath.Join(t.TempDir(), "copy")}
		b, _ := os.ReadFile(idFile)
		os.WriteFile(d.IDFile, b, 0o600)
		if err := d.Post(Banner{Key: keyA, Title: "t", Subtitle: "s"}); err != nil {
			t.Fatal(err)
		}
		d.Close()
		if ns := srv.notifies(); len(ns) != 1 || ns[0][1] != uint32(0) {
			t.Errorf("%s: replaces_id %v, want 0", name, ns)
		}
	}
	if ids, err := LiveIDs(first.serveSocket(), idFile); err != nil || ids[keyA] != 41 {
		t.Errorf("the same server: live ids %v, %v", ids, err)
	}
}

func TestDBusAdapterServerProblems(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unix sockets")
	}
	srv := newNotifServer(t, "body") // no actions, no markup
	d := &DBus{Addr: srv.serveSocket(), OnClick: func(string) {}}
	defer d.Close()
	if p := d.Check(); p != ProblemNoActions {
		t.Errorf("Check without actions: %q", p)
	}
	if err := d.Post(Banner{Key: keyA, Title: "a <b>", Subtitle: "x & y"}); err != nil {
		t.Fatal(err)
	}
	if body := srv.notifies()[0][4]; body != "x & y" {
		t.Errorf("body without markup: %q", body)
	}
	if info, err := d.ServerInfo(); err != nil || strings.Join(info, " ") != "fake-server beckon-tests 1.0 1.2" {
		t.Errorf("ServerInfo: %v, %v", info, err)
	}
	// the server went away: an error, then a reconnect once it is back
	srv.mu.Lock()
	srv.conn.Close()
	srv.mu.Unlock()
	eventually(t, "the connection to drop", func() bool { d.mu.Lock(); defer d.mu.Unlock(); return !d.conn.alive() })
	if err := d.Post(Banner{Key: keyA, Title: "t", Subtitle: "s"}); err != nil {
		t.Errorf("post after the server returned: %v", err)
	}
	broken := newNotifServer(t, "actions")
	broken.capsSig = "s" // not the spec's `as`: an error, never a crash
	if err := (&DBus{Addr: broken.serveSocket()}).Post(Banner{Key: keyA, Title: "t"}); err == nil ||
		!strings.Contains(err.Error(), "GetCapabilities") {
		t.Errorf("a server answering GetCapabilities with a string: %v", err)
	}
	// a server that never answers Notify holds a post (the daemon's loop)
	// for PostWait, connecting included
	hung := newNotifServer(t, "actions")
	hung.hang = "Notify"
	start := time.Now()
	if err := (&DBus{Addr: hung.serveSocket()}).Post(Banner{Key: keyA, Title: "t"}); err == nil ||
		time.Since(start) > PostWait+time.Second {
		t.Errorf("a hung server: %v after %s", err, time.Since(start))
	}
	none := &DBus{Addr: "unix:path=/nonexistent/bus"}
	if err := none.Post(Banner{Key: keyA, Title: "t"}); err == nil {
		t.Error("posted without a bus")
	}
	if p := none.Check(); !strings.Contains(p, "cannot reach the notification server") {
		t.Errorf("Check without a bus: %q", p)
	}
	if err := (&DBus{Addr: "tcp:host=127.0.0.1,port=1"}).Post(Banner{Key: keyA}); !errors.Is(err, ErrNetworkBus) {
		t.Errorf("a tcp bus: %v", err)
	}
}

// The notifier step on Linux: doctor names the server and its actions and
// notify-send; uninstall closes the daemon's banners.
func TestLinuxStep(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unix sockets")
	}
	srv := newNotifServer(t, "actions")
	addr := srv.serveSocket()
	ns := newNotifySendShim(t, "notify-send 0.8.3\n")
	idFile := filepath.Join(t.TempDir(), IDFileName)
	s := LinuxStep{Adapter: "dbus", Bus: addr, NotifySend: ns.Path, IDFile: idFile}
	fs := s.Check()
	if len(fs) != 3 || fs[0].Status != doctor.OK || !strings.Contains(fs[0].Evidence, "fake-server beckon-tests 1.0 1.2") ||
		fs[1].Status != doctor.OK || fs[2].Status != doctor.OK || !strings.Contains(fs[2].Evidence, "0.8.3") {
		t.Errorf("doctor: %+v", fs)
	}
	if r := s.Install(doctor.Options{}); r.Worst() != doctor.Info {
		t.Errorf("install: %+v", r)
	}
	if r := s.Uninstall(doctor.Options{}); r.Worst() != doctor.Unchanged {
		t.Errorf("uninstall with nothing posted: %+v", r)
	}
	d := &DBus{Addr: addr, IDFile: idFile}
	d.Post(Banner{Key: keyA, Title: "t", Subtitle: "s"})
	d.Post(Banner{Key: keyB, Title: "t", Subtitle: "s"})
	d.Close()
	if r := s.Uninstall(doctor.Options{DryRun: true}); r.Worst() != doctor.Changed || len(srv.bodies("CloseNotification")) != 0 {
		t.Errorf("dry-run uninstall: %+v", r)
	}
	if r := s.Uninstall(doctor.Options{}); r.Worst() != doctor.Changed || len(r.Actions) != 2 ||
		len(srv.bodies("CloseNotification")) != 2 {
		t.Errorf("uninstall: %+v, closes %v", r, srv.bodies("CloseNotification"))
	}
	// ids kept from an earlier server (a new login): nothing is closed
	os.WriteFile(idFile, []byte(`{"bus":"another","server":":1.0","ids":{"`+keyA+`":41}}`), 0o600)
	for _, dry := range []bool{true, false} {
		r := s.Uninstall(doctor.Options{DryRun: dry})
		if r.Worst() != doctor.Unchanged || !strings.Contains(r.Actions[0].Text, "earlier notification server") ||
			len(srv.bodies("CloseNotification")) != 2 {
			t.Errorf("uninstall (dry run %v) with an earlier server's ids: %+v", dry, r)
		}
	}
	old := newNotifySendShim(t, "notify-send 0.7.9\n")
	s.NotifySend = old.Path
	if fs := s.Check(); fs[2].Status != doctor.Warn || !strings.Contains(fs[2].Evidence, "0.7.10") {
		t.Errorf("doctor with an old notify-send: %+v", fs[2])
	}
	s.NotifySend = ""
	if fs := s.Check(); fs[2].Status != doctor.Warn || !strings.Contains(fs[2].Evidence, "not installed") {
		t.Errorf("doctor without notify-send: %+v", fs[2])
	}
	s.Adapter = "notify-send"
	if fs := s.Check(); len(fs) != 1 || fs[0].Status != doctor.Fail {
		t.Errorf("doctor, notifier.linux = notify-send, none installed: %+v", fs)
	}
	plain := newNotifServer(t) // a server without actions: clicks do nothing
	s.Bus, s.Adapter = plain.serveSocket(), "dbus"
	if fs := s.Check(); len(fs) != 3 || fs[0].Status != doctor.OK || fs[1].Status != doctor.Warn ||
		fs[1].Evidence != ProblemNoActions {
		t.Errorf("doctor, a server without actions: %+v", fs)
	}
	s.Bus = "unix:path=/nonexistent/bus"
	if fs := s.Check(); fs[0].Status != doctor.Fail || !strings.Contains(fs[0].Evidence, "cannot reach") {
		t.Errorf("doctor without a bus: %+v", fs)
	}
}

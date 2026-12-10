package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// The freedesktop notification service (note 19 F2).
const (
	NotifyName  = "org.freedesktop.Notifications"
	notifyPath  = "/org/freedesktop/Notifications"
	notifyIface = "org.freedesktop.Notifications"
)

// AppName is the application name banners carry on Linux.
const AppName = "claude-beckon"

// ClickAction is the action a click on a Linux banner invokes; ClickLabel is
// its label where a server shows actions as buttons.
const (
	ClickAction = "default"
	ClickLabel  = "Open session"
)

// Problem texts of the Linux adapters, for health banners, notify --test and
// doctor.
const (
	ProblemNoActions = "the notification server does not support actions, so clicking a banner cannot bring you " +
		"to its session"
	ProblemOldNotifySend      = "notify-send is older than libnotify 0.7.10, so its banners have no click action"
	ProblemConfinedNotifySend = "notify-send is confined by AppArmor (/etc/apparmor.d/notify-send) to " +
		"GetServerInformation and Notify, so it cannot see the server's actions and its banners have no click " +
		"action"
)

// DBus is Linux's delivery adapter (REQ-C-9): org.freedesktop.Notifications
// on the session bus, from the daemon. Each banner key keeps its server id,
// so a post replaces the banner showing (replaces_id). With OnClick set a
// banner carries the default action, and the server's ActionInvoked runs
// OnClick with the banner's key; NotificationClosed forgets the id. Safe for
// concurrent use.
type DBus struct {
	// Addr is the session bus address (SessionBus).
	Addr string
	// OnClick receives the key of a clicked banner, on a goroutine of its
	// own; nil posts banners without an action.
	OnClick func(key string)
	// IDFile keeps the key → id map across restarts, so a restarted daemon
	// replaces its banners in place; "" keeps it in memory. Only the daemon
	// sets it (it is the single writer, invariant 2). The ids are the
	// server's, so the file names the bus (its guid) and the server (its
	// unique name) they came from, and ids from any other are dropped: they
	// would name another application's notifications.
	IDFile string

	cmu    sync.Mutex // serialises connecting
	mu     sync.Mutex
	conn   *busConn
	bus    string // the guid of the bus the ids belong to
	server string // the unique name of the notification server: the only sender of its signals
	caps   []string
	ids    map[string]uint32
}

// connect opens the bus connection when there is none, by deadline.
func (d *DBus) connect(deadline time.Time) (*busConn, error) {
	d.cmu.Lock()
	defer d.cmu.Unlock()
	d.mu.Lock()
	c := d.conn
	d.mu.Unlock()
	if c != nil && c.alive() {
		return c, nil
	}
	c, err := openBusBy(d.Addr, d.handle, deadline)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*busConn, error) { c.Close(); return nil, err }
	owner, err := serverOwner(c, deadline)
	if err != nil {
		return fail(err)
	}
	d.mu.Lock()
	d.adopt(c.guid, owner) // before the signals can arrive: handle checks their sender
	d.mu.Unlock()
	for _, rule := range matchRules {
		if _, err := c.callUntil(deadline, busName, busPath, busIface, "AddMatch", "s", rule); err != nil {
			return fail(err)
		}
	}
	body, err := c.callUntil(deadline, NotifyName, notifyPath, notifyIface, "GetCapabilities", "")
	if err != nil {
		return fail(fmt.Errorf("the notification server: %w", err))
	}
	caps, ok := stringsOf(body)
	if !ok {
		return fail(fmt.Errorf("the notification server answered GetCapabilities with %v", body))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		d.conn.Close()
	}
	d.conn, d.caps = c, caps
	return c, nil
}

// matchRules are the signals the adapter hears: the server's own (the bus
// delivers them only from the name's owner) and a change of that owner.
var matchRules = []string{
	"type='signal',sender='" + NotifyName + "',path='" + notifyPath + "',interface='" + notifyIface +
		"',member='ActionInvoked'",
	"type='signal',sender='" + NotifyName + "',path='" + notifyPath + "',interface='" + notifyIface +
		"',member='NotificationClosed'",
	"type='signal',sender='" + busName + "',interface='" + busIface + "',member='NameOwnerChanged',arg0='" +
		NotifyName + "'",
}

// serverOwner is the unique name now owning org.freedesktop.Notifications.
func serverOwner(c *busConn, deadline time.Time) (string, error) {
	body, err := c.callUntil(deadline, busName, busPath, busIface, "GetNameOwner", "s", NotifyName)
	if err != nil {
		return "", fmt.Errorf("no notification server on the session bus: %w", err)
	}
	if len(body) == 1 {
		if s, ok := body[0].(string); ok && s != "" {
			return s, nil
		}
	}
	return "", fmt.Errorf("GetNameOwner answered %v", body)
}

// stringsOf is an `as` reply's strings.
func stringsOf(body []any) ([]string, bool) {
	if len(body) != 1 {
		return nil, false
	}
	vs, ok := body[0].([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// adopt makes the ids those of this bus and server: the file's when it was
// written for them, else none; d.mu is held.
func (d *DBus) adopt(bus, server string) {
	if d.ids != nil && d.bus == bus && d.server == server {
		return
	}
	d.bus, d.server, d.ids = bus, server, map[string]uint32{}
	if f := readIDFile(d.IDFile); f.Bus == bus && f.Server == server {
		d.ids = f.IDs
	}
}

// Close ends the bus connection.
func (d *DBus) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return nil
	}
	err := d.conn.Close()
	d.conn = nil
	return err
}

// Capabilities are the server's (GetCapabilities), read on connecting.
func (d *DBus) Capabilities() ([]string, error) {
	if _, err := d.connect(time.Now().Add(callTimeout)); err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.caps), nil
}

// ServerInfo is the server's name, vendor, version and spec version.
func (d *DBus) ServerInfo() ([]string, error) {
	c, err := d.connect(time.Now().Add(callTimeout))
	if err != nil {
		return nil, err
	}
	body, err := c.call(NotifyName, notifyPath, notifyIface, "GetServerInformation", "")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, v := range body {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out, nil
}

func (d *DBus) has(cap string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Contains(d.caps, cap)
}

// Args are Notify's arguments for b with replaces_id id (REQ-C-9): the app
// name, the summary (Title), the body (Subtitle, then Body), the default
// action when a click can be handled, and the hints — urgency normal, the
// sound by name or suppress-sound when silent. Markup in session text is
// escaped where the server reads markup (REQ-AR-12: text stays data).
func (d *DBus) Args(b Banner, id uint32, markup, click bool) []any {
	body := b.Subtitle
	if b.Body != "" {
		body = strings.TrimPrefix(body+"\n"+b.Body, "\n")
	}
	if markup {
		body = escapeMarkup(body)
	}
	body, title := strings.ToValidUTF8(body, "\uFFFD"), strings.ToValidUTF8(b.Title, "\uFFFD")
	actions := []string{}
	if click {
		actions = []string{ClickAction, ClickLabel}
	}
	hints := map[string]Variant{"urgency": {"y", byte(1)}}
	if b.Sound != "" {
		hints["sound-name"] = Variant{"s", SoundName(b.Sound)}
	} else {
		hints["suppress-sound"] = Variant{"b", true}
	}
	return []any{AppName, id, "", title, body, actions, hints, int32(-1)}
}

// macSounds are the macOS system sounds a config names (Glass, the default);
// freedesktop sound themes do not have them.
var macSounds = []string{"Basso", "Blow", "Bottle", "Frog", "Funk", "Glass", "Hero", "Morse", "Ping", "Pop", "Purr",
	"Sosumi", "Submarine", "Tink"}

// SoundName is a banner's sound as a freedesktop sound-theme name: a macOS
// system sound becomes message-new-instant; any other name (a theme name set
// for Linux) is kept.
func SoundName(s string) string {
	if slices.Contains(macSounds, s) {
		return "message-new-instant"
	}
	return s
}

// escapeMarkup escapes the characters the notification spec's body markup
// reads.
func escapeMarkup(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// Post shows b, replacing the banner with its key.
func (d *DBus) Post(b Banner) error {
	if !ValidKey(b.Key) {
		return fmt.Errorf("banner key %q", b.Key)
	}
	deadline := time.Now().Add(PostWait) // the daemon posts inline, as terminal-notifier does
	c, err := d.connect(deadline)
	if err != nil {
		return err
	}
	d.mu.Lock()
	id := d.ids[b.Key]
	d.mu.Unlock()
	args := d.Args(b, id, d.has("body-markup"), d.OnClick != nil)
	r, err := c.callBy(deadline, NotifyName, notifyPath, notifyIface, "Notify", "susssasa{sv}i", args...)
	if err != nil {
		return err
	}
	got, ok := uint32(0), len(r.body) == 1
	if ok {
		got, ok = r.body[0].(uint32)
	}
	if !ok {
		return fmt.Errorf("Notify answered %v", r.body)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for k, v := range d.ids { // a server may hand a freed id out again
		if v == got && k != b.Key {
			delete(d.ids, k)
		}
	}
	d.ids[b.Key] = got
	d.save()
	return nil
}

// Remove closes the banner with this key (CloseNotification); a key with no
// id is not showing.
func (d *DBus) Remove(key string) error {
	c, err := d.connect(time.Now().Add(PostWait))
	if err != nil {
		return err
	}
	d.mu.Lock()
	id, ok := d.ids[key]
	d.mu.Unlock()
	if !ok {
		return nil
	}
	if _, err := c.call(NotifyName, notifyPath, notifyIface, "CloseNotification", "u", id); err != nil {
		return err
	}
	d.forget(id)
	return nil
}

// List reports nothing: the notification spec has no way to list what a
// server shows. A restarted daemon posts again, replacing its banners in
// place through the kept ids (IDFile).
func (d *DBus) List() ([]Listed, error) { return nil, nil }

// Check reports a server that cannot be reached, or that has no actions (a
// click does nothing), for the daemon's health banner (REQ-PO-6).
func (d *DBus) Check() string {
	caps, err := d.Capabilities()
	switch {
	case err != nil:
		return "cannot reach the notification server on the session bus: " + err.Error()
	case d.OnClick != nil && !slices.Contains(caps, "actions"):
		return ProblemNoActions
	}
	return ""
}

// handle receives signals on the reader: it must not call the bus.
func (d *DBus) handle(m *message) {
	if m.typ != msgSignal {
		return
	}
	if m.iface == busIface && m.member == "NameOwnerChanged" && m.sender == busName && len(m.body) == 3 {
		if name, _ := m.body[0].(string); name == NotifyName {
			owner, _ := m.body[2].(string)
			d.serverChanged(owner)
		}
		return
	}
	if m.iface != notifyIface || len(m.body) != 2 {
		return
	}
	id, ok := m.body[0].(uint32)
	if !ok {
		return
	}
	d.mu.Lock()
	server := d.server
	d.mu.Unlock()
	if server == "" || m.sender != server {
		return // only the server's own signals: any client may send one
	}
	switch m.member {
	case "ActionInvoked":
		if action, _ := m.body[1].(string); action != ClickAction || d.OnClick == nil {
			return
		}
		if key := d.keyOf(id); key != "" {
			go d.OnClick(key)
		}
	case "NotificationClosed":
		d.forget(id)
	}
}

// serverChanged: another process owns the notification name now (or none
// does). Its ids name none of beckon's banners.
func (d *DBus) serverChanged(owner string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if owner == d.server {
		return
	}
	d.server, d.ids = owner, map[string]uint32{}
	d.save()
}

func (d *DBus) keyOf(id uint32) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	for k, v := range d.ids {
		if v == id {
			return k
		}
	}
	return ""
}

// forget drops id: the banner is gone.
func (d *DBus) forget(id uint32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := len(d.ids)
	maps.DeleteFunc(d.ids, func(_ string, v uint32) bool { return v == id })
	if len(d.ids) != n {
		d.save()
	}
}

// save writes IDFile (atomically); d.mu is held. A failure costs only the
// in-place replacement after a restart.
func (d *DBus) save() {
	if d.IDFile == "" {
		return
	}
	b, err := json.Marshal(idFile{Bus: d.bus, Server: d.server, IDs: d.ids})
	if err != nil {
		return
	}
	tmp := d.IDFile + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		if os.Rename(tmp, d.IDFile) != nil {
			os.Remove(tmp)
		}
	}
}

// idFile is the daemon's banner ids and the bus and server they belong to.
type idFile struct {
	Bus    string            `json:"bus"`
	Server string            `json:"server"`
	IDs    map[string]uint32 `json:"ids"`
}

// readIDFile reads path; ids is empty (not nil) when it cannot be read.
func readIDFile(path string) idFile {
	var f idFile
	if path != "" {
		if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &f) != nil {
			f = idFile{}
		}
	}
	if f.IDs == nil {
		f.IDs = map[string]uint32{}
	}
	maps.DeleteFunc(f.IDs, func(k string, v uint32) bool { return !ValidKey(k) || v == 0 })
	return f
}

// ReadIDs is a banner-id file's map, whatever server it names; empty when
// it cannot be read.
func ReadIDs(path string) map[string]uint32 { return readIDFile(path).IDs }

// liveIDs are the file's ids when it was written for the bus c is on and
// the notification server now on it; none otherwise.
func liveIDs(c *busConn, path string, deadline time.Time) (map[string]uint32, error) {
	owner, err := serverOwner(c, deadline)
	if err != nil {
		return nil, err
	}
	if f := readIDFile(path); f.Bus == c.guid && f.Server == owner {
		return f.IDs, nil
	}
	return map[string]uint32{}, nil
}

// LiveIDs are the daemon's banner ids still shown by the notification server
// on the bus at addr (liveIDs); nil without connecting when there are none.
func LiveIDs(addr, path string) (map[string]uint32, error) {
	if len(ReadIDs(path)) == 0 {
		return nil, nil
	}
	deadline := time.Now().Add(PostWait)
	c, err := openBusBy(addr, nil, deadline)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return liveIDs(c, path, deadline)
}

// IDFileName is the daemon's banner-id file in the state dir.
const IDFileName = "dbus-ids.json"

// IDFilePath is the banner-id file in stateDir.
func IDFilePath(stateDir string) string { return filepath.Join(stateDir, IDFileName) }

// CloseIDs closes every banner in the id file through the bus at addr
// (uninstall, REQ-CL-9); it reports the keys it closed.
func CloseIDs(addr, path string) ([]string, error) {
	if len(ReadIDs(path)) == 0 {
		return nil, nil
	}
	c, err := openBus(addr, nil)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	ids, err := liveIDs(c, path, time.Now().Add(callTimeout))
	if err != nil {
		return nil, err
	}
	var closed []string
	var errs []error
	for k, id := range ids {
		if _, err := c.call(NotifyName, notifyPath, notifyIface, "CloseNotification", "u", id); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", k, err))
			continue
		}
		closed = append(closed, k)
	}
	slices.Sort(closed)
	return closed, errors.Join(errs...)
}

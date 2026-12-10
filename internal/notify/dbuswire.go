package notify

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// A minimal D-Bus client (the wire protocol of the D-Bus specification): enough
// for the session bus and org.freedesktop.Notifications — SASL EXTERNAL,
// method calls with replies, signals, and the basic and container types. It
// replaces a dependency (godbus) and opens no network connection: only unix
// socket addresses are dialled (REQ-F-4, ADR-024).

// Message types.
const (
	msgCall   byte = 1
	msgReturn byte = 2
	msgError  byte = 3
	msgSignal byte = 4
)

// flagNoReply asks for no method return.
const flagNoReply byte = 1

// maxMessage caps a message read from the bus: notifications are small, and
// a declared length is never trusted for an allocation beyond it.
const maxMessage = 8 << 20

// Variant is a D-Bus variant: a value with its signature.
type Variant struct {
	Sig   string
	Value any
}

// message is one D-Bus message: the header fields beckon uses, and the body.
type message struct {
	typ, flags  byte
	serial      uint32
	path, iface string
	member      string
	errName     string
	replySerial uint32
	dest        string
	sender      string
	sig         string
	body        []any
}

// Header field codes.
const (
	fieldPath        = 1
	fieldInterface   = 2
	fieldMember      = 3
	fieldErrorName   = 4
	fieldReplySerial = 5
	fieldDestination = 6
	fieldSender      = 7
	fieldSignature   = 8
)

// nextType splits the first complete type off a signature.
func nextType(sig string) (string, string, error) {
	if sig == "" {
		return "", "", errors.New("empty signature")
	}
	switch sig[0] {
	case 'a':
		t, rest, err := nextType(sig[1:])
		return "a" + t, rest, err
	case '(', '{':
		end := map[byte]byte{'(': ')', '{': '}'}[sig[0]]
		depth := 0
		for i := 0; i < len(sig); i++ {
			switch sig[i] {
			case '(', '{':
				depth++
			case ')', '}':
				depth--
				if depth == 0 {
					inner, err := types(sig[1:i])
					if sig[i] != end || len(inner) == 0 || err != nil ||
						end == '}' && (len(inner) != 2 || len(inner[0]) != 1 || inner[0] == "v") {
						return "", "", fmt.Errorf("bad signature %q", sig)
					}
					return sig[:i+1], sig[i+1:], nil
				}
			}
		}
		return "", "", fmt.Errorf("unbalanced signature %q", sig)
	case 'y', 'b', 'n', 'q', 'i', 'u', 'x', 't', 'd', 'h', 's', 'o', 'g', 'v':
		return sig[:1], sig[1:], nil
	}
	return "", "", fmt.Errorf("unknown type %q in signature", sig[0])
}

// types splits a signature into its complete types; a dict entry stands
// only inside an array.
func types(sig string) ([]string, error) {
	var out []string
	for sig != "" {
		t, rest, err := nextType(sig)
		if err == nil && t[0] == '{' {
			err = fmt.Errorf("dict entry outside an array in %q", sig)
		}
		if err != nil {
			return nil, err
		}
		out, sig = append(out, t), rest
	}
	return out, nil
}

// alignOf is the alignment of a type's first byte.
func alignOf(t string) int {
	switch t[0] {
	case 'y', 'g', 'v':
		return 1
	case 'n', 'q':
		return 2
	case 'x', 't', 'd', '(', '{':
		return 8
	}
	return 4
}

// encoder marshals values in its byte order (nil: little-endian, which every
// message beckon sends uses).
type encoder struct {
	b     []byte
	order binary.AppendByteOrder
}

func (e *encoder) o() binary.AppendByteOrder {
	if e.order == nil {
		return binary.LittleEndian
	}
	return e.order
}

func (e *encoder) align(n int) {
	for len(e.b)%n != 0 {
		e.b = append(e.b, 0)
	}
}

func (e *encoder) u32(v uint32) { e.align(4); e.b = e.o().AppendUint32(e.b, v) }

func (e *encoder) str(s string) {
	e.u32(uint32(len(s)))
	e.b = append(append(e.b, s...), 0)
}

func (e *encoder) sig(s string) { e.b = append(append(append(e.b, byte(len(s))), s...), 0) }

// value marshals v as the complete type t.
func (e *encoder) value(t string, v any) error {
	bad := func() error { return fmt.Errorf("cannot marshal %T as %q", v, t) }
	switch t[0] {
	case 'y':
		b, ok := v.(byte)
		if !ok {
			return bad()
		}
		e.b = append(e.b, b)
	case 'b':
		b, ok := v.(bool)
		if !ok {
			return bad()
		}
		n := uint32(0)
		if b {
			n = 1
		}
		e.u32(n)
	case 'i':
		n, ok := v.(int32)
		if !ok {
			return bad()
		}
		e.u32(uint32(n))
	case 'u', 'h':
		n, ok := v.(uint32)
		if !ok {
			return bad()
		}
		e.u32(n)
	case 's', 'o':
		s, ok := v.(string)
		if !ok || strings.IndexByte(s, 0) >= 0 || !utf8.ValidString(s) { // the bus drops a peer for invalid UTF-8
			return bad()
		}
		e.str(s)
	case 'g':
		s, ok := v.(string)
		if !ok || len(s) > 255 {
			return bad()
		}
		e.sig(s)
	case 'v':
		vv, ok := v.(Variant)
		if !ok {
			return bad()
		}
		if _, rest, err := nextType(vv.Sig); err != nil || rest != "" {
			return bad()
		}
		e.sig(vv.Sig)
		return e.value(vv.Sig, vv.Value)
	case 'a':
		return e.array(t[1:], v)
	case '(':
		fs, ok := v.([]any)
		ts, err := types(t[1 : len(t)-1])
		if !ok || err != nil || len(fs) != len(ts) {
			return bad()
		}
		e.align(8)
		for i, ft := range ts {
			if err := e.value(ft, fs[i]); err != nil {
				return err
			}
		}
	default:
		return bad()
	}
	return nil
}

// array marshals an array of elem: []string for as, map[string]Variant for
// a{sv}, else []any (a dict entry is a two-element []any).
func (e *encoder) array(elem string, v any) error {
	e.u32(0)
	at := len(e.b) - 4
	e.align(alignOf(elem))
	start := len(e.b)
	var err error
	switch a := v.(type) {
	case []string:
		for _, s := range a {
			if err = e.value(elem, s); err != nil {
				return err
			}
		}
	case map[string]Variant:
		if elem != "{sv}" {
			return fmt.Errorf("cannot marshal a map as a%s", elem)
		}
		keys := make([]string, 0, len(a))
		for k := range a {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			e.align(8)
			e.str(k)
			if err = e.value("v", a[k]); err != nil {
				return err
			}
		}
	case []any:
		for _, x := range a {
			if elem[0] == '{' {
				kv, ok := x.([]any)
				if !ok || len(kv) != 2 {
					return fmt.Errorf("cannot marshal %T as a dict entry", x)
				}
				kt, vt, _ := nextType(elem[1 : len(elem)-1])
				e.align(8)
				if err = e.value(kt, kv[0]); err == nil {
					err = e.value(vt, kv[1])
				}
			} else {
				err = e.value(elem, x)
			}
			if err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("cannot marshal %T as a%s", v, elem)
	}
	n := e.o().AppendUint32(nil, uint32(len(e.b)-start))
	copy(e.b[at:], n)
	return nil
}

// decoder unmarshals values; the first error sticks.
type decoder struct {
	b     []byte
	off   int
	order binary.ByteOrder
	err   error
	depth int
}

func (d *decoder) fail(format string, args ...any) {
	if d.err == nil {
		d.err = fmt.Errorf(format, args...)
	}
}

func (d *decoder) align(n int) {
	for d.off%n != 0 {
		d.off++
	}
	if d.off > len(d.b) {
		d.fail("truncated message")
		d.off = len(d.b)
	}
}

func (d *decoder) take(n int) []byte {
	if d.err != nil || n < 0 || d.off+n > len(d.b) {
		d.fail("truncated message")
		return make([]byte, max(n, 0))
	}
	p := d.b[d.off : d.off+n]
	d.off += n
	return p
}

func (d *decoder) u32() uint32 { d.align(4); return d.order.Uint32(d.take(4)) }

func (d *decoder) str() string {
	n := d.u32()
	if n > maxMessage {
		d.fail("string of %d bytes", n)
		return ""
	}
	s := string(d.take(int(n)))
	if d.take(1)[0] != 0 {
		d.fail("string not terminated")
	}
	return s
}

func (d *decoder) sig() string {
	n := int(d.take(1)[0])
	s := string(d.take(n))
	if d.take(1)[0] != 0 {
		d.fail("signature not terminated")
	}
	return s
}

// value unmarshals the complete type t: byte, bool, int16, uint16, int32,
// uint32, int64, uint64, float64, string, Variant, []any (an array, a struct,
// a dict entry).
func (d *decoder) value(t string) any {
	if d.err != nil {
		return nil
	}
	if d.depth++; d.depth > 64 {
		d.fail("nested too deeply")
		return nil
	}
	defer func() { d.depth-- }()
	switch t[0] {
	case 'y':
		return d.take(1)[0]
	case 'b':
		return d.u32() != 0
	case 'n', 'q':
		d.align(2)
		n := d.order.Uint16(d.take(2))
		if t[0] == 'n' {
			return int16(n)
		}
		return n
	case 'i':
		return int32(d.u32())
	case 'u', 'h':
		return d.u32()
	case 'x', 't', 'd':
		d.align(8)
		n := d.order.Uint64(d.take(8))
		switch t[0] {
		case 'x':
			return int64(n)
		case 'd':
			return math.Float64frombits(n)
		}
		return n
	case 's', 'o':
		return d.str()
	case 'g':
		return d.sig()
	case 'v':
		s := d.sig()
		if _, rest, err := nextType(s); err != nil || rest != "" {
			d.fail("bad variant signature %q", s)
			return nil
		}
		return Variant{s, d.value(s)}
	case 'a':
		n := int(d.u32())
		elem := t[1:]
		d.align(alignOf(elem))
		end := d.off + n
		if n > maxMessage || end > len(d.b) {
			d.fail("truncated array")
			return nil
		}
		out := []any{}
		for d.err == nil && d.off < end {
			out = append(out, d.value(elem))
		}
		if d.off != end {
			d.fail("array overran its length")
		}
		return out
	case '(', '{':
		d.align(8)
		ts, err := types(t[1 : len(t)-1])
		if err != nil {
			d.fail("%v", err)
			return nil
		}
		out := make([]any, 0, len(ts))
		for _, ft := range ts {
			out = append(out, d.value(ft))
		}
		return out
	}
	d.fail("unknown type %q", t)
	return nil
}

// marshal encodes m, little-endian, with the given serial.
func (m *message) marshal(serial uint32) ([]byte, error) {
	return m.marshalIn(binary.LittleEndian, serial)
}

// marshalIn encodes m in a byte order.
func (m *message) marshalIn(order binary.AppendByteOrder, serial uint32) ([]byte, error) {
	body := encoder{order: order}
	ts, err := types(m.sig)
	if err != nil {
		return nil, err
	}
	if len(ts) != len(m.body) {
		return nil, fmt.Errorf("signature %q for %d values", m.sig, len(m.body))
	}
	for i, t := range ts {
		if err := body.value(t, m.body[i]); err != nil {
			return nil, err
		}
	}
	mark := byte('l')
	if order == binary.BigEndian {
		mark = 'B'
	}
	e := encoder{b: []byte{mark, m.typ, m.flags, 1}, order: order}
	e.u32(uint32(len(body.b)))
	e.u32(serial)
	var fields []any
	add := func(code byte, sig string, v any) {
		fields = append(fields, []any{code, Variant{sig, v}})
	}
	for _, f := range []struct {
		code byte
		sig  string
		v    string
	}{{fieldPath, "o", m.path}, {fieldInterface, "s", m.iface}, {fieldMember, "s", m.member},
		{fieldErrorName, "s", m.errName}, {fieldDestination, "s", m.dest}, {fieldSender, "s", m.sender},
		{fieldSignature, "g", m.sig}} {
		if f.v != "" {
			add(f.code, f.sig, f.v)
		}
	}
	if m.replySerial != 0 {
		add(fieldReplySerial, "u", m.replySerial)
	}
	if err := e.array("(yv)", fields); err != nil {
		return nil, err
	}
	e.align(8)
	return append(e.b, body.b...), nil
}

// readMessage reads one message.
func readMessage(r io.Reader) (*message, error) {
	head := make([]byte, 16)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	var order binary.ByteOrder
	switch head[0] {
	case 'l':
		order = binary.LittleEndian
	case 'B':
		order = binary.BigEndian
	default:
		return nil, fmt.Errorf("bad byte order %q", head[0])
	}
	if head[3] != 1 {
		return nil, fmt.Errorf("protocol version %d", head[3])
	}
	bodyLen, fieldsLen := order.Uint32(head[4:]), order.Uint32(head[12:])
	pad := (8 - (16+int(fieldsLen))%8) % 8
	total := 16 + int64(fieldsLen) + int64(pad) + int64(bodyLen)
	if total > maxMessage {
		return nil, fmt.Errorf("message of %d bytes", total)
	}
	buf := make([]byte, total)
	copy(buf, head)
	if _, err := io.ReadFull(r, buf[16:]); err != nil {
		return nil, err
	}
	m := &message{typ: head[1], flags: head[2], serial: order.Uint32(head[8:])}
	d := &decoder{b: buf[:16+int(fieldsLen)], off: 12, order: order}
	fields, _ := d.value("a(yv)").([]any)
	if d.err != nil {
		return nil, d.err
	}
	for _, f := range fields {
		kv := f.([]any)
		v, _ := kv[1].(Variant)
		s, _ := v.Value.(string)
		switch kv[0].(byte) {
		case fieldPath:
			m.path = s
		case fieldInterface:
			m.iface = s
		case fieldMember:
			m.member = s
		case fieldErrorName:
			m.errName = s
		case fieldReplySerial:
			m.replySerial, _ = v.Value.(uint32)
		case fieldDestination:
			m.dest = s
		case fieldSender:
			m.sender = s
		case fieldSignature:
			m.sig = s
		}
	}
	ts, err := types(m.sig)
	if err != nil {
		return nil, err
	}
	bd := &decoder{b: buf[16+int(fieldsLen)+pad:], order: order}
	for _, t := range ts {
		m.body = append(m.body, bd.value(t))
	}
	if bd.err != nil {
		return nil, bd.err
	}
	return m, nil
}

// errClosed is a call's error once the connection has gone.
var errClosed = errors.New("the D-Bus connection is closed")

// busConn is one connection: a writer, and a reader goroutine that routes
// replies to their calls and hands every other message to handle, which runs
// on the reader and so must not block on the connection.
type busConn struct {
	rw     io.ReadWriteCloser
	r      *bufio.Reader
	handle func(*message)

	wmu    sync.Mutex
	serial uint32

	mu    sync.Mutex
	calls map[uint32]chan *message
	err   error
	done  chan struct{}
	// name is the unique name the bus gave this connection (Hello).
	name string
	// guid is the bus's id (SASL OK): it changes when the bus does.
	guid string
}

// callTimeout bounds every call: a notification server that does not
// answer must not hold the daemon.
const callTimeout = 5 * time.Second

// newConn starts the reader on an authenticated stream.
func newConn(rw io.ReadWriteCloser, r *bufio.Reader, handle func(*message)) *busConn {
	c := &busConn{rw: rw, r: r, handle: handle, calls: map[uint32]chan *message{}, done: make(chan struct{})}
	go c.read()
	return c
}

func (c *busConn) read() {
	for {
		m, err := readMessage(c.r)
		if err != nil {
			c.mu.Lock()
			c.err = err
			c.mu.Unlock()
			close(c.done)
			c.rw.Close()
			return
		}
		if m.typ == msgReturn || m.typ == msgError {
			c.mu.Lock()
			ch := c.calls[m.replySerial]
			delete(c.calls, m.replySerial)
			c.mu.Unlock()
			if ch != nil {
				ch <- m
			}
			continue
		}
		if c.handle != nil {
			c.handle(m)
		}
	}
}

// send writes m with the next serial.
func (c *busConn) send(m *message, reply chan *message) (uint32, error) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.serial++
	b, err := m.marshal(c.serial)
	if err != nil {
		return 0, err
	}
	if reply != nil {
		c.mu.Lock()
		c.calls[c.serial] = reply
		c.mu.Unlock()
	}
	if d, ok := c.rw.(interface{ SetWriteDeadline(time.Time) error }); ok {
		_ = d.SetWriteDeadline(time.Now().Add(callTimeout))
	}
	if _, err := c.rw.Write(b); err != nil {
		c.Close()
		return 0, err
	}
	return c.serial, nil
}

// call sends a method call and waits for its reply's body.
func (c *busConn) call(dest, path, iface, member, sig string, args ...any) ([]any, error) {
	r, err := c.callMsg(dest, path, iface, member, sig, args...)
	if err != nil {
		return nil, err
	}
	return r.body, nil
}

// callMsg sends a method call and waits at most callTimeout for its reply.
func (c *busConn) callMsg(dest, path, iface, member, sig string, args ...any) (*message, error) {
	return c.callBy(time.Now().Add(callTimeout), dest, path, iface, member, sig, args...)
}

// callUntil is call with a deadline.
func (c *busConn) callUntil(deadline time.Time, dest, path, iface, member, sig string, args ...any) ([]any, error) {
	r, err := c.callBy(deadline, dest, path, iface, member, sig, args...)
	if err != nil {
		return nil, err
	}
	return r.body, nil
}

// callBy sends a method call and waits for its reply until deadline.
func (c *busConn) callBy(deadline time.Time, dest, path, iface, member, sig string, args ...any) (*message, error) {
	reply := make(chan *message, 1)
	m := &message{typ: msgCall, dest: dest, path: path, iface: iface, member: member, sig: sig, body: args}
	serial, err := c.send(m, reply)
	if err != nil {
		return nil, err
	}
	t := time.NewTimer(time.Until(deadline))
	defer t.Stop()
	select {
	case r := <-reply:
		if r.typ == msgError {
			text := r.errName
			if len(r.body) > 0 {
				if s, ok := r.body[0].(string); ok {
					text += ": " + s
				}
			}
			return nil, &BusError{Name: r.errName, Text: text}
		}
		return r, nil
	case <-c.done:
		return nil, c.closedErr()
	case <-t.C:
		c.mu.Lock()
		delete(c.calls, serial)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s.%s: no answer in time", iface, member)
	}
}

func (c *busConn) closedErr() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil || errors.Is(c.err, io.EOF) || errors.Is(c.err, os.ErrClosed) {
		return errClosed
	}
	return fmt.Errorf("%w: %v", errClosed, c.err)
}

// alive reports whether the reader still runs.
func (c *busConn) alive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// Close ends the connection; the reader stops.
func (c *busConn) Close() error { return c.rw.Close() }

// BusError is an error reply.
type BusError struct{ Name, Text string }

func (e *BusError) Error() string { return e.Text }

// The message bus itself.
const (
	busName  = "org.freedesktop.DBus"
	busPath  = "/org/freedesktop/DBus"
	busIface = "org.freedesktop.DBus"
)

// authenticate runs SASL EXTERNAL as this user (the bus reads the peer's
// credentials from the socket); it returns the bus's guid.
func authenticate(w io.Writer, r *bufio.Reader, uid int) (string, error) {
	id := fmt.Sprintf("%x", strconv.Itoa(uid))
	if _, err := io.WriteString(w, "\x00AUTH EXTERNAL "+id+"\r\n"); err != nil {
		return "", err
	}
	line, err := r.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("D-Bus authentication: %w", err)
	}
	if !strings.HasPrefix(line, "OK ") {
		return "", fmt.Errorf("D-Bus authentication refused: %s", strings.TrimSpace(line))
	}
	_, err = io.WriteString(w, "BEGIN\r\n")
	return strings.TrimSpace(strings.TrimPrefix(line, "OK ")), err
}

// openBus connects to the bus at addr, authenticates and says Hello; handle
// receives signals and calls.
func openBus(addr string, handle func(*message)) (*busConn, error) {
	return openBusBy(addr, handle, time.Now().Add(callTimeout))
}

// openBusBy is openBus done by deadline.
func openBusBy(addr string, handle func(*message), deadline time.Time) (*busConn, error) {
	path, err := BusSocket(addr)
	if err != nil {
		return nil, err
	}
	f, err := dialUnix(path)
	if err != nil {
		return nil, fmt.Errorf("connect to the session bus %s: %w", addr, err)
	}
	_ = f.SetDeadline(deadline)
	r := bufio.NewReader(f)
	guid, err := authenticate(f, r, os.Getuid())
	if err != nil {
		f.Close()
		return nil, err
	}
	_ = f.SetDeadline(time.Time{})
	c := newConn(f, r, handle)
	c.guid = guid
	body, err := c.callUntil(deadline, busName, busPath, busIface, "Hello", "")
	if err != nil {
		c.Close()
		return nil, err
	}
	if len(body) == 1 {
		c.name, _ = body[0].(string)
	}
	return c, nil
}

// ErrNetworkBus refuses a bus address that is not a unix socket: beckon makes
// no network connection (REQ-F-4).
var ErrNetworkBus = errors.New("only unix-socket bus addresses are used (no network)")

// BusSocket is the socket of the first unix: entry of a D-Bus address list,
// an abstract one as "@name".
func BusSocket(addr string) (string, error) {
	if strings.TrimSpace(addr) == "" {
		return "", errors.New("no session bus address (DBUS_SESSION_BUS_ADDRESS)")
	}
	for _, entry := range strings.Split(addr, ";") {
		transport, params, ok := strings.Cut(entry, ":")
		if !ok || transport != "unix" {
			continue
		}
		for _, kv := range strings.Split(params, ",") {
			k, v, _ := strings.Cut(kv, "=")
			v, err := unescapeAddr(v)
			if err != nil || v == "" {
				continue
			}
			switch k {
			case "path":
				return v, nil
			case "abstract":
				return "@" + v, nil
			}
		}
	}
	return "", fmt.Errorf("%w: %q", ErrNetworkBus, addr)
}

// unescapeAddr undoes an address value's %XX escapes.
func unescapeAddr(v string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] != '%' {
			b.WriteByte(v[i])
			continue
		}
		if i+2 >= len(v) {
			return "", errors.New("bad escape")
		}
		n, err := strconv.ParseUint(v[i+1:i+3], 16, 8)
		if err != nil {
			return "", err
		}
		b.WriteByte(byte(n))
		i += 2
	}
	return b.String(), nil
}

// SessionBus is the session bus address in env: DBUS_SESSION_BUS_ADDRESS,
// else systemd's per-user bus under XDG_RUNTIME_DIR; "" when neither is set.
func SessionBus(lookup func(string) (string, bool)) string {
	if v, ok := lookup("DBUS_SESSION_BUS_ADDRESS"); ok && v != "" {
		return v
	}
	if v, ok := lookup("XDG_RUNTIME_DIR"); ok && strings.HasPrefix(v, "/") {
		return "unix:path=" + strings.TrimRight(v, "/") + "/bus"
	}
	return ""
}

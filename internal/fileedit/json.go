package fileedit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrNotObject and ErrNotArray are values the splice functions will not edit:
// a shape nobody here understands well enough to splice.
var (
	ErrNotObject = errors.New("not a JSON object")
	ErrNotArray  = errors.New("not a JSON array")
)

// member is one member of an object: where its key starts and where its
// value starts and ends, as byte offsets into the object's text.
type member struct {
	key                        string
	keyStart, valStart, valEnd int
}

// object is the parsed outline of one JSON object's text.
type object struct {
	src             string
	members         []member
	openAt, closeAt int
}

// parseObject outlines an object. It is a token walk: encoding/json decides
// what is valid, and offsets come from the decoder's own position, so a
// string holding a brace or an escaped quote cannot confuse it. Text after
// the closing brace must be whitespace.
func parseObject(src string) (object, error) {
	o := object{src: src}
	dec := json.NewDecoder(strings.NewReader(src))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return o, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return o, ErrNotObject
	}
	o.openAt = int(dec.InputOffset()) - 1
	for dec.More() {
		before := int(dec.InputOffset())
		tok, err := dec.Token()
		if err != nil {
			return o, err
		}
		name, ok := tok.(string)
		if !ok {
			return o, ErrNotObject
		}
		keyEnd := int(dec.InputOffset())
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return o, err
		}
		o.members = append(o.members, member{
			key:      name,
			keyStart: skipSeparators(src, before),
			valStart: valueStart(src, keyEnd),
			valEnd:   int(dec.InputOffset()),
		})
	}
	if _, err := dec.Token(); err != nil {
		return o, err
	}
	o.closeAt = int(dec.InputOffset()) - 1
	if strings.TrimSpace(src[o.closeAt+1:]) != "" {
		return o, errors.New("text after the end of the JSON object")
	}
	return o, nil
}

func (o object) find(key string) (member, int, error) {
	at, n := -1, 0
	for i, m := range o.members {
		if m.key == key {
			at, n = i, n+1
		}
	}
	if n > 1 {
		return member{}, -1, fmt.Errorf("key %q appears %d times", key, n)
	}
	if at < 0 {
		return member{}, -1, nil
	}
	return o.members[at], at, nil
}

// Keys lists an object's keys in document order.
func Keys(obj string) ([]string, error) {
	o, err := parseObject(obj)
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(o.members))
	for i, m := range o.members {
		keys[i] = m.key
	}
	return keys, nil
}

// Get returns the raw text of a key's value. A key that appears more than
// once is an error: which value a reader takes is not something to guess.
func Get(obj, key string) (string, bool, error) {
	o, err := parseObject(obj)
	if err != nil {
		return "", false, err
	}
	m, at, err := o.find(key)
	if err != nil || at < 0 {
		return "", false, err
	}
	return obj[m.valStart:m.valEnd], true, nil
}

// Layout is how an inserted member is written.
type Layout struct {
	// Pretty puts the member on its own line, indented by Indent; the
	// closing brace of an object that had no members goes on its own line
	// indented by Close.
	Pretty        bool
	Indent, Close string
}

// LayoutOf is the layout an object's existing members use, or, for an object
// with none, its parent's member indentation plus unit.
func LayoutOf(obj, parentIndent, unit string) Layout {
	o, err := parseObject(obj)
	if err == nil && len(o.members) > 0 {
		line := strings.LastIndexByte(obj[:o.members[0].keyStart], '\n')
		if line < 0 {
			return Layout{}
		}
		if p := obj[line+1 : o.members[0].keyStart]; strings.TrimLeft(p, " \t") == "" {
			return Layout{Pretty: true, Indent: p, Close: parentIndent}
		}
		return Layout{}
	}
	return Layout{Pretty: unit != "", Indent: parentIndent + unit, Close: parentIndent}
}

// Set sets key to value (raw JSON text), preserving every other byte. A new
// key is appended as the last member, so deleting it again restores the text
// exactly.
func Set(obj, key, value string, l Layout) (string, error) {
	o, err := parseObject(obj)
	if err != nil {
		return "", err
	}
	m, at, err := o.find(key)
	if err != nil {
		return "", err
	}
	if at >= 0 {
		return obj[:m.valStart] + value + obj[m.valEnd:], nil
	}
	quoted, _ := json.Marshal(key)
	text := string(quoted) + ": " + value
	if len(o.members) == 0 {
		if l.Pretty {
			return obj[:o.openAt+1] + "\n" + l.Indent + text + "\n" + l.Close + obj[o.closeAt:], nil
		}
		return obj[:o.openAt+1] + text + obj[o.closeAt:], nil
	}
	last := o.members[len(o.members)-1].valEnd
	sep := ", "
	if l.Pretty {
		sep = ",\n" + l.Indent
	}
	return obj[:last] + sep + text + obj[last:], nil
}

// Delete removes a key, its value and the comma joining it to its
// neighbours, and reports whether it was there.
func Delete(obj, key string) (string, bool, error) {
	o, err := parseObject(obj)
	if err != nil {
		return "", false, err
	}
	_, i, err := o.find(key)
	if err != nil || i < 0 {
		return obj, false, err
	}
	s := o.members[i]
	switch {
	case len(o.members) == 1:
		return obj[:o.openAt] + "{}" + obj[o.closeAt+1:], true, nil
	case i == 0:
		return obj[:s.keyStart] + obj[o.members[1].keyStart:], true, nil
	default:
		return obj[:o.members[i-1].valEnd] + obj[s.valEnd:], true, nil
	}
}

// array is the parsed outline of one JSON array's text: each element's
// start and end offsets.
type array struct {
	src             string
	elems           [][2]int
	openAt, closeAt int
}

func parseArray(src string) (array, error) {
	a := array{src: src}
	dec := json.NewDecoder(strings.NewReader(src))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return a, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return a, ErrNotArray
	}
	a.openAt = int(dec.InputOffset()) - 1
	for dec.More() {
		before := int(dec.InputOffset())
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return a, err
		}
		a.elems = append(a.elems, [2]int{skipSeparators(src, before), int(dec.InputOffset())})
	}
	if _, err := dec.Token(); err != nil {
		return a, err
	}
	a.closeAt = int(dec.InputOffset()) - 1
	if strings.TrimSpace(src[a.closeAt+1:]) != "" {
		return a, errors.New("text after the end of the JSON array")
	}
	return a, nil
}

// Elements returns the raw text of each element of an array.
func Elements(arr string) ([]string, error) {
	a, err := parseArray(arr)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(a.elems))
	for i, e := range a.elems {
		out[i] = arr[e[0]:e[1]]
	}
	return out, nil
}

// ArrayLayoutOf is the layout an array's existing elements use, or, for an
// empty array, its parent's member indentation plus unit.
func ArrayLayoutOf(arr, parentIndent, unit string) Layout {
	a, err := parseArray(arr)
	if err == nil && len(a.elems) > 0 {
		line := strings.LastIndexByte(arr[:a.elems[0][0]], '\n')
		if line < 0 {
			return Layout{}
		}
		if p := arr[line+1 : a.elems[0][0]]; strings.TrimLeft(p, " \t") == "" {
			return Layout{Pretty: true, Indent: p, Close: parentIndent}
		}
		return Layout{}
	}
	return Layout{Pretty: unit != "", Indent: parentIndent + unit, Close: parentIndent}
}

// Append adds value (raw JSON text) as the array's last element, preserving
// every other byte, so removing it again restores the text exactly.
func Append(arr, value string, l Layout) (string, error) {
	a, err := parseArray(arr)
	if err != nil {
		return "", err
	}
	if len(a.elems) == 0 {
		if l.Pretty {
			return arr[:a.openAt+1] + "\n" + l.Indent + value + "\n" + l.Close + arr[a.closeAt:], nil
		}
		return arr[:a.openAt+1] + value + arr[a.closeAt:], nil
	}
	last := a.elems[len(a.elems)-1][1]
	sep := ", "
	if l.Pretty {
		sep = ",\n" + l.Indent
	}
	return arr[:last] + sep + value + arr[last:], nil
}

// Remove deletes element i and the comma joining it to its neighbours.
func Remove(arr string, i int) (string, error) {
	a, err := parseArray(arr)
	if err != nil {
		return "", err
	}
	if i < 0 || i >= len(a.elems) {
		return "", fmt.Errorf("no element %d", i)
	}
	switch {
	case len(a.elems) == 1:
		return arr[:a.openAt] + "[]" + arr[a.closeAt+1:], nil
	case i == 0:
		return arr[:a.elems[0][0]] + arr[a.elems[1][0]:], nil
	default:
		return arr[:a.elems[i-1][1]] + arr[a.elems[i][1]:], nil
	}
}

// ReplaceElement sets element i to value, preserving every other byte.
func ReplaceElement(arr string, i int, value string) (string, error) {
	a, err := parseArray(arr)
	if err != nil {
		return "", err
	}
	if i < 0 || i >= len(a.elems) {
		return "", fmt.Errorf("no element %d", i)
	}
	return arr[:a.elems[i][0]] + value + arr[a.elems[i][1]:], nil
}

// Render lays out value (valid JSON text) as the value of a member indented
// by indent: compact when unit is empty, else one element per line with each
// level indented by unit more.
func Render(value, indent, unit string) (string, error) {
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(value)); err != nil {
		return "", err
	}
	if unit == "" {
		return b.String(), nil
	}
	var out bytes.Buffer
	if err := json.Indent(&out, b.Bytes(), indent, unit); err != nil {
		return "", err
	}
	return out.String(), nil
}

// skipSeparators walks forward over whitespace and the comma between the
// previous member and this one, to the opening quote of the key.
func skipSeparators(src string, from int) int {
	for from < len(src) {
		switch src[from] {
		case ' ', '\t', '\r', '\n', ',':
			from++
		default:
			return from
		}
	}
	return from
}

// valueStart walks forward from the end of a key over the colon to the
// first byte of the value.
func valueStart(src string, from int) int {
	for from < len(src) && src[from] != ':' {
		from++
	}
	from++
	for from < len(src) && strings.IndexByte(" \t\r\n", src[from]) >= 0 {
		from++
	}
	return from
}

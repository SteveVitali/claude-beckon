package config

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
)

// Dump writes c as TOML in §10's layout: the same tables, keys and order,
// without the comments. It parses back to c (NoNotify aside, which is not a
// file key).
func Dump(c Config) []byte {
	var b bytes.Buffer
	w := reflect.ValueOf(toWire(c))
	for i := 0; i < w.NumField(); i++ {
		emitTable(&b, w.Type().Field(i).Tag.Get("toml"), w.Field(i))
	}
	return b.Bytes()
}

// emitTable writes one [table]: its scalar keys first, then its sub-tables,
// as TOML requires.
func emitTable(b *bytes.Buffer, name string, table reflect.Value) {
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	fmt.Fprintf(b, "[%s]\n", name)
	t := table.Type()
	for i := 0; i < t.NumField(); i++ {
		if table.Field(i).Kind() != reflect.Struct {
			fmt.Fprintf(b, "%s = %s\n", t.Field(i).Tag.Get("toml"), value(table.Field(i)))
		}
	}
	for i := 0; i < t.NumField(); i++ {
		if table.Field(i).Kind() == reflect.Struct {
			emitTable(b, name+"."+t.Field(i).Tag.Get("toml"), table.Field(i))
		}
	}
}

func value(v reflect.Value) string {
	switch v.Kind() {
	case reflect.Bool:
		return fmt.Sprint(v.Bool())
	case reflect.Int:
		return fmt.Sprint(v.Int())
	case reflect.String:
		return quote(v.String())
	case reflect.Slice:
		items := make([]string, v.Len())
		for i := range items {
			items[i] = quote(v.Index(i).String())
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	panic("config: no TOML form for " + v.Kind().String())
}

// quote writes a TOML basic string. Go's strconv.Quote is close but emits
// \x escapes, which TOML does not have.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range strings.ToValidUTF8(s, "\uFFFD") {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

package fileedit

import (
	"encoding/json"
	"strings"
	"testing"
)

const doc = `{
  "model": "opus",
  "weird": "a } brace, an \" escaped quote and a , comma",
  "n": 1.50e3,
  "nested": {"a": [1, 2]}
}
`

// Every byte outside the edited value survives: key order, spacing, the
// number's spelling, strings holding JSON punctuation.
func TestSetAndDeleteSplice(t *testing.T) {
	got, err := Set(doc, "model", `"sonnet"`, Layout{})
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(doc, `"opus"`, `"sonnet"`, 1); got != want {
		t.Errorf("replace:\n%s\nwant\n%s", got, want)
	}

	l := LayoutOf(doc, "", "  ")
	if !l.Pretty || l.Indent != "  " {
		t.Fatalf("layout %+v, want pretty with two spaces", l)
	}
	added, err := Set(doc, "hooks", `{}`, l)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(added, "\"nested\": {\"a\": [1, 2]},\n  \"hooks\": {}\n}\n") {
		t.Errorf("insert is not the last member on its own line:\n%s", added)
	}
	back, ok, err := Delete(added, "hooks")
	if err != nil || !ok || back != doc {
		t.Errorf("delete after insert did not restore the text exactly (ok %v err %v):\n%s", ok, err, back)
	}

	for _, key := range []string{"model", "weird", "n", "nested"} {
		out, ok, err := Delete(doc, key)
		if err != nil || !ok || !json.Valid([]byte(out)) || strings.Contains(out, `"`+key+`"`) {
			t.Errorf("delete %s: ok %v err %v:\n%s", key, ok, err, out)
		}
	}
	if out, ok, _ := Delete(doc, "absent"); ok || out != doc {
		t.Error("deleting an absent key changed the text")
	}
	if out, _, _ := Delete(`{"only": 1}`, "only"); out != "{}" {
		t.Errorf("delete the only member = %q", out)
	}
}

func TestSetIntoEmptyAndCompactObjects(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"{}\n", "{\n  \"k\": 1\n}\n"},
		{`{"a": 1}`, `{"a": 1, "k": 1}`},
	} {
		got, err := Set(c.src, "k", "1", LayoutOf(c.src, "", "  "))
		if err != nil || got != c.want {
			t.Errorf("Set(%q) = %q, %v; want %q", c.src, got, err, c.want)
		}
		back, _, _ := Delete(got, "k")
		if strings.TrimSpace(back) != strings.TrimSpace(c.src) {
			t.Errorf("round trip of %q gave %q", c.src, back)
		}
	}
}

func TestGetAndKeys(t *testing.T) {
	v, ok, err := Get(doc, "nested")
	if err != nil || !ok || v != `{"a": [1, 2]}` {
		t.Errorf("Get nested = %q %v %v", v, ok, err)
	}
	keys, err := Keys(doc)
	if err != nil || strings.Join(keys, ",") != "model,weird,n,nested" {
		t.Errorf("Keys = %v %v", keys, err)
	}
	if _, _, err := Get(`{"hooks": {}, "hooks": {}}`, "hooks"); err == nil {
		t.Error("a duplicated key was not reported")
	}
	for _, bad := range []string{`[1]`, `"s"`, `{"a": 1} {"b": 2}`, `{"a": }`, ``} {
		if _, err := Keys(bad); err == nil {
			t.Errorf("Keys(%q) accepted a non-object", bad)
		}
	}
}

func TestArraySplices(t *testing.T) {
	arr := "[\n      {\"a\": 1},\n      {\"b\": 2}\n    ]"
	els, err := Elements(arr)
	if err != nil || len(els) != 2 || els[0] != `{"a": 1}` || els[1] != `{"b": 2}` {
		t.Fatalf("Elements = %q %v", els, err)
	}
	l := ArrayLayoutOf(arr, "    ", "  ")
	if !l.Pretty || l.Indent != "      " {
		t.Fatalf("layout %+v", l)
	}
	added, err := Append(arr, `{"c": 3}`, l)
	if err != nil || added != "[\n      {\"a\": 1},\n      {\"b\": 2},\n      {\"c\": 3}\n    ]" {
		t.Fatalf("Append = %q %v", added, err)
	}
	back, err := Remove(added, 2)
	if err != nil || back != arr {
		t.Errorf("remove after append = %q, want the original", back)
	}
	first, _ := Remove(arr, 0)
	if first != "[\n      {\"b\": 2}\n    ]" {
		t.Errorf("remove first = %q", first)
	}
	if only, _ := Remove(`[1]`, 0); only != "[]" {
		t.Errorf("remove only = %q", only)
	}
	rep, _ := ReplaceElement(arr, 1, `{"z": 0}`)
	if rep != "[\n      {\"a\": 1},\n      {\"z\": 0}\n    ]" {
		t.Errorf("replace = %q", rep)
	}
	empty, _ := Append("[]", "1", ArrayLayoutOf("[]", "  ", "  "))
	if empty != "[\n    1\n  ]" {
		t.Errorf("append to empty = %q", empty)
	}
	if _, err := Remove(arr, 5); err == nil {
		t.Error("out-of-range remove accepted")
	}
	if _, err := Elements(`{}`); err == nil {
		t.Error("Elements accepted an object")
	}
}

func TestRender(t *testing.T) {
	v := `{"hooks": [ {"a": 1} ]}`
	if got, _ := Render(v, "", ""); got != `{"hooks":[{"a":1}]}` {
		t.Errorf("compact = %q", got)
	}
	got, _ := Render(v, "  ", "  ")
	if want := "{\n    \"hooks\": [\n      {\n        \"a\": 1\n      }\n    ]\n  }"; got != want {
		t.Errorf("indented =\n%s\nwant\n%s", got, want)
	}
	if _, err := Render("{", "", ""); err == nil {
		t.Error("invalid JSON rendered")
	}
}

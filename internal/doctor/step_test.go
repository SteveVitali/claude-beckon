package doctor

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

type fakeStep struct {
	name string
	log  *[]string
	out  Outcome
}

func (f fakeStep) Name() string { return f.name }
func (f fakeStep) Install(o Options) Result {
	*f.log = append(*f.log, "install "+f.name)
	return Result{Actions: []Action{{Outcome: f.out, Text: f.name}}}
}
func (f fakeStep) Uninstall(Options) Result {
	*f.log = append(*f.log, "uninstall "+f.name)
	return Result{Actions: []Action{{Outcome: f.out, Text: f.name}}, Notes: []string{"note " + f.name}}
}
func (f fakeStep) Check() []Finding { return nil }

// ADR-008: install runs steps in order, uninstall in reverse; the report's
// worst outcome decides the exit status.
func TestRunOrderAndWorst(t *testing.T) {
	var log []string
	steps := []Step{fakeStep{"a", &log, Unchanged}, fakeStep{"b", &log, Changed}, fakeStep{"c", &log, Info}}
	r := Run(steps, Install, Options{})
	if strings.Join(log, ",") != "install a,install b,install c" {
		t.Errorf("install order %v", log)
	}
	if r.Worst() != Changed || r.Changed() != 1 || r.Results[0].Step != "a" {
		t.Errorf("worst %v changed %d results %+v", r.Worst(), r.Changed(), r.Results)
	}
	log = nil
	r = Run(steps, Uninstall, Options{DryRun: true})
	if strings.Join(log, ",") != "uninstall c,uninstall b,uninstall a" {
		t.Errorf("uninstall order %v", log)
	}
	var b bytes.Buffer
	r.Write(&b)
	out := b.String()
	if !strings.HasPrefix(out, "Dry run: nothing is written.") || !strings.Contains(out, "\n  + b\n") ||
		!strings.Contains(out, "note a") || strings.Index(out, "note c") > strings.Index(out, "note a") {
		t.Errorf("report:\n%s", out)
	}
	for _, c := range []struct {
		outs []Outcome
		want Outcome
	}{{[]Outcome{Refused, Changed}, Refused}, {[]Outcome{Refused, Failed}, Failed}, {nil, Info}} {
		var steps []Step
		for i, o := range c.outs {
			steps = append(steps, fakeStep{string(rune('a' + i)), &log, o})
		}
		if got := Run(steps, Install, Options{}).Worst(); got != c.want {
			t.Errorf("worst of %v = %v, want %v", c.outs, got, c.want)
		}
	}
}

// Printed commands can be pasted: whatever a path holds, the shell sees one
// word with the path's exact bytes.
func TestShellQuote(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	for _, s := range []string{"/plain/path", "/my home/.claude", "it's", `a"b`, "$HOME", "x;rm -rf y", "", "tab\there"} {
		out, err := exec.Command(sh, "-c", "printf %s "+ShellQuote(s)).Output()
		if err != nil || string(out) != s {
			t.Errorf("ShellQuote(%q) = %s → %q %v", s, ShellQuote(s), out, err)
		}
	}
	if ShellQuote("/a/b-c_d.json") != "/a/b-c_d.json" {
		t.Error("a plain path was quoted")
	}
}

func TestDisplay(t *testing.T) {
	for _, c := range []struct{ p, home, want string }{
		{"/h/u/.claude", "/h/u", "~/.claude"}, {"/h/u", "/h/u", "~"}, {"/h/uv/x", "/h/u", "/h/uv/x"}, {"/x", "", "/x"},
	} {
		if got := Display(c.p, c.home); got != c.want {
			t.Errorf("Display(%q, %q) = %q, want %q", c.p, c.home, got, c.want)
		}
	}
}

package hookfile

import (
	"strings"
	"testing"
)

func shellSpec(id string) Spec {
	return Spec{
		Program: "Test Agent",
		Events:  []Event{{Name: "Stop"}, {Name: "PreToolUse", Matcher: "exec"}},
		Handler: func(exe string) string { return ShellHandler(exe, id, 5) },
		Owns:    OwnsShell(id),
		Other:   OtherShell(id),
	}
}

// A path with a quote and a space survives sh quoting and reads back exactly.
func TestShellCommandQuoting(t *testing.T) {
	exe := "/Users/o'b ri/bin/claude-beckon"
	c := ShellCommand(exe, "devin")
	if want := `'/Users/o'\''b ri/bin/claude-beckon' hook --agent devin`; c != want {
		t.Fatalf("command %q, want %q", c, want)
	}
	if p, ok := shellUnquote(strings.TrimSuffix(c, " hook --agent devin")); !ok || p != exe {
		t.Errorf("unquote %q %v", p, ok)
	}
	for _, bad := range []string{"/bin/x", "'a'b'", "'"} {
		if _, ok := shellUnquote(bad); ok {
			t.Errorf("unquote accepted %q", bad)
		}
	}
}

// Ownership is exact: this executable and this agent id, no args; another
// copy of beckon is reported, never owned.
func TestOwnsAndOther(t *testing.T) {
	exe := "/opt/homebrew/bin/claude-beckon"
	h := ShellHandler(exe, "codex", 5)
	owns, other := OwnsShell("codex"), OtherShell("codex")
	if !owns(h, exe) || owns(h, "/usr/local/bin/claude-beckon") || OwnsShell("devin")(h, exe) {
		t.Error("ownership is not exact")
	}
	if owns(`{"type":"command","command":"'/opt/homebrew/bin/claude-beckon' hook --agent codex","args":["x"]}`, exe) {
		t.Error("a handler with args is owned")
	}
	if p, named := other(ShellHandler("/usr/local/bin/claude-beckon", "codex", 5), exe); p != "/usr/local/bin/claude-beckon" || !named {
		t.Errorf("other %q %v", p, named)
	}
	if _, ok := other(h, exe); ok {
		t.Error("our own handler reported as another")
	}
}

// Install then uninstall restores a file with the user's own hooks byte for
// byte; the user's handlers are never touched.
func TestShellRoundTrip(t *testing.T) {
	src := `{
  "permission_mode": "auto",
  "hooks": {
    "Stop": [
      {
        "matcher": "",
        "hooks": [
          {
            "type": "command",
            "command": "/Users/x/.config/devin/hooks/title.sh"
          }
        ]
      }
    ]
  }
}
`
	s, exe := shellSpec("devin"), "/opt/homebrew/bin/claude-beckon"
	in, err := s.Edit([]byte(src), exe, true, false)
	if err != nil || len(in.Added) != 2 {
		t.Fatalf("install %+v %v", in, err)
	}
	st, err := s.Inspect(in.Out, exe)
	if err != nil || !st.Complete() {
		t.Fatalf("inspect after install %+v %v", st, err)
	}
	if !strings.Contains(string(in.Out), "title.sh") || !strings.Contains(string(in.Out), `hook --agent devin`) {
		t.Fatalf("install output:\n%s", in.Out)
	}
	again, _ := s.Edit(in.Out, exe, true, false)
	if again.Changed() {
		t.Errorf("a second install changed %+v", again)
	}
	out, err := s.Edit(in.Out, exe, false, false)
	if err != nil || string(out.Out) != src {
		t.Fatalf("uninstall did not restore the file (%v):\n%s", err, out.Out)
	}
}

func TestInvalidJSONNamesTheProgram(t *testing.T) {
	_, err := shellSpec("codex").Edit([]byte("{"), "/b/claude-beckon", true, false)
	if err == nil || !strings.Contains(err.Error(), "Test Agent") {
		t.Errorf("error %v", err)
	}
}

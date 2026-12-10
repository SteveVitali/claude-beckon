package notify

import (
	"testing"
	"time"
)

// REQ-AR-12 / REQ-C-11: the click command carries only the quoted absolute
// binary and the banner key.
func TestClickCommand(t *testing.T) {
	for _, c := range []struct {
		exe, key, want string
		ok             bool
	}{
		{"/opt/homebrew/bin/claude-beckon", "beckon.0123456789ab", "'/opt/homebrew/bin/claude-beckon' focus --banner beckon.0123456789ab", true},
		{"/Users/Steve V's/bin/claude-beckon", "beckon.digest", `'/Users/Steve V'\''s/bin/claude-beckon' focus --banner beckon.digest`, true},
		{"/x/claude-beckon", HealthKey, "'/x/claude-beckon' focus --banner beckon.health", true},
		{"claude-beckon", "beckon.0123456789ab", "", false},
		{"/x/claude-beckon", "beckon.0123456789ab; rm -rf ~", "", false},
		{"/x/claude-beckon", "beckon.$(id)", "", false},
	} {
		got, ok := ClickCommand(c.exe, c.key)
		if got != c.want || ok != c.ok {
			t.Errorf("ClickCommand(%q, %q) = %q %v", c.exe, c.key, got, ok)
		}
	}
}

// The fake shows one banner per key, replaced by a post and gone after a
// remove, and records every call.
func TestFake(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	f := &Fake{Now: func() time.Time { return now }}
	f.Post(Banner{Key: "beckon.000000000001", Subtitle: "a"})
	f.Post(Banner{Key: "beckon.000000000001", Subtitle: "b"})
	f.Post(Banner{Key: "beckon.000000000002", Subtitle: "c"})
	f.Remove("beckon.000000000002")
	f.Remove("beckon.000000000009")
	l, _ := f.List()
	if len(l) != 1 || l[0].Subtitle != "b" || !l[0].At.Equal(now) || len(f.Calls()) != 5 || len(f.Posts()) != 3 {
		t.Errorf("list %+v calls %d", l, len(f.Calls()))
	}
	var n Notifier = None{}
	if err := n.Post(Banner{}); err != nil {
		t.Error(err)
	}
	if l, err := n.List(); l != nil || err != nil {
		t.Error("None lists nothing")
	}
}

package agent

import (
	"io"
	"testing"

	"github.com/SteveVitali/claude-beckon/internal/paths"
)

type fake struct{ id string }

func (f fake) ID() string                                       { return f.id }
func (fake) DiscoverConfigDirs() ([]string, error)              { return nil, nil }
func (fake) InstallHooks(string) error                          { return nil }
func (fake) UninstallHooks(string) error                        { return nil }
func (fake) HooksPresent(string) (bool, error)                  { return false, nil }
func (fake) ParseHookEvent(io.Reader, paths.Env) (Event, error) { return Event{}, nil }
func (fake) PollSessions(string) ([]Observation, error)         { return nil, nil }
func (fake) AttachCommand(SessionRef) ([]string, error)         { return nil, nil }

func TestRegistry(t *testing.T) {
	r, err := NewRegistry(fake{"a"}, fake{"b"})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.All(); len(got) != 2 || got[0].ID() != "a" || got[1].ID() != "b" {
		t.Errorf("All() = %v, want [a b] in registration order", got)
	}
	if a, ok := r.Lookup("b"); !ok || a.ID() != "b" {
		t.Errorf("Lookup(b) = %v, %v", a, ok)
	}
	if _, ok := r.Lookup("c"); ok {
		t.Error("Lookup(c) found an agent that was never registered")
	}
	if _, err := NewRegistry(fake{"a"}, fake{"a"}); err == nil {
		t.Error("duplicate IDs were accepted")
	}
	if _, err := NewRegistry(fake{""}); err == nil {
		t.Error("an empty ID was accepted")
	}
}

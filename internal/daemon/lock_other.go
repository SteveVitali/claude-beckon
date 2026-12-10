//go:build !darwin && !linux

package daemon

import "github.com/SteveVitali/claude-beckon/internal/platform"

// Lock is unsupported off macOS and Linux (REQ-PL-3).
type Lock struct{}

func Acquire(string, Holder) (*Lock, error) { return nil, platform.ErrUnsupported }

func (*Lock) Release() error { return nil }

func Held(string) (Holder, bool) { return Holder{}, false }

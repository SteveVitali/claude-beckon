// Package platform says whether the hook, daemon and adapters run here. macOS
// is first-class and Linux tier-2; everywhere else claude-beckon builds and its
// readers work, but the platform-specific parts are no-ops that report
// ErrUnsupported (spec §12, REQ-PL-3).
//
// Code that needs OS-specific system calls lives behind build tags in the
// package that owns it, with a fallback file for other systems that returns
// ErrUnsupported, so every target still compiles.
package platform

import (
	"errors"
	"fmt"
)

// ErrUnsupported is the error every platform-specific no-op returns.
var ErrUnsupported = errors.New("unsupported platform")

// Supported reports whether goos runs the hook, daemon and adapters.
func Supported(goos string) bool { return goos == "darwin" || goos == "linux" }

// Check returns nil on a supported platform and ErrUnsupported, naming goos,
// otherwise.
func Check(goos string) error {
	if Supported(goos) {
		return nil
	}
	return fmt.Errorf("%w: %s (claude-beckon runs its hook, daemon and adapters on macOS and Linux)", ErrUnsupported, goos)
}

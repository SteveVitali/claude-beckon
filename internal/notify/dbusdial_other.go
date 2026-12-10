//go:build !darwin && !linux

package notify

import (
	"os"

	"github.com/SteveVitali/claude-beckon/internal/platform"
)

// dialUnix is unsupported off macOS and Linux (REQ-PL-3).
func dialUnix(string) (*os.File, error) { return nil, platform.ErrUnsupported }

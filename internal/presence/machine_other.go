//go:build !darwin

package presence

import (
	"time"

	"github.com/SteveVitali/claude-beckon/internal/platform"
)

// IORegPath is macOS's; elsewhere the machine inputs are unknown, which
// counts against presence (REQ-D-20). Linux's are T12's.
const IORegPath = ""

func Idle(string) (time.Duration, error) { return 0, platform.ErrUnsupported }
func Locked(string) (bool, error)        { return false, platform.ErrUnsupported }

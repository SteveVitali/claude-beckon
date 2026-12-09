//go:build !darwin && !linux

package proc

import "github.com/SteveVitali/claude-beckon/internal/platform"

func lookup(int) (Info, error) { return Info{}, platform.ErrUnsupported }

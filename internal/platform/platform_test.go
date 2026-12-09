package platform

import (
	"errors"
	"testing"
)

func TestCheck(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		if err := Check(goos); err != nil {
			t.Errorf("%s: %v", goos, err)
		}
	}
	for _, goos := range []string{"windows", "freebsd", ""} {
		if err := Check(goos); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: got %v, want ErrUnsupported", goos, err)
		}
	}
}

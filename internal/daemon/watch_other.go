//go:build !darwin && !linux

package daemon

// watch has no file-system notification here; the loop's one-second scan
// covers the spool.
func watch(string) (<-chan struct{}, func(), error) { return nil, func() {}, nil }

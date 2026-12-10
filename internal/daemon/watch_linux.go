package daemon

import (
	"golang.org/x/sys/unix"
)

// watch signals on every file renamed into or written in dir (inotify,
// REQ-AR-5); stop ends it. The loop also scans every second.
func watch(dir string) (<-chan struct{}, func(), error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, func() {}, err
	}
	if _, err := unix.InotifyAddWatch(fd, dir, unix.IN_MOVED_TO|unix.IN_CLOSE_WRITE|unix.IN_CREATE); err != nil {
		unix.Close(fd)
		return nil, func() {}, err
	}
	ch, done := make(chan struct{}, 1), make(chan struct{})
	go func() {
		defer unix.Close(fd)
		buf := make([]byte, 4096)
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		for {
			n, _ := unix.Poll(fds, int(scanEvery.Milliseconds()))
			select {
			case <-done:
				return
			default:
			}
			if n > 0 {
				for {
					if m, err := unix.Read(fd, buf); m <= 0 || err != nil {
						break
					}
				}
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		}
	}()
	return ch, func() { close(done) }, nil
}

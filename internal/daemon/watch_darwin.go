package daemon

import (
	"golang.org/x/sys/unix"
)

// watch signals on every change to dir's entries (kqueue, REQ-AR-5); stop
// ends it. The loop also scans every second, so a missed signal costs at most
// that.
func watch(dir string) (<-chan struct{}, func(), error) {
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_EVTONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, func() {}, err
	}
	kq, err := unix.Kqueue()
	if err != nil {
		unix.Close(fd)
		return nil, func() {}, err
	}
	var ev unix.Kevent_t
	unix.SetKevent(&ev, fd, unix.EVFILT_VNODE, unix.EV_ADD|unix.EV_CLEAR)
	ev.Fflags = unix.NOTE_WRITE
	if _, err := unix.Kevent(kq, []unix.Kevent_t{ev}, nil, nil); err != nil {
		unix.Close(kq)
		unix.Close(fd)
		return nil, func() {}, err
	}
	ch, done := make(chan struct{}, 1), make(chan struct{})
	go func() {
		defer unix.Close(fd)
		defer unix.Close(kq)
		out := make([]unix.Kevent_t, 4)
		timeout := unix.NsecToTimespec(int64(scanEvery))
		for {
			n, err := unix.Kevent(kq, nil, out, &timeout)
			select {
			case <-done:
				return
			default:
			}
			if err == nil && n > 0 {
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		}
	}()
	return ch, func() { close(done) }, nil
}

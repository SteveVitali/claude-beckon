//go:build darwin || linux

package notify

import (
	"os"

	"golang.org/x/sys/unix"
)

// dialUnix connects a stream socket to path ("@name" is Linux's abstract
// namespace). The socket is opened with x/sys/unix rather than package net,
// so no package of beckon's imports a network-capable one (REQ-F-4); it is
// non-blocking, so the returned file honours deadlines and Close.
func dialUnix(path string) (*os.File, error) {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(fd)
	if err := unix.Connect(fd, &unix.SockaddrUnix{Name: path}); err != nil {
		unix.Close(fd)
		return nil, err
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), "dbus:"+path), nil
}

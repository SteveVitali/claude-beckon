package proc

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func lookup(pid int) (Info, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	// The kernel answers a missing pid with an empty reply, which x/sys reports
	// as EIO (a short read); a zeroed record is treated the same way.
	if errors.Is(err, unix.EIO) || errors.Is(err, unix.ESRCH) {
		return Info{}, ErrNoProcess
	}
	if err != nil {
		return Info{}, err
	}
	if int(k.Proc.P_pid) != pid {
		return Info{}, ErrNoProcess
	}
	name := k.Proc.P_comm[:]
	if i := bytes.IndexByte(name, 0); i >= 0 {
		name = name[:i]
	}
	return Info{
		PID:   pid,
		PPID:  int(k.Eproc.Ppid),
		Start: time.Unix(k.Proc.P_starttime.Sec, int64(k.Proc.P_starttime.Usec)*1000),
		TTY:   ttyName(k.Eproc.Tdev),
		Name:  string(name),
	}, nil
}

// ttyName maps a terminal device number to its path. Pseudo-terminal slaves
// are /dev/ttys<minor, three digits>; the candidate is accepted only when its
// device number matches, so an unexpected numbering yields "" rather than a
// wrong terminal. NODEV (-1) is no terminal.
func ttyName(dev int32) string {
	if dev == -1 || dev == 0 {
		return ""
	}
	path := fmt.Sprintf("/dev/ttys%03d", uint32(dev)&0xffffff)
	if fi, err := os.Stat(path); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Rdev == dev {
			return path
		}
	}
	return ""
}

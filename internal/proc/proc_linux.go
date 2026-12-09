package proc

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"time"
)

// clockTicks is USER_HZ, which Linux fixes at 100 for /proc on every
// architecture Go supports.
const clockTicks = 100

func lookup(pid int) (Info, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if errors.Is(err, os.ErrNotExist) {
		return Info{}, ErrNoProcess
	}
	if err != nil {
		return Info{}, err
	}
	// pid (comm) state ppid pgrp session tty_nr … starttime is field 22. The
	// name may contain spaces and parentheses, so split at the last ')'.
	open, end := bytes.IndexByte(b, '('), bytes.LastIndexByte(b, ')')
	if open < 0 || end < open {
		return Info{}, fmt.Errorf("proc %d: malformed stat", pid)
	}
	f := bytes.Fields(b[end+1:])
	if len(f) < 20 {
		return Info{}, fmt.Errorf("proc %d: short stat", pid)
	}
	ppid, _ := strconv.Atoi(string(f[1]))
	tty, _ := strconv.ParseInt(string(f[4]), 10, 64)
	ticks, _ := strconv.ParseInt(string(f[19]), 10, 64)
	boot, err := bootTime()
	if err != nil {
		return Info{}, err
	}
	return Info{
		PID:   pid,
		PPID:  ppid,
		Start: time.Unix(boot+ticks/clockTicks, 0),
		TTY:   ttyName(uint64(tty)),
		Name:  string(b[open+1 : end]),
	}, nil
}

func bootTime() (int64, error) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, err
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		if v, ok := bytes.CutPrefix(line, []byte("btime ")); ok {
			return strconv.ParseInt(string(bytes.TrimSpace(v)), 10, 64)
		}
	}
	return 0, errors.New("/proc/stat has no btime")
}

// ttyName maps tty_nr to a device path: Unix98 pty slaves (majors 136–143)
// are /dev/pts/N and virtual consoles (major 4, minor < 64) /dev/ttyN. The
// candidate is accepted only when its device number matches.
func ttyName(dev uint64) string {
	major, minor := (dev>>8)&0xfff, (dev&0xff)|((dev>>12)&0xfff00)
	var path string
	switch {
	case dev == 0:
		return ""
	case major >= 136 && major <= 143:
		path = fmt.Sprintf("/dev/pts/%d", (major-136)<<8|minor)
	case major == 4 && minor < 64:
		path = fmt.Sprintf("/dev/tty%d", minor)
	default:
		return ""
	}
	if fi, err := os.Stat(path); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Rdev == dev {
			return path
		}
	}
	return ""
}

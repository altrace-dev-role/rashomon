//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package main

import (
	"os"
	"syscall"
	"time"
)

// setWritten gives the open file f the time at as when it was last written,
// and now as when it was last read. It names the file by its handle, never
// by its path (TestRS1a_R22_NoModeChangeByPath), so the time lands on the
// file this process wrote and not on whatever holds its name by then. A
// Timeval counts microseconds, so at is kept to the microsecond.
func setWritten(f *os.File, at time.Time) error {
	now := syscall.NsecToTimeval(time.Now().UnixNano())
	return syscall.Futimes(int(f.Fd()), []syscall.Timeval{now, syscall.NsecToTimeval(at.UnixNano())})
}

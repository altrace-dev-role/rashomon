//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package main

import (
	"fmt"
	"os"
	"syscall"
	"testing"
)

// TestW8A3_P8_AFlockTheFileSystemCannotGiveIsNoLockHeld: on a Linux NFS
// mount flock(2) answers EBADF for an exclusive lock asked of a descriptor
// that is not open for writing, as a directory's never is, and lockRoot
// returned that as an error, so every sync of a repository there failed.
// That answer, and a file system's "no locks" in its other spellings, is a
// sync that goes on with no lock held, as on a system with no flock at all;
// a lock another sync holds, and any other error, is not. Break: return
// every error but EWOULDBLOCK and EINTR, and EBADF is a failed sync again.
func TestW8A3_P8_AFlockTheFileSystemCannotGiveIsNoLockHeld(t *testing.T) {
	for _, no := range []syscall.Errno{syscall.EBADF, syscall.ENOLCK, syscall.ENOTSUP, syscall.EOPNOTSUPP} {
		if !lockUnsupported(no) || !lockUnsupported(&os.PathError{Op: "flock", Path: "root", Err: no}) || !lockUnsupported(fmt.Errorf("lock: %w", no)) {
			t.Errorf("%v (errno %d) is read as an error of the lock, want no lock to take", no, int(no))
		}
	}
	for _, held := range []error{syscall.EWOULDBLOCK, syscall.EINTR, syscall.EACCES, syscall.EIO, errLocked, nil} {
		if lockUnsupported(held) {
			t.Errorf("%v is read as a file system with no lock to take", held)
		}
	}
}

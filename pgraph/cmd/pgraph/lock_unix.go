//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package main

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"
)

// lockRoot takes an exclusive flock on the directory root itself, waiting
// for another sync of root to end until ctx does (review item 2 on #230).
// Locking the directory, not a file in .pgraph, writes nothing, so a sync
// that fails still leaves no .pgraph behind. The kernel drops a flock when
// its holder exits, a timeout's kill included, so a killed sync never stops
// the next one, where a lock file made with O_EXCL would outlive it.
//
// The file is built where syscall.Flock is: the systems named above, which
// are those the go command's own file lock takes a flock on. Solaris and AIX
// are unix and have none, so they take lock_other.go's.
//
// held is whether the lock was taken. Where the file system has no flock to
// give (lockUnsupported), the sync goes on without one, as it does where
// there is no flock at all: failing there would fail every sync of a
// repository on such a mount. unlock is never nil.
func lockRoot(ctx context.Context, root string) (unlock func(), held bool, err error) {
	f, err := os.Open(root)
	if err != nil {
		return nil, false, err
	}
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { f.Close() }, true, nil
		}
		if lockUnsupported(err) {
			f.Close()
			return func() {}, false, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			f.Close()
			return nil, false, err
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, false, errLocked
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// lockUnsupported is whether err is a flock the file system cannot give,
// which is not one another sync holds: EBADF, which flock(2) names for an
// exclusive lock asked of a descriptor not open for writing, as a directory's
// never is, on a Linux NFS mount, where the lock is emulated by a byte-range
// one; ENOLCK, a lock table that is full or a lock daemon that is not there;
// and ENOTSUP and EOPNOTSUPP, a file system with no locks.
func lockUnsupported(err error) bool {
	for _, no := range [...]syscall.Errno{syscall.EBADF, syscall.ENOLCK, syscall.ENOTSUP, syscall.EOPNOTSUPP} {
		if errors.Is(err, no) {
			return true
		}
	}
	return false
}

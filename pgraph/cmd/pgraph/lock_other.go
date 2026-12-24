//go:build !(darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd)

package main

import "context"

// lockRoot takes no lock where flock is not: Windows, and Solaris and AIX,
// whose syscall package has no Flock. held is false, which is what keeps a
// sync from removing temp files that may be another's (removeCut). Two syncs
// of one root at once may then leave digests beside a log they were not
// written with, until the next sync (each file is still renamed whole).
func lockRoot(ctx context.Context, root string) (unlock func(), held bool, err error) {
	return func() {}, false, nil
}

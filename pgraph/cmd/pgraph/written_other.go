//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package main

import (
	"os"
	"time"
)

// setWritten sets no time where the syscall package has none to set on an
// open file. A compacted log is then as new as its compaction, and
// -cha-debounce counts from it: the dispatch facts are kept that much
// longer, and no fact is lost.
func setWritten(f *os.File, at time.Time) error {
	return nil
}

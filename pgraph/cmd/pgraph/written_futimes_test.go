//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// TestPL5_ACompactedLogKeepsTheTimeItWasWritten (W6-2): the log's time is
// -cha-debounce's clock (writtenWithin): a sync keeps the dispatch facts of a
// log newer than the debounce, and a hook leaves a tree whose dispatch is
// behind alone for as long. A compaction writes a new log file that holds no
// fact the old one did not, so it gives the new file the old one's time, to
// the microsecond, and still its mode of 0644. Break: let the compacted log
// be as new as its write, and a compaction puts off the next run of the
// dispatch by a whole debounce.
func TestPL5_ACompactedLogKeepsTheTimeItWasWritten(t *testing.T) {
	root, dir, log := retracted(t)
	logPath := filepath.Join(dir, pgraph.LogFile)
	if !writtenWithin(logPath, time.Hour) {
		t.Fatal("premise: a log written now does not read as written within the hour")
	}
	at := logWritten(t, root, 2*time.Hour)
	if compacted := compact(t, root); bytes.Equal(compacted, log) {
		t.Fatal("premise: the compaction left the log as it was")
	}
	fi, err := os.Lstat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(at) {
		t.Errorf("the compacted log was written at %s, want the prior log's %s", fi.ModTime(), at)
	}
	if writtenWithin(logPath, time.Hour) {
		t.Error("the compacted log reads as written within the hour: -cha-debounce 1h would keep its dispatch facts again")
	}
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("the compacted log's mode is %v, want 0644", fi.Mode().Perm())
	}
}

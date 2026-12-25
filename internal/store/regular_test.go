//go:build unix

package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// fifoAt makes a named pipe at path. Its cleanup opens the write end without
// blocking, which lets a read still waiting in the pipe's open go on to end
// of file, so a red run leaves no goroutine parked in open(2).
func fifoAt(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("mkfifo %s: %v", path, err)
	}
	t.Cleanup(func() {
		if w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close() //nolint:errcheck // only wakes a waiting reader
		}
	})
}

// returnsWithin runs read and fails the test if it has not returned within
// d: an open of a named pipe with no writer waits for one, the hang these
// rows guard against. read must not call t; its results are read only after
// it returns.
func returnsWithin(t *testing.T, d time.Duration, read func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { read(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("the read had not returned after %v: it waits on the named pipe for a writer", d)
	}
}

// A named pipe at config.json is a file that is there and does not read, so
// it is unreadable at once: the hook clamps on it and `steer on --repair`
// replaces it, as for one that does not parse. Before STORE-READ-REGULAR1
// the open waited for a writer, and the Stop hook with it, every turn.
func TestSRR1_AFIFOConfigReadsUnreadableAtOnce(t *testing.T) {
	root := t.TempDir()
	fifoAt(t, filepath.Join(root, FileConfig))
	var err error
	returnsWithin(t, 2*time.Second, func() { _, err = ReadConfig(root) })
	if !errors.Is(err, ErrConfigUnreadable) || !errors.Is(err, regfile.ErrNotRegular) {
		t.Errorf("ReadConfig on a named pipe = %v, want ErrConfigUnreadable over ErrNotRegular", err)
	}
}

// A named pipe at a run's records.ndjson ends the tail read at once with an
// error: LatestRecordTail runs on the SessionStart path (receipt's previous
// session line).
func TestSRR1_AFIFORecordsFileEndsTheTailReadAtOnce(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(st.RunDir("s1"), 0o700); err != nil {
		t.Fatal(err)
	}
	fifoAt(t, filepath.Join(st.RunDir("s1"), FileRecords))
	var ok bool
	var tailErr error
	returnsWithin(t, 2*time.Second, func() { _, ok, _, tailErr = st.LatestRecordTail("s1", TypeVerify, 4096) })
	if ok || !errors.Is(tailErr, regfile.ErrNotRegular) {
		t.Errorf("LatestRecordTail on a named pipe = ok %v, err %v; want ok false and ErrNotRegular", ok, tailErr)
	}
}

// A named pipe at any file a run's read opens ends that read at once with
// ErrNotRegular: spill.ndjson and coverage.ndjson, which the Stop reads after
// records.ndjson, on both the unlocked read and the one under the try-lock.
// Before STORE-2 these were os.Open's, which waits for a writer, so one pipe
// in a run directory held every Stop of the session to its timeout.
func TestSRR1_AFIFOSpillEndsTheRunReadAtOnce(t *testing.T) {
	for _, name := range []string{FileSpill, FileCoverage} {
		st, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.AppendRecord("s1", NewThenCheck("s1", "spec:r", "sha256:1", 1, ThenNo, 1)); err != nil {
			t.Fatal(err)
		}
		fifoAt(t, filepath.Join(st.RunDir("s1"), name))
		var plainErr, lockedErr error
		returnsWithin(t, 2*time.Second, func() {
			_, plainErr = st.ReadRunDir("s1")
			_, lockedErr = st.ReadRunConsistent("s1", 50*time.Millisecond)
		})
		if !errors.Is(plainErr, regfile.ErrNotRegular) || !errors.Is(lockedErr, regfile.ErrNotRegular) {
			t.Errorf("a named pipe at %s: ReadRunDir = %v, ReadRunConsistent = %v; want ErrNotRegular from both", name, plainErr, lockedErr)
		}
	}
}

// The same for the two logs read beside a run's records: the steer log, which
// a post reads at every matching call, and the gap log, which every Stop's
// digest reads.
func TestSRR1_AFIFOSteerOrGapLogEndsItsReadAtOnce(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(st.RunDir("s1"), 0o700); err != nil {
		t.Fatal(err)
	}
	fifoAt(t, filepath.Join(st.RunDir("s1"), FileSteer))
	fifoAt(t, filepath.Join(st.Root(), FileGaps))
	var steerErr, gapsErr error
	returnsWithin(t, 2*time.Second, func() {
		_, _, steerErr = st.ReadSteer("s1")
		_, _, gapsErr = st.ReadGaps()
	})
	if !errors.Is(steerErr, regfile.ErrNotRegular) || !errors.Is(gapsErr, regfile.ErrNotRegular) {
		t.Errorf("ReadSteer = %v, ReadGaps = %v; want ErrNotRegular from both", steerErr, gapsErr)
	}
}

// A named pipe at a run's seq counter fails the ordered append at once and
// writes nothing through it: the counter is read, then written back by its
// name, both under the run's lock, and before STORE-2 the read waited for a
// writer with every other append of the run queued behind the lock. Premise:
// a counter that is missing, or holds no number, is recovered from the
// records, as it was.
func TestSRR1_AFIFOSeqFailsTheAppendAtOnce(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	check := func() *ThenCheck { return NewThenCheck("s1", "spec:r", "sha256:1", 1, ThenNo, 1) }
	if err := st.AppendRecord("s1", check()); err != nil {
		t.Fatal(err)
	}
	seq := filepath.Join(st.RunDir("s1"), FileSeq)
	for _, damage := range []func() error{
		func() error { return os.Remove(seq) },
		func() error { return os.WriteFile(seq, []byte("not a number\n"), 0o600) },
	} {
		if err := damage(); err != nil {
			t.Fatal(err)
		}
		if err := st.AppendRecord("s1", check()); err != nil {
			t.Fatalf("premise: an append over a missing or damaged counter = %v, want it recovered from the records", err)
		}
	}
	if lines := recordLines(t, st, "s1"); len(lines) != 3 || !strings.Contains(lines[2], `"seq":3,`) {
		t.Fatalf("premise: records %q, want three, the last at seq 3", lines)
	}
	if err := os.Remove(seq); err != nil {
		t.Fatal(err)
	}
	fifoAt(t, seq)
	var appendErr error
	returnsWithin(t, 2*time.Second, func() { appendErr = st.AppendRecord("s1", check()) })
	if !errors.Is(appendErr, regfile.ErrNotRegular) {
		t.Errorf("an append over a named pipe at seq = %v, want ErrNotRegular", appendErr)
	}
	if lines := recordLines(t, st, "s1"); len(lines) != 3 {
		t.Errorf("the refused append left %d records, want the three before it", len(lines))
	}
}

// A named pipe at install.json or install.key is an error at once to every
// reader of it: the store's open, which each hook invocation makes, the
// install record's own read and update, and the key's read.
func TestSRR1_AFIFOInstallFileEndsItsReadAtOnce(t *testing.T) {
	root := t.TempDir()
	fifoAt(t, filepath.Join(root, FileInstallMeta))
	fifoAt(t, filepath.Join(root, FileInstallKey))
	errs := map[string]error{}
	returnsWithin(t, 2*time.Second, func() {
		_, errs["OpenExisting"] = OpenExisting(root)
		_, errs["ReadInstallRecord"] = ReadInstallRecord(root)
		errs["UpdateInstallRecord"] = UpdateInstallRecord(root, func(*InstallRecord) {})
		_, errs["ReadKey"] = ReadKey(root)
	})
	for name, err := range errs {
		if !errors.Is(err, regfile.ErrNotRegular) {
			t.Errorf("%s on a named pipe = %v, want ErrNotRegular", name, err)
		}
	}
}

// A file over its cap is refused unread by the same readers, and an update
// that would write an install record over the cap is refused with the file
// left as it was, so no writer makes a file its readers refuse.
func TestSRR1_AnInstallFileOverItsCapIsRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileInstallKey), bytes.Repeat([]byte("a"), maxKeyFileBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadKey(root); !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("ReadKey of a key over its cap = %v, want ErrOverCap", err)
	}
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(st.Root(), FileInstallMeta))
	if err != nil {
		t.Fatal(err)
	}
	err = UpdateInstallRecord(st.Root(), func(r *InstallRecord) { r.RootInWorkTree = strings.Repeat("d", maxInstallRecordBytes) })
	after, rerr := os.ReadFile(filepath.Join(st.Root(), FileInstallMeta))
	if err == nil || rerr != nil || !bytes.Equal(before, after) {
		t.Errorf("an update over the cap = %v, the file changed %v (%v); want an error and the file as it was", err, !bytes.Equal(before, after), rerr)
	}
	if _, err := ReadInstallRecord(st.Root()); err != nil {
		t.Errorf("the record after the refused update reads %v, want it as it was", err)
	}
}

// A named pipe at a /clear's link is an error at once to the side that finds
// it there. The link is read to tell this pair from another, and that read
// was os.ReadFile's, which waited for a writer with the SessionEnd or the
// SessionStart hook behind it (W8-C). No pair is reported from it.
func TestSRR1_AFIFOClearLinkEndsTheMeetAtOnce(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	fifoAt(t, filepath.Join(dir, clearLinkName+clrN1))
	touch(t, filepath.Join(dir, clearStartArm+clrN1))
	var ok bool
	var meetErr error
	returnsWithin(t, 2*time.Second, func() { _, ok, meetErr = meetClear(dir, ClearEnd, clrO1, now) })
	if ok || !errors.Is(meetErr, regfile.ErrNotRegular) {
		t.Errorf("meetClear over a named pipe at the link = ok %v, err %v; want no pair and ErrNotRegular", ok, meetErr)
	}
}

// A named pipe at a run's lock-wait note is an error at once to status's read
// of the longest wait.
func TestSRR1_AFIFOLockWaitNoteEndsItsReadAtOnce(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(st.RunDir("s1"), 0o700); err != nil {
		t.Fatal(err)
	}
	fifoAt(t, filepath.Join(st.RunDir("s1"), FileLockWait))
	var waitErr error
	returnsWithin(t, 2*time.Second, func() { _, _, waitErr = st.LongestLockWait() })
	if !errors.Is(waitErr, regfile.ErrNotRegular) {
		t.Errorf("LongestLockWait on a named pipe = %v, want ErrNotRegular", waitErr)
	}
}

// The same for the walk over a run's records of one kind.
func TestSRR1_AFIFORecordsFileEndsTheKindWalkAtOnce(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(st.RunDir("s1"), 0o700); err != nil {
		t.Fatal(err)
	}
	fifoAt(t, filepath.Join(st.RunDir("s1"), FileRecords))
	var called bool
	var eachErr error
	returnsWithin(t, 2*time.Second, func() {
		_, eachErr = st.EachRecordOfKind("s1", TypeVerify, func([]byte) bool { called = true; return true })
	})
	if called || !errors.Is(eachErr, regfile.ErrNotRegular) {
		t.Errorf("EachRecordOfKind on a named pipe = called %v, err %v; want no line and ErrNotRegular", called, eachErr)
	}
}

package store

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// The reads here are of small files a hook reaches on every ordered append
// or every store open. Each is regfile.ReadCapped's, so a named pipe or a
// device put at the name is refused at the open and never waited on, with a
// hook's timeout and the run's lock held behind it (STORE-2), and a file
// over its bound is not read. They live apart from store.go, which Law 10
// holds to the size it has.

const (
	// maxSeqFileBytes bounds the seq counter's read: a decimal int64 and a
	// newline is 21 bytes.
	maxSeqFileBytes = 64
	// maxInstallRecordBytes bounds install.json: an id, three hashes and the
	// directories watch created. UpdateInstallRecord writes none over it.
	maxInstallRecordBytes = 1 << 20
)

// noWait is the open flag a write of a small file a hook reaches carries, so
// a named pipe put at its name never holds the hook until a reader comes; a
// regular file ignores it. onlyRegular checks what the open gave.
const noWait = syscall.O_NONBLOCK

// onlyRegular is regfile.Regular over an open made with noWait. The open
// stays at its caller, where TRU-23's count of write sites finds it.
func onlyRegular(f *os.File, err error) (*os.File, error) { return regfile.Regular(f, err) }

// openLines opens a file a reader scans line by line. The open is
// regfile.Open's, so a named pipe, a socket or a device at the path is an
// error at once (regfile.ErrNotRegular), never a wait for a writer with the
// hook's turn behind it. A directory is the one thing not regular it hands
// back, opened as regfile.OpenDir opens one, which waits on nothing either:
// its read fails at once with the read's own error, as it did under
// os.Open. That keeps a directory's error the one the readers' refusal
// handling is driven by where no lock can refuse a read (test-11's stand-in
// on unix), so what a refused read does is still exercised end to end.
func openLines(path string) (*os.File, error) {
	f, err := regfile.Open(path)
	if errors.Is(err, regfile.ErrNotRegular) {
		if d, derr := regfile.OpenDir(path); derr == nil {
			return d, nil
		}
	}
	return f, err
}

// lastSeq is the last seq a run allocated: the counter at path, or, where
// that is missing or does not read as a number, the highest seq in f, the
// run's already-open records handle whose lock the caller holds.
//
// The records are the authority for a counter that is gone or damaged. That
// read is through f, not a second os.Open of the same path: on Windows a
// LockFileEx lock refuses a read through any other handle, including one
// opened by the lock's own holder (doc.go's "under the lock that writer
// holds" names f, not the path).
//
// A counter that is there and is not a regular file is an error, with no
// recovery: nextSeq writes the counter back by its name, and a write to a
// named pipe waits for a reader as the read waited for a writer.
func lastSeq(f *os.File, path string) (int64, error) {
	b, err := regfile.ReadCapped(path, maxSeqFileBytes)
	if errors.Is(err, regfile.ErrNotRegular) {
		return 0, err
	}
	if err == nil {
		if last, perr := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); perr == nil {
			return last, nil
		}
	}
	return maxSeq(f)
}

// loadMeta is the install record at path, waited on as settleAttempts says,
// and never made: a missing file is an error matching fs.ErrNotExist. One
// that is not a regular file, or is over maxInstallRecordBytes, is the
// read's own error at once.
func loadMeta(path string) (InstallRecord, error) {
	var meta InstallRecord
	for attempt := 0; ; attempt++ {
		b, err := regfile.ReadCapped(path, maxInstallRecordBytes)
		if err != nil {
			return meta, err
		}
		if json.Unmarshal(b, &meta) == nil && meta.InstallID != "" {
			return meta, nil
		}
		if attempt >= settleAttempts {
			return meta, errors.New("store: install metadata is malformed")
		}
		time.Sleep(settleDelay)
	}
}

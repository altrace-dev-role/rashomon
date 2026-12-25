package learn

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// FileLock is the lock file of a project's ledger, beside its state files:
// an empty file a learn command locks while it changes the state, so two
// commands at two terminals change it one after the other. The state files
// are replaced by rename, and a lock on a file a rename replaces guards
// nothing, so the lock has a file of its own (store.LockPath).
const FileLock = ".lock"

// lock takes the ledger's lock and returns its release. A write holds it
// from the read it depends on to its save: the compare and the write of
// Save, and the disk's state, the row and the save of an append. A read of
// a state that checks takes none, and no command holds it from Open to
// Save, where a person reads a code and types it. Exclusion is between
// descriptors (store.LockFile), so a step that holds the lock calls write
// and never Save. A wait past the store's budget is store.ErrLockTimeout:
// busy, not broken, and nothing was written.
func (l *Ledger) lock() (release func(), err error) {
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return nil, err
	}
	return store.LockPath(filepath.Join(l.dir, FileLock))
}

// tail is the end of labels.ndjson that the manifest does not sign.
type tail struct {
	keep   int  // the signed bytes of the file; they end a row
	absent bool // the signed state held no such file at all
	rows   int  // the rows after them, one cut short counted as one
}

// unsignedTail finds it, asked of a state that did not check as it was
// read. ok is one that does with the end of labels.ndjson left out, or
// with the whole file gone where it is empty: what a label command
// stopped between its append and its save leaves, and what a reader finds
// while one is between the two. The state with the tail left out is the
// last one a save signed, byte for byte. ok is false for a state that
// checks (no shorter file has its digest), for one with no key to check
// it under, and for one in which something a save signed was written; a
// quarantine answers the last two.
//
// Every cut that ends a row is tried in one pass over the file: the digest
// of a prefix is the running SHA-256 summed there, and the manifest over
// the three digests is one short HMAC.
func unsignedTail(key []byte, files map[string][]byte, sum []byte) (tail, bool) {
	if len(key) == 0 {
		return tail{}, false
	}
	labels := files[FileLabels]
	digests := make([]string, len(stateFiles))
	for i, name := range stateFiles {
		digests[i] = "-"
		if b, ok := files[name]; ok {
			digests[i] = digestHex(b)
		}
	}
	at := slices.Index(stateFiles, FileLabels)
	checks := func(digest string) bool {
		digests[at] = digest
		return hmac.Equal(sum, []byte(signDigests(key, digests)))
	}
	if checks("-") {
		return tail{absent: true, rows: rowsIn(labels)}, true
	}
	h := sha256.New()
	for start := 0; start < len(labels); {
		if checks(hex.EncodeToString(h.Sum(nil))) {
			return tail{keep: start, rows: rowsIn(labels[start:])}, true
		}
		end := bytes.IndexByte(labels[start:], '\n')
		if end < 0 {
			break
		}
		h.Write(labels[start : start+end+1])
		start += end + 1
	}
	return tail{}, false
}

// rowsIn counts the rows of b, one cut short at its end counted as one.
func rowsIn(b []byte) int {
	n := bytes.Count(b, []byte("\n"))
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	return n
}

// without is files with the tail left out; files itself is not changed.
func (t tail) without(files map[string][]byte) map[string][]byte {
	out := maps.Clone(files)
	if t.absent {
		delete(out, FileLabels)
	} else {
		out[FileLabels] = out[FileLabels][:t.keep]
	}
	return out
}

// errNotCut is cut's refusal of a path that is not a file of its own.
var errNotCut = errors.New("learn: " + FileLabels + " is not a regular file; nothing was cut")

// cut takes the tail off the file at path; the caller holds the lock. Only
// a regular file is cut, never one the path links to: what is cut is the
// learner's own file.
func (t tail) cut(path string) error {
	if t.absent {
		return os.Remove(path)
	}
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return errors.Join(errNotCut, err)
	}
	return os.Truncate(path, int64(t.keep))
}

// readKey reads the learner's key; none is no key and no error. A key that
// is no regular file, or is over keyMaxBytes, is the read's error: a named
// pipe there is never waited on (HD6-8), and a key that is there and does
// not read is never taken for no key (ensureKey).
func (l *Ledger) readKey() ([]byte, error) {
	key, err := regfile.ReadCapped(filepath.Join(l.root, DirLearn, FileKey), keyMaxBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return key, err
}

// fresh is a ledger of l's project that holds nothing yet, for take.
func (l *Ledger) fresh() *Ledger {
	return &Ledger{root: l.root, dir: l.dir, project: l.project, tallies: map[string]Tally{}}
}

// signed is a read-only Open of a state that did not check. Where the
// state checks with the tail of labels.ndjson left out, the ledger returned
// holds that state, the last one a save signed, and counts the rows left
// out (Unsigned). Nothing is written and no lock is taken: a label command
// may be between its append and its save right now, and the rows it has not
// signed are not the ledger's yet. Any other mismatch is l, read as
// quarantined, as it always was.
func (l *Ledger) signed(files map[string][]byte, sum []byte) (*Ledger, error) {
	key, err := l.readKey()
	if err != nil {
		return nil, err
	}
	t, ok := unsignedTail(key, files, sum)
	if !ok {
		return l, nil
	}
	next := l.fresh()
	next.readOnly, next.Unsigned = true, t.rows
	if err := next.take(t.without(files), sum); err != nil {
		return nil, err
	}
	return next, nil
}

// settle is a writable Open of a state that did not check, under the lock.
// It reads the state again: a label command holds the lock from its append
// to its save, so what did not check a moment ago may be a row that command
// has signed by now. A tail of labels.ndjson that no save signed is cut
// from the file, which leaves the last state a save did sign, so a command
// that was stopped quarantines nothing; the rows cut are counted (Unsigned)
// and never signed. Any other mismatch, and a tail that could not be cut,
// is quarantined and written back so, as it always was.
func (l *Ledger) settle(now time.Time) (*Ledger, error) {
	release, err := l.lock()
	if err != nil {
		return l, err
	}
	defer release()
	files, sum, err := l.readState()
	if err != nil {
		return l, err
	}
	key, err := l.readKey()
	if err != nil {
		return l, err
	}
	next := l.fresh()
	if t, ok := unsignedTail(key, files, sum); ok && t.cut(filepath.Join(l.dir, FileLabels)) == nil {
		files, next.Unsigned = t.without(files), t.rows
	}
	if err := next.take(files, sum); err != nil {
		return nil, err
	}
	if !next.Quarantined {
		return next, nil
	}
	next.file.QuarantinedAtUnixMS = now.UnixMilli()
	return next, next.write()
}

// unchanged is whether the file at path already holds b. write leaves such
// a file as it is, so a save that changes no lesson replaces the manifest
// alone, and a label command stopped in it has written nothing but its
// row: the tail settle cuts. The read is capped at b's own length: a longer
// file does not hold b, and what is not a regular file is not read (HD6-8).
func unchanged(path string, b []byte) bool {
	old, err := regfile.ReadCapped(path, int64(len(b)))
	return err == nil && bytes.Equal(old, b)
}

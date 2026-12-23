package learn

import (
	"encoding/json"
	"errors"
)

// ErrStale is Save's refusal, and a label append's, when the state on disk
// is no longer the one this ledger read or last wrote and the ledger cannot
// take the new one: another command saved in between, or a write this
// package did not make landed. Nothing is written; the command is run again
// and reads the state as it is now.
var ErrStale = errors.New("learn: the ledger changed on disk since this command read it; nothing was written; run the command again")

// stamp names one read of the state: the manifest's digests of the three
// files under no key, and the manifest's own bytes. Two reads with one stamp
// read the same four files.
func stamp(files map[string][]byte, sum []byte) string {
	return sign(nil, files) + " " + string(sum)
}

// held is the lessons as the ledger holds them, to compare with base.
func (l *Ledger) held() string {
	b, _ := json.Marshal(l.file) //nolint:errcheck // strings and numbers: it does not fail
	return string(b)
}

// note records files and sum as the state this ledger is level with: one it
// has just read, or just written.
func (l *Ledger) note(files map[string][]byte, sum []byte) {
	l.seen, l.base = stamp(files, sum), l.held()
}

// current is the first step of a label append. A row does not depend on
// what the command read earlier, so where another command has saved since
// (a withdrawal typed in another terminal while this one judged a session),
// the ledger takes the state on disk and the row is appended to that: the
// withdrawal is kept, where saving the lessons as first read would undo it.
//
// Two cases refuse with ErrStale. The ledger holds a change it has not
// saved (an append saves it, so taking the disk would drop it without a
// word). Or the state on disk does not check against its manifest: the
// append's save would sign a write this package did not make, and the next
// Open is what records a quarantine.
func (l *Ledger) current() error {
	files, sum, err := l.readState()
	if err != nil {
		return err
	}
	if stamp(files, sum) == l.seen {
		return nil
	}
	if l.held() != l.base {
		return ErrStale
	}
	next := &Ledger{root: l.root, dir: l.dir, project: l.project, tallies: map[string]Tally{}}
	if err := next.take(files, sum); err != nil {
		return err
	}
	if next.Quarantined {
		return ErrStale
	}
	*l = *next
	return nil
}

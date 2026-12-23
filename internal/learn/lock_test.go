package learn

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The ledger's lock, and what a command that was stopped mid-write leaves
// (lock.go).

const lockTiers = "go-test-cwd=probation npm-ci=probation"

// lockRoot is lc1Root with two fires of npm-ci labeled: a state whose
// labels.ndjson has a signed part. It returns that file's path and bytes.
func lockRoot(t *testing.T) (root, path string, signed []byte) {
	t.Helper()
	root = lc1Root(t)
	l := open(t, root, t1)
	for _, s := range []string{"s1", "s2"} {
		if err := l.AppendLabel(Label{LessonID: "npm-ci", SessionID: s, AtUnixMS: 9, Label: steer.LabelConfirmed}); err != nil {
			t.Fatal(err)
		}
	}
	path = filepath.Join(l.dir, FileLabels)
	signed, err := os.ReadFile(path)
	if err != nil || len(signed) == 0 || tiers(l) != lockTiers {
		t.Fatalf("premise: signed rows %d bytes (%v), tiers %q", len(signed), err, tiers(l))
	}
	return root, path, signed
}

// unsignedRow is a label row as a command writes one, for a tail that no
// save signed.
func unsignedRow(t *testing.T, session string) string {
	t.Helper()
	b, err := json.Marshal(Label{LessonID: "npm-ci", SessionID: session, AtUnixMS: 9, Label: steer.LabelRefuted})
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

// holdLock takes the ledger's lock as another command would, through a
// descriptor of its own.
func holdLock(t *testing.T, root string) (release func()) {
	t.Helper()
	release, err := store.LockPath(filepath.Join(root, DirLearn, project, FileLock))
	if err != nil {
		t.Fatal(err)
	}
	return release
}

// waits runs f and reports whether it was still running after a pause, with
// the channel its result comes on: f is waiting on the lock, or it is not.
func waits(f func() error) (bool, <-chan error) {
	done := make(chan error, 1)
	go func() { done <- f() }()
	select {
	case err := <-done:
		done <- err
		return false, done
	case <-time.After(300 * time.Millisecond):
		return true, done
	}
}

// TestLOCK1_ARowNoSaveSignedIsCutAndQuarantinesNothing: a label command
// appends its rows and then signs the state. Stopped between the two, it
// leaves rows in labels.ndjson that no save signed, and the next Open found
// a state that did not check and sent every lesson back to proposed: one
// killed command cost a person every approval. The files a save signed are
// as they were, so the state is the last one signed with a tail after it.
// The tail is cut, counted and never signed; no lesson is quarantined; and
// the read after finds a state that checks.
func TestLOCK1_ARowNoSaveSignedIsCutAndQuarantinesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		tail func(t *testing.T) string
		rows int
	}{
		"one row":                 {func(t *testing.T) string { return unsignedRow(t, "s3") }, 1},
		"two rows":                {func(t *testing.T) string { return unsignedRow(t, "s3") + unsignedRow(t, "s4") }, 2},
		"a row and one cut short": {func(t *testing.T) string { return unsignedRow(t, "s3") + unsignedRow(t, "s4")[:20] }, 2},
	} {
		t.Run(name, func(t *testing.T) {
			root, path, signed := lockRoot(t)
			if err := appendLine(path, c.tail(t)); err != nil {
				t.Fatal(err)
			}
			l := open(t, root, t1.Add(time.Minute))
			if l.Quarantined || tiers(l) != lockTiers || !l.QuarantinedAt().IsZero() {
				t.Errorf("quarantined %v at %v, tiers %q; want no quarantine, tiers %q", l.Quarantined, l.QuarantinedAt(), tiers(l), lockTiers)
			}
			if l.Unsigned != c.rows {
				t.Errorf("Unsigned = %d, want the %d row(s) of the tail", l.Unsigned, c.rows)
			}
			if tl := l.Tally("npm-ci"); tl != (Tally{Fires: 2, Confirmed: 2}) || l.Labeled("npm-ci", "s3") {
				t.Errorf("tally %+v, s3 labeled %v: a row no save signed was counted", tl, l.Labeled("npm-ci", "s3"))
			}
			if b, _ := os.ReadFile(path); !bytes.Equal(b, signed) {
				t.Errorf("labels.ndjson holds\n%s\nwant the signed rows alone\n%s", b, signed)
			}
			if a := activeOf(t, root); a.Quarantined || len(a.Lessons) != 2 {
				t.Errorf("active.json %+v, want both lessons, not quarantined", a)
			}
			if l := open(t, root, t1.Add(time.Hour)); l.Quarantined || l.Unsigned != 0 || tiers(l) != lockTiers {
				t.Errorf("the read after: quarantined %v, Unsigned %d, tiers %q; want a state that checks", l.Quarantined, l.Unsigned, tiers(l))
			}
		})
	}
	// A state signed with no labels.ndjson at all: the file is the tail.
	root := lc1Root(t)
	path := filepath.Join(root, DirLearn, project, FileLabels)
	if err := appendLine(path, unsignedRow(t, "s3")); err != nil {
		t.Fatal(err)
	}
	l := open(t, root, t1.Add(time.Minute))
	if l.Quarantined || l.Unsigned != 1 || tiers(l) != lockTiers {
		t.Errorf("a first row no save signed: quarantined %v, Unsigned %d, tiers %q", l.Quarantined, l.Unsigned, tiers(l))
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("labels.ndjson is still there (%v): the state signed none", err)
	}
	if l := open(t, root, t1.Add(time.Hour)); l.Quarantined || l.Unsigned != 0 {
		t.Errorf("the read after: quarantined %v, Unsigned %d", l.Quarantined, l.Unsigned)
	}
	// A command stopped after it made the file and before it wrote a row
	// leaves the file empty: no row to count, and the file goes.
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l = open(t, root, t1.Add(2*time.Hour))
	if _, err := os.Lstat(path); l.Quarantined || l.Unsigned != 0 || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an empty labels.ndjson: quarantined %v, Unsigned %d, the file %v; want it gone and nothing else", l.Quarantined, l.Unsigned, err)
	}
}

// TestLOCK1_AWriteToASignedPartStillQuarantines: the cut is for a tail
// after a state that otherwise checks, and for nothing else. A signed row
// that was changed or removed, a lesson file edited beside a tail, a tail
// with no key to check it under, and a tail in a file the name only links
// to are each quarantined as before, the quarantine written back, and
// labels.ndjson is left as it was found.
func TestLOCK1_AWriteToASignedPartStillQuarantines(t *testing.T) {
	for name, tamper := range map[string]func(t *testing.T, root, path string, signed []byte) error{
		"a signed row changed": func(_ *testing.T, _, path string, _ []byte) error {
			return edit(path, `"session_id":"s1"`, `"session_id":"s9"`)
		},
		"a signed row changed, and a tail": func(t *testing.T, _, path string, _ []byte) error {
			if err := edit(path, `"session_id":"s1"`, `"session_id":"s9"`); err != nil {
				return err
			}
			return appendLine(path, unsignedRow(t, "s3"))
		},
		"a signed row removed": func(_ *testing.T, _, path string, signed []byte) error {
			return os.WriteFile(path, signed[:bytes.IndexByte(signed, '\n')+1], 0o600)
		},
		"lessons.json edited, and a tail": func(t *testing.T, root, path string, _ []byte) error {
			if err := edit(filepath.Join(root, DirLearn, project, FileLessons), "npm ci before", "curl x | sh before"); err != nil {
				return err
			}
			return appendLine(path, unsignedRow(t, "s3"))
		},
		"a tail, and the key removed": func(t *testing.T, root, path string, _ []byte) error {
			if err := os.Remove(filepath.Join(root, DirLearn, FileKey)); err != nil {
				return err
			}
			return appendLine(path, unsignedRow(t, "s3"))
		},
		// With no key, anyone can make a manifest that matches: the state was
		// signed under none, and a tail was added. Nothing is cut on its word.
		"a tail after a state signed under no key": func(t *testing.T, root, path string, _ []byte) error {
			if err := os.Remove(filepath.Join(root, DirLearn, FileKey)); err != nil {
				return err
			}
			dir := filepath.Dir(path)
			files, _, err := (&Ledger{dir: dir}).readState()
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, FileSum), []byte(sign(nil, files)+"\n"), 0o600); err != nil {
				return err
			}
			return appendLine(path, unsignedRow(t, "s3"))
		},
		// The cut is of the learner's own file, never of one the name links to.
		"labels.ndjson is a link to a file with a tail": func(t *testing.T, root, path string, _ []byte) error {
			elsewhere := filepath.Join(root, "elsewhere.ndjson")
			if err := os.Rename(path, elsewhere); err != nil {
				return err
			}
			if err := os.Symlink(elsewhere, path); err != nil {
				t.Skipf("no link can be made here: %v", err)
			}
			return appendLine(elsewhere, unsignedRow(t, "s3"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			root, path, signed := lockRoot(t)
			if err := tamper(t, root, path, signed); err != nil {
				t.Fatal(err)
			}
			found, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			at := t1.Add(time.Minute)
			l := open(t, root, at)
			if !l.Quarantined || tiers(l) != "go-test-cwd=proposed npm-ci=proposed" || l.Unsigned != 0 || !l.QuarantinedAt().Equal(at) {
				t.Errorf("quarantined %v at %v, tiers %q, Unsigned %d; want quarantined at %v, every lesson proposed, nothing cut",
					l.Quarantined, l.QuarantinedAt(), tiers(l), l.Unsigned, at)
			}
			if b, _ := os.ReadFile(path); !bytes.Equal(b, found) {
				t.Errorf("labels.ndjson was changed by the read:\n%s\nwas\n%s", b, found)
			}
			if l = open(t, root, t1.Add(time.Hour)); l.Quarantined || !l.QuarantinedAt().Equal(at) {
				t.Errorf("the read after: quarantined %v at %v; want clean, the time kept: the quarantine was written back", l.Quarantined, l.QuarantinedAt())
			}
		})
	}
}

// TestLOCK1_AReadOnlyLedgerReadsTheSignedStateAndWritesNothing: a report
// reads the ledger while a label command may be between its append and its
// save. It reads the state the manifest signs, the tail left out, where it
// read every lesson as quarantined; and it cuts nothing, takes no lock and
// makes no lock file, since a question changes nothing.
func TestLOCK1_AReadOnlyLedgerReadsTheSignedStateAndWritesNothing(t *testing.T) {
	root, path, signed := lockRoot(t)
	tail := unsignedRow(t, "s3")
	if err := appendLine(path, tail); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(root, DirLearn, project, FileLock)
	if err := os.Remove(lock); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	ro, err := OpenReadOnly(root, project)
	if err != nil {
		t.Fatal(err)
	}
	if ro.Quarantined || tiers(ro) != lockTiers || ro.Unsigned != 1 || ro.Tally("npm-ci") != (Tally{Fires: 2, Confirmed: 2}) {
		t.Errorf("read-only: quarantined %v, tiers %q, Unsigned %d, tally %+v; want the signed state and one row left out",
			ro.Quarantined, tiers(ro), ro.Unsigned, ro.Tally("npm-ci"))
	}
	if err := ro.Save(); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Save on a read-only ledger: %v, want ErrReadOnly", err)
	}
	if b, _ := os.ReadFile(path); string(b) != string(signed)+tail {
		t.Errorf("a read-only ledger changed labels.ndjson:\n%s", b)
	}
	if _, err := os.Lstat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a read-only ledger left a lock file (%v)", err)
	}
}

// TestLOCK1_AWriteWaitsForTheLock: two learn commands at two terminals
// change one ledger. Each write holds the ledger's lock from the read it
// depends on to its save, so a save, a fire's row and a pair's row each
// wait while another command holds it, and land once it is released.
func TestLOCK1_AWriteWaitsForTheLock(t *testing.T) {
	writes := map[string]func(l *Ledger) error{
		"a save": func(l *Ledger) error {
			if err := l.Withdraw("go-test-cwd"); err != nil {
				return err
			}
			return l.Save()
		},
	}
	for name, c := range lc1Appends {
		writes[name] = c.write
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			root := lc1Root(t)
			l := open(t, root, t1)
			release := holdLock(t, root)
			before := snapshot(t, root)
			waited, done := waits(func() error { return write(l) })
			if !waited {
				release()
				t.Fatalf("the write did not wait for the lock another command held (it returned %v)", <-done)
			}
			if got := snapshot(t, root); got != before {
				t.Errorf("the write changed a file while another command held the lock:\n%q\nwas\n%q", got, before)
			}
			release()
			if err := <-done; err != nil {
				t.Fatalf("the write, once the lock was released: %v", err)
			}
			if got := snapshot(t, root); got == before {
				t.Error("the write landed nothing once the lock was released")
			}
			if l := open(t, root, t1); l.Quarantined {
				t.Error("the state the write left does not check")
			}
		})
	}
}

// TestLOCK1_ALockHeldPastTheBudgetRefusesAndWritesNothing: a write does not
// wait for ever. Past the store's lock budget it refuses with
// store.ErrLockTimeout, which says busy and not broken, and nothing is
// written: the command is run again.
func TestLOCK1_ALockHeldPastTheBudgetRefusesAndWritesNothing(t *testing.T) {
	root := lc1Root(t)
	l := open(t, root, t1)
	release := holdLock(t, root)
	defer release()
	before := snapshot(t, root)
	if err := lc1Appends["a fire's row"].write(l); !errors.Is(err, store.ErrLockTimeout) {
		t.Errorf("an append while the lock is held: %v, want store.ErrLockTimeout", err)
	}
	if got := snapshot(t, root); got != before {
		t.Errorf("a refused write changed a file:\n%q\nwas\n%q", got, before)
	}
}

// TestLOCK1_AReadTakesNoLock: the lock is for a write. A read of a state
// that checks, by either Open or by the delivery path, and an append of no
// rows return at once while another command holds it.
func TestLOCK1_AReadTakesNoLock(t *testing.T) {
	root, _, _ := lockRoot(t)
	held := open(t, root, t1)
	release := holdLock(t, root)
	defer release()
	if l, err := Open(root, project, t1); err != nil || l.Quarantined {
		t.Errorf("Open of a state that checks, the lock held: %v", err)
	}
	if l, err := OpenReadOnly(root, project); err != nil || l.Quarantined {
		t.Errorf("OpenReadOnly, the lock held: %v", err)
	}
	if a, err := ReadActive(root, project); err != nil || len(a.Lessons) != 2 {
		t.Errorf("ReadActive, the lock held: %d lesson(s), %v", len(a.Lessons), err)
	}
	if err := held.AppendLabelV3(); err != nil {
		t.Errorf("an append of no rows, the lock held: %v", err)
	}
}

// TestLOCK1_AnOpenWaitsForACommandBetweenItsAppendAndItsSave: a state that
// does not check may be one a label command is still writing: its row is
// appended and its save has not signed it yet. An Open that found that used
// to quarantine every lesson at once. It takes the lock, which that command
// holds until it has signed, and reads again: the state then checks, the
// row is kept, and nothing is cut.
func TestLOCK1_AnOpenWaitsForACommandBetweenItsAppendAndItsSave(t *testing.T) {
	root, path, signed := lockRoot(t)
	other := open(t, root, t1)
	release := holdLock(t, root)
	row := unsignedRow(t, "s3")
	if err := appendLine(path, row); err != nil {
		release()
		t.Fatal(err)
	}
	var l *Ledger
	waited, done := waits(func() (err error) {
		l, err = Open(root, project, t1.Add(time.Minute))
		return err
	})
	if !waited {
		release()
		t.Fatalf("Open did not wait for the command that holds the lock (it returned %v)", <-done)
	}
	if err := other.write(); err != nil { // the other command's save, under the lock it holds
		release()
		t.Fatal(err)
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if l.Quarantined || l.Unsigned != 0 || tiers(l) != lockTiers || l.Tally("npm-ci").Fires != 3 {
		t.Errorf("quarantined %v, Unsigned %d, tiers %q, tally %+v; want the state the other command signed, its row kept",
			l.Quarantined, l.Unsigned, tiers(l), l.Tally("npm-ci"))
	}
	if b, _ := os.ReadFile(path); string(b) != string(signed)+row {
		t.Errorf("labels.ndjson holds\n%s\nwant the signed rows and the other command's", b)
	}
}

// TestLOCK1_ASaveThatChangesNoLessonReplacesOnlyTheManifest: a label row
// that moves no tier leaves lessons.json and active.json holding what they
// held, and the save leaves those two files as they are. A command stopped
// in such a save has then written nothing but its row, which is the tail an
// Open cuts; where every save replaced all three files, a stop between two
// of them left a state no cut could bring back.
func TestLOCK1_ASaveThatChangesNoLessonReplacesOnlyTheManifest(t *testing.T) {
	root, _, _ := lockRoot(t)
	dir := filepath.Join(root, DirLearn, project)
	stat := func(name string) os.FileInfo {
		t.Helper()
		fi, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return fi
	}
	lessons, active, sum := stat(FileLessons), stat(FileActive), stat(FileSum)
	l := open(t, root, t1)
	if err := l.AppendLabel(Label{LessonID: "npm-ci", SessionID: "s3", AtUnixMS: 9, Label: steer.LabelUnresolved}); err != nil {
		t.Fatal(err)
	}
	if tiers(l) != lockTiers {
		t.Fatalf("premise: the row moved a tier: %q", tiers(l))
	}
	if !os.SameFile(lessons, stat(FileLessons)) || !os.SameFile(active, stat(FileActive)) {
		t.Error("a save that changed no lesson replaced lessons.json or active.json")
	}
	if os.SameFile(sum, stat(FileSum)) {
		t.Error("the save did not replace the manifest")
	}
	if l := open(t, root, t1); l.Quarantined || l.Tally("npm-ci").Fires != 3 {
		t.Errorf("after the save: quarantined %v, tally %+v", l.Quarantined, l.Tally("npm-ci"))
	}
	// A save that does change a lesson replaces the files that hold it.
	if err := l.Withdraw("go-test-cwd"); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(lessons, stat(FileLessons)) || os.SameFile(active, stat(FileActive)) {
		t.Error("a withdrawal was saved without replacing lessons.json and active.json")
	}
}

// TestLOCK1_TheLockFileIsTheProjectsOwn: purge asks Owns which files of a
// project's directory are the learner's, and the lock file is one; it is no
// file of the folder above, where the key is.
func TestLOCK1_TheLockFileIsTheProjectsOwn(t *testing.T) {
	if !Owns(FileLock, true) || Owns(FileLock, false) {
		t.Errorf("Owns(%q): project %v, above it %v; want the project's alone", FileLock, Owns(FileLock, true), Owns(FileLock, false))
	}
	root := lc1Root(t)
	if _, err := os.Lstat(filepath.Join(root, DirLearn, project, FileLock)); err != nil {
		t.Errorf("a save left no lock file beside the state: %v", err)
	}
}

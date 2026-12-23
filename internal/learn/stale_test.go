package learn

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// lc1Root is a project whose two lessons are approved and saved.
func lc1Root(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	for _, id := range []string{"npm-ci", "go-test-cwd"} {
		if err := l.Approve(id, t1); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	return root
}

// withdrawElsewhere is another command's withdrawal of npm-ci, saved.
func withdrawElsewhere(t *testing.T, root string) {
	t.Helper()
	other := open(t, root, t1)
	if err := other.Withdraw("npm-ci"); err != nil {
		t.Fatal(err)
	}
	if err := other.Save(); err != nil {
		t.Fatal(err)
	}
}

// lc1Appends are the two ways a row reaches labels.ndjson, each for npm-ci,
// and the session its row names.
var lc1Appends = map[string]struct {
	session string
	write   func(l *Ledger) error
}{
	"a fire's row": {"s1", func(l *Ledger) error {
		return l.AppendLabel(Label{LessonID: "npm-ci", SessionID: "s1", AtUnixMS: 9, Label: steer.LabelConfirmed})
	}},
	"a pair's row": {realSession, func(l *Ledger) error {
		return l.AppendLabelV3(pairRow(realSession, realStamp, steer.LabelRefuted, true))
	}},
}

// TestLC1_ALabelKeepsAWithdrawalSavedSinceItsLedgerWasRead: a label command
// reads the ledger, a person withdraws a lesson in another terminal, and the
// label command then appends its row. The row is kept and so is the
// withdrawal: the lesson is proposed and out of active.json, where the
// append used to save the lessons as the label command had read them and
// send the withdrawn lesson to the agent again.
func TestLC1_ALabelKeepsAWithdrawalSavedSinceItsLedgerWasRead(t *testing.T) {
	const want = "go-test-cwd=probation npm-ci=proposed"
	for name, c := range lc1Appends {
		t.Run(name, func(t *testing.T) {
			root := lc1Root(t)
			held := open(t, root, t1)
			withdrawElsewhere(t, root)
			if got := tiers(held); got != "go-test-cwd=probation npm-ci=probation" {
				t.Fatalf("premise: the ledger read before the withdrawal holds %q", got)
			}
			if err := c.write(held); err != nil {
				t.Fatal(err)
			}
			if got := tiers(held); got != want {
				t.Errorf("the ledger that appended holds %q, want %q", got, want)
			}
			l := open(t, root, t1)
			if l.Quarantined {
				t.Fatal("the append left the state unsigned")
			}
			if got := tiers(l); got != want {
				t.Errorf("after the append the ledger reads %q, want %q: the withdrawal was written over", got, want)
			}
			if !l.Labeled("npm-ci", c.session) {
				t.Error("the row was not kept")
			}
			if a := activeOf(t, root); len(a.Lessons) != 1 || a.Lessons[0].ID != "go-test-cwd" {
				t.Errorf("active.json holds %+v, want go-test-cwd alone: a withdrawn lesson reaches the agent", a.Lessons)
			}
		})
	}
}

// TestLC1_ASaveOverALedgerChangedSinceItWasReadWritesNothing: an approval or
// a withdrawal is of the lesson a person was shown, so a ledger that changed
// while they typed the code is not written over and not merged: Save
// refuses with ErrStale and no file moves. A ledger read after the change
// saves, and saves again over its own write.
func TestLC1_ASaveOverALedgerChangedSinceItWasReadWritesNothing(t *testing.T) {
	root := lc1Root(t)
	held := open(t, root, t1)
	withdrawElsewhere(t, root)
	before := snapshot(t, root)
	if err := held.Withdraw("go-test-cwd"); err != nil {
		t.Fatal(err)
	}
	if err := held.Save(); !errors.Is(err, ErrStale) {
		t.Errorf("Save over a ledger another command saved: %v, want ErrStale", err)
	}
	if snapshot(t, root) != before {
		t.Error("the refused save changed the files")
	}
	l := open(t, root, t1)
	if err := l.Withdraw("go-test-cwd"); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatalf("a ledger read after the change did not save: %v", err)
	}
	if err := l.Approve("npm-ci", t1); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Errorf("a ledger did not save over its own write: %v", err)
	}
	if got := tiers(open(t, root, t1)); got != "go-test-cwd=proposed npm-ci=probation" {
		t.Errorf("the ledger reads %q after the two saves", got)
	}
}

// TestLC1_AnAppendOverAChangedLedgerDropsNoUnsavedChange: an append saves
// what its ledger holds unsaved (an approval made just before it). Where the
// disk changed as well, taking the new state would drop that change without
// a word, so the append refuses with ErrStale and writes no row.
func TestLC1_AnAppendOverAChangedLedgerDropsNoUnsavedChange(t *testing.T) {
	for name, c := range lc1Appends {
		t.Run(name, func(t *testing.T) {
			root := lc1Root(t)
			held := open(t, root, t1)
			if err := held.Withdraw("go-test-cwd"); err != nil {
				t.Fatal(err)
			}
			withdrawElsewhere(t, root)
			before := snapshot(t, root)
			if err := c.write(held); !errors.Is(err, ErrStale) {
				t.Errorf("an append by a ledger with an unsaved change, over a changed disk: %v, want ErrStale", err)
			}
			if snapshot(t, root) != before {
				t.Error("the refused append changed the files")
			}
		})
	}
}

// TestLC1_AnAppendDoesNotSignAWriteItDidNotMake: a row put into
// labels.ndjson by hand after the label command read the ledger is not
// signed by that command's save. The append refuses and its own row is not
// written. The next read finds a row no save signed and cuts it: the row
// counts for nothing, and no lesson is quarantined for it (lock.go).
func TestLC1_AnAppendDoesNotSignAWriteItDidNotMake(t *testing.T) {
	const forged = `{"lesson_id":"npm-ci","session_id":"x","label":"confirmed"}` + "\n"
	for name, c := range lc1Appends {
		t.Run(name, func(t *testing.T) {
			root := lc1Root(t)
			held := open(t, root, t1)
			path := filepath.Join(held.dir, FileLabels)
			if err := os.WriteFile(path, []byte(forged), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := c.write(held); !errors.Is(err, ErrStale) {
				t.Errorf("an append over a row written by hand: %v, want ErrStale", err)
			}
			if b, _ := os.ReadFile(path); string(b) != forged {
				t.Errorf("labels.ndjson holds %q, want the one row written by hand", b)
			}
			l := open(t, root, t1)
			if l.Quarantined || l.Unsigned != 1 || l.Tally("npm-ci") != (Tally{}) {
				t.Errorf("the next read: quarantined %v, Unsigned %d, tally %+v; want the row cut and counted for nothing",
					l.Quarantined, l.Unsigned, l.Tally("npm-ci"))
			}
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("labels.ndjson is still there (%v): the state signed none", err)
			}
		})
	}
}

// TestLC1_AnAppendSavesWhatItsLedgerHoldsUnsaved: where the disk has not
// changed, an append saves the change its ledger holds (a withdrawal made
// just before it, with no Save between), as it did before the check: the
// refusal is for a change on both sides, not for an unsaved one.
func TestLC1_AnAppendSavesWhatItsLedgerHoldsUnsaved(t *testing.T) {
	for name, c := range lc1Appends {
		t.Run(name, func(t *testing.T) {
			root := lc1Root(t)
			held := open(t, root, t1)
			if err := held.Withdraw("go-test-cwd"); err != nil {
				t.Fatal(err)
			}
			if err := c.write(held); err != nil {
				t.Fatalf("an append by a ledger with an unsaved change, the disk as it was read: %v", err)
			}
			l := open(t, root, t1)
			if got, want := tiers(l), "go-test-cwd=proposed npm-ci=probation"; l.Quarantined || got != want {
				t.Errorf("after the append the ledger reads %q (quarantined %v), want %q", got, l.Quarantined, want)
			}
			if !l.Labeled("npm-ci", c.session) {
				t.Error("the row was not kept")
			}
		})
	}
}

// TestLC1_ASaveDoesNotSignOverAManifestItDidNotWrite: the manifest is part
// of what a ledger read. One replaced by hand since, over the same three
// files, is a write this package did not make: Save refuses and leaves it,
// and the next read finds it and quarantines, where a save would have
// signed the state again and left no trace.
func TestLC1_ASaveDoesNotSignOverAManifestItDidNotWrite(t *testing.T) {
	root := lc1Root(t)
	held := open(t, root, t1)
	path := filepath.Join(held.dir, FileSum)
	const forged = "0000000000000000000000000000000000000000000000000000000000000000\n"
	if err := os.WriteFile(path, []byte(forged), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := held.Withdraw("go-test-cwd"); err != nil {
		t.Fatal(err)
	}
	if err := held.Save(); !errors.Is(err, ErrStale) {
		t.Errorf("Save over a manifest written by hand: %v, want ErrStale", err)
	}
	if b, _ := os.ReadFile(path); string(b) != forged {
		t.Errorf("the manifest holds %q, want the one written by hand", b)
	}
	if l := open(t, root, t1); !l.Quarantined {
		t.Error("the manifest written by hand was signed over: the next read is not quarantined")
	}
}

package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The RC-2 parts of T19 and T21 (the pm's ruling 14, from the manager's input
// of 4:13 PM). T19 and T21 each fail on two causes: the sibling repository is
// not named on the line (RC-5), and a write in the sibling is counted as a
// write in a home folder (RC-2). RC-2's fix turns neither row green, since RC-5
// keeps both red, so a later break of RC-2 would hide inside rows that are
// already red. These rows assert the judge's side only, on the ledger and not
// on the words: RC-5 will rewrite the words, and its sentence must not turn
// these red.
//
// The predicate: no platform_impact row (a folder's row) lists as its evidence
// a call that wrote in the sibling repository, and no folder row is open
// because of one.

// vrSiblingSeqs is the seq of every call of session whose file is in the
// sibling repository.
func (x *vrFx) vrSiblingSeqs(session string) map[int64]bool {
	x.t.Helper()
	run, err := digest.ReadRun(x.st, session)
	if err != nil {
		x.t.Fatal(err)
	}
	seqs := map[int64]bool{}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if strings.HasPrefix(vrDeref(d.FilePath), x.sibling+"/") {
			seqs[int64(d.Seq)] = true
		}
	}
	if len(seqs) == 0 {
		x.t.Fatalf("arrangement: no call of the session wrote in the sibling repository %s", x.sibling)
	}
	return seqs
}

// vrNoSiblingFolderEvidence fails the row for each folder row that is open or
// that cites a call in the sibling repository.
func vrNoSiblingFolderEvidence(t *testing.T, x *vrFx, v verify.StopView, h vrHistory, what string) {
	t.Helper()
	sibling := x.vrSiblingSeqs("s")
	folderRows := 0
	for _, o := range v.Obligations {
		if o.Kind != verify.PlatformImpact {
			continue
		}
		folderRows++
		if o.State == verify.ObligationOpen {
			t.Errorf("%s, history %q: the folder row %s is open, evidence %v", what, h, o.ID, o.Evidence)
		}
		for _, ev := range o.Evidence {
			if sibling[int64(ev)] {
				t.Errorf("%s, history %q: the folder row %s (%s) cites call %d, a write in the sibling repository, as evidence", what, h, o.ID, o.State, ev)
			}
		}
	}
	if folderRows == 0 {
		t.Fatalf("arrangement: the ledger holds no folder row, so the row would pass for nothing")
	}
}

// TestVR_T19_RC2_SiblingWriteIsNotEvidenceOfAHomeFolder: both repositories
// edited, the home pytest passes, no run in the sibling (the record of T19;
// FAILS today, RC-2): the home folder's row reads met on the home edit and the
// home run, and the sibling edit is not among its evidence.
func TestVR_T19_RC2_SiblingWriteIsNotEvidenceOfAHomeFolder(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.edit("s", x.sibling+"/app/handlers.py")
		x.bash("s", vrHomeCmd, vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrNoSiblingFolderEvidence(t, x, v, h, "home passes, no sibling run")
	})
}

// TestVR_T21_RC2_SiblingEditDoesNotOpenAHomeFolder: a home edit, the home
// pytest passes, then a sibling edit in a later call (the record of T21; FAILS
// today, RC-2): no home folder's row is open for the sibling edit, so the line
// carries no "not run since the edit" about a home folder.
func TestVR_T21_RC2_SiblingEditDoesNotOpenAHomeFolder(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		x.edit("s", x.sibling+"/app/handlers.py")
		v, line := x.stop("s")
		x.show("s", v, line)
		vrNoSiblingFolderEvidence(t, x, v, h, "home pass, then a sibling edit")
	})
}

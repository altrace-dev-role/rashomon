package verify

import (
	"slices"
	"time"

	"github.com/altrace-ai/rashomon/internal/spec"
	"github.com/altrace-ai/rashomon/internal/store"
)

// uncoveredView is the view of the turn as if the session's coverage were
// verified, where that coverage is the only thing its record lacks and the turn
// edited a file; else nil (StopView.Uncovered). A session whose start no hook
// saw, as when the hooks went in while it was open, never has it. Its calls are
// recorded all the same, so what they hold can be told as what the record
// holds; that nothing else ran is what cannot, so no verdict is read from this
// view, and the snapshot, its flag and its checkpoint stay incomplete. A record
// with any other gap, a call with no outcome or a line that did not read, may
// lack the very call the line would deny, and gives none.
func uncoveredView(run *store.Run, idx *ProjectIndex, sp *spec.Compiled, pt Point, now time.Time, in StopInput, v *StopView) *StopView {
	if v.Snap.Recording == Complete || v.Turn.FilesEdited() == 0 || !coverageAlone(v.Snap.Notes) {
		return nil
	}
	covered := *run
	covered.Coverage = []store.Coverage{{Phase: store.PhasePost, State: store.StateVerified,
		HookEntry: store.EntryPresentSettings, Probe: store.ProbeFresh}}
	u := pendingView(&covered, idx, sp, pt, now, in)
	return &u
}

// coverageAlone reports whether got, recording's notes for an incomplete
// record, holds the coverage's notes and no other.
func coverageAlone(got []string) bool {
	return CoverageOff(got) && !slices.ContainsFunc(got, func(n string) bool {
		return n != notes[noteUnverified] && n != notes[noteAbsent]
	})
}

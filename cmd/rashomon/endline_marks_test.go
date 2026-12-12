package main

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestENDLINE1e_EndLineMarksWhatPrinted (card ENDLINE1): endLine's shown is
// the flag's evidence only where the line printed the flag; its evidence is
// that digest wherever the flag fires, printed or not; and its clause is the
// counts' fingerprint only where the counts printed, under the flag or the
// state sentence: never with the summary switch off, never on counts a line
// last showed. A turn that does not speak marks nothing.
func TestENDLINE1e_EndLineMarksWhatPrinted(t *testing.T) {
	v := platformView(nil)
	im := recap.Impact{Findings: []recap.FindingRef{{State: recap.FindingResolved, ResolvedBy: 41}}}
	if im.Empty() || recap.ValueLine(v, im, "sess-1", false) == recap.ValueLine(v, recap.Impact{}, "sess-1", false) {
		t.Fatal("premise: the counts print nothing on the fixture's value line")
	}
	evidence := verify.DoneEvidence(v)
	if _, ok := recap.DoneFlag(v, "sess-1", false); !ok || evidence == "" {
		t.Fatalf("premise: the flag does not fire on the fixture, or its evidence is %q", evidence)
	}
	fp := im.Fingerprint()
	d := &digest.Digest{SessionID: "sess-1"}
	check := func(name string, s stopTurn, clause, shown, ev string) {
		t.Helper()
		_, _, gotClause, gotShown, gotEv := s.endLine(d, false)
		if gotClause != clause || gotShown != shown || gotEv != ev {
			t.Errorf("%s: endLine marks clause %q, shown %q, evidence %q; want %q, %q, %q", name, gotClause, gotShown, gotEv, clause, shown, ev)
		}
	}
	on := stopTurn{view: v, impact: im, speaks: true, summary: true, stops: true}
	check("the flag and the counts print", on, fp, evidence, evidence)

	flagShown := on
	flagShown.doneShown = evidence
	check("the flag's evidence was shown", flagShown, fp, "", evidence)

	countsShown := on
	countsShown.shown = fp
	check("the counts were shown", countsShown, "", evidence, evidence)

	off := on
	off.summary = false
	check("the switch is off", off, "", evidence, evidence)

	mute := on
	mute.speaks = false
	check("the turn does not speak", mute, "", "", "")
}

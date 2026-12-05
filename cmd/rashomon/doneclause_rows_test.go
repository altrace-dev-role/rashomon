package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestDONECLAUSE1a_FlaggedLineTellsTheCountsByTheValueLinesRule
// (DONECLAUSE1, rows 2, 4 and 5): a flagged line tells the counts as the
// value line does. New counts put the clause above the pointer of the flag's
// 1.0 bytes; with the switch off, or with the counts a line last showed, the
// flag prints its 1.0 bytes. A flag already shown for the same evidence
// falls to the value line, which tells new counts and repeats none.
func TestDONECLAUSE1a_FlaggedLineTellsTheCountsByTheValueLinesRule(t *testing.T) {
	v := platformView(nil)
	im := recap.Impact{Findings: []recap.FindingRef{{State: recap.FindingResolved, ResolvedBy: 41}}}
	flag, ok := recap.DoneFlag(v, "sess-1", false)
	evidence := verify.DoneEvidence(v)
	if !ok || evidence == "" {
		t.Fatalf("premise: the flag does not fire on the fixture, or its evidence is %q", evidence)
	}
	counted := recap.ValueLine(v, im, "sess-1", false)
	bare := recap.ValueLine(v, recap.Impact{}, "sess-1", false)
	pointer := bare[strings.LastIndex(bare, "\n")+1:]
	clauseLine := strings.TrimSuffix(strings.TrimPrefix(counted, strings.TrimSuffix(bare, pointer)), pointer)
	if clauseLine == "" || clauseLine == counted || !strings.HasSuffix(flag, pointer) {
		t.Fatalf("premise: no clause line between the value lines %q and %q, or the flag %q does not end with the pointer", bare, counted, flag)
	}
	d := &digest.Digest{SessionID: "sess-1"}
	line := func(s stopTurn) string {
		t.Helper()
		l, _, _, _, _ := s.endLine(d, false)
		return l
	}
	on := stopTurn{view: v, impact: im, speaks: true, summary: true, stops: true}
	if got, want := line(on), strings.TrimSuffix(flag, pointer)+clauseLine+pointer; got != want {
		t.Errorf("new counts under the flag:\n%s\nwant\n%s", got, want)
	}

	off := on
	off.summary = false
	if got := line(off); got != flag {
		t.Errorf("the switch off:\n%s\nwant the flag's 1.0 bytes\n%s", got, flag)
	}

	same := on
	same.shown = im.Fingerprint()
	if got := line(same); got != flag {
		t.Errorf("a second flagged Stop with the same counts:\n%s\nwant the flag's 1.0 bytes\n%s", got, flag)
	}

	shown := on
	shown.doneShown = evidence
	if got := line(shown); got != counted {
		t.Errorf("the flag shown, new counts:\n%s\nwant the value line with the clause\n%s", got, counted)
	}
	shown.shown = im.Fingerprint()
	if got := line(shown); got != bare {
		t.Errorf("the flag shown, the counts shown:\n%s\nwant the value line with no clause\n%s", got, bare)
	}
}

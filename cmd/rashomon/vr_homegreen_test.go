package main

import (
	"strings"
	"testing"
)

// T12 case 2 (the pm's default of 6:21 PM 12-02, ruling 70 and the T12 gap):
// two turns in one session, history home established. Turn 1 edits a home file
// and the home command passes after it, so the turn's own Stop stores a green
// record. Turn 2 is the record of T12 (T11's record: a sibling file edited,
// then pytest in the sibling fails). The one-turn form of T12, in T25, reads the
// stored flag not green; probe 6 read it green, and the table (RC-6) says the
// stored flag counted the home gate's green although that gate was off the turn,
// and that a gate that is not required does not block it. A one-turn fixture
// cannot hold a green of the home gate from an earlier turn, so this row does.
//
// The predicates are the two the pm named: the stored flag is not green, and
// the next session's last session row does not say record green. The end line
// of turn 2 is logged, not asserted (T12 asserts it one layer below). Turn 1
// must itself store a green record, or the arrangement did not reach the state
// the probe was in, and the row fails as an arrangement and not as a finding.
//
// Break: compute the stored green point over the required gates before the
// turn's gates are marked and keep it (RC-6), or let a gate off this turn count
// toward the turn's green point.

// vrT12Case2 lays both turns of the row into session s: turn 1, whose Stop it
// takes and checks, and turn 2's calls, whose Stop the caller takes.
func vrT12Case2(t *testing.T, x *vrFx) {
	t.Helper()
	x.edit("s", x.cwd+"/app/core.py")
	x.bash("s", vrHomeCmd, vrPass)
	first, firstLine := x.stop("s")
	x.show("s", first, firstLine)
	if !first.Snap.RecordGreen {
		t.Fatalf("arrangement: turn 1, a home edit and then the home command passing, did not store a green record; line:\n%s", firstLine)
	}
	x.prompt = "p2"
	vrT25SiblingFails(x)
}

// TestVR_T12Case2_EarlierTurnHomeGreenThenSiblingFails: see above.
func TestVR_T12Case2_EarlierTurnHomeGreenThenSiblingFails(t *testing.T) {
	x := vrArranged(t, vrHome)
	vrT12Case2(t, x)
	v, line := x.stop("s")
	x.show("s", v, line)
	row := x.nextSessionRow("s-next")
	t.Logf("turn 2's end line, asserted by T12 one layer below and only logged here:\n%s", line)

	t.Run("stored-flag-is-not-green", func(t *testing.T) {
		if v.Snap.RecordGreen {
			t.Errorf("the stored record's green flag is true after a turn whose sibling run failed, beside a home pass of an earlier turn")
		}
	})
	t.Run("last-session-row-does-not-say-record-green", func(t *testing.T) {
		if strings.Contains(row, "record green") {
			t.Errorf("the next session's row says record green after a turn whose sibling run failed: %q", row)
		}
	})
}

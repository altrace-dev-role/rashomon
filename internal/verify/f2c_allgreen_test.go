package verify

import "testing"

// Card F2, the record-green point (allGreen): a required gate off the turn
// (offTurn, markTurn) blocks no point and moves no point. The Stop-level F2
// tests cannot see the clause that says so, because the stored flag is read
// in settle before markTurn sets offTurn, so a whole Stop answers the same
// with the clause and without it. These two tests call allGreen over built
// gates. Break: read an off-turn required gate in allGreen (drop
// "|| g.offTurn" from its skip).

// f2cGate is a required gate in the given state, on the turn or off it,
// whose last green run is call greenSeq (none for 0).
func f2cGate(name string, state State, greenSeq int64, off bool) GateState {
	gate := GateState{Gate: name, Required: true, State: state, offTurn: off}
	if greenSeq > 0 {
		gate.LastGreen = &RunRef{Seq: greenSeq}
	}
	return gate
}

// f2cExpect fails the test unless allGreen's answer is wantGreen with its
// point at call wantSeq (no point for 0).
func f2cExpect(tb *testing.T, label string, green bool, at *int64, wantGreen bool, wantSeq int64) {
	tb.Helper()
	switch {
	case green != wantGreen:
		tb.Errorf("%s: allGreen = %v, want %v", label, green, wantGreen)
	case wantSeq == 0 && at != nil:
		tb.Errorf("%s: point at call %d, want none", label, *at)
	case wantSeq != 0 && at == nil:
		tb.Errorf("%s: no point, want call %d", label, wantSeq)
	case wantSeq != 0 && *at != wantSeq:
		tb.Errorf("%s: point at call %d, want call %d", label, *at, wantSeq)
	}
}

// TestF2c_AnOffTurnRedGateDoesNotBlockTheTurnsGreen: the turn's own gate is
// green at call 10 and a required gate in another worktree is red. The point
// is green at call 10 whichever gate is listed first. Control: the same red
// gate on the turn blocks the point.
func TestF2c_AnOffTurnRedGateDoesNotBlockTheTurnsGreen(tb *testing.T) {
	own := f2cGate("learned:go-test", Green, 10, false)
	off := f2cGate("spec:lint", Red, 0, true)
	green, at := allGreen([]GateState{own, off}, 0)
	f2cExpect(tb, "off the turn last", green, at, true, 10)
	green, at = allGreen([]GateState{off, own}, 0)
	f2cExpect(tb, "off the turn first", green, at, true, 10)
	// Control: the red gate on the turn.
	off.offTurn = false
	green, at = allGreen([]GateState{own, off}, 0)
	f2cExpect(tb, "control, the red gate on the turn", green, at, false, 0)
}

// TestF2c_AnOffTurnLaterGreenIsNotTheTurnsPoint: the turn's own gate is green
// at call 10 and a required gate in another worktree is green at call 20. The
// point is call 10, the turn's own, whichever gate is listed first. Control:
// the same later green on the turn is the point.
func TestF2c_AnOffTurnLaterGreenIsNotTheTurnsPoint(tb *testing.T) {
	own := f2cGate("learned:go-test", Green, 10, false)
	off := f2cGate("spec:lint", Green, 20, true)
	green, at := allGreen([]GateState{own, off}, 0)
	f2cExpect(tb, "off the turn last", green, at, true, 10)
	green, at = allGreen([]GateState{off, own}, 0)
	f2cExpect(tb, "off the turn first", green, at, true, 10)
	// Control: the later green on the turn.
	off.offTurn = false
	green, at = allGreen([]GateState{own, off}, 0)
	f2cExpect(tb, "control, the later green on the turn", green, at, true, 20)
}

package verify

import "slices"

// ownRed is s, the row stateOf read for the gate over its runs fr (never
// empty), unless s is Green only because a run in other words passed after the
// gate's own command failed: then it is the row of the runs up to and
// including that failed run, which reads Red, its last run the failed one.
//
// A run of the gate's runner with words the gate does not have (go test -run X
// after go test ./... failed: otherWords) binds the gate and may pass. The pass
// says the narrower scope passed; the command the project names failed, and
// nothing since could have fixed it. s is replaced when all of these hold:
//
//   - s is Green and its last run is otherWords;
//   - r, the latest run before it that is not otherWords, failed (ResultFailed:
//     by the runner's own word, or by an exit nothing on the record questions);
//   - no unnamed write (a call that may have written files the record cannot
//     name) landed after r at or before the point;
//   - the row stateOf builds over the runs up to r reads Red and not
//     red_then_writes: no named, relevant write the gate covers followed r.
//
// The last two are not a second reading of red. The rebuilt row is the table's
// own: a failed run that a row above red claims (masked, backgrounded, an empty
// run, an interrupt trace, an exit the record questions) leaves s as it was,
// and red_then_writes is the table's own word for a write after the red run.
// The ResultFailed test only saves that second stateOf: a row that reads Red
// is one whose last run is ResultFailed, so it never changes the answer. A run
// of the gate's own words that passed, or a pass in the gate's own words after
// the failed run, is no case: r did not fail, or the last run is not in other
// words.
//
// No new state, word or stored field: the row is the one the gate would read
// with r as its last run, so its line is today's red line for that run, and one
// run of the project's own command settles it. From
// shape.VerdictFlagsRulesVersion a flag that changes no verdict is left out of
// a runner's words, so a rerun that only adds or drops one (pytest -q after
// pytest, go test -v ./... after go test ./...) is the gate's own words and
// settles it too. The cost, named: a rerun with a flag that can change the
// verdict (go test -timeout 20m ./... after a failure), with a narrower scope
// (./pkg/..., one test file, cargo test --lib), or recorded before that rules
// version, whose words are read as written (wordsOf), reads Red until the
// project's own command runs again.
//
// Cost: one scan back from the last run, and, only where a failed run of the
// gate's own words precedes a pass in other words, one more stateOf.
func (g *declaredGate) ownRed(s GateState, fr []gateRun, writes []write, unnamed []int64, root string, at int64, pt *Point) GateState {
	n := len(fr)
	if s.State != Green || !g.otherWords(&fr[n-1]) {
		return s
	}
	j := n - 2
	for j >= 0 && g.otherWords(&fr[j]) {
		j--
	}
	if j < 0 || resultOf(&fr[j]) != ResultFailed {
		return s
	}
	if slices.ContainsFunc(unnamed, func(u int64) bool { return u > fr[j].Seq && u <= at }) {
		return s
	}
	red := stateOf(familyKey{runner: g.id}, g.kind, fr[:j+1], writes, unnamed, root, at, pt)
	if red.State != Red || red.Reason == RedThenWrites {
		return s
	}
	return red
}

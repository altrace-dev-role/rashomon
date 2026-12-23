package verify

import (
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// A pass in other words after the gate's own command failed does not make the
// gate green (ownRed): the project's own command failed, and the narrower run
// is not it. These rows run the inferred go test gate (goTestAll: go test
// ./...) over a run and read its row at the Stop point.

const (
	// ofOwn is the gate's own words; ofNarrow and ofOther bind it at its runner
	// with words it does not have (otherWords).
	ofOwn    = "go test ./..."
	ofNarrow = "go test -count=1 ./pkg/..."
	ofOther  = "go test -count=1 ./cmd/..."
)

// ofStep is one call of a test run: its call literal, with the line a gate call
// ran, "" for any other call. ofGate numbers the steps from 1.
type ofStep struct {
	c    call
	line string
}

func ofEdit(path string) ofStep { return ofStep{c: edit(0, path)} }

// ofUnnamed is a call that may have written files and names none (an unnamed
// write).
func ofUnnamed() ofStep {
	return ofStep{c: call{tool: "Bash", prog: "sed", class: shape.VerbExecute, outcome: store.ExecOK, mayWrite: true}}
}

func ofRun(line, outcome string) ofStep {
	return ofStep{c: gateCall(0, "go-test", outcome), line: line}
}

// ofRunOut is ofRun with the output kind the post classified it as.
func ofRunOut(line, outcome, kind string) ofStep {
	return ofStep{c: withOutput(gateCall(0, "go-test", outcome), kind), line: line}
}

// ofGate is the inferred gate's row, the Stop view and the run, for steps
// placed in /repo, read at the Stop point at. Call n of the run is the n-th
// step, and its declaration is declOf(r, n).
func ofGate(t *testing.T, at int64, steps ...ofStep) (GateState, StopView, *store.Run) {
	t.Helper()
	return ofGateOf(t, goTestAll, 0, at, steps...)
}

// ofGateOf is ofGate for another inferred gate, its records as the hooks write
// them at rules (vfRun).
func ofGateOf(t *testing.T, inferred *InferredGate, rules int, at int64, steps ...ofStep) (GateState, StopView, *store.Run) {
	t.Helper()
	calls := make([]call, len(steps))
	for i, s := range steps {
		s.c.seq = int64(i + 1)
		calls[i] = s.c
	}
	r := runOf(t, calls...)
	for i, s := range steps {
		if s.line != "" {
			vfRun(t, r, int64(i+1), s.line, rules)
		}
	}
	ranIn(r, "/repo", "")
	v := EvaluateStop(inPrompt(r, "p1"), nil, nil, dgPoint(at), time.Time{}, StopInput{PromptID: "p1", Key: dgKey, ProjectKey: "/repo", Inferred: inferred})
	g, ok := gateNamed(v.Snap.Gates, InferredGateID)
	if !ok {
		t.Fatalf("rows %+v, want the inferred row %s", v.Snap.Gates, InferredGateID)
	}
	return g, v, r
}

// ofWant fails the test unless g is state for why, with call last as its last
// run and other as that run's OtherArgs.
func ofWant(t *testing.T, g GateState, r *store.Run, state State, why Reason, last int64, other bool) {
	t.Helper()
	if g.State != state || g.Reason != why {
		t.Fatalf("row %s %s, want %s %s: %+v", g.State, g.Reason, state, why, g)
	}
	if g.LastRun == nil || g.LastRun.Seq != declOf(r, last).Seq || g.LastRun.OtherArgs != other {
		t.Fatalf("last run %+v, want call %d (seq %d) with OtherArgs %t", g.LastRun, last, declOf(r, last).Seq, other)
	}
}

// TestOF1a_ANarrowerPassAfterTheOwnFailureReadsRed: go test ./... fails, then
// go test -count=1 ./pkg/... passes. The gate reads Red from the failed run,
// which is its last run, in its own words; no earlier green; the turn's row is
// red. Before this card the pass in other words made the row green. Break:
// drop the call in state, or read the rebuilt row only where it is green.
func TestOF1a_ANarrowerPassAfterTheOwnFailureReadsRed(t *testing.T) {
	g, v, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofOwn, store.ExecFailed), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Red, FailedExit, 2, false)
	if g.LastGreen != nil || g.WritesSinceGreen != 0 {
		t.Errorf("last green %+v, writes since green %d, want none: no run of the gate passed, and the edit came before the failed run", g.LastGreen, g.WritesSinceGreen)
	}
	if v.Summary.Row != RowRed {
		t.Errorf("row %s, want %s", v.Summary.Row, RowRed)
	}
}

// TestOF1b_SeveralNarrowerPassesAreStillRed: two runs in other words, both
// passing, after the failed one: the walk goes back past both to the failed
// run. Break: walk back one run only.
func TestOF1b_SeveralNarrowerPassesAreStillRed(t *testing.T) {
	g, v, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofOwn, store.ExecFailed), ofRun(ofNarrow, store.ExecOK), ofRun(ofOther, store.ExecOK))
	ofWant(t, g, r, Red, FailedExit, 2, false)
	if v.Summary.Row != RowRed {
		t.Errorf("row %s, want %s", v.Summary.Row, RowRed)
	}
}

// TestOF1c_AnOwnPassBesideANarrowerPassStaysGreen: the control. The gate's own
// command passed and a narrower run passed after it: green, the last run
// marked as other words, as before. Break: rebuild the row for any run before
// the last, or read a pass as the failure.
func TestOF1c_AnOwnPassBesideANarrowerPassStaysGreen(t *testing.T) {
	g, v, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofOwn, store.ExecOK), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Green, OK, 3, true)
	if v.Summary.Row == RowRed {
		t.Errorf("row %s on a green gate", v.Summary.Row)
	}
}

// TestOF1d_AnOwnPassAfterTheFailureClearsIt: the own command failed, was
// edited, and passed; a narrower run passed after that. The latest run that is
// not in other words passed, so there is nothing to rebuild: green. Break:
// walk back to the first failure instead of the latest own run.
func TestOF1d_AnOwnPassAfterTheFailureClearsIt(t *testing.T) {
	g, _, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofOwn, store.ExecFailed), ofEdit("pkg/b.go"), ofRun(ofOwn, store.ExecOK), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Green, OK, 5, true)
}

// TestOF1e_TheOwnCommandPassingLastIsGreen: own fails, a narrower run passes,
// then the own command passes: the last run is in the gate's own words, so the
// gate is green and that run is its last run, not marked. Break: drop the
// guard that the last run is in other words.
func TestOF1e_TheOwnCommandPassingLastIsGreen(t *testing.T) {
	g, _, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofOwn, store.ExecFailed), ofRun(ofNarrow, store.ExecOK), ofRun(ofOwn, store.ExecOK))
	ofWant(t, g, r, Green, OK, 4, false)
}

// TestOF1f_ANarrowerFailureIsTheLastRunOfARedGate: own fails and the narrower
// run fails too: the gate was red already, and its last run stays the
// narrower one, marked as other words. Where own passes after a narrower
// failure the gate is green in its own words. Break: drop the guard that the
// row is green, and the red row's last run moves back to the own call.
func TestOF1f_ANarrowerFailureIsTheLastRunOfARedGate(t *testing.T) {
	g, _, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofOwn, store.ExecFailed), ofRun(ofNarrow, store.ExecFailed))
	ofWant(t, g, r, Red, FailedExit, 3, true)
	g, _, r = ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofNarrow, store.ExecFailed), ofRun(ofOwn, store.ExecOK))
	ofWant(t, g, r, Green, OK, 3, false)
}

// TestOF1g_AnEarlierGreenIsTheLastGreenOfTheRebuiltRow: own passes, an edit
// follows, own fails, a narrower run passes. Red at the failed run, as the
// table reads it with that run last: the earlier pass is the last green and the
// edit after it is counted. Break: build the red row without the runs before
// the failed one.
func TestOF1g_AnEarlierGreenIsTheLastGreenOfTheRebuiltRow(t *testing.T) {
	g, v, r := ofGate(t, 100, ofRun(ofOwn, store.ExecOK), ofEdit("pkg/a.go"), ofRun(ofOwn, store.ExecFailed), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Red, FailedExit, 3, false)
	if g.LastGreen == nil || g.LastGreen.Seq != declOf(r, 1).Seq || g.WritesSinceGreen != 1 {
		t.Errorf("last green %+v, writes since green %d, want call 1 (seq %d) and 1", g.LastGreen, g.WritesSinceGreen, declOf(r, 1).Seq)
	}
	if v.Summary.Row != RowRed {
		t.Errorf("row %s, want %s: the earlier pass is no verified turn", v.Summary.Row, RowRed)
	}
}

// TestOF1h_ANamedEditAfterTheFailureLeavesTodaysRow: own fails, a source file
// the gate covers is edited, a narrower run passes. The edit may have fixed
// what failed, so the row is what it was: green from the narrower run, marked
// as other words. The rebuilt row says it in the table's own word, red after
// writes. Break: read a red row that writes followed as red.
func TestOF1h_ANamedEditAfterTheFailureLeavesTodaysRow(t *testing.T) {
	g, _, r := ofGate(t, 100, ofRun(ofOwn, store.ExecFailed), ofEdit("pkg/a.go"), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Green, OK, 3, true)
}

// TestOF1i_AnUnnamedWriteAfterTheFailureLeavesTodaysRow: the same with a call
// that may have written files and names none: it may have fixed what failed,
// and the table's red row holds the write in its count, not as red after
// writes. Break: drop the unnamed-write guard.
func TestOF1i_AnUnnamedWriteAfterTheFailureLeavesTodaysRow(t *testing.T) {
	g, _, r := ofGate(t, 100, ofRun(ofOwn, store.ExecFailed), ofUnnamed(), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Green, OK, 3, true)
}

// TestOF1j_AnUnnamedWriteAfterThePointIsNoWrite: the unnamed call came after
// the Stop point, so it is not one of the gate's writes at that point: own
// failed, a narrower run passed, and the row is red. Break: count an unnamed
// write past the point.
func TestOF1j_AnUnnamedWriteAfterThePointIsNoWrite(t *testing.T) {
	g, _, r := ofGate(t, 4, ofRun(ofOwn, store.ExecFailed), ofRun(ofNarrow, store.ExecOK), ofUnnamed())
	ofWant(t, g, r, Red, FailedExit, 1, false)
}

// TestOF1k_AnEditNoGateCountsLeavesItRed: a README edited between the failure
// and the narrower pass counts for no gate (VER11c), so the failed command is
// still the last word: red. Break: treat any named write as a reason to keep
// the green row.
func TestOF1k_AnEditNoGateCountsLeavesItRed(t *testing.T) {
	g, _, r := ofGate(t, 100, ofRun(ofOwn, store.ExecFailed), ofEdit("README.md"), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Red, FailedExit, 1, false)
}

// TestOF1l_AFailureInTheRunnersWordsReadsRed: the own run exited ok but its
// output says fail (summary_fail): the rebuilt row is red by output, the
// reason the table gives that run. Break: read only an exit as a failure.
func TestOF1l_AFailureInTheRunnersWordsReadsRed(t *testing.T) {
	g, _, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRunOut(ofOwn, store.ExecOK, "summary_fail"), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Red, FailedOutput, 2, false)
}

// TestOF1m_ARunTheTableReadsAboveRedLeavesTodaysRow: a failed own run that a
// row above red claims is no red: an empty run that exited failed (absent),
// and a run launched in the background (its launch record is ok, so the walk
// stops at its result before the table is asked). The rebuilt row is the
// table's, so neither turns the gate red; the narrower run's green stands.
// The third row is not one of them: a bare runner whose exit failed under its
// own pass line is a red the table does not question (exitIsRunners, ruling
// 104: the exit is the runner's, as with pytest -q printing its pass line and
// exiting 1), so the rebuilt row reads red and replaces the green. This row
// first expected green, as for an exit the record questions; the table gives
// red, and the rule takes the table's reading.
// Break: take the rebuilt row's state whatever it is (the empty run reads
// absent), or read the bare runner's exit as questioned (the third reads
// green).
func TestOF1m_ARunTheTableReadsAboveRedLeavesTodaysRow(t *testing.T) {
	bg := ofRun(ofOwn, store.ExecOK)
	bg.c.bg = true
	for _, tc := range []struct {
		name string
		own  ofStep
	}{
		{"an empty run that exited failed", ofRunOut(ofOwn, store.ExecFailed, "empty_run")},
		{"a run in the background", bg},
	} {
		g, _, r := ofGate(t, 100, ofEdit("pkg/a.go"), tc.own, ofRun(ofNarrow, store.ExecOK))
		if g.State != Green || g.Reason != OK || g.LastRun == nil || g.LastRun.Seq != declOf(r, 3).Seq {
			t.Errorf("%s: row %s %s with last run %+v, want green from the narrower run, call 3", tc.name, g.State, g.Reason, g.LastRun)
		}
	}
	g, _, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRunOut(ofOwn, store.ExecFailed, "summary_pass"), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Red, FailedExit, 2, false)
}

// TestOF1n_NoOwnRunIsNoCase: runs in other words alone, one and two of them,
// are green and never walked back to a run that is not there. Break: drop the
// guard that the walk found a run.
func TestOF1n_NoOwnRunIsNoCase(t *testing.T) {
	g, _, r := ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Green, OK, 2, true)
	g, _, r = ofGate(t, 100, ofEdit("pkg/a.go"), ofRun(ofNarrow, store.ExecOK), ofRun(ofOther, store.ExecOK))
	ofWant(t, g, r, Green, OK, 3, true)
}

// TestOF1p_AnUnnamedWriteBeforeTheFailureIsNoWriteAfterIt: a call that may
// have written files came before the failed run, so it could not have fixed
// what failed there: own failed, a narrower run passed, and the row is red.
// Break: count an unnamed write whatever its place, with none after the failed
// run.
func TestOF1p_AnUnnamedWriteBeforeTheFailureIsNoWriteAfterIt(t *testing.T) {
	g, _, r := ofGate(t, 100, ofUnnamed(), ofRun(ofOwn, store.ExecFailed), ofRun(ofNarrow, store.ExecOK))
	ofWant(t, g, r, Red, FailedExit, 2, false)
}

// TestOF1o_TheVerifyVersionIsThree: one stored record reads to other states
// under 3 than under 2, so a Stop stored at 2 is read as rebuilt, as after any
// bump. Break: leave Version at 2.
func TestOF1o_TheVerifyVersionIsThree(t *testing.T) {
	if Version != 3 {
		t.Errorf("Version %d, want 3: a gate whose own command failed began to read red beside a later pass in other words", Version)
	}
}

// TestPHP1_AFilteredRunIsPartOfTheGate: a run with --filter runs part of the
// tests, so its pass is marked as other words and does not clear a failure of
// the gate's own command, where a flag that changes only what is printed leaves
// the run the gate's own. For php artisan test, Pest and swift test. Break: list
// --filter among the flags that change no verdict (verdictFlags), or leave the
// runner off that list.
func TestPHP1_AFilteredRunIsPartOfTheGate(t *testing.T) {
	for _, tc := range []struct {
		argv            []string
		filter, printed string
	}{
		{[]string{"php", "artisan", "test"}, " --filter=adds", " --compact"},
		{[]string{"vendor/bin/pest"}, " --filter=adds", " --compact"},
		{[]string{"swift", "test"}, " --filter Alpha", " --quiet"},
	} {
		own := strings.Join(tc.argv, " ")
		t.Run(own, func(t *testing.T) {
			gate := &InferredGate{Argv: tc.argv}
			g, _, r := ofGateOf(t, gate, shape.RulesVersion, 100, ofEdit("pkg/a.go"), ofRun(own+tc.filter, store.ExecOK))
			ofWant(t, g, r, Green, OK, 2, true)
			g, _, r = ofGateOf(t, gate, shape.RulesVersion, 100, ofEdit("pkg/a.go"), ofRun(own, store.ExecFailed), ofRun(own+tc.filter, store.ExecOK))
			ofWant(t, g, r, Red, FailedExit, 2, false)
			g, _, r = ofGateOf(t, gate, shape.RulesVersion, 100, ofEdit("pkg/a.go"), ofRun(own, store.ExecFailed), ofRun(own+tc.printed, store.ExecOK))
			ofWant(t, g, r, Green, OK, 3, false)
		})
	}
}

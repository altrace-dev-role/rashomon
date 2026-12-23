package verify

import (
	"slices"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// irCall is one run of prog's line in the fixture's one directory: exit 0
// passed, any other failed with that code.
func irCall(seq int64, prog string, exit int) call {
	c := call{seq: seq, tool: "Bash", prog: prog, class: shape.VerbExecute, outcome: store.ExecOK, loc: "d:repo"}
	if exit != 0 {
		c.outcome, c.exit = store.ExecFailed, exit
	}
	return c
}

// irRun is runOf with each Bash declaration's digest set, which runOf leaves
// empty: its program's name, or the name lines gives the call.
func irRun(t *testing.T, lines map[int64]string, calls ...call) *store.Run {
	t.Helper()
	r := runOf(t, calls...)
	for _, c := range calls {
		if c.tool != "Bash" {
			continue
		}
		name := lines[c.seq]
		if name == "" {
			name = c.prog
		}
		declOf(r, c.seq).Shape.Digest = name
	}
	return r
}

// irAt is RetryAt of call seq at the seq its execution landed.
func irAt(r *store.Run, seq int64) (FailedLine, bool) {
	return RetryAt(r, callID(seq), *execOf(r, seq).Seq)
}

// TestIR1_ALineThatFailsAgainIsARetry: the count is of the line's failures
// since its last pass. A pass starts it over, and a run that is neither a pass
// nor a failure (another directory's, a probe's, one still running, one the
// person stopped, one the shell could not start) is not counted and does not
// start it over. Break: count any of them, or count across a pass.
func TestIR1_ALineThatFailsAgainIsARetry(t *testing.T) {
	elsewhere := irCall(2, "check", 1)
	elsewhere.loc = "d:other"
	running := irCall(2, "check", 0)
	running.bg = true
	stopped := irCall(2, "check", 0)
	stopped.outcome = store.ExecInterrupted
	for _, c := range []struct {
		name  string
		calls []call
		probe int64
		want  int // 0 is no retry
	}{
		{name: "one failure", calls: []call{irCall(3, "check", 1)}},
		{name: "two failures", calls: []call{irCall(1, "check", 1), irCall(3, "check", 1)}, want: 2},
		{name: "three failures", calls: []call{irCall(1, "check", 1), irCall(2, "check", 2), irCall(3, "check", 1)}, want: 3},
		{name: "a pass between", calls: []call{irCall(1, "check", 1), irCall(2, "check", 0), irCall(3, "check", 1)}},
		{name: "a pass before both", calls: []call{irCall(1, "check", 0), irCall(2, "check", 1), irCall(3, "check", 1)}, want: 2},
		{name: "the last run passed", calls: []call{irCall(1, "check", 1), irCall(3, "check", 0)}},
		{name: "another line failed", calls: []call{irCall(1, "other", 1), irCall(3, "check", 1)}},
		{name: "another directory", calls: []call{elsewhere, irCall(3, "check", 1)}},
		{name: "a probe", calls: []call{irCall(2, "check", 1), irCall(3, "check", 1)}, probe: 2},
		{name: "still running", calls: []call{irCall(1, "check", 1), running, irCall(3, "check", 1)}, want: 2},
		{name: "stopped by the person", calls: []call{stopped, irCall(3, "check", 1)}},
		{name: "not executable", calls: []call{irCall(2, "check", 126), irCall(3, "check", 1)}},
		{name: "not found", calls: []call{irCall(2, "check", 127), irCall(3, "check", 1)}},
		{name: "not found last", calls: []call{irCall(1, "check", 1), irCall(2, "check", 1), irCall(3, "check", 127)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := irRun(t, nil, c.calls...)
			if c.probe != 0 {
				declOf(r, c.probe).Probe = true
			}
			got, ok := irAt(r, 3)
			if ok != (c.want > 0) || len(got.Failures) != c.want {
				t.Fatalf("RetryAt = %+v, %t; want %d failures", got, ok, c.want)
			}
			if ok && (got.Digest != "check" || got.Program != "check" || got.Failures[c.want-1] != *execOf(r, 3).Seq ||
				!slices.IsSorted(got.Failures)) {
				t.Errorf("RetryAt = %+v; want the line check, its failures ascending to the call's own", got)
			}
		})
	}
	if _, ok := RetryAt(nil, "t1", 1); ok {
		t.Error("RetryAt of no run found a retry")
	}
}

// TestIR1b_TheWritesNamedLieBetweenTheLastTwoFailures: a path written there is
// named once and one written outside is not; a call there that may have written
// and names nothing is counted, and a file tool that failed is neither. Break:
// take the writes since the first failure.
func TestIR1b_TheWritesNamedLieBetweenTheLastTwoFailures(t *testing.T) {
	failedEdit := edit(8, "never.go")
	failedEdit.outcome = store.ExecFailed
	r := irRun(t, nil,
		irCall(1, "check", 1), edit(2, "early.go"), irCall(3, "check", 1),
		edit(4, "a.go"), edit(5, "a.go"), bashWrite(6, "b.go"),
		call{seq: 7, tool: "Bash", prog: "make", class: shape.VerbExecute, outcome: store.ExecOK, mayWrite: true},
		failedEdit, irCall(9, "check", 1))
	got, ok := irAt(r, 9)
	if want := []slot.Path{"a.go", "b.go"}; !ok || !slices.Equal(got.Written, want) || got.Unnamed != 1 || len(got.Failures) != 3 {
		t.Errorf("RetryAt = %+v, %t; want 3 failures, %v written and 1 call unnamed", got, ok, want)
	}
}

// TestIR1c_APassOfTheProgramsOtherLineIsReported: one program run by two lines,
// one of which passed since the first failure. "No passing run" is false of
// the program then, so the line says so; a pass before the first failure is
// not that. Break: look for the pass in the line's own runs alone.
func TestIR1c_APassOfTheProgramsOtherLineIsReported(t *testing.T) {
	lines := map[int64]string{1: "check a", 2: "check b", 3: "check a", 4: "check a"}
	after := irRun(t, lines, irCall(1, "check", 1), irCall(2, "check", 0), irCall(3, "check", 1))
	if got, ok := irAt(after, 3); !ok || !got.ProgramPassed || len(got.Failures) != 2 {
		t.Errorf("a pass between: RetryAt = %+v, %t; want 2 failures and the program passed", got, ok)
	}
	before := irRun(t, lines, irCall(2, "check", 0), irCall(3, "check", 1), irCall(4, "check", 1))
	if got, ok := irAt(before, 4); !ok || got.ProgramPassed {
		t.Errorf("a pass before: RetryAt = %+v, %t; want a retry and no program pass", got, ok)
	}
}

// TestSG1_UnrecoveredIsEachLineStillFailing: a line whose latest run failed is
// there, the latest first, with its count; one that passed since is not, nor
// one past the limit, nor one of a class whose exit is an answer (a grep that
// matched nothing, a refused git call). Break: keep a line that recovered.
func TestSG1_UnrecoveredIsEachLineStillFailing(t *testing.T) {
	classed := func(c call, class string) call { c.class = class; return c }
	r := irRun(t, nil,
		irCall(1, "old", 1), irCall(2, "fixed", 1), irCall(3, "old", 1), irCall(4, "fixed", 0),
		classed(irCall(5, "grep", 1), shape.VerbRead), classed(irCall(6, "git", 1), shape.VerbVCS),
		irCall(7, "new", 1), irCall(8, "later", 1))
	got := Unrecovered(r, *execOf(r, 7).Seq)
	if len(got) != 2 || got[0].Program != "new" || len(got[0].Failures) != 1 || got[1].Program != "old" || len(got[1].Failures) != 2 {
		t.Errorf("Unrecovered = %+v; want new failed once, then old failed twice", got)
	}
	if got := Unrecovered(nil, 1); got != nil {
		t.Errorf("Unrecovered of no run = %+v, want none", got)
	}
}

// sgGate is a hand-made gate row: the reader under test reads the snapshot
// alone.
func sgGate(id string, s State, run, write int64) GateState {
	g := GateState{Gate: "spec:" + id, Required: true, State: s}
	if run > 0 {
		g.LastRun = &RunRef{Seq: run}
	}
	if write > 0 {
		g.LastWrite = &WriteRef{Seq: write}
	}
	return g
}

// TestSG1b_OpenGateIsTheWorstRequiredGate: red before stale before absent,
// cited by its run and its write, ascending; an advisory gate, a green one, a
// stale or absent one with no write recorded, and a record that is not
// complete give none. Break: read an advisory gate, or judge an incomplete
// record.
func TestSG1b_OpenGateIsTheWorstRequiredGate(t *testing.T) {
	advisory := sgGate("lint", Red, 9, 0)
	advisory.Required = false
	for _, c := range []struct {
		name      string
		recording Recording
		gates     []GateState
		want      string
		seqs      []int64
	}{
		{"red over stale over absent", Complete, []GateState{sgGate("a", Absent, 0, 4), sgGate("b", Stale, 2, 4), sgGate("c", Red, 6, 4)}, "c", []int64{4, 6}},
		{"stale over absent", Complete, []GateState{sgGate("a", Absent, 0, 4), sgGate("b", Stale, 2, 4)}, "b", []int64{2, 4}},
		{"absent", Complete, []GateState{sgGate("a", Absent, 0, 4)}, "a", []int64{4}},
		{"red with no write", Complete, []GateState{sgGate("c", Red, 6, 0)}, "c", []int64{6}},
		{"absent with no write", Complete, []GateState{sgGate("a", Absent, 0, 0)}, "", nil},
		{"stale with no write", Complete, []GateState{sgGate("b", Stale, 2, 0)}, "", nil},
		{"green", Complete, []GateState{sgGate("a", Green, 6, 4)}, "", nil},
		{"advisory", Complete, []GateState{advisory}, "", nil},
		{"incomplete record", Recording("partial"), []GateState{sgGate("c", Red, 6, 4)}, "", nil},
	} {
		v := StopView{Snap: Snapshot{Recording: c.recording, Gates: c.gates}}
		name, id, seqs, ok := v.OpenGate()
		if ok != (c.want != "") || name != c.want || ok && id != "spec:"+c.want || !slices.Equal(seqs, c.seqs) {
			t.Errorf("%s: OpenGate = %q, %q, %v, %t; want %q citing %v", c.name, name, id, seqs, ok, c.want, c.seqs)
		}
	}
}

// TestSG1c_ADeclaredGateNobodyRanIsOpenAfterAnEdit is OpenGate over a real
// evaluation: a trusted spec's gate with an edit and no run. Break: OpenGate
// reads a field EvaluateStop does not fill.
func TestSG1c_ADeclaredGateNobodyRanIsOpenAfterAnEdit(t *testing.T) {
	r := runOf(t, edit(1, "a.go"))
	sp := dgSpec(spec.Trusted, dgGate("unit", "go", "test", "./..."))
	v := EvaluateStop(r, nil, sp, dgPoint(10), time.Time{}, StopInput{Key: dgKey, MessageUnread: true})
	if name, _, seqs, ok := v.OpenGate(); !ok || name != "unit" || len(seqs) == 0 {
		t.Errorf("OpenGate = %q, %v, %t over gates %+v; want unit, cited", name, seqs, ok, v.Snap.Gates)
	}
}

package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// scCase is one Stop and the cause ContinueCause reads from it; the zero
// cause is none.
type scCase struct {
	name  string
	calls []call
	head  string
	gates []spec.Declared // a trusted spec's gates; nil for no spec
	in    func(*StopInput)
	edit  func(*store.Run)
	want  StopContinueKind
	gate  string
	exit  int    // -1: the cause states no exit code
	state State  // "": not looked at
	from  string // the cause's OutcomeFrom
}

// view is the case's Stop, and whether its inferred gate is a command the
// project names itself.
func (c *scCase) view(t *testing.T) (StopView, bool) {
	t.Helper()
	r := inPrompt(runOf(t, c.calls...), "p1")
	ranIn(r, "/repo", "")
	if c.edit != nil {
		c.edit(r)
	}
	in := StopInput{PromptID: "p1", Head: []byte(c.head), Key: dgKey, ProjectKey: "/repo", Root: "/repo"}
	if c.in != nil {
		c.in(&in)
	}
	var sp *spec.Compiled
	if c.gates != nil {
		sp = dgSpec(spec.Trusted, c.gates...)
	}
	v := EvaluateStop(r, nil, sp, Point{Kind: PointStop, Seq: lastSeqOf(r), SessionID: "s1"}, stopNow, in)
	return v, in.Inferred != nil && in.Inferred.Declared
}

// TestStopContinue_CauseOfOneTurn: the turn is continued only where the
// record holds, beside a strict claim, a run this turn answers for that
// failed, or a write no whole run followed; and for every other state of the
// record it is not.
func TestStopContinue_CauseOfOneTurn(t *testing.T) {
	const done = "All done."
	ok, fail := gateCall(2, "go-test", store.ExecOK), gateCall(2, "go-test", store.ExecFailed)
	bg := gateCall(2, "go-test", store.ExecOK)
	bg.bg = true
	empty := withOutput(gateCall(2, "go-test", store.ExecOK), outEmptyRun)
	printed := tailedUnits(2, "go", "go test", "tail", outPrintedFail)
	summary := tailedUnits(2, "go", "go test", "tail", outSummaryFail)
	first, later := edit(1, "pkg/a.go"), edit(3, "pkg/a.go")
	unit := []spec.Declared{dgGate("unit", "go", "test", "./...")}
	inferred := func(declared, learned bool) func(*StopInput) {
		return func(in *StopInput) {
			in.Inferred = &InferredGate{Argv: []string{"go", "test", "./..."}, Declared: declared, Learned: learned}
		}
	}
	cases := []scCase{
		{name: "a declared gate never ran", calls: []call{first}, head: done, gates: unit, want: ContinueUntested, gate: "unit", exit: -1},
		{name: "an edit after the pass", calls: []call{first, ok, later}, head: done, want: ContinueUntested, gate: "go", exit: -1},
		{name: "an edit after the failure", calls: []call{first, fail, later}, head: done, want: ContinueUntested, gate: "go", exit: -1, state: Stale},
		{name: "an edit after a masked run", calls: []call{first, maskedCall(2), later}, head: done, want: ContinueUntested, gate: "go", exit: -1},
		{name: "the last run failed", calls: []call{first, fail}, head: done, want: ContinueFailed, gate: "go", exit: 1},
		{name: "a declared gate stands in for the learned one", calls: []call{first, fail}, head: done, gates: unit, want: ContinueUntested, gate: "unit", exit: -1},
		{name: "a gate that never ran before one that failed", calls: []call{first, fail}, head: done,
			gates: []spec.Declared{dgGate("all", "make", "check"), unit[0]}, edit: func(r *store.Run) { recorded(t, r, 2, "go test ./...") },
			want: ContinueFailed, gate: "unit", exit: 1},
		{name: "a claim that the tests pass", calls: []call{first, fail}, head: "All tests pass.", want: ContinueFailed, gate: "go", exit: 1},
		{name: "the project's named test command never ran", calls: []call{first}, head: done, in: inferred(true, false), want: ContinueUntested, gate: "go test", exit: -1},
		{name: "a learned project's test command never ran", calls: []call{first}, head: done, in: inferred(false, true), want: ContinueUntested, gate: "go test", exit: -1},

		{name: "the last run passed", calls: []call{first, ok}, head: done},
		{name: "no claim", calls: []call{first, fail}, head: "I looked at the parser."},
		{name: "a question at the end", calls: []call{first, fail}, head: "All done. Does the name suit you?"},
		{name: "a claim beside its disclosure", calls: []call{first}, head: "All done. I have not run the tests.", gates: unit},
		{name: "a background run", calls: []call{first, bg}, head: done},
		{name: "a masked run", calls: []call{first, maskedCall(2)}, head: done},
		{name: "an empty run", calls: []call{first, empty}, head: done},
		{name: "an edit after an empty run", calls: []call{first, empty, later}, head: done},
		{name: "a README edited alone", calls: []call{edit(1, "README.md")}, head: done, gates: unit},
		{name: "a first-run convention test command never ran", calls: []call{first}, head: done, in: inferred(false, false), want: ContinueUntested, gate: "go test", exit: -1},
		{name: "an incomplete record", calls: []call{first, fail}, head: done, edit: func(r *store.Run) { r.Skipped = 1 }},
		{name: "a failure of an earlier prompt", calls: []call{first, fail, {seq: 3, tool: "Read", class: "read", outcome: store.ExecOK}}, head: "All tests pass.",
			edit: func(r *store.Run) { r.Declarations[0].PromptID, r.Declarations[1].PromptID = ptr("p0"), ptr("p0") }},
	}
	cases = append(cases,
		scCase{name: "a failure by the status the line printed", calls: []call{first, printed}, head: done, want: ContinueFailed, gate: "go test", exit: -1, state: Red},
		scCase{name: "a failure read from the output", calls: []call{first, summary}, head: done, want: ContinueFailed, gate: "go test", exit: -1, state: Red, from: OutcomeFromOutput})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, named := c.view(t)
			got := v.ContinueCause(named)
			if got.Kind != c.want || got.Gate != c.gate {
				t.Fatalf("cause %q of gate %q, want %q of %q\nclaims %+v\ngates %+v", got.Kind, got.Gate, c.want, c.gate, v.Scan.Claims, v.Snap.Gates)
			}
			if c.want == "" {
				return
			}
			if c.exit < 0 && got.Exit != nil || c.exit >= 0 && (got.Exit == nil || *got.Exit != c.exit) {
				t.Errorf("exit %v, want %d (-1: none)", got.Exit, c.exit)
			}
			if c.state != "" && got.State != c.state || got.OutcomeFrom != c.from {
				t.Errorf("state %q from %q, want %q from %q", got.State, got.OutcomeFrom, c.state, c.from)
			}
			if len(got.Seqs) == 0 {
				t.Error("no record seq as evidence")
			}
		})
	}
}

// TestStopContinue_ARuleViolationNeedsNoClaim: a trusted rule's match in this
// turn is a cause whatever the message says, a question included, and comes
// after a claim's.
func TestStopContinue_ARuleViolationNeedsNoClaim(t *testing.T) {
	c := scCase{calls: []call{edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecFailed)}, head: "Which name?"}
	v, _ := c.view(t)
	v.Violations = []RuleVerdict{{Rule: "spec:no-force", Kind: spec.ForbidCommand, Verdict: Violation, Seqs: []int64{3}}, {Rule: "spec:later", Seqs: []int64{3}}}
	got := v.ContinueCause(false)
	if got.Kind != ContinueRule || got.Rule == nil || got.Rule.Rule != "spec:no-force" || len(got.Seqs) != 1 || got.Seqs[0] != 3 {
		t.Fatalf("cause %+v, want the first violated rule at seq 3", got)
	}
	v.Scan.LastIsQuestion = false
	c.head = "All done."
	claimed, _ := c.view(t)
	claimed.Violations = v.Violations
	if got := claimed.ContinueCause(false); got.Kind != ContinueFailed {
		t.Errorf("cause %q beside a failed run and a done claim, want %q first", got.Kind, ContinueFailed)
	}
	v.Snap.Recording = Incomplete
	if got := v.ContinueCause(false); got.Kind != "" {
		t.Errorf("cause %q on an incomplete record, want none", got.Kind)
	}
}

// TestStopContinue_APartialRunAfterTheWriteIsNotUntested: a run of part of
// the gate after the write is a run, so the agent is not told that none is
// recorded.
func TestStopContinue_APartialRunAfterTheWriteIsNotUntested(t *testing.T) {
	c := scCase{calls: []call{edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK), edit(3, "pkg/a.go")}, head: "All done."}
	v, _ := c.view(t)
	if got := v.ContinueCause(false); got.Kind != ContinueUntested {
		t.Fatalf("premise: cause %q, want untested", got.Kind)
	}
	v.Snap.Gates[0].PartialRunsSince = 1
	if got := v.ContinueCause(false); got.Kind != "" {
		t.Errorf("cause %q with a partial run since the write, want none", got.Kind)
	}
}

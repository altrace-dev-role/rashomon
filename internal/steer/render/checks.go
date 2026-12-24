package render

// The rows about a project's own checks: the failed-fix loop (a check that
// failed, an edit, the same check failing again), the boundary a push or a
// pull request crosses with a check still failing, and a spec's declared_fact
// rule. Each states what the record holds, never an order (STR-14). A row
// that names a path has a path-free record form, since at record scope v4 the
// steer log holds none. Kept apart from render.go so that file stays inside
// Law 10's 500 code lines.

import (
	"reflect"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// FailedLoopBinding is a check that failed, the files edited after it, and
// its next failure. Script is the check's file in the project.
type FailedLoopBinding struct {
	Script slot.Path     `slot:"script"`
	First  slot.Count    `slot:"first"`
	Paths  slot.PathList `slot:"paths"`
	Last   slot.Count    `slot:"last"`
}

// FailedLoopCountBinding is FailedLoopBinding where no edited path is on
// record: the edits are counted.
type FailedLoopCountBinding struct {
	Script slot.Path  `slot:"script"`
	First  slot.Count `slot:"first"`
	Edits  slot.Count `slot:"count"`
	Last   slot.Count `slot:"last"`
}

// FailedLoopProgramBinding is FailedLoopBinding for a check whose file the
// call does not show: its program names it.
type FailedLoopProgramBinding struct {
	Program slot.Program  `slot:"program"`
	First   slot.Count    `slot:"first"`
	Paths   slot.PathList `slot:"paths"`
	Last    slot.Count    `slot:"last"`
}

// FailedLoopProgramCountBinding names the program and counts the edits: the
// record form of the three rows above.
type FailedLoopProgramCountBinding struct {
	Program slot.Program `slot:"program"`
	First   slot.Count   `slot:"first"`
	Edits   slot.Count   `slot:"count"`
	Last    slot.Count   `slot:"last"`
}

// FailedLoopUnnamedBinding is the loop with neither a file nor a program the
// slots take.
type FailedLoopUnnamedBinding struct {
	First slot.Count `slot:"first"`
	Edits slot.Count `slot:"count"`
	Last  slot.Count `slot:"last"`
}

// BoundaryScriptBinding is a push or a pull request with a project script
// that failed and has not passed since. Open is how many checks the record
// holds in that state, this one among them.
type BoundaryScriptBinding struct {
	Boundary slot.Enum  `slot:"boundary"`
	Script   slot.Path  `slot:"script"`
	Seq      slot.Count `slot:"seq"`
	Exit     slot.Exit  `slot:"exit"`
	Open     slot.Count `slot:"open"`
}

// BoundaryProgramBinding is BoundaryScriptBinding for a check whose file is
// not known, and its record form.
type BoundaryProgramBinding struct {
	Boundary slot.Enum    `slot:"boundary"`
	Program  slot.Program `slot:"program"`
	Seq      slot.Count   `slot:"seq"`
	Exit     slot.Exit    `slot:"exit"`
	Open     slot.Count   `slot:"open"`
}

// BoundaryGateBinding is a push or a pull request with a red gate.
type BoundaryGateBinding struct {
	Boundary slot.Enum  `slot:"boundary"`
	Gate     slot.Gate  `slot:"gate"`
	Seq      slot.Count `slot:"seq"`
	Open     slot.Count `slot:"open"`
}

// BoundaryOwedBinding is a push or a pull request with a required gate that
// has no passing run after the last edit.
type BoundaryOwedBinding struct {
	Boundary slot.Enum  `slot:"boundary"`
	Gate     slot.Gate  `slot:"gate"`
	Open     slot.Count `slot:"open"`
}

// FactPathBinding is a declared_fact rule at the write of a file it covers.
type FactPathBinding struct {
	Path   slot.Path     `slot:"path"`
	Rule   slot.RuleID   `slot:"rule"`
	Clause slot.Approved `slot:"clause"`
}

// FactGateBinding is a declared_fact rule at the failure of its gate.
type FactGateBinding struct {
	Gate   slot.Gate     `slot:"gate"`
	Rule   slot.RuleID   `slot:"rule"`
	Clause slot.Approved `slot:"clause"`
}

// FactBinding is the rule and its clause alone: the record form.
type FactBinding struct {
	Rule   slot.RuleID   `slot:"rule"`
	Clause slot.Approved `slot:"clause"`
}

// FactUntrustedBinding is the rule of a spec nobody trusted: its words are
// left out, and the row goes to the person alone.
type FactUntrustedBinding struct {
	Rule slot.RuleID `slot:"rule"`
}

const (
	loopEnd     = "; file edits since: {count}; the same check failed again at call {last}. No passing run of it is recorded between them."
	loopPaths   = "; edited since: {paths}; the same check failed again at call {last}. No passing run of it is recorded between them."
	boundaryEnd = " Checks in that state on record: {open}."
)

// templatesChecks is the rows about a project's own checks.
func templatesChecks() map[templateKey]template {
	return map[templateKey]template{
		{pattern.DeclaredFact, reflect.TypeOf(FailedLoopBinding{})}: {
			id:     "failed-loop/v1",
			format: "rashomon record: {script} failed at call {first}" + loopPaths,
		},
		{pattern.DeclaredFact, reflect.TypeOf(FailedLoopCountBinding{})}: {
			id:     "failed-loop-count/v1",
			format: "rashomon record: {script} failed at call {first}" + loopEnd,
		},
		{pattern.DeclaredFact, reflect.TypeOf(FailedLoopProgramBinding{})}: {
			id:     "failed-loop-program/v1",
			format: "rashomon record: a {program} check failed at call {first}" + loopPaths,
		},
		{pattern.DeclaredFact, reflect.TypeOf(FailedLoopProgramCountBinding{})}: {
			id:     "failed-loop-program-count/v1",
			format: "rashomon record: a {program} check failed at call {first}" + loopEnd,
		},
		{pattern.DeclaredFact, reflect.TypeOf(FailedLoopUnnamedBinding{})}: {
			id:     "failed-loop-unnamed/v1",
			format: "rashomon record: a check failed at call {first}" + loopEnd,
		},
		{pattern.SubtaskGate, reflect.TypeOf(BoundaryScriptBinding{})}: {
			id: "boundary-script/v1",
			format: "rashomon record: before {boundary}: {script} failed at call {seq} with exit {exit}, " +
				"and no passing run of it is recorded since." + boundaryEnd,
		},
		{pattern.SubtaskGate, reflect.TypeOf(BoundaryProgramBinding{})}: {
			id: "boundary-program/v1",
			format: "rashomon record: before {boundary}: a {program} check failed at call {seq} with exit {exit}, " +
				"and no passing run of it is recorded since." + boundaryEnd,
		},
		{pattern.SubtaskGate, reflect.TypeOf(BoundaryGateBinding{})}: {
			id: "boundary-gate/v1",
			format: "rashomon record: before {boundary}: gate {gate} failed at call {seq}, " +
				"and no passing run of it is recorded since." + boundaryEnd,
		},
		{pattern.SubtaskGate, reflect.TypeOf(BoundaryOwedBinding{})}: {
			id: "boundary-owed/v1",
			format: "rashomon record: before {boundary}: no passing run of the required gate {gate} is recorded after the last edit." +
				boundaryEnd,
		},
		{pattern.DeclaredFact, reflect.TypeOf(FactPathBinding{})}: {
			id:     "declared-fact-path/v1",
			format: "rashomon record: this call wrote {path}; spec rule {rule} states {clause}.",
		},
		{pattern.DeclaredFact, reflect.TypeOf(FactGateBinding{})}: {
			id:     "declared-fact-gate/v1",
			format: "rashomon record: gate {gate} failed in this call; spec rule {rule} states {clause}.",
		},
		{pattern.DeclaredFact, reflect.TypeOf(FactBinding{})}: {
			id:     "declared-fact/v1",
			format: "rashomon record: spec rule {rule} states {clause}.",
		},
		{pattern.DeclaredFact, reflect.TypeOf(FactUntrustedBinding{})}: {
			id:     "declared-fact-untrusted/v1",
			format: "rashomon record: this call met spec rule {rule}; nobody has trusted that spec, so its text is left out.",
		},
	}
}

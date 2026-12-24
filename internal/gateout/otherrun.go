package gateout

import (
	"bytes"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// failNeedles are the byte strings one of which every failing summary line of
// every signed row holds: a call's raw output with none of them holds no
// failing summary, so the post hook decodes nothing of it. rror stands for
// error, Error and ctest's "Errors while running CTest", and Failed and Aborted
// are dotnet test's ("Failed!  - Failed: 1", "Test Run Aborted.").
// TestFR31_EveryFailingLineHoldsANeedle holds the rows to it.
var failNeedles = [...][]byte{[]byte("FAIL"), []byte("fail"), []byte("rror"), []byte("ERROR"), []byte("Killed"), []byte("cancelled"),
	[]byte("Failed"), []byte("Aborted")}

// MayHoldFailure reports raw, a call's output still encoded as JSON, as one
// that may hold a failing summary. It allocates nothing and is asked of every
// Bash call that names no runner and launches nothing (rules version 31). No
// needle needs an escape in JSON; a letter written as a \u escape hides one,
// which leaves a failure unread and never makes a pass.
func MayHoldFailure(raw []byte) bool {
	for _, needle := range failNeedles {
		if bytes.Contains(raw, needle) {
			return true
		}
	}
	return false
}

// OtherRun reports x, decl's execution, as a call that ran a test runner in
// words no list of ours reads (env CI=1 go test, docker exec, a git hook):
// neither a gate's run nor a wrapper's as it ran, whose output the post hook
// kept because it holds a runner's failing summary. The hook keeps no other
// read of such a call (rules version 31), so the kept output is the record's
// trace of it, as a python launch's is (WrapperLaunch). It stands beside
// WrapperLaunch and does not widen it: such a line has no launch, and an
// execution before shape.AnyWordsRulesVersion keeps its reading.
//
// runner and masked are the line's runner digest and masked status as it ran.
func OtherRun(decl *store.Declaration, x *store.Execution, runner, masked *string) bool {
	return decl.ToolName == "Bash" && x.RulesVersion >= shape.AnyWordsRulesVersion &&
		x.GateOutput != nil && x.GateOutput.Kind == "summary_fail" && Runner(x.GateOutput.Parser) &&
		!shape.GateRun(runner, masked, decl.Shape.VerbClass) &&
		!shape.WrapperRun(decl.ToolName, WrapperLaunch(decl, x.GateOutput), runner, masked, decl.Shape.VerbClass)
}

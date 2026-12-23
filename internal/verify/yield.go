package verify

import "github.com/altrace-dev-role/rashomon/internal/gateout"

// exitNotFound is a shell's exit for a program it did not find.
const exitNotFound = 127

// yieldInferred takes the requirement off an inferred delegate gate (make
// test, npm test) nobody has made run, where the project's own runner passed
// after the last edit (card D7). A Makefile's test target is a guess at what
// the project owes: where make is not installed, or the agent runs go test
// itself, holding the turn on it says "not run" over the very tests it would
// have run. The runner's row takes the requirement, so the turn is judged by
// what ran and not by nothing.
//
// It yields only where nothing says the target works: no run of it at the
// point, or a last run whose program was not found (127), with no pass in the
// session and no run of it in the index. A target that ran and failed stays
// owed whatever passed beside it, since it may check more than the runner
// does, and so does one in any state but absent or red (a run in the
// background, an unread one, a failing test elsewhere that is a doubt of it).
// A declared gate is the project's word, never a guess, and never yields.
func yieldInferred(gates []GateState, dgs []declaredGate, idx *ProjectIndex) {
	var gate *declaredGate
	for i := range dgs {
		if dgs[i].id == InferredGateID && dgs[i].delegate {
			gate = &dgs[i]
		}
	}
	if gate == nil || idx != nil && gate.ranBefore(idx) {
		return
	}
	for i := range gates {
		if g := &gates[i]; g.Gate == InferredGateID && g.neverRan() {
			if native := nativeGreen(gates, g.root); native != nil {
				g.Required, native.Required = false, true
				if g.State == Red {
					// A failed row is read whether it is owed or not (role), and
					// a program nobody found ran no test to fail.
					g.State, g.Reason = Absent, EmptyRun
				}
			}
			return
		}
	}
}

// ranBefore reports whether idx holds a run of the gate's own command from an
// earlier session.
func (g *declaredGate) ranBefore(idx *ProjectIndex) bool {
	for i := range idx.Entries {
		if g.owns(idx.Entries[i].Family) {
			return true
		}
	}
	return false
}

// neverRan reports a row no run of which got as far as its command.
func (g *GateState) neverRan() bool {
	switch {
	case g.LastGreen != nil:
		return false
	case g.LastRun == nil:
		return g.State == Absent
	}
	return g.State == Red && g.LastRun.ExitCode != nil && *g.LastRun.ExitCode == exitNotFound
}

// nativeGreen is the first learned test row at root whose runner is no
// delegate and which is green, so passed after every edit it covers; nil for
// none.
func nativeGreen(gates []GateState, root string) *GateState {
	for i := range gates {
		g := &gates[i]
		if g.Source == sourceLearned && g.Kind == kindTest && g.State == Green && g.root == root && g.LastRun != nil &&
			gateout.Runner(gateout.ProgramFor("", g.LastRun.RunnerName.String())) {
			return g
		}
	}
	return nil
}

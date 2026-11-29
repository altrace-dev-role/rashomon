package main

import (
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/gateinfer"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// inferredGate is the Stop's inferred test gate (card GATE-INFER1, W3'):
// the command gateinfer reads from the project at root while sp declares
// no test gate at any trust, as the brief's tests line reads it (a spec
// wins); Learned when idx holds a test family, which drops the line's label
// and never ends the gate, since a learned family that did not run is never
// a row (gates.go). A command read from the names of the project's files by
// a registered language's rule (card PYGATE1) is Pending, which the caller
// clears where the project's passed file names a pass (clearPassed). nil
// for none, or with no root.
func inferredGate(root string, sp *spec.Compiled, idx *verify.ProjectIndex) *verify.InferredGate {
	if root == "" || sp != nil && slices.ContainsFunc(sp.Gates, func(d spec.Declared) bool { return d.Gate.Kind == "test" }) {
		return nil
	}
	in, ok := gateinfer.Infer(root, index.Wire().TestNames()...)
	if !ok {
		return nil
	}
	g := &verify.InferredGate{Argv: in.Argv, Dir: in.Dir, Pending: in.FromNames, From: in.From, Declared: in.Declared}
	if idx != nil {
		g.Learned = slices.ContainsFunc(idx.Entries, func(e verify.IndexEntry) bool { return e.Kind == "test" })
	}
	return g
}

// replayInferred is inferredGate for a replayed Stop (laststop.go), from
// the project's files as they are now. With required, the replayed
// checkpoint's gates: where that Stop judged the inferred gate it is not
// pending, since that Stop judged it; where it judged none it is kept only
// while pending, and Replayed. A pending gate whose row did not join leaves
// no gate in the checkpoint, and its line (row 7, or the line marked
// required after a pass) is that Stop's, so the replay derives it again
// (card HANDOVER1); a Replayed row never joins. The limit: a checkpoint
// that judged none because none was read then replays a pending gate read
// now, which gives at most those lines. With none, there being no
// checkpoint, by the Stop's rule.
func replayInferred(root string, sp *spec.Compiled, idx *verify.ProjectIndex, required map[string]bool) *verify.InferredGate {
	g := inferredGate(root, sp, idx)
	if g == nil || required == nil {
		return g
	}
	if _, ok := required[verify.InferredGateID]; ok {
		g.Pending = false
		return g
	}
	if !g.Pending {
		return nil
	}
	g.Replayed = true
	return g
}

// clearPassed makes g, a pending gate, required where the passed file of
// the project key under storeRoot names a pass (card PYGATE1): from the
// Stop after the first pass on, the command is the inferred gate. A file
// that cannot be read, or no store root or key, leaves it pending.
func clearPassed(g *verify.InferredGate, storeRoot, key string) {
	if g != nil && g.Pending && storeRoot != "" && key != "" && verify.HasPassed(verify.PassedPath(storeRoot, key)) {
		g.Pending = false
	}
}

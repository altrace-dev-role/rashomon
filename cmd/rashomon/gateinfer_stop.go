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
	return inferredGateFrom(root, sp, idx, nil)
}

// manifestRead is one read of a project's test command from its own files
// (gateinfer.Infer) and the root it was made at. A prompt's note makes it
// (inferredName) and the Stop view of the same call is handed it (stopView),
// so a call that speaks both reads the manifests once. It is an argument, in
// memory for the one call: nothing keeps it and nothing writes it. The gates
// built from one read share its Argv, which nothing writes. The zero value
// is no read.
type manifestRead struct {
	root string
	in   gateinfer.Inferred
	ok   bool
}

// inferredGateFrom is inferredGate over read: where read was made at root the
// gate is built from it and no file is read; otherwise the files are read
// and, with a read to fill, the read is left there for the next caller. The
// spec's word and idx are this caller's own either way, so a spec's test gate
// still wins over a read handed in, and Learned is never taken from an
// earlier gate. A nil read is inferredGate.
func inferredGateFrom(root string, sp *spec.Compiled, idx *verify.ProjectIndex, read *manifestRead) *verify.InferredGate {
	if root == "" || sp != nil && slices.ContainsFunc(sp.Gates, func(d spec.Declared) bool { return d.Gate.Kind == "test" }) {
		return nil
	}
	var in gateinfer.Inferred
	var ok bool
	if read != nil && read.root == root {
		in, ok = read.in, read.ok
	} else {
		in, ok = gateinfer.Infer(root, index.Wire().TestNames()...)
		if read != nil {
			*read = manifestRead{root: root, in: in, ok: ok}
		}
	}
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
// checkpoint, by the Stop's rule. named reports a gate read from the names
// of the project's files (Pending as inferredGate set it, before the
// checkpoint's word clears it), which the ledger's line reads (F-614-3 (b)).
func replayInferred(root string, sp *spec.Compiled, idx *verify.ProjectIndex, required map[string]bool) (g *verify.InferredGate, named bool) {
	g = inferredGate(root, sp, idx)
	if g == nil || required == nil {
		return g, g != nil && g.Pending
	}
	named = g.Pending
	if _, ok := required[verify.InferredGateID]; ok {
		g.Pending = false
		return g, named
	}
	if !g.Pending {
		return nil, false
	}
	g.Replayed = true
	return g, named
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

// clearBeside makes g, a pending gate, required where idx requires at nowMS
// a test family that is the command's own (verify.RequiredBeside, the read
// the brief's "required" comes from, card ROW7-A): the Stop then judges it
// as any required inferred gate, so row 7, the line marked required after a
// pass and the brief read one bit. Its first pass still writes the passed
// file (joinedPass). No gate, no argv or no key leaves it pending, and so
// does a nil idx, which requires nothing.
func clearBeside(g *verify.InferredGate, key []byte, root string, idx *verify.ProjectIndex, nowMS int64) {
	if g == nil || !g.Pending {
		return
	}
	if b, ok := verify.RequiredBeside(g, key, root, idx, nowMS); ok && b.Own {
		g.Pending = false
	}
}

// joinedPass reports whether snap's inferred gate row holds a pass at or
// before the point in the gate's own words (GateState.OwnPass): for a gate
// clearBeside made required, the pass that writes the passed file, as
// StopView.FirstPass is for a pending one (card ROW7-A). A pass with other
// arguments writes none (F-614-3 (b)). The row is the one evaluate's
// pendingRow builds, since a declared gate's row is built from the gate,
// the candidates and the writes alone. False with no such row.
func joinedPass(snap *verify.Snapshot) bool {
	for i := range snap.Gates {
		if snap.Gates[i].Gate == verify.InferredGateID {
			return snap.Gates[i].OwnPass()
		}
	}
	return false
}

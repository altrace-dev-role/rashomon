package verify

import (
	"cmp"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The unnamed write's platform row (PF-PL11). A package's row is made from
// the path of a write, so a shell write whose path the record does not hold
// made none, and a ledger with no row read as if no package had changed. Where
// the session has a platform read to speak of, such a write owes one unknown
// row of its own: which package it changed is not known.

// evaluateStopPlatform adds the platform rows to v: Go's over in.Platform's
// read of the written files, the one for a write with no path, and Python's
// before them. The unnamed row is added while v.Platform holds Go's families
// alone, so a Python unit never calls for one, and it comes after every row
// with a family, since those pair with v.Platform.Families in order.
func evaluateStopPlatform(v *StopView, snap Snapshot, c *classified, run *store.Run, in StopInput, at int64) {
	if written := platformPaths(in.Platform, snap.ProjectRoot, c.writes, at); len(written) > 0 {
		v.Platform = in.Platform(snap.ProjectRoot, written)
		v.Obligations = append(v.Obligations, platformObligations(snap, c, run, in.Key, v.Platform)...)
	}
	if in.Platform != nil && hasUnnamedPlatformWrite(run, c, snap.ProjectRoot, at) {
		appendUnnamedPlatformRow(v, snap, c)
	}
	if written := pyPlatformPaths(in.PyPlatform, snap.ProjectRoot, c.writes, at); len(written) > 0 {
		pyPlatform(v, snap, c, run, in.Key, in.PyPlatform(snap.ProjectRoot, written))
	}
}

// hasUnnamedPlatformWrite reports a write at or before at that names no path
// and may be in root: a write classify recorded with no path (blind) that is
// not an opaque script, a call whose written paths were withheld, or a stage
// past a runner that may write an unnamed path (AfterRun.Unnamed or paths past
// WrittenPaths). A call or after-run stage taken to write for its program
// alone (opaque, AfterRun.Unread alone) owes no row, or every script and
// chained check a session ran would.
func hasUnnamedPlatformWrite(run *store.Run, c *classified, root string, at int64) bool {
	if len(c.unnamed) == 0 {
		return false
	}
	for i := range c.writes {
		if w := &c.writes[i]; w.Path == nil && w.Seq <= at && (w.decl == nil || !opaque(w.decl)) && coversCall(root, w.decl) {
			return true
		}
	}
	calls, window := map[int64]*store.Declaration{}, map[int64]bool{}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		calls[d.Seq], window[d.Seq] = d, true
	}
	owner := withCalls(run, window, at)
	for _, seq := range c.unnamed {
		if d := calls[callOf(seq, owner)]; seq <= at && d != nil && coversCall(root, d) {
			ar := d.Shape.AfterRun
			partlyNamed := d.ToolName == "Bash" && !d.Shape.MayWrite && len(d.WrittenPaths) > 0 &&
				d.WrittenPathsComplete != nil && !*d.WrittenPathsComplete && !opaque(d)
			if d.WrittenPathsWithheld != nil || partlyNamed || (ar != nil && (ar.Unnamed || ar.Paths > len(d.WrittenPaths))) {
				return true
			}
		}
	}
	return false
}

// appendUnnamedPlatformRow adds the one row to a Go project's ledger: where
// the read gave a family, or read, or could not read, a log, or where a go
// test gate is required (goTestGate). In any other project it adds none, so a
// shell write there owes no platform row. A read not made, for want of a
// written Go file, has the empty log state and says as little as LogNone.
func appendUnnamedPlatformRow(v *StopView, snap Snapshot, c *classified) {
	if len(v.Platform.Families) == 0 && cmp.Or(v.Platform.Log, LogNone) == LogNone && !goTestGate(c) {
		return
	}
	v.Obligations = append(v.Obligations, platformRow(pointScope(snap), PlatformUnnamed, ObligationUnknown))
}

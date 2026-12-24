package verify

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// gateConfigEdited adds a gate_config_edited entry to out for each write in
// (from, at] whose path isGateConfig names, with the write's seq and path. As
// store_touched does, it counts a write whatever its outcome and never
// resolves. Where the record withholds a call's paths (record scope v4) there
// is no path to read and so no entry: an under-claim.
func gateConfigEdited(out *Integrity, writes []write, from, at int64) {
	for _, w := range writes {
		if w.Path != nil && w.Seq > from && w.Seq <= at && isGateConfig(*w.Path) {
			out.Unresolved = append(out.Unresolved, IntegrityEntry{Check: GateConfigEdited, Seq: w.Seq, Path: *w.Path})
		}
	}
}

// gateWeakened adds a gate_weakened entry to out for each id a call declared
// in (from, at] carries on the gate_weakened basis (shape.WeakenedGate, which
// the post hook records), with the id as Marker and the declaration's seq. The
// marks are those of the execution classify picks for the call, so a call
// recorded twice is one entry. It reads no path, so it speaks at every record
// scope, and it never resolves: the check that was skipped did not run.
func gateWeakened(out *Integrity, run *store.Run, picked map[string]*store.Execution, from, at int64) {
	if run == nil {
		return
	}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if d.Seq <= from || d.Seq > at {
			continue
		}
		e := picked[d.ToolUseID]
		if e == nil || e.EditMarks == nil || e.EditMarks.Basis != shape.GateWeakenedBasis {
			continue
		}
		for id := range e.EditMarks.Added {
			out.Unresolved = append(out.Unresolved, IntegrityEntry{Check: GateWeakened, Marker: id, Seq: d.Seq})
		}
	}
}

// The files that configure a gate, lower case: whole basenames, and basename
// prefixes for the ones whose extension varies.
var (
	gateConfigBasenames = []string{".gitlab-ci.yml", "pytest.ini", "tox.ini", ".golangci.yml", ".golangci.yaml",
		"ruff.toml", ".ruff.toml", "mypy.ini", ".pre-commit-config.yaml"}
	gateConfigPrefixes = []string{"noxfile.", "jest.config.", "vitest.config.", "phpunit.xml", ".mocharc"}
)

// isGateConfig reports whether p is a file that says what a gate checks: a CI
// definition or a check runner's own configuration. The CI files are matched
// with their directory, at the root or below any directory, and the rest by
// basename. A manifest that holds a runner's settings among others (a
// package's or a project's) is not one: most of its edits touch no gate.
func isGateConfig(p string) bool {
	n := normalise(p)
	switch {
	case inSet(n.base, gateConfigBasenames), hasAnyPrefix(n.base, gateConfigPrefixes):
		return true
	case n.ext == ".yml" || n.ext == ".yaml":
		return underDir(n.dir, ".github/workflows/") || n.base == "config.yml" && underDir(n.dir, ".circleci/")
	}
	return false
}

// underDir reports whether dir, a path's directory part, is want or ends in it
// at an element's start.
func underDir(dir, want string) bool {
	rest, ok := strings.CutSuffix(dir, want)
	return ok && (rest == "" || strings.HasSuffix(rest, "/"))
}

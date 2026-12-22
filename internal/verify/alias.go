package verify

import (
	"math"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// A family learned before shape.VerdictFlagsRulesVersion is keyed by its
// runner as written, `pytest -q` at a location. From that version the
// execution digests the same line as `pytest`, a key the index has not seen,
// so a family the project already requires would read as new. The
// declaration's runner digest is its group's first run with every word kept,
// as every version wrote it (shape.DeriveDeclared), and that key, where it
// differs from the run's own, is the run's alias: evaluate requires a row
// whose alias the index requires, and Observe starts a new family's entry
// from its aliases' entries (ProjectIndex.Observe). Nothing is stored for it:
// the alias is read from the run's own records.

// writtenRunner is d's runner digest as its line was written: the one
// report.MaskingAsRan kept in run.WrittenRunner where it put the execution's
// over it, else the declaration's own. nil where the declaration has no
// runner digest, a line another hook rewrote among them; such a line has no
// alias, as its words as written keyed no family before either.
func writtenRunner(run *store.Run, d *store.Declaration) *string {
	if w, ok := run.WrittenRunner[d.ToolUseID]; ok {
		return w
	}
	return d.Shape.RunnerDigest
}

// aliasRequired is evaluate's read of a row its own family does not require:
// it is required where one of its aliases is (aliasesOf), the family the
// index learned before shape.VerdictFlagsRulesVersion under the runner as
// written. The aliases are read once, and only where such a row is.
type aliasRequired struct {
	aliases map[string][]string
	read    bool
}

// of reports whether idx requires, at nowMS, one of family's aliases among
// run's runs at or before at, reading those aliases on its first call.
func (r *aliasRequired) of(family string, idx *ProjectIndex, nowMS int64, run *store.Run, runs []gateRun, at int64) bool {
	if !r.read {
		r.aliases, r.read = aliasesOf(run, runs, at), true
	}
	for _, a := range r.aliases[family] {
		if idx.Required(a, nowMS) {
			return true
		}
	}
	return false
}

// aliasesOfAll is aliasesOf over every run, past any point: the Stop's
// Observe reads it, since every run of the session is observed. A call that
// names no package, so the Stop's line can go whole and leave every import
// of stop.go in use.
func aliasesOfAll(run *store.Run, runs []gateRun) map[string][]string {
	return aliasesOf(run, runs, math.MaxInt64)
}

// aliasesOf maps the family of each run of runs at or before at (by where it
// landed, as gateStates cuts them) to its aliases: the runner digest its
// declaration had as written (writtenRunner), at the run's own location,
// where that differs from the run's own runner digest. A run with no family
// has none: no runner, or no location, as a rewritten line has. The aliases
// of a family are listed once each, in the order of runs, unsorted; a reader
// of more than one takes what does not depend on their order. Only the runs
// with a family are keyed, by their declaration's seq, so the declarations
// are read once with no map of them all.
func aliasesOf(run *store.Run, runs []gateRun, at int64) map[string][]string {
	var (
		picked  []int
		written map[int64]*string
	)
	for i, r := range runs {
		if _, ok := r.family(); !ok {
			continue
		}
		if s, _ := landed(r); s > at {
			continue
		}
		if written == nil {
			written = make(map[int64]*string)
		}
		picked, written[r.Seq] = append(picked, i), nil
	}
	if len(picked) == 0 {
		return nil
	}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if _, ok := written[d.Seq]; ok {
			written[d.Seq] = writtenRunner(run, d)
		}
	}
	var out map[string][]string
	for _, i := range picked {
		r := runs[i]
		k, _ := r.family()
		w := written[r.Seq]
		if w == nil || *w == k.runner {
			continue
		}
		family, alias := k.runner+"@"+k.location, *w+"@"+r.Location
		if slices.Contains(out[family], alias) {
			continue
		}
		if out == nil {
			out = make(map[string][]string)
		}
		out[family] = append(out[family], alias)
	}
	return out
}

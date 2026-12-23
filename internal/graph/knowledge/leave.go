package knowledge

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// Leave is what a row that says to leave paths unchanged says to leave, as
// spec.MatchPath patterns on a path relative to the repository's root.
// Patterns are the ones a write under is a write against the row: each
// paths_untouched predicate's own pattern, and each file the row applies
// to. Units are the directory of each unit the row applies to: which files
// under it the unit holds is the index's to say (its containing edges),
// so a write under one is not known to be against the row, nor known not
// to be.
type Leave struct {
	Patterns []string
	Units    []string
}

// LeaveUnchanged is whether r says to leave paths unchanged, and what it
// says to leave: true when a predicate of r is paths_untouched
// (spec.PredicatePathsUntouched), the one field of a row that says which
// way following it goes. The row's words are never read for it (Rules:
// there is no prose parsing), so a row that says so in prose alone is false
// here. What it leaves is what the engine raises a decision_contradicted
// for (engine.pathsTouched): the predicate's pattern, and the files and
// units the row applies to in the repository rid; another repository's
// target, and one that is no file and no unit, give nothing. The row's
// status, tier and kind are not asked: they say whether a check compiles
// from the row (Rules), not what the row says.
func LeaveUnchanged(r Row, rid string) (Leave, bool) {
	var l Leave
	says := false
	for _, p := range r.Predicates {
		if p.Kind != spec.PredicatePathsUntouched {
			continue
		}
		says = true
		if p.Arg != "" {
			l.Patterns = append(l.Patterns, p.Arg)
		}
	}
	if !says {
		return Leave{}, false
	}
	for _, t := range r.AppliesTo {
		trid, local, ok := graph.SplitGlobal(graph.ID(t))
		if !ok || trid != rid {
			continue
		}
		if rel, ok := strings.CutPrefix(string(local), "file:"); ok {
			l.Patterns = append(l.Patterns, "/"+rel)
		} else if u, ok := strings.CutPrefix(string(local), "unit:"); ok {
			l.Units = append(l.Units, unitDir(u))
		}
	}
	return l, true
}

// unitDir is the pattern of everything under a unit's directory, from the
// unit's id past "unit:" (graph.UnitID: its language, then its path): the
// path anchored at the root, and for the unit at the root itself ("."),
// the pattern every path matches.
func unitDir(u string) string {
	_, dir, _ := strings.Cut(u, ":")
	if dir == "" || dir == "." {
		return "*"
	}
	return "/" + dir
}

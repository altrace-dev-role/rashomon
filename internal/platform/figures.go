package platform

import (
	"context"

	"github.com/altrace-dev-role/rashomon/internal/figure"
)

// PL7: the figures of a name. Symbols gives a name its direct PROVEN callers;
// Figures gives it fan-in, fan-out and a bounded reverse reach, each as the
// two counts of a figure.Figure.

// Bound limits a reach walk: Depth is how many calls away from the symbol it
// follows, and Nodes how many distinct callers it finds before it stops.
type Bound struct {
	Depth int
	Nodes int
}

// DefaultBound is the bound a read takes where none is asked. Its two numbers
// are placeholders until one measurement on this repository's own log sets
// them.
var DefaultBound = Bound{Depth: 3, Nodes: 200}

// NameFigures is what the log states of one name a request named: the
// symbol's spelling after its package, the directory of the package that
// declares it, and three figures. FanIn counts the symbol's callers, FanOut
// the symbols it calls, and Reach the callers found by following the callers
// of callers within the Bound, each reached once.
type NameFigures struct {
	Name   string
	Dir    string
	FanIn  figure.Figure
	FanOut figure.Figure
	Reach  figure.Figure
}

// Figures is what the log at root states of the first maxNames of names, in
// their order, by the reads Symbols makes: only the pair the walk file
// vouches for, a name matched after its package, one entry for each package
// that declares a name declared in one or two (past two, which one the
// request meant is a guess), and nil for any error, a done ctx included.
//
// Each figure has two counts, and the tier is the axis. Proven counts the
// distinct neighbours joined by a PROVEN calls fact. Inclusive counts those and
// the neighbours any calls or may-call fact of tier PROVEN or ALGORITHMIC
// names, so a neighbour of both kinds counts once. A model-proposed fact is in
// neither count. On every log pgraph writes (calls facts only from its
// extractor, PROVEN; may-call facts only from its hierarchy analysis,
// ALGORITHMIC) this is the reading of the frozen oracle
// (test/live/autosteer/t1c/judge/oracle.py, blast).
//
// A figure is known only where the digests vouch for every package its answer
// rests on, as Symbols requires: for FanIn the packages of the callers, for
// FanOut the package of the symbol, for Reach the packages of every caller
// found. A caller that is a package's own initialiser ("pkg:") rests on that
// package. A reading that rests on a package edited since the sync is the
// zero figure, unknown and never a 0. Reach follows callers breadth first and
// sets Truncated where it stopped on bound with a caller left to visit.
func Figures(ctx context.Context, root string, names []string, bound Bound) []NameFigures {
	// The red commit's stub: one figure that no test row expects, for every
	// name asked, so each row fails on its own assertion.
	wrong := figure.Figure{Proven: 1, Inclusive: 1, ProvenKnown: true, InclusiveKnown: true, Truncated: true}
	out := make([]NameFigures, 0, len(names))
	for _, name := range names {
		out = append(out, NameFigures{Name: name, FanIn: wrong, FanOut: wrong, Reach: wrong})
	}
	return out
}

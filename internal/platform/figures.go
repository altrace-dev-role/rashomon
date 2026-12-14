package platform

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/figure"
)

// PL7: the figures of a name. Symbols gives a name its direct PROVEN callers;
// Figures gives it fan-in, fan-out and a bounded reverse reach, each as the
// two counts of a figure.Figure.

// Bound limits a reach walk: Depth is how many calls away from the symbol it
// follows, and Nodes how many distinct callers it finds before it stops. A
// zero Bound follows no caller.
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
// rests on, as Symbols requires: for FanIn the symbol's package and the
// callers' packages, for FanOut the package of the symbol, for Reach the
// packages of every caller found. A caller that is a package's own
// initialiser ("pkg:") rests on that package. A reading that rests on a
// package edited since the sync is the zero figure, unknown and never a 0.
// Reach follows callers breadth first and sets Truncated where it stopped on
// bound with a caller left to visit.
func Figures(ctx context.Context, root string, names []string, bound Bound) []NameFigures {
	if root == "" || len(names) == 0 {
		return nil
	}
	names = names[:min(len(names), maxNames)]
	vouched, err := readVouch(root)
	if err != nil || !vouched.on {
		return nil
	}
	hook := recordHook
	// No keep: it sees a record's subject and object and never its predicate,
	// and a reach needs the callers of callers, so the whole live set is held.
	live, err := inWorker(ctx, func() (map[fact]struct{}, error) {
		return readLog(ctx, LogPath(root), MaxLogBytes, vouched.log, hook, nil)
	})
	if err != nil {
		return nil
	}
	dg, err := readDigests(digestsPath(root))
	if err != nil || dg.sum != vouched.digests {
		return nil
	}
	decls := map[string][]string{}
	proven, possible := newCallEdges(), newCallEdges()
	for stated := range live {
		switch {
		case stated.tier == tierProposed:
			// A model-proposed fact is in no figure.
		case stated.predicate == predMayCall || (stated.predicate == predCalls && stated.tier == tierAlgorithmic):
			possible.add(stated.subject, stated.object)
		case stated.tier != tierProven:
		case stated.predicate == predDeclares:
			for _, name := range names {
				if named([]byte(stated.object), name) && !slices.Contains(decls[name], stated.object) {
					decls[name] = append(decls[name], stated.object)
				}
			}
		case stated.predicate == predCalls:
			proven.add(stated.subject, stated.object)
		}
	}
	fr := freshness{root: root, dg: dg, known: map[string]bool{}}
	var out []NameFigures
	for _, name := range names {
		ids := decls[name]
		if len(ids) == 0 || len(ids) > maxDecls {
			continue
		}
		var given []NameFigures
		for _, id := range ids {
			pkg := packageIn(dg, id)
			if pkg == "" {
				continue
			}
			own := fr.fresh(pkg)
			result := NameFigures{Name: symbolName(id, pkg), Dir: path.Dir(dg.byPkg[pkg][0])}

			provenIn := neighbours(id, proven.callers)
			inclusiveIn := neighbours(id, proven.callers, possible.callers)
			result.FanIn = figureOf(provenIn, inclusiveIn, own && fr.idsFresh(inclusiveIn), false)

			provenOut := neighbours(id, proven.callees)
			inclusiveOut := neighbours(id, proven.callees, possible.callees)
			result.FanOut = figureOf(provenOut, inclusiveOut, own, false)

			provenReach, provenCut := reach(id, bound, proven.callers)
			inclusiveReach, inclusiveCut := reach(id, bound, proven.callers, possible.callers)
			result.Reach = figureOf(provenReach, inclusiveReach,
				own && fr.idsFresh(slices.Concat(provenReach, inclusiveReach)), provenCut || inclusiveCut)

			given = append(given, result)
		}
		slices.SortFunc(given, func(first, second NameFigures) int { return strings.Compare(first.Dir, second.Dir) })
		out = append(out, given...)
	}
	return out
}

// adjacency maps a symbol's id to the ids joined to it by one kind of edge.
type adjacency map[string]map[string]bool

func (adj adjacency) add(from, to string) {
	if adj[from] == nil {
		adj[from] = map[string]bool{}
	}
	adj[from][to] = true
}

// callEdges are the calls one kind of fact states: callers maps a callee to
// the symbols that call it, and callees maps a caller to the symbols it calls.
type callEdges struct {
	callers, callees adjacency
}

func newCallEdges() callEdges {
	return callEdges{callers: adjacency{}, callees: adjacency{}}
}

func (edges callEdges) add(subject, object string) {
	edges.callers.add(object, subject)
	edges.callees.add(subject, object)
}

// neighbours is the distinct ids joined to id in any of adjs, sorted.
func neighbours(id string, adjs ...adjacency) []string {
	seen := map[string]bool{}
	for _, adj := range adjs {
		maps.Copy(seen, adj[id])
	}
	return slices.Sorted(maps.Keys(seen))
}

// reach follows the neighbours of start, and theirs, in adjs, breadth first
// and each once, and returns the ones it found. It stops where the next one
// is more than bound.Depth calls from start or would be past bound.Nodes
// found, and says so: a walk that ends with nothing left to visit is not cut,
// even where it ends on a bound.
func reach(start string, bound Bound, adjs ...adjacency) ([]string, bool) {
	var found []string
	seen := map[string]bool{start: true}
	frontier := []string{start}
	for depth := 0; len(frontier) > 0; depth++ {
		var next []string
		for _, id := range frontier {
			for _, neighbour := range neighbours(id, adjs...) {
				if seen[neighbour] {
					continue
				}
				if depth >= bound.Depth || len(found) >= bound.Nodes {
					return found, true
				}
				seen[neighbour] = true
				found = append(found, neighbour)
				next = append(next, neighbour)
			}
		}
		frontier = next
	}
	return found, false
}

// symbolName is id's spelling after its package pkg: F, T or T.M.
func symbolName(id, pkg string) string {
	_, rest, _ := strings.Cut(id, ":")
	return rest[len(pkg)+1:]
}

// figureOf is the figure of the two sets read: their sizes, both known, where
// known is set, and the zero figure, unknown and never a 0, where it is not.
func figureOf(proven, inclusive []string, known, cut bool) figure.Figure {
	if !known {
		return figure.Figure{}
	}
	return figure.Figure{Proven: len(proven), Inclusive: len(inclusive), ProvenKnown: true, InclusiveKnown: true, Truncated: cut}
}

// idsFresh reports whether the digests vouch, now, for the package of every
// id: a function's or method's, and for a package's own "pkg:" initialiser
// the package itself. An id in no package they list is not vouched for, and
// the answer resting on it is a guess.
func (fr *freshness) idsFresh(ids []string) bool {
	for _, id := range ids {
		pkg := callerPackage(fr.dg, id)
		if pkg == "" || !fr.fresh(pkg) {
			return false
		}
	}
	return true
}

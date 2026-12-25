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
// Bound with either at zero follows no caller, and a read under one holds the
// named symbols' own records alone.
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
// of callers within the Bound, each reached once. CallerPackages is how many
// packages the PROVEN callers are in, 0 where FanIn's proven count is not
// known. Boundary is the call boundaries the figures were read beside
// (boundary.go), "" for none.
type NameFigures struct {
	Name           string
	Dir            string
	FanIn          figure.Figure
	FanOut         figure.Figure
	Reach          figure.Figure
	CallerPackages int
	Boundary       string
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
//
// No count of none is given past a call boundary (PF-PL11, boundaryFigure).
// For who calls a symbol, one is a call through package reflect anywhere in
// the log, which can run any function, or a file of the symbol's own package
// that imports "C"; for what the symbol calls, one in its own package.
//
// A name no live record declares is looked up in the links pgraph kept
// (links.go): it is given as the symbol it was renamed to, under its new
// name, where the log declares that one.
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
	var (
		movedTo map[string][]string
		seen    = &configCounts{}
		live    map[fact]struct{}
	)
	live, err = inWorker(ctx, func() (map[fact]struct{}, error) {
		// A links file that cannot be read whole renames nothing; read it
		// inside the worker so it is bounded by ctx (L2).
		links, _ := ReadLinks(root)
		movedTo = renamed(links, names)
		// A reach needs the callers of callers, and keep sees a record's subject
		// and object and never its predicate, so a walk holds the whole live set.
		// With no walk the answer is the named symbols' own records, and a hook's
		// memory follows their degree and not the log.
		var keep func(subject, object []byte) bool
		if bound.Depth <= 0 || bound.Nodes <= 0 {
			keep = keepNamedEither(names, slices.Concat(slices.Collect(maps.Values(movedTo))...)...)
		}
		return readLogSeen(ctx, root, LogPath(root), MaxLogBytes, vouched.log, hook, keep, seen)
	})
	if err != nil {
		return nil
	}
	dg, err := readDigests(root)
	if err != nil || dg.sum != vouched.digests {
		return nil
	}
	dg.within(ctx)
	decls, declared, proven, possible, err := stated(ctx, live, names)
	if err != nil {
		return nil
	}
	fr := freshness{root: root, dg: dg, known: map[string]bool{}}
	var out []NameFigures
	for _, name := range names {
		ids := decls[name]
		if len(ids) == 0 {
			ids = slices.DeleteFunc(movedTo[name], func(id string) bool { return !declared[id] })
		}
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
			itself, _, err := packageBoundary(ctx, root, result.Dir, seen.within(pkg))
			if err != nil {
				return nil
			}
			result.Boundary = itself
			if seen.hasReflect() && !strings.HasPrefix(itself, BoundaryReflect) {
				result.Boundary = strings.TrimSuffix(BoundaryReflect+","+itself, ",")
			}

			provenIn := neighbours(id, proven.callers)
			inclusiveIn := neighbours(id, proven.callers, possible.callers)
			result.FanIn = boundaryFigure(figureOf(provenIn, inclusiveIn, own && fr.idsFresh(inclusiveIn), false), result.Boundary)
			if result.FanIn.ProvenKnown {
				result.CallerPackages = packagesOf(dg, provenIn)
			}

			provenOut := neighbours(id, proven.callees)
			inclusiveOut := neighbours(id, proven.callees, possible.callees)
			result.FanOut = boundaryFigure(figureOf(provenOut, inclusiveOut, own, false), itself)

			provenReach, provenCut := reach(id, bound, proven.callers)
			inclusiveReach, inclusiveCut := reach(id, bound, proven.callers, possible.callers)
			result.Reach = boundaryFigure(figureOf(provenReach, inclusiveReach,
				own && fr.idsFresh(slices.Concat(provenReach, inclusiveReach)), provenCut || inclusiveCut), result.Boundary)

			given = append(given, result)
		}
		slices.SortFunc(given, func(first, second NameFigures) int { return strings.Compare(first.Dir, second.Dir) })
		out = append(out, given...)
	}
	if dg.timedOut() {
		return nil
	}
	return out
}

// stated sorts the live facts of a read: the ids each of names spells, every
// id a PROVEN fact declares, and the PROVEN and the possible calls. It looks at
// ctx every checkEvery facts and returns ctx's error once it is done.
func stated(ctx context.Context, live map[fact]struct{}, names []string) (decls map[string][]string, declared map[string]bool, proven, possible callEdges, err error) {
	decls, declared = map[string][]string{}, map[string]bool{}
	proven, possible = newCallEdges(), newCallEdges()
	n := 0
	for f := range live {
		if n++; n%checkEvery == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, callEdges{}, callEdges{}, err
			}
		}
		switch {
		case f.tier == tierProposed:
			// A model-proposed fact is in no figure.
		case f.predicate == predMayCall || (f.predicate == predCalls && f.tier == tierAlgorithmic):
			possible.add(f.subject, f.object)
		case f.tier != tierProven:
		case f.predicate == predDeclares:
			declared[f.object] = true
			noteDeclared(decls, names, f.object)
		case f.predicate == predCalls:
			proven.add(f.subject, f.object)
		}
	}
	return decls, declared, proven, possible, nil
}

// noteDeclared adds id, a symbol a fact declares, to the ids of each of names
// that spells it. A name in more than maxDecls packages is given for none, so
// one past them is all that is collected: a log where every package declares
// main would else have each id looked for among all before it.
func noteDeclared(decls map[string][]string, names []string, id string) {
	for _, name := range names {
		if len(decls[name]) <= maxDecls && named([]byte(id), name) && !slices.Contains(decls[name], id) {
			decls[name] = append(decls[name], id)
		}
	}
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

// boundaryFigure is f where a call it could not see may be past boundary, ""
// for none (PF-PL11). Such a call only adds to a count, so one above zero is
// the least it can be, and Truncated says so; a count of zero is no reading of
// none, and is unknown.
func boundaryFigure(f figure.Figure, boundary string) figure.Figure {
	if boundary == "" {
		return f
	}
	f.ProvenKnown = f.ProvenKnown && f.Proven > 0
	f.InclusiveKnown = f.InclusiveKnown && f.Inclusive > 0
	f.Truncated = f.Truncated || f.ProvenKnown || f.InclusiveKnown
	return f
}

// packagesOf is how many packages the callers ids are in.
func packagesOf(dg *digests, ids []string) int {
	in := map[string]bool{}
	for _, id := range ids {
		in[callerPackage(dg, id)] = true
	}
	return len(in)
}

// keepNamedEither is decode's keep for a read that walks no reach: a record
// that declares, calls or is made by a symbol one of names spells, or one of
// ids. It allocates nothing, as keep must not.
func keepNamedEither(names []string, ids ...string) func(subject, object []byte) bool {
	is := func(end []byte) bool {
		for _, name := range names {
			if named(end, name) {
				return true
			}
		}
		for _, id := range ids {
			if string(end) == id {
				return true
			}
		}
		return false
	}
	return func(subject, object []byte) bool { return is(object) || is(subject) }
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

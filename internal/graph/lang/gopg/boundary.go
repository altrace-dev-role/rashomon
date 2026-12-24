package gopg

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/platform"
)

// The call boundaries on the graph's records (PF-PL11): a file node says in
// its boundary attribute why a call past it is not in the sync, so a count of
// none that rests on it reads unknown (engine's coverage). The attribute is
// platform.BoundaryReflect, platform.BoundaryCgo, or both joined by a comma.

// boundaryAttr is the file node's attribute engine's coverage reads.
const boundaryAttr = "boundary"

// annotateBoundaries sets the boundary attribute on recs' file nodes, for the
// sync m holds of root, and returns recs. A reflect call marks the file that
// declares its caller. A file that imports "C" has no node, since a sync has
// cgo off and never reads it, so its package's first file in recs is marked in
// its place, as it is for a reflect call of a package's own initialiser and of
// a symbol the sync did not place. A package whose every file imports "C" is
// not in the sync at all, and has no file to mark.
func (m *mapper) annotateBoundaries(root string, recs []graph.Record) []graph.Record {
	files := map[string]*graph.Node{} // path -> its node
	first := map[string]string{}      // import path -> its first kept file
	for i := range recs {
		n := recs[i].Node
		if n == nil || n.Kind != "file" {
			continue
		}
		rel := strings.TrimPrefix(string(n.ID), "file:")
		files[rel] = n
		if _, ok := first[n.Attrs["pkg"]]; !ok {
			first[n.Attrs["pkg"]] = rel
		}
	}
	reflects := map[string]bool{}
	for _, f := range m.s.Facts {
		if f.Predicate == platform.PredCalls && f.Tier != platform.TierProposed && platform.IsReflectCallTarget(f.Object) {
			reflects[m.callerFile(f.Subject, first)] = true
		}
	}
	cgo := map[string]bool{}
	for pkg, rel := range first {
		if len(platform.CgoFiles(root, m.units[pkg])) > 0 {
			cgo[rel] = true
		}
	}
	for rel, n := range files {
		var kinds []string
		if reflects[rel] {
			kinds = append(kinds, platform.BoundaryReflect)
		}
		if cgo[rel] {
			kinds = append(kinds, platform.BoundaryCgo)
		}
		if len(kinds) > 0 {
			n.Attrs[boundaryAttr] = strings.Join(kinds, ",")
		}
	}
	return recs
}

// callerFile is the file that stands for the caller id: the one the sync
// placed it in, else the first of its package, "" for a package first does
// not hold.
func (m *mapper) callerFile(id string, first map[string]string) string {
	if p, ok := m.placed[id]; ok && p.File != "" {
		return p.File
	}
	if pkg, ok := strings.CutPrefix(id, "pkg:"); ok {
		return first[pkg]
	}
	s, _ := m.symOf(id)
	return first[s.pkg]
}

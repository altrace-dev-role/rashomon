package graphview

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"
)

// Deps is the units an index knows and, for each, the units that call into
// it, read off the edges the index is certain of. An edge that only may hold
// (a call through an interface) is left out: one such edge from a reader's
// method to every implementation of it joins most of a repository into one
// cycle, and every unit then reads as depending on every other.
type Deps struct {
	Callers map[string]map[string]bool
	Callees map[string]map[string]bool
	Units   map[string]bool
	Files   map[string]bool
	langs   map[string]string // the language of each unit
	linked  map[string]bool   // the languages some call or import is recorded in
}

// Known is whether the graph can say what depends on u: it holds a call or an
// import in u's language. A language it holds none of has a reader that
// records none, so nothing depending on u is unknown there, not zero.
func (d Deps) Known(u string) bool { return d.linked[d.langs[u]] }

// langOf is the language in a unit's or a symbol's id, "" for another node's.
func langOf(id graph.ID) string {
	kind, rest, _ := strings.Cut(string(id), ":")
	if kind != "unit" && kind != "sym" {
		return ""
	}
	l, _, _ := strings.Cut(rest, ":")
	return l
}

// UnitOfID is the unit path a node id lies in, and false for an id that names
// no unit (a decision, a contract).
func UnitOfID(id graph.ID) (string, bool) {
	kind, rest, ok := strings.Cut(string(id), ":")
	if !ok {
		return "", false
	}
	switch kind {
	case "unit":
		_, p, ok := strings.Cut(rest, ":")
		return p, ok
	case "sym":
		parts := strings.SplitN(rest, ":", 3)
		if len(parts) < 3 {
			return "", false
		}
		return parts[1], true
	case "file":
		return path.Dir(rest), true
	}
	return "", false
}

// DepsOf reads g at rev. A nil graph knows no unit.
func DepsOf(g *graph.Store, rev graph.Rev) Deps {
	d := Deps{Callers: map[string]map[string]bool{}, Callees: map[string]map[string]bool{}, Units: map[string]bool{}, Files: map[string]bool{},
		langs: map[string]string{}, linked: map[string]bool{}}
	if g == nil {
		return d
	}
	for _, n := range g.Nodes(rev) {
		if u, ok := UnitOfID(n.ID); ok {
			d.Units[u] = true
			if l := langOf(n.ID); l != "" {
				d.langs[u] = l
			}
		}
		if rel, ok := strings.CutPrefix(string(n.ID), "file:"); ok {
			d.Files[rel] = true
		}
	}
	for _, e := range g.Edges(rev) {
		switch e.Pred {
		case graph.Calls, graph.Imports:
		default:
			continue
		}
		from, a := UnitOfID(e.Src)
		to, b := UnitOfID(e.Dst)
		if !a || !b || from == to {
			continue
		}
		if l := langOf(e.Dst); l != "" {
			d.linked[l] = true
		}
		add(d.Callers, to, from)
		add(d.Callees, from, to)
	}
	return d
}

func add(m map[string]map[string]bool, k, v string) {
	if m[k] == nil {
		m[k] = map[string]bool{}
	}
	m[k][v] = true
}

// Reach is every unit that depends on u, directly or through others, u left
// out.
func (d Deps) Reach(u string) map[string]bool {
	seen := map[string]bool{u: true}
	queue := []string{u}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for c := range d.Callers[at] {
			if !seen[c] {
				seen[c] = true
				queue = append(queue, c)
			}
		}
	}
	delete(seen, u)
	return seen
}

// UnitFor is the unit a repository-relative file is in: the nearest directory
// at or above it, short of the root, that the index knows, else its own
// directory. The root holds only the files directly in it.
func (d Deps) UnitFor(file string) string {
	for dir := path.Dir(file); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if d.Units[dir] {
			return dir
		}
	}
	return path.Dir(file)
}

// Place is p as a path in the repository: under root, or else the longest tail
// of it that the index knows as a file, or whose directory it knows as a unit
// two parts deep. That is how an edit in another checkout of the repository is
// still counted.
func (d Deps) Place(root, p string) (string, bool) {
	if rel, ok := pagetext.Relative(root, p); ok {
		return rel, true
	}
	if !filepath.IsAbs(p) {
		return "", false
	}
	parts := strings.Split(filepath.ToSlash(filepath.Clean(p)), "/")
	for i := 1; i < len(parts); i++ {
		tail := strings.Join(parts[i:], "/")
		dir := path.Dir(tail)
		if d.Files[tail] && dir != "." || d.Units[dir] && strings.Contains(dir, "/") {
			return tail, true
		}
	}
	return "", false
}

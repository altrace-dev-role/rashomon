package index

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// ForeignKind is the kind of a node that stands for a file or a symbol of
// another repository of the workspace, under its global id. Its attrs are
// the repository (repo), the name and kind it has there (name, symkind,
// sig) and the path of its file there (file). It is in the graph for the
// contract it is an end of and holds nothing else of that repository.
const ForeignKind = "foreign"

// confJoin is the most a joined end is held at: under graph.CertainConf,
// since another repository's index can be behind its code.
const confJoin = 0.7

// end is one edge a repository has into a contract or a table, with the
// scope the workspace declares for it, "" where it declares none, and the
// node the edge ends at under that scope.
type end struct {
	graph.Edge
	scope string
	to    graph.ID
}

// provides reports whether the end is the side the other side depends on.
// Two ends that both only use a contract are not joined: a change in one
// does not reach the other.
func (e end) provides() bool {
	return e.Pred == graph.Exposes || e.Pred == graph.Publishes || e.Pred == graph.Writes
}

// meeting is a node under a declared scope. A contract's id holds its
// scope; a table's does not, so the two are kept side by side.
type meeting struct {
	scope string
	at    graph.ID
}

// joinWorkspace joins the contracts and tables of s, the store of the
// repository rid at root and rev, to their other ends in the repositories
// of the workspace root is in (PLAN B2). An end joins only under a scope
// the workspace declares, never by its name: a repository in no workspace,
// or one the workspace does not list, keeps its store as it was. A route or
// an event under a declared scope moves to the node of that scope; a table
// keeps its local id. The other ends are read from each repository's own
// index, as it was last written, and are never certain. A listed repository
// whose index does not read, whose path does not resolve, or whose path leads
// through a link to a directory the workspace does not hold (held), is
// returned by its path from root, with why.
// The scope of every end is read from the end, not from the node it was
// at, so joining a joined store changes nothing.
func joinWorkspace(s *graph.Store, root, rid string, rev graph.Rev) ([]graph.LeftDir, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	w, dir, err := ReadWorkspace(root)
	if err != nil || len(w.ServiceMap) == 0 {
		return nil, err
	}
	self, err := w.self(dir, root, rid)
	if err != nil || self == "" {
		return nil, err
	}
	j := joiner{s: s, rev: rev, w: &w, met: map[meeting]bool{}}
	j.own(self)
	var left []graph.LeftDir
	for _, r := range w.Repos {
		if r.RID == self {
			continue
		}
		at := filepath.Join(dir, filepath.FromSlash(r.Path))
		why := "its path leads out of the workspace's directory through a link"
		if in, err := held(dir, r.Path); err != nil {
			why = unresolved(err)
		} else if in {
			why = j.sibling(r.RID, at)
		}
		if why != "" {
			rel, err := filepath.Rel(root, at)
			if err != nil {
				return nil, err
			}
			left = append(left, graph.LeftDir{Path: filepath.ToSlash(rel), Why: why})
		}
	}
	j.settle()
	return left, nil
}

// self is the id the workspace in dir lists the repository rid at root
// under, "" where it lists none. An entry for root's own path under
// another id is an error: its ends would be joined as another
// repository's.
func (w *Workspace) self(dir, root, rid string) (string, error) {
	self := ""
	for _, r := range w.Repos {
		if r.RID == w.known(rid) {
			self = r.RID
		} else if filepath.Join(dir, filepath.FromSlash(r.Path)) == root {
			return "", fmt.Errorf("graph: %s lists %s as %s, and its id is %s", filepath.Join(dir, filepath.FromSlash(WorkspaceFile)), r.Path, r.RID, rid)
		}
	}
	return self, nil
}

// joiner writes one repository's joins. met is every node the repository
// has an end at under a declared scope, and whether an end that provides
// it is known.
type joiner struct {
	s   *graph.Store
	rev graph.Rev
	w   *Workspace
	met map[meeting]bool
	// first is the nodes met, in the order they were, and mine whether an
	// end of this repository's provides each.
	first []meeting
	mine  map[meeting]bool
}

// own moves each end of the repository's to the node of its declared scope,
// and drops the ends an earlier join brought in and the nodes no end is
// left at.
func (j *joiner) own(self string) {
	j.mine = map[meeting]bool{}
	moved := map[string]bool{}
	var write []graph.Edge
	left := map[graph.ID]bool{}
	for _, e := range endsOf(j.s, j.rev, j.w, self) {
		if e.scope == "" {
			continue
		}
		m := meeting{e.scope, e.to}
		if _, ok := j.met[m]; !ok {
			j.first = append(j.first, m)
			j.node(e)
		}
		j.met[m] = j.met[m] || e.provides()
		j.mine[m] = j.met[m]
		if e.Dst == e.to {
			continue
		}
		moved[e.Key()], left[e.Dst] = true, true
		next := e.Edge
		next.Dst = e.to
		next.Prov.Evidence = append(slices.Clone(e.Prov.Evidence), declaredBy(e.scope))
		write = append(write, next)
	}
	j.s.Hold(func(n graph.Node) bool { return n.Kind == ForeignKind }, func(e graph.Edge) bool {
		_, _, foreign := graph.SplitGlobal(e.Src)
		return foreign || moved[e.Key()]
	})
	for _, e := range write {
		j.s.AssertEdge(e)
	}
	for id := range left {
		if len(j.s.In(id, j.rev)) > 0 {
			delete(left, id)
		}
	}
	j.s.Hold(func(n graph.Node) bool { return left[n.ID] }, func(graph.Edge) bool { return false })
}

// node writes the contract e moves to, from the one it was at, less the
// base: a base is one caller's, and is on that caller's edge.
func (j *joiner) node(e end) {
	n, ok := j.s.Node(e.Dst, j.rev)
	if !ok || n.Kind != "contract" {
		return
	}
	attrs := map[string]string{}
	for k, v := range n.Attrs {
		if k != graph.ConsumerBaseAttr {
			attrs[k] = v
		}
	}
	n.ID, n.Attrs, n.Prov.Evidence = e.to, attrs, []string{declaredBy(e.scope)}
	j.s.AssertNode(n)
}

// sibling brings in the ends the repository rid, checked out at at, has at
// a node this one has an end at, where one of the two provides it; its
// answer is why its index was not read, "" when it was.
func (j *joiner) sibling(rid, at string) string {
	from, h, err := graph.LoadFile(at)
	switch {
	case errors.Is(err, graph.ErrNoGraph):
		return "it has no index; run rashomon graph index there"
	case err != nil:
		return err.Error()
	case j.w.known(h.Repo) != rid:
		return "its index is of " + h.Repo + ", and the workspace says " + rid
	}
	rev := graph.RevCommit(h.Rev.Commit)
	for _, e := range endsOf(from, rev, j.w, rid) {
		m := meeting{e.scope, e.to}
		if _, ok := j.met[m]; !ok || !j.mine[m] && !e.provides() {
			continue
		}
		j.met[m] = j.met[m] || e.provides()
		prov := graph.Prov{Extractor: "workspace", Version: "1", Evidence: []string{declaredBy(e.scope), rid + "@" + h.Rev.Commit}}
		src := graph.GlobalID(rid, e.Src)
		j.s.AssertNode(graph.Node{ID: src, Kind: ForeignKind, Attrs: foreignAttrs(from, rev, rid, e.Src),
			Tier: e.Tier, Conf: min(e.Conf, confJoin), Rev: j.rev, Prov: prov})
		j.s.AssertEdge(graph.Edge{Src: src, Pred: e.Pred, Dst: e.to, Attrs: e.Attrs,
			Tier: e.Tier, Conf: min(e.Conf, confJoin), Rev: j.rev, Prov: prov})
	}
	return ""
}

// settle writes each contract met as asserted where an end that provides it
// is known, and as unresolved where none is.
func (j *joiner) settle() {
	for _, m := range j.first {
		n, ok := j.s.Node(m.at, j.rev)
		if !ok || n.Kind != "contract" {
			continue
		}
		n.Status = graph.Unresolved
		if j.met[m] {
			n.Status = graph.Asserted
		}
		j.s.AssertNode(n)
	}
}

// declaredBy is the evidence of a join: the file, and the scope in it.
func declaredBy(scope string) string { return WorkspaceFile + "#" + scope }

// endsOf is the ends the repository rid has in s, its own store at rev, in
// the store's order; one another repository has there is not among them.
func endsOf(s *graph.Store, rev graph.Rev, w *Workspace, rid string) []end {
	var out []end
	for _, e := range s.Edges(rev) {
		if _, _, foreign := graph.SplitGlobal(e.Src); foreign {
			continue
		}
		rel, ckind, canonical := placeOf(e.Src), "", ""
		switch e.Pred {
		case graph.Exposes, graph.Consumes, graph.Publishes, graph.Subscribes:
			if ckind, canonical = contractParts(e.Dst); canonical == "" {
				continue
			}
		case graph.Reads, graph.Writes:
			if !strings.HasPrefix(string(e.Dst), "tbl:") {
				continue
			}
		default:
			continue
		}
		scope := ""
		switch e.Pred {
		case graph.Exposes:
			scope, _ = w.scopeAt("comp", rid, rel)
		case graph.Consumes:
			scope, _ = w.component(e.Attrs[graph.ConsumerBaseAttr])
		case graph.Publishes, graph.Subscribes:
			scope, _ = w.scopeAt("broker", rid, rel)
		default:
			scope, _ = w.scopeAt("db", rid, rel)
		}
		to := e.Dst
		if scope != "" && canonical != "" {
			to = graph.ContractID(ckind, scope, canonical)
		}
		out = append(out, end{Edge: e, scope: scope, to: to})
	}
	return out
}

// placeOf is the path a source is at in its repository: a file's own, a
// symbol's unit's.
func placeOf(id graph.ID) string {
	if p, ok := strings.CutPrefix(string(id), "file:"); ok {
		return p
	}
	if parts := strings.SplitN(string(id), ":", 4); len(parts) > 2 {
		return parts[2]
	}
	return ""
}

// contractParts is a contract id's kind and canonical name, whatever scope
// it is under (graph.ContractID): the scope is graph.UnknownScope, or an id
// of two parts. Both are "" for any other id.
func contractParts(id graph.ID) (ckind, canonical string) {
	parts := strings.SplitN(string(id), ":", 4)
	if len(parts) < 4 || parts[0] != "contract" {
		return "", ""
	}
	if parts[2] == graph.UnknownScope {
		return parts[1], parts[3]
	}
	_, canonical, _ = strings.Cut(parts[3], ":")
	return parts[1], canonical
}

// foreignAttrs is what a node of another repository says of itself: s is
// that repository's store at rev, id its own id there.
func foreignAttrs(s *graph.Store, rev graph.Rev, rid string, id graph.ID) map[string]string {
	attrs := map[string]string{"repo": rid, "name": string(id[strings.LastIndex(string(id), ":")+1:])}
	if p, ok := strings.CutPrefix(string(id), "file:"); ok {
		attrs["file"] = p
		return attrs
	}
	for _, e := range s.In(id, rev, graph.Declares) {
		attrs["file"] = strings.TrimPrefix(string(e.Src), "file:")
	}
	n, _ := s.Node(id, rev)
	for _, k := range []string{"symkind", "sig"} {
		if v := n.Attrs[k]; v != "" {
			attrs[k] = v
		}
	}
	return attrs
}

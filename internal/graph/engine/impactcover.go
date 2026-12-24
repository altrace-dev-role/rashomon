package engine

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// Cause is why files that can hold a use were not read for it.
type Cause string

// The causes: the reader of the file refused it, or read it as it was
// before it changed; the file was edited and its uses not read again; its
// reader reads no such use; the repository is another of the workspace, and
// its index was not read. The last two are call boundaries (PF-PL11): the file
// was read, and calls through package reflect, or stands for a package with a
// file that imports "C", so a call made there may be in no record.
const (
	Refused Cause = "refused"
	Edited  Cause = "edited"
	Unread  Cause = "unread"
	Apart   Cause = "apart"
	Reflect Cause = "reflect"
	Cgo     Cause = "cgo"
)

// Gap is the files, or for Apart the repositories, that can hold a use of
// Pred and were not read for it, for one cause: how many, and the first
// maxGapNamed by path. Files over the length of Named may be ones the index
// header counts and does not name.
type Gap struct {
	Pred  graph.Pred
	Why   Cause
	Files int
	Named []string
}

// maxGapNamed is how many of a gap's files are named.
const maxGapNamed = 5

// coverage is what the readers of a graph read of each file, and the files
// they read nothing of.
type coverage struct {
	h     graph.Header
	files map[graph.ID]coveredFile
	// ends is the endings of each language's files: a file is of a language
	// where its ending is one the language's reader states (lang.Uses), or
	// one of a file that says so or that declares a symbol of it. A file
	// that declares nothing, and a refused one, which has no node, are told
	// by their ending alone.
	ends map[string]map[string]bool
}

// coveredFile is one file and what its extractor reads of it. boundary is its
// node's attribute of that name, "" for none.
type coveredFile struct {
	path     string
	carried  graph.Carried
	whole    graph.Carried
	proves   bool
	edited   bool
	refused  bool
	boundary string
}

// boundaries is why a use of pred may be past the file though it was read:
// each call boundary it has, for calls alone, since reflect and cgo hide no
// other use, and none for a kind this package does not name.
func (f coveredFile) boundaries(pred graph.Pred) []Cause {
	if pred != graph.Calls || f.boundary == "" {
		return nil
	}
	var out []Cause
	for _, kind := range strings.Split(f.boundary, ",") {
		if why := Cause(kind); why == Reflect || why == Cgo {
			out = append(out, why)
		}
	}
	return out
}

// missing is why the file was not read for pred, "" where it was. A file
// refused that has a node too, one read as it was before it changed, was
// not read, whatever its extractor carries, until an overlay reads it.
func (f coveredFile) missing(pred graph.Pred) Cause {
	switch {
	case f.refused:
		return Refused
	case f.carried.Has(pred):
		return ""
	case f.edited:
		return Edited
	}
	return Unread
}

// coverOf is the coverage of g at rev under header h, by what uses states
// of each file's extractor. A file whose node names no language, as an older
// reader wrote it, is of that of the first symbol it declares.
func coverOf(g *graph.Store, h graph.Header, rev graph.Rev, uses []lang.Uses) coverage {
	type useKey struct{ extractor, lang string }
	stated := map[useKey]lang.Uses{}
	c := coverage{h: h, files: map[graph.ID]coveredFile{}, ends: map[string]map[string]bool{}}
	for _, u := range uses {
		stated[useKey{u.Extractor, u.Lang}] = u
		for _, s := range u.Suffixes {
			c.of(u.Lang, "x"+s)
		}
	}
	refused := map[string]bool{}
	for _, r := range h.RefusedFiles {
		refused[r.Path] = true
	}
	for _, n := range g.Nodes(rev) {
		p, ok := strings.CutPrefix(string(n.ID), "file:")
		if !ok {
			continue
		}
		fileLang, declared := n.Attrs["lang"], g.Out(n.ID, rev, graph.Declares)
		if fileLang == "" && len(declared) > 0 {
			fileLang = symbolLang(declared[0].Dst)
		}
		u, ok := stated[useKey{n.Prov.Extractor, fileLang}]
		if !ok {
			u = stated[useKey{n.Prov.Extractor, ""}]
		}
		f := coveredFile{path: p, carried: u.Carried, whole: u.Whole, proves: u.Proves, refused: refused[p], boundary: n.Attrs["boundary"]}
		if n.Rev.Kind == graph.RevKindOverlay {
			f.carried, f.edited, f.refused = u.Edited, true, false
		}
		c.files[n.ID] = f
		c.of(fileLang, p)
		for _, e := range declared {
			c.of(symbolLang(e.Dst), p)
		}
	}
	return c
}

// of records that the file at p is of a language, "" recording nothing.
func (c coverage) of(name, p string) {
	if name == "" {
		return
	}
	if c.ends[name] == nil {
		c.ends[name] = map[string]bool{}
	}
	c.ends[name][path.Ext(p)] = true
}

// gaps is the files that can hold a use n names and were not read for it,
// by cause, and whether the calls of every file that can are proven. A
// language with no file read, and none refused, is a gap of no file.
func (c coverage) gaps(n need) ([]Gap, bool) {
	missing := map[Cause][]string{}
	unnamed := map[Cause]int{Refused: c.h.Refused - len(c.h.RefusedFiles)}
	for _, r := range c.h.RefusedFiles {
		_, read := c.files[graph.FileID(r.Path)]
		if !read && (n.lang == "" || c.ends[n.lang][path.Ext(r.Path)]) {
			missing[Refused] = append(missing[Refused], r.Path)
		}
	}
	read, proves := 0, true
	for _, f := range c.files {
		if n.lang != "" && !c.ends[n.lang][path.Ext(f.path)] {
			continue
		}
		read++
		proves = proves && f.proves
		if why := f.missing(n.pred); why != "" {
			missing[why] = append(missing[why], f.path)
		}
		for _, why := range f.boundaries(n.pred) {
			missing[why] = append(missing[why], f.path)
		}
	}
	if n.lang == "" {
		unnamed[Apart] = c.h.LeftOut - len(c.h.LeftOutDirs)
		for _, d := range c.h.LeftOutDirs {
			if strings.HasPrefix(d.Path, "../") {
				missing[Apart] = append(missing[Apart], d.Path)
			}
		}
	}
	var out []Gap
	for _, why := range []Cause{Refused, Edited, Unread, Apart, Reflect, Cgo} {
		named := missing[why]
		if len(named)+max(unnamed[why], 0) == 0 {
			continue
		}
		slices.Sort(named)
		out = append(out, Gap{Why: why, Files: len(named) + max(unnamed[why], 0), Named: named[:min(len(named), maxGapNamed)]})
	}
	if read == 0 && len(out) == 0 {
		out = append(out, Gap{Why: Unread})
	}
	return out, proves
}

// CallGaps is the files that can hold a call of one of ids, by the language
// each is of, and were not read for calls: with one, a list of callers is of
// those that were read, and an empty list is no answer. uses is what each
// extractor states (index.Resolvers.Uses).
func CallGaps(g *graph.Store, h graph.Header, rev graph.Rev, ids []graph.ID, uses []lang.Uses) []Gap {
	var langs []string
	for _, id := range ids {
		if l := symbolLang(id); l != "" && !slices.Contains(langs, l) {
			langs = append(langs, l)
		}
	}
	slices.Sort(langs)
	c := coverOf(g, h, rev, uses)
	var out []Gap
	for _, l := range langs {
		gaps, _ := c.gaps(need{l, graph.Calls})
		for _, gap := range gaps {
			gap.Pred = graph.Calls
			out = append(out, gap)
		}
	}
	return out
}

// whole is the gaps of n where a reader of its language says that a use of
// its kind rests on every file of the language, and none where none does.
func (c coverage) whole(n need) []Gap {
	for _, f := range c.files {
		if f.whole.Has(n.pred) && c.ends[n.lang][path.Ext(f.path)] {
			gaps, _ := c.gaps(n)
			return gaps
		}
	}
	return nil
}

// NameRefused is Impact's answer to a name that is not one node's
// (PF-PL8): Near is the nodes it may have meant, by id, the first maxNear,
// and More how many more there are.
type NameRefused struct {
	Name string
	Near []graph.ID
	More int
}

// maxNear is how many nodes a refused name is answered with.
const maxNear = 10

func (e *NameRefused) Error() string {
	if len(e.Near) == 0 {
		return "graph: no symbol, contract or table is named " + e.Name
	}
	near := make([]string, len(e.Near))
	for i, id := range e.Near {
		near[i] = string(id)
	}
	if e.More > 0 {
		near = append(near, "and more")
	}
	return "graph: " + e.Name + " is not the name of one symbol, contract or table; it may be " + strings.Join(near, ", ")
}

// resolveName is the one symbol, contract or table name names: by its id,
// by its qualified name in its file's unit (T.M, a table's or a contract's
// whole name), or by that after its unit's path or the last elements of it
// (core.T.M). A part of a qualified name, a contract no scope serves and
// the name of a file name nothing: each is refused with what it may mean.
func resolveName(g *graph.Store, rev graph.Rev, name string) (graph.ID, error) {
	id := graph.ID(name)
	if _, ok := g.Node(id, rev); ok && (userPred(id) != "" || symbolLang(id) != "") {
		return id, nil
	}
	var hits, near []graph.ID
	for _, e := range g.Out(id, rev, graph.Declares) {
		near = append(near, e.Dst)
	}
	last := name[strings.LastIndexByte(name, '.')+1:]
	for _, n := range g.Nodes(rev) {
		qual, prefixed := nodeName(n.ID, name)
		switch {
		case qual == "" || name == "":
		case prefixed && !strings.HasPrefix(string(n.ID), "contract:"+string(contractKind(n.ID))+":"+graph.UnknownScope+":"):
			hits = append(hits, n.ID)
		case qual[strings.LastIndexByte(qual, '.')+1:] == last:
			near = append(near, n.ID)
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	if len(hits) > 1 {
		near = hits
	}
	slices.SortFunc(near, cmp.Compare[graph.ID])
	near = slices.Compact(near)
	kept := near[:min(len(near), maxNear)]
	return "", &NameRefused{Name: name, Near: kept, More: len(near) - len(kept)}
}

// nodeName is the qualified name of a symbol, a table or a contract, ""
// for any other node, and whether name is it, or it after its unit's path.
func nodeName(id graph.ID, name string) (qual string, is bool) {
	if _, unit, q, ok := symbolParts(id); ok {
		if name == q {
			return q, true
		}
		in, after := strings.CutSuffix(name, "."+q)
		return q, after && (in == unit || strings.HasSuffix(unit, "/"+in))
	}
	if t, ok := strings.CutPrefix(string(id), "tbl:"); ok {
		return t, t == name
	}
	if kind := contractKind(id); kind != "" {
		q := strings.TrimPrefix(string(id), "contract:"+kind+":")
		if rest, ok := strings.CutPrefix(q, graph.UnknownScope+":"); ok {
			return rest, rest == name
		}
		if parts := strings.SplitN(q, ":", 3); len(parts) == 3 {
			return parts[2], parts[2] == name
		}
	}
	return "", false
}

// contractKind is the kind a contract's id names, "" for any other id.
func contractKind(id graph.ID) string {
	if rest, ok := strings.CutPrefix(string(id), "contract:"); ok {
		kind, _, _ := strings.Cut(rest, ":")
		return kind
	}
	return ""
}

// symbolParts is the language, the unit's path and the qualified name a
// symbol's id holds (graph.SymID), false for any other id.
func symbolParts(id graph.ID) (of, unit, qual string, ok bool) {
	parts := strings.SplitN(string(id), ":", 5)
	if len(parts) < 5 || parts[0] != "sym" {
		return "", "", "", false
	}
	return parts[1], parts[2], parts[4], true
}

// symbolLang is the language a symbol's id names, "" for any other id.
func symbolLang(id graph.ID) string {
	of, _, _, _ := symbolParts(id)
	return of
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// The caps of one impact answer: how many symbols of a name are answered,
// how many rows a list prints, and how much of a file is read to compare its
// digest with the index's.
const (
	impactSymbols = 4
	impactRows    = 25
	impactFileMax = 8 << 20
)

// impactView is the index as one impact call reads it.
type impactView struct {
	s    *graph.Store
	hdr  graph.Header
	rev  graph.Rev
	root string
	rel  func(string) string // a root-relative path as the caller opens it
}

// impact is who depends on a file, a package or a symbol.
func (m *mcpServer) impact(raw json.RawMessage) (mcpAnswer, error) {
	var in struct {
		Dir    string `json:"dir"`
		Target string `json:"target"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return mcpAnswer{}, err
	}
	abs, _, err := m.at(in.Dir)
	if err != nil {
		return mcpAnswer{}, err
	}
	a := mcpAnswer{dir: abs}
	target := strings.TrimSpace(in.Target)
	if target == "" {
		return a, errors.New("target names nothing: give a path or a symbol's name")
	}
	root, err := m.index(abs)
	if err != nil {
		return a, err
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		return a, err
	}
	v := impactView{s: s, hdr: h, rev: graph.RevCommit(h.Rev.Commit), root: root, rel: relTo(abs, root)}
	var b strings.Builder
	files, ok := v.path(&b, abs, target)
	if !ok {
		files, ok = v.symbols(&b, target)
	}
	if !ok {
		return a, fmt.Errorf("%q is no file, package or symbol in the index (at commit %s); it may be new since, or not indexed",
			target, shown(h.Rev.Commit))
	}
	v.basis(&b, h.Rev.Commit, files)
	a.text = strings.TrimSuffix(b.String(), "\n")
	return a, nil
}

// path answers a target that is an indexed file or package, tried from dir
// and then from the index's root, an absolute one as it is spelled and then
// with its links resolved, and gives the files it read about.
func (v impactView) path(b *strings.Builder, dir, target string) ([]string, bool) {
	for i, from := range []string{dir, v.root} {
		p, root := target, v.root
		switch {
		case !filepath.IsAbs(p):
			p = filepath.Join(from, filepath.FromSlash(p))
		case i > 0:
			p, root = realDir(p), baseline.Resolve(root)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		rel = filepath.ToSlash(rel)
		if _, ok := v.s.Node(graph.FileID(rel), v.rev); ok {
			unit := unitOf(v.s, v.rev, graph.FileID(rel))
			fmt.Fprintf(b, "%s (file of package %s), from outside the file:\n", shown(v.rel(rel)), shown(unitPath(unit)))
			v.uses(b, []string{rel}, []graph.ID{unit})
			return []string{rel}, true
		}
		for _, n := range v.s.Nodes(v.rev) {
			if n.Kind != "unit" || unitPath(n.ID) != rel {
				continue
			}
			var files []string
			for _, e := range v.s.Out(n.ID, v.rev, graph.Contains) {
				if f, ok := strings.CutPrefix(string(e.Dst), "file:"); ok {
					files = append(files, f)
				}
			}
			fmt.Fprintf(b, "%s (package, %s), from outside the package:\n", shown(v.rel(rel)), counted(len(files), "file"))
			v.uses(b, files, []graph.ID{n.ID})
			return files, true
		}
	}
	return nil, false
}

// uses lists the callers of every symbol the files declare and the importers
// of the units and of the modules the files declare, each from a file that is
// not one of them. An import ends at the package in one language and at the
// file's own module in another.
func (v impactView) uses(b *strings.Builder, files []string, units []graph.ID) {
	slices.Sort(files) // searched once for every edge, of which an index may hold a million
	var syms []graph.ID
	imported := slices.Clone(units)
	for _, f := range files {
		for _, e := range v.s.Out(graph.FileID(f), v.rev, graph.Declares) {
			syms = append(syms, e.Dst)
			if kind, _ := symName(e.Dst); kind == "mod" {
				imported = append(imported, e.Dst)
			}
		}
	}
	outside := func(id graph.ID) bool { _, in := slices.BinarySearch(files, v.fileOf(id)); return !in }
	v.callers(b, syms, outside)
	importers := v.sources(imported, graph.Imports, outside)
	v.list(b, "package or module imported by", "", importers)
}

// symbols answers a symbol's name: the ones whose whole qualified name it
// is, else the ones whose last part it is.
func (v impactView) symbols(b *strings.Builder, name string) ([]string, bool) {
	var whole, part []graph.ID
	for _, n := range v.s.Nodes(v.rev) {
		if n.Kind != "sym" {
			continue
		}
		switch _, q := symName(n.ID); {
		case q == name:
			whole = append(whole, n.ID)
		case n.Attrs["name"] == name || strings.HasSuffix(q, "."+name):
			part = append(part, n.ID)
		}
	}
	found := whole
	if len(found) == 0 {
		found = part
	}
	slices.Sort(found)
	var files []string
	for _, id := range found[:min(len(found), impactSymbols)] {
		kind, q := symName(id)
		fmt.Fprintf(b, "%s (%s), %s\n", shown(q), shown(kind), v.place(id))
		v.callers(b, []graph.ID{id}, func(graph.ID) bool { return true })
		files = append(files, v.fileOf(id))
	}
	if more := len(found) - impactSymbols; more > 0 {
		fmt.Fprintf(b, "%d more of that name are not shown; a qualified name such as Type.Method picks one\n", more)
	}
	return files, len(found) > 0
}

// callers lists who calls any of syms, and apart from them who may. Files
// that can hold a call and were not read for one are named, and with them no
// caller found is "not known": an agent takes "none" as leave to delete.
func (v impactView) callers(b *strings.Builder, syms []graph.ID, keep func(graph.ID) bool) {
	sure := v.sources(syms, graph.Calls, keep)
	gaps := engine.CallGaps(v.s, v.hdr, v.rev, syms, index.Wire().Uses())
	if len(sure) == 0 && len(gaps) > 0 {
		b.WriteString("called by: not known\n")
	} else {
		v.list(b, "called by", "", sure)
	}
	for _, gap := range gaps {
		fmt.Fprintf(b, "  not read, so a caller there is not listed: %s\n", gapWords(gap))
	}
	may := v.sources(syms, graph.MayCall, func(id graph.ID) bool {
		_, certain := slices.BinarySearch(sure, id) // sources sorts it
		return !certain && keep(id)
	})
	if len(may) > 0 {
		v.list(b, "may be called by", " (not certain)", may)
	}
}

// sources is every node with a pred edge into one of ids, once, sorted.
func (v impactView) sources(ids []graph.ID, pred graph.Pred, keep func(graph.ID) bool) []graph.ID {
	var out []graph.ID
	for _, id := range ids {
		for _, e := range v.s.In(id, v.rev, pred) {
			if keep(e.Src) {
				out = append(out, e.Src)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// list prints a heading with its count and the rows under it.
func (v impactView) list(b *strings.Builder, head, tail string, ids []graph.ID) {
	if len(ids) == 0 {
		fmt.Fprintf(b, "%s: none in the index\n", head)
		return
	}
	fmt.Fprintf(b, "%s %d%s:\n", head, len(ids), tail)
	for _, id := range ids[:min(len(ids), impactRows)] {
		if _, q := symName(id); q != "" {
			fmt.Fprintf(b, "  %s, %s\n", shown(q), v.place(id))
		} else {
			fmt.Fprintf(b, "  %s\n", v.place(id))
		}
	}
	if more := len(ids) - impactRows; more > 0 {
		fmt.Fprintf(b, "  and %d more\n", more)
	}
}

// fileOf is the root-relative file a node is or is declared in, "" for none.
func (v impactView) fileOf(id graph.ID) string {
	if f, ok := strings.CutPrefix(string(id), "file:"); ok {
		return f
	}
	for _, e := range v.s.In(id, v.rev, graph.Declares) {
		if f, ok := strings.CutPrefix(string(e.Src), "file:"); ok {
			return f
		}
	}
	return ""
}

// place is where a node is, as path:line where the index has the line.
func (v impactView) place(id graph.ID) string {
	f := v.fileOf(id)
	if f == "" {
		return "in no indexed file"
	}
	at := shown(v.rel(f))
	if n, ok := v.s.Node(id, v.rev); ok && n.Attrs["line"] != "" {
		at += ":" + shown(n.Attrs["line"])
	}
	return at
}

// basis says what the answer rests on: the index's commit, HEAD where that
// is another commit, each of files whose bytes are not the ones the index
// read, HEAD or a file that could not be read to tell, and that a call the
// index could not resolve is in no list. The index is a file a repository can commit, so a path in it that is not one inside
// the root is not read: whether such a file is there, and holds what the index
// says, is nothing of the repository's.
func (v impactView) basis(b *strings.Builder, commit string, files []string) {
	fmt.Fprintf(b, "index at commit %s", shown(commit))
	if head, err := headCommit(v.root); err == nil && head != noCommit && head != commit {
		fmt.Fprintf(b, "; HEAD is %s, so what changed between them is not in this answer", shown(head))
	} else if err != nil || head == noCommit && commit != noCommit {
		b.WriteString("; HEAD could not be read, so whether it is another commit is unknown")
	}
	b.WriteString("\n")
	slices.Sort(files)
	for _, f := range slices.Compact(files) {
		n, ok := v.s.Node(graph.FileID(f), v.rev)
		if !ok || n.Attrs["digest"] == "" || !fs.ValidPath(f) || !filepath.IsLocal(filepath.FromSlash(f)) {
			continue
		}
		now, err := regfile.ReadCapped(filepath.Join(v.root, filepath.FromSlash(f)), impactFileMax)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			fmt.Fprintf(b, "%s is gone since the index read it\n", shown(v.rel(f)))
		case err != nil:
			fmt.Fprintf(b, "%s could not be read, so whether it has changed since is unknown\n", shown(v.rel(f)))
		case graph.ContentDigest(now) != n.Attrs["digest"]:
			fmt.Fprintf(b, "%s has changed since the index read it\n", shown(v.rel(f)))
		}
	}
	b.WriteString("a call the index could not resolve, and a file it does not hold, are in no list here\n")
}

// symName is a symbol id's kind and qualified name (graph.SymID), "" and ""
// for a node that is no symbol.
func symName(id graph.ID) (kind, qualified string) {
	p := strings.SplitN(string(id), ":", 5)
	if len(p) < 5 || p[0] != "sym" {
		return "", ""
	}
	return p[3], p[4]
}

// unitPath is a unit id's path (graph.UnitID), "" for a node that is none.
func unitPath(id graph.ID) string {
	p := strings.SplitN(string(id), ":", 3)
	if len(p) < 3 || p[0] != "unit" {
		return ""
	}
	return p[2]
}

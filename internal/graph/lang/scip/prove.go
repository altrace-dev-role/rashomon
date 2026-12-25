package scip

import (
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
)

// The confidence of an edge that is not proven: to a symbol of a file that
// changed since the index was written, found by its name; and to each
// method that implements the one a call names.
const (
	confNamed = 0.9
	confMay   = 0.5
)

// target is the declaration a symbol of the index is: its id, and whether
// it was found where the index has it, in a file as it stands.
type target struct {
	id     graph.ID
	proven bool
}

// prover joins what the documents say into records.
type prover struct {
	r       Resolver
	rev     graph.Rev
	sources []*source
	modules map[string]string      // a file, by its symbol
	targets map[string]target      // a declaration, by its symbol
	impls   map[string][]string    // the symbols that implement one
	seen    map[string]bool        // an edge written, by its ends and predicate
	weak    map[string]*graph.Edge // of those, each written by name
	renamed map[string]bool        // a symbol and a line of it with a call the index has under another name
	out     []graph.Record
}

// prove is recs with each record the index confirms made proven, and the
// uses it binds.
func (p *prover) prove(recs []graph.Record) []graph.Record {
	for _, s := range p.sources {
		p.define(s)
	}
	for _, s := range p.sources {
		if s.current {
			p.uses(s)
		}
	}
	for _, s := range p.sources {
		for _, im := range s.doc.impls {
			from, ok := p.targets[im.from]
			to, both := p.targets[im.to]
			if ok && both {
				p.edge(from.id, graph.ResolvesTo, to.id, from.proven && to.proven, nil)
			}
		}
	}
	return append(p.confirm(recs), p.out...)
}

// define finds the declaration of each symbol a document defines: by its
// place in a file as it stands, by its name in one that changed.
func (p *prover) define(s *source) {
	if s.module != "" {
		p.modules[s.module] = s.doc.path
	}
	for _, o := range s.doc.occs {
		if !o.def || local(o.symbol) || o.at.empty() {
			continue
		}
		var d treesit.Decl
		var ok bool
		if s.current {
			if a, b, in := s.bytes(o.at); in {
				d, ok = s.at(o.at.line, s.spelling(a, b))
			}
		} else {
			d, ok = s.byName(o.symbol)
		}
		if !ok {
			continue
		}
		if id, in := p.r.Symbol(s.doc.path, d); in && !p.targets[o.symbol].proven {
			p.targets[o.symbol] = target{id, s.current}
		}
	}
	for _, im := range s.doc.impls {
		p.impls[im.to] = append(p.impls[im.to], im.from)
	}
}

// byName is the declaration whose name, with those of what it lies in, a
// symbol of the file spells.
func (s *source) byName(symbol string) (treesit.Decl, bool) {
	rest, ok := strings.CutPrefix(symbol, s.module)
	ds, spelled := parts(rest)
	if s.module == "" || !ok || !spelled {
		return treesit.Decl{}, false
	}
	names := make([]string, len(ds))
	for i := range ds {
		names[i] = written(ds, i)
	}
	i, ok := s.quals[strings.Join(names, ".")]
	if !ok {
		return treesit.Decl{}, false
	}
	return s.decls[i], true
}

// find is the declaration a symbol is, or the nearest around it that is
// one: a field is its class's. exact is false for the second.
func (p *prover) find(symbol string) (t target, exact, ok bool) {
	if t, ok := p.targets[symbol]; ok {
		return t, true, true
	}
	ds, spelled := descriptors(symbol)
	for n := len(ds) - 1; spelled && n > 0; n-- {
		symbol = symbol[:ds[n].at]
		if t, ok := p.targets[symbol]; ok {
			return t, false, true
		}
	}
	return target{}, false, false
}

// uses writes an edge for each use a file's document binds to a
// declaration of the repository, from the declaration around it, or from
// the file for one outside every declaration. A use whose place does not spell
// what it is of is written by name (source.spells, source.names).
func (p *prover) uses(s *source) {
	file := graph.FileID(s.doc.path)
	for _, o := range s.doc.occs {
		if o.def || local(o.symbol) {
			continue
		}
		at, end, in := s.bytes(o.at)
		if !in {
			continue
		}
		if rel, ok := p.modules[o.symbol]; ok {
			if m, ok := p.r.Module(rel); ok && rel != s.doc.path {
				p.edge(file, graph.Imports, m, s.names(rel, at, end), nil)
			}
			continue
		}
		src := file
		if d, ok := s.around(at); ok {
			src, _ = p.r.Symbol(s.doc.path, d)
		}
		line, said := strconv.Itoa(o.at.line+1), s.spells(o.symbol, at, end)
		called := map[string]string{"line": line}
		argc, call := s.calls[at]
		if call && argc >= 0 {
			called["argc"] = strconv.Itoa(argc)
		}
		if call && !said {
			p.renamed[string(src)+" "+line] = true
		}
		if t, exact, ok := p.find(o.symbol); ok {
			if call && exact {
				p.edge(src, graph.Calls, t.id, t.proven && said, called)
			} else {
				p.edge(src, graph.References, t.id, t.proven && said, map[string]string{"line": line})
			}
		}
		if call {
			for _, im := range p.impls[o.symbol] {
				if t, ok := p.targets[im]; ok {
					p.edge(src, graph.MayCall, t.id, false, called)
				}
			}
		}
	}
}

// edge writes one edge between two symbols, the first of its ends and
// predicate, or the first proven where those before it were by name; one from a
// symbol to itself says nothing and is not written.
func (p *prover) edge(src graph.ID, pred graph.Pred, dst graph.ID, proven bool, attrs map[string]string) {
	key := string(src) + " " + string(pred) + " " + string(dst)
	if e := p.weak[key]; e != nil && proven {
		e.Tier, e.Conf, e.Attrs = graph.Proven, 1.0, attrs
		delete(p.weak, key)
	}
	if src == dst || p.seen[key] {
		return
	}
	p.seen[key] = true
	tier, conf := graph.Proven, 1.0
	switch {
	case pred == graph.MayCall:
		tier, conf = graph.Algorithmic, confMay
	case !proven:
		tier, conf = graph.Algorithmic, confNamed
	}
	e := &graph.Edge{Src: src, Pred: pred, Dst: dst, Attrs: attrs, Tier: tier, Conf: conf, Rev: p.rev, Prov: prov()}
	if pred != graph.MayCall && !proven {
		p.weak[key] = e
	}
	p.out = append(p.out, graph.Record{Edge: e})
}

func prov() graph.Prov { return graph.Prov{Extractor: provExtractor, Version: provVersion} }

// confirm makes proven each of treesit's records the documents confirm: a
// file whose document describes it, with its place in its unit, and each
// declaration the document defines. An import both found is written once,
// proven. A call treesit read by name out of a file that has a document is
// dropped: the index has said every call of a file as it stands, and what
// one changed since calls is told as not known (staleReason). One on a line
// where the index has a call under another name is kept as it was, by name: it
// may be what stands there now.
func (p *prover) confirm(recs []graph.Record) []graph.Record {
	told := map[graph.ID]bool{} // a file with a document, or a symbol of one
	for _, s := range p.sources {
		told[graph.FileID(s.doc.path)] = true
		for _, d := range s.decls {
			if id, ok := p.r.Symbol(s.doc.path, d); ok {
				told[id] = true
			}
		}
	}
	held := map[graph.ID]bool{} // a file, its module, or a symbol of one
	for _, s := range p.sources {
		if s.current {
			held[graph.FileID(s.doc.path)] = true
			if m, ok := p.r.Module(s.doc.path); ok {
				held[m] = true
			}
		}
	}
	for _, t := range p.targets {
		if t.proven {
			held[t.id] = true
		}
	}
	kept := recs[:0]
	for _, r := range recs {
		switch {
		case r.Node != nil && held[r.Node.ID]:
			r.Node.Tier, r.Node.Conf, r.Node.Prov = graph.Proven, 1.0, prov()
		case r.Edge == nil:
		case r.Edge.Pred == graph.Imports && p.seen[string(r.Edge.Src)+" "+string(graph.Imports)+" "+string(r.Edge.Dst)]:
			continue
		case r.Edge.Pred == graph.Calls && p.renamed[string(r.Edge.Src)+" "+r.Edge.Attrs["line"]] &&
			!p.seen[string(r.Edge.Src)+" "+string(graph.Calls)+" "+string(r.Edge.Dst)]:
		case r.Edge.Pred == graph.Calls && told[r.Edge.Src]:
			continue
		case r.Edge.Pred == graph.Contains && held[r.Edge.Dst], r.Edge.Pred == graph.Declares && held[r.Edge.Src] && held[r.Edge.Dst]:
			r.Edge.Tier, r.Edge.Conf, r.Edge.Prov = graph.Proven, 1.0, prov()
		}
		kept = append(kept, r)
	}
	return kept
}

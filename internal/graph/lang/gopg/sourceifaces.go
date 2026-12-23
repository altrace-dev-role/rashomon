package gopg

import (
	"go/ast"
	"maps"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// standsFor is a type of the repository and an interface of it the type may
// stand behind.
type standsFor struct{ typ, iface *srcType }

// matchInterfaces finds which types may stand behind which interfaces: a
// type that has, itself or by a type it embeds, a method of each name the
// interface asks for that takes and gives as many values. No type of a
// value is compared, so each is a possibility and no fact. behind is, by
// the id of an interface's method, the methods a call of it may reach: a
// type's own, never another interface's. A generic type is not matched,
// since what it is made of is not said until it is used.
func (s *source) matchInterfaces() (found []standsFor, behind map[graph.ID][]*srcFunc) {
	having := map[string][]*srcType{}
	var ifaces []*srcType
	for _, p := range s.sorted() {
		for _, name := range slices.Sorted(maps.Keys(p.types)) {
			d := p.types[name]
			if d.spec.Assign.IsValid() || len(d.params) > 0 {
				continue
			}
			if _, ok := d.made().under().e.(*ast.InterfaceType); ok {
				ifaces = append(ifaces, d)
				continue
			}
			for m := range d.methodNames() {
				having[m] = append(having[m], d)
			}
		}
	}
	behind = map[graph.ID][]*srcFunc{}
	for _, i := range ifaces {
		asks, ok := asked(i.byName(), 0)
		if !ok || len(asks) == 0 {
			continue
		}
		for _, d := range having[asks[0].name] {
			has := d.answers(asks)
			if has == nil {
				continue
			}
			found = append(found, standsFor{typ: d, iface: i})
			for n, fn := range has {
				if !fn.abstract {
					behind[asks[n].id] = append(behind[asks[n].id], fn)
				}
			}
		}
	}
	return found, behind
}

// made is the type d's declaration spells, byName d as its name spells it.
func (d *srcType) made() texpr   { return texpr{e: d.spec.Type, in: d.in, params: d.params} }
func (d *srcType) byName() texpr { return texpr{e: d.spec.Name, in: d.in} }

// methodNames is the name of every method d may have: its own and those of
// every type it embeds, at any depth.
func (d *srcType) methodNames() map[string]bool {
	out, seen := map[string]bool{}, map[*srcType]bool{}
	for next := []*srcType{d}; len(next) > 0; {
		d := next[0]
		if next = next[1:]; seen[d] {
			continue
		}
		seen[d] = true
		for m := range d.pkg.methods[d.name] {
			out[m] = true
		}
		if x, ok := d.made().under().e.(*ast.InterfaceType); ok {
			for _, m := range fieldNames(x.Methods) {
				out[m] = true
			}
		}
		next = append(next, d.made().embeds()...)
	}
	return out
}

// askedFor is one method an interface asks for: its name and type, the
// package that spells it, and the id it has as the method of the interface
// that declares it, "" for one with no name.
type askedFor struct {
	name string
	id   graph.ID
	typ  *ast.FuncType
	pkg  *srcPkg
}

// asked is every method the interface t asks for, those of the interfaces
// it embeds among them; false where the source does not list them: it
// embeds another project's type, or is a constraint.
func asked(t texpr, depth int) ([]askedFor, bool) {
	d := t.named()
	u := t.under()
	x, ok := u.e.(*ast.InterfaceType)
	if !ok || depth >= maxTypeSteps {
		return nil, false
	}
	var out []askedFor
	for _, f := range x.Methods.List {
		if len(f.Names) == 0 {
			more, ok := asked(u.part(f.Type), depth+1)
			if !ok {
				return nil, false
			}
			out = append(out, more...)
		}
		for _, n := range f.Names {
			typ, _ := f.Type.(*ast.FuncType)
			m := askedFor{name: n.Name, typ: typ, pkg: u.in.pkg}
			if d != nil {
				m.id = graph.SymID(Lang, d.pkg.dir, "method", d.name+"."+n.Name)
			}
			out = append(out, m)
		}
	}
	return out, true
}

// answers is d's method for each one asked for, nil where one is not there
// or takes or gives another number of values. A name with no capital is the
// name of its own package's alone.
func (d *srcType) answers(asks []askedFor) []*srcFunc {
	out := make([]*srcFunc, len(asks))
	for i, m := range asks {
		fn, _ := member(d.byName(), m.name)
		if fn == nil || (fn.pkg != m.pkg && !ast.IsExported(m.name)) {
			return nil
		}
		has, ok := fn.typ.e.(*ast.FuncType)
		if !ok || m.typ == nil || has.Params.NumFields() != m.typ.Params.NumFields() || has.Results.NumFields() != m.typ.Results.NumFields() {
			return nil
		}
		out[i] = fn
	}
	return out
}

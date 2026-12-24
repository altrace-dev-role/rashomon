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
// since what it is made of is not said until it is used. An interface more
// than maxBehind types may stand behind is said nothing of, and the
// interfaces read after maxBehindAll pairs are found, or maxAnswered methods
// asked of the types tried, are not matched; nor is any where the types have
// more than maxMethodNames method names among them, since the types read
// past that are given none and a part of the types behind an interface would
// read as all of them. A method an interface has by
// one it embeds is the embedded one's to answer for: the types behind the
// larger interface are a part of those behind the smaller, and written under
// its method they would read as all of them where it is itself said nothing
// of.
func (s *source) matchInterfaces() (found []standsFor, behind map[graph.ID][]*srcFunc) {
	having, had := map[string][]*srcType{}, &methodSets{kept: map[*srcType]methodSet{}}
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
			for m := range had.of(d) {
				having[m] = append(having[m], d)
			}
		}
	}
	behind = map[graph.ID][]*srcFunc{}
	if had.spent() {
		return nil, behind
	}
	said := &asking{of: map[askKey]listed{}}
	answered := 0
	for _, i := range ifaces {
		asks, ok := said.asked(i.byName(), 0)
		if !ok || len(asks) == 0 {
			continue
		}
		var types []*srcType
		var has [][]*srcFunc
		for _, d := range having[asks[0].name] {
			if answered += len(asks); answered > maxAnswered {
				return found, behind
			}
			if fns := d.answers(asks); fns != nil {
				types, has = append(types, d), append(has, fns)
			}
			if len(types) > maxBehind {
				break
			}
		}
		if len(types) > maxBehind {
			continue
		}
		if len(found)+len(types) > maxBehindAll {
			return found, behind
		}
		for k, d := range types {
			found = append(found, standsFor{typ: d, iface: i})
			for n, fn := range has[k] {
				if !fn.abstract && asks[n].of == i {
					behind[asks[n].id] = append(behind[asks[n].id], fn)
				}
			}
		}
	}
	return found, behind
}

// maxBehind is how many types may stand behind one interface, maxBehindAll
// how many behind the interfaces of one source in all, and maxAnswered how
// many methods those interfaces may ask of the types tried for them, each
// type tried counted for every method its interface asks for. An interface
// that asks for what every type has, as one method named Close is, has every
// type behind it, and a call of its method may reach them all: a source of n
// such interfaces and n such types holds n squared pairs, each one a record
// and each tried at the cost of the methods asked. Past maxBehind the source
// says nothing of who stands behind that interface, since a part of the
// types would read as all of them; past either of the others it says nothing
// of the interfaces not yet matched. It says less, never wrong.
const (
	maxBehind    = 1 << 8
	maxBehindAll = 1 << 16
	maxAnswered  = 1 << 22
)

// made is the type d's declaration spells, byName d as its name spells it.
func (d *srcType) made() texpr   { return texpr{e: d.spec.Type, in: d.in, params: d.params} }
func (d *srcType) byName() texpr { return texpr{e: d.spec.Name, in: d.in} }

// methodSet is the names of the methods a type may have, and how many
// levels of embedded types below it they were read from.
type methodSet struct {
	names map[string]bool
	deep  int
}

// maxMethodNames is how many method names the types of one source may be
// given in all, a name counted once for each type that has it. A type has
// the methods of each type it embeds, so one type of n methods that n others
// embed is n squared names, in a file no longer than the two written out:
// ten thousand of each were a hundred million names, and gigabytes of them.
const maxMethodNames = 1 << 20

// methodSets is the methodSet of each type of one source that was read
// whole from the types themselves, and names how many names its types were
// given in all. A type others embed is otherwise read again for each of
// them.
type methodSets struct {
	kept  map[*srcType]methodSet
	names int
}

// spent is whether the types were given more than maxMethodNames names: the
// ones read after that were given none, so what the source has of who has
// which method is a part of it.
func (ms *methodSets) spent() bool { return ms.names > maxMethodNames }

// of is the name of every method d may have: its own and those of the types
// it embeds, maxTypeSteps levels of them and no farther. A line of types
// that each embed the next would otherwise be walked to its end from each of
// them, and each given the methods of all below it: the square of the line
// in steps and in names. Past the bound the source says less of what a type
// has; a type cut there is not kept, since from nearer by it reads whole,
// and one kept is used only where all it holds lies within the bound. Nor is
// one kept that holds a copy of a kept set: what is kept would then be the
// larger set again for each type that embeds it. Once the types have been
// given maxMethodNames names (spent), a type is given none.
func (ms *methodSets) of(d *srcType) map[string]bool {
	if ms.spent() {
		return nil
	}
	if was, ok := ms.kept[d]; ok {
		ms.names += len(was.names)
		return was.names
	}
	out, seen, deep := map[string]bool{}, map[*srcType]bool{d: true}, 0
	level, copied := []*srcType{d}, false
	for depth := 0; len(level) > 0 && depth < maxTypeSteps; depth++ {
		var next []*srcType
		for _, d := range level {
			if was, ok := ms.kept[d]; ok && depth+was.deep < maxTypeSteps {
				maps.Copy(out, was.names)
				deep, copied = max(deep, depth+was.deep), true
				continue
			}
			deep = max(deep, depth)
			for m := range d.pkg.methods[d.name] {
				out[m] = true
			}
			if x, ok := d.made().under().e.(*ast.InterfaceType); ok {
				for _, m := range fieldNames(x.Methods) {
					out[m] = true
				}
			}
			for _, e := range d.made().embeds() {
				if !seen[e] {
					seen[e] = true
					next = append(next, e)
				}
			}
		}
		level = next
	}
	if ms.names += len(out); ms.spent() {
		return nil
	}
	if len(level) == 0 && !copied {
		ms.kept[d] = methodSet{names: out, deep: deep}
	}
	return out
}

// maxMayCalls is how many calls through an interface the functions of one
// source may be said to reach in all. Each function that calls an
// interface's method may reach every method behind it, maxBehind of them: a
// source of n such functions holds n times maxBehind records, as many as
// its length many times over. A call whose methods the budget has no room
// for is said nothing of, as is every one after it: a part of the methods
// would read as all of them. It says less, never wrong.
const maxMayCalls = 1 << 18

// reach writes that id, which calls an interface's method, may call each of
// fns, the methods behind it: all of them or, past maxMayCalls, none.
func (w *srcRecords) reach(id graph.ID, fns []*srcFunc) {
	if w.mays+len(fns) > maxMayCalls {
		w.mays = maxMayCalls
		return
	}
	w.mays += len(fns)
	for _, fn := range fns {
		w.may(id, graph.MayCall, fn.id())
	}
}

// askedFor is one method an interface asks for: its name and type, the
// package that spells it, the interface that declares it, nil for one with
// no name, and the id it has as that one's method, "" for none.
type askedFor struct {
	name string
	id   graph.ID
	typ  *ast.FuncType
	pkg  *srcPkg
	of   *srcType
}

// maxAsked is how many methods one interface may ask for, those of the
// interfaces it embeds counted once for each way it embeds them, and
// maxAskedAll how many the interfaces of one source may ask for in all. An
// interface that embeds two which embed the same two, and so on down, asks
// for twice as many at each level, and a long line of interfaces that each
// embed the next for as many each as there are below it: past either bound
// the source does not say what an interface asks for, and says less, never
// wrong.
const (
	maxAsked    = 1 << 12
	maxAskedAll = 1 << 20
)

// askKey is one interface that asks for methods: the type that declares it,
// nil where none does, and the interface it is made of.
type askKey struct {
	d *srcType
	x *ast.InterfaceType
}

// listed is what one interface asks for, ok false where the source does
// not list it.
type listed struct {
	asks []askedFor
	ok   bool
}

// asking is what the interfaces of one source ask for, each read once: an
// interface others embed is otherwise read again for each of them, and one
// embedded so at every level once for each way down to it. total is how
// many methods they ask for in all, and deep whether the one being read
// was cut at maxTypeSteps.
type asking struct {
	of    map[askKey]listed
	total int
	deep  bool
}

// asked is every method the interface t asks for, those of the interfaces
// it embeds among them; false where the source does not list them: it
// embeds another project's type or itself, is a constraint, or asks for
// more than maxAsked. What it says of an interface is kept, but for one cut
// at maxTypeSteps, which read from nearer by may be listed whole.
func (a *asking) asked(t texpr, depth int) ([]askedFor, bool) {
	d, u := t.named(), t.under()
	x, ok := u.e.(*ast.InterfaceType)
	if !ok {
		return nil, false
	}
	k := askKey{d: d, x: x}
	if was, ok := a.of[k]; ok {
		return was.asks, was.ok
	}
	if depth == 0 {
		a.deep = false
	}
	if depth >= maxTypeSteps {
		a.deep = true
		return nil, false
	}
	a.of[k] = listed{} // what embeds itself is not listed
	out, ok := a.list(d, u, x, depth)
	if a.deep {
		delete(a.of, k)
		return nil, false
	}
	if !ok || len(out) > maxAsked || a.total+len(out) > maxAskedAll {
		out, ok = nil, false
	}
	a.total += len(out)
	a.of[k] = listed{asks: out, ok: ok}
	return out, ok
}

// list is asked for the interface x that u spells and d declares, read
// where it is written.
func (a *asking) list(d *srcType, u texpr, x *ast.InterfaceType, depth int) ([]askedFor, bool) {
	var out []askedFor
	for _, f := range x.Methods.List {
		if len(f.Names) == 0 {
			more, ok := a.asked(u.part(f.Type), depth+1)
			if !ok {
				return nil, false
			}
			if out = append(out, more...); len(out) > maxAsked {
				return nil, false
			}
		}
		for _, n := range f.Names {
			typ, _ := f.Type.(*ast.FuncType)
			m := askedFor{name: n.Name, typ: typ, pkg: u.in.pkg, of: d}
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

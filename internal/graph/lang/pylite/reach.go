package pylite

import (
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// fileRef is where a name in one file is looked up: the file's unit, its
// module, and its imports with relative ones resolved (resolveRelative).
type fileRef struct {
	unit    Unit
	mod     string
	imports map[string]importRef
}

// classKey is the table's key of the class whose qualified name, its module
// and its class path joined by dots, is qual in the unit whose Path is unit.
func classKey(unit, qual string) string { return unit + "\x00" + qual }

// classInfo is one class of the table: where it is declared, the file its
// names are looked up in (from), its bases as scan read them, the names of
// the methods its own body defines, and its attribute binds by name. Those
// are the binds of its body outside its defs, those of self.name in its
// methods, and a class nested in its body, kept as a bind no rule follows.
// params is the parameters of each method its body defines, nil for one it
// defines twice.
type classInfo struct {
	unit, mod, path string
	from            fileRef
	bases           []string
	methods         map[string]bool
	attrs           map[string][]bind
	params          map[string]*paramSet
}

// paramSet is one method's parameters as a rule reads them: their names in
// order, each one's annotation by name (annotation), "?" when the method's
// body binds the name again, and how many from the first a positional
// argument can take (def.pos).
type paramSet struct {
	names []string
	anns  map[string]string
	pos   int
}

// newParamSet is the paramSet of d, as scan read it.
func newParamSet(d def) *paramSet {
	ps := &paramSet{names: d.params, anns: map[string]string{}, pos: d.pos}
	for i, p := range d.params {
		ps.anns[p] = "?"
		if i < len(d.anns) {
			ps.anns[p] = d.anns[i]
		}
	}
	return ps
}

// table is every class of the files read in one pass, by classKey, and the
// method order of each, made when first asked (order). A key two files
// declare, as a module's .py file and its package's __init__.py may, maps
// to nil: no call resolves to either, and no base is either. injected is
// the classes the constructor calls of the files pass for a parameter of a
// class's __init__ (inject), by the class's key and the parameter's name
// joined by \x00.
type table struct {
	r        Resolver
	classes  map[string]*classInfo
	orders   map[string]order
	injected map[string][]string
}

// newTable is the table of the classes files declare, with the methods and
// the attribute binds of each, in the file that declares it. A class one
// file declares twice, as in the two branches of an if, has the methods
// and the binds of both, and its bases when both write the same ones, else
// one base no class is. A parameter a method's body binds again, as a name
// that is not self's attribute, is annotated "?" in its paramSet.
func newTable(r Resolver, files []scanned) *table {
	t := &table{r: r, classes: map[string]*classInfo{}, orders: map[string]order{}, injected: map[string][]string{}}
	declared := map[string]string{}
	for _, s := range files {
		from := fileRef{unit: s.u, mod: s.mod, imports: s.f.imports}
		for _, c := range s.f.classes {
			k := classKey(s.u.Path, s.mod+"."+c.path)
			if rel, seen := declared[k]; seen {
				switch prev := t.classes[k]; {
				case rel != s.rel:
					t.classes[k] = nil
				case prev != nil && !slices.Equal(prev.bases, c.bases):
					prev.bases = []string{""}
				}
				continue
			}
			declared[k] = s.rel
			t.classes[k] = &classInfo{unit: s.u.Path, mod: s.mod, path: c.path, from: from, bases: c.bases,
				methods: map[string]bool{}, attrs: map[string][]bind{}, params: map[string]*paramSet{}}
		}
	}
	for _, s := range files {
		own := func(path string) *classInfo {
			k := classKey(s.u.Path, s.mod+"."+path)
			if declared[k] != s.rel {
				return nil
			}
			return t.classes[k]
		}
		for _, d := range s.f.defs {
			if d.class == "" {
				continue
			}
			if c := own(d.class); c != nil {
				c.methods[d.name] = true
				if _, dup := c.params[d.name]; dup {
					c.params[d.name] = nil
				} else {
					c.params[d.name] = newParamSet(d)
				}
			}
		}
		for _, b := range s.f.binds {
			path := b.scope
			dot := strings.LastIndex(b.scope, ".")
			switch {
			case b.inClass:
			case b.self:
				if dot < 0 {
					continue
				}
				path = b.scope[:dot]
			default:
				if dot < 0 {
					continue
				}
				if c := own(b.scope[:dot]); c != nil {
					if ps := c.params[b.scope[dot+1:]]; ps != nil {
						if _, ok := ps.anns[b.name]; ok {
							ps.anns[b.name] = "?"
						}
					}
				}
				continue
			}
			if c := own(path); c != nil {
				c.attrs[b.name] = append(c.attrs[b.name], b)
			}
		}
		for _, cd := range s.f.classes {
			dot := strings.LastIndex(cd.path, ".")
			if dot < 0 {
				continue
			}
			if c := own(cd.path[:dot]); c != nil {
				n := cd.path[dot+1:]
				c.attrs[n] = append(c.attrs[n], bind{scope: cd.path[:dot], inClass: true, name: n, line: cd.line})
			}
		}
	}
	return t
}

// inject reads into injected what each call in files that names a class of
// the table (class) passes for a parameter of that class's __init__, when
// the class's own body defines __init__ once and the parameter has no
// annotation: an argument by place past the first parameter and before
// def.pos, or by keyword, that is a constructor of a class the table holds,
// or a local every binding of which is one (localClasses), adds each such
// class once. Any other argument adds nothing. Only Extract calls it: the
// calls that construct a class may be in any file.
func (t *table) inject(files []scanned) {
	for _, s := range files {
		x := newReach(t, s)
		for _, c := range s.f.calls {
			k, ok := t.class(x.from, c.name)
			if !ok {
				continue
			}
			ps := t.classes[k].params["__init__"]
			if ps == nil {
				continue
			}
			n := 0
			for _, a := range c.args {
				p := a.kw
				if p == "" {
					n++
					if n >= ps.pos {
						continue
					}
					p = ps.names[n]
				}
				if ann, ok := ps.anns[p]; !ok || ann != "" {
					continue
				}
				var keys []string
				switch a.val {
				case valCtor:
					if ck, ok := t.class(x.from, a.ref); ok {
						keys = []string{ck}
					}
				case valName:
					keys = x.localClasses(c.caller, a.ref)
				}
				ik := k + "\x00" + p
				for _, ck := range keys {
					if !slices.Contains(t.injected[ik], ck) {
						t.injected[ik] = append(t.injected[ik], ck)
					}
				}
			}
		}
	}
}

// class is the key of the class a dotted name in file from names, when the
// table holds it: a class of the file's own module first, else through the
// longest prefix of the name that the file imports. Through import mod the
// rest of the name is under mod; through a from-import of a module (owner
// and IsModule) it is under that module; through any other from-import the
// imported name and the rest are under the import's module. The unit is the
// one the import resolves to (owner).
func (t *table) class(from fileRef, name string) (string, bool) {
	if k := classKey(from.unit.Path, from.mod+"."+name); t.classes[k] != nil {
		return k, true
	}
	for head := name; ; {
		if im, ok := from.imports[head]; ok {
			return t.imported(from, im, strings.TrimPrefix(name[len(head):], "."))
		}
		dot := strings.LastIndex(head, ".")
		if dot < 0 {
			return "", false
		}
		head = head[:dot]
	}
}

// imported is the key of the class rest names through import im in file
// from (class), when the table holds it.
func (t *table) imported(from fileRef, im importRef, rest string) (string, bool) {
	mod, qual := im.module, rest
	switch {
	case im.attr == "":
	case t.r.isModule(from.unit, im.module+"."+im.attr):
		mod = im.module + "." + im.attr
	case rest == "":
		qual = im.attr
	default:
		qual = im.attr + "." + rest
	}
	if qual == "" {
		return "", false
	}
	up, known := t.r.owner(from.unit, mod)
	if !known {
		return "", false
	}
	k := classKey(up, mod+"."+qual)
	if t.classes[k] == nil {
		return "", false
	}
	return k, true
}

// method is the symbol of method m of the class at key, when the class's
// own body defines m: the id the declaring file writes for it (symbols).
func (t *table) method(key, m string) (graph.ID, bool) {
	c := t.classes[key]
	if c == nil || !c.methods[m] {
		return "", false
	}
	return graph.SymID(Lang, c.unit, "method", c.mod+"."+c.path+"."+m), true
}

// order is the method order of a class as far as it is known: keys holds
// the class, then each class Python's C3 puts after it (merge), every one a
// class of the table. open is true when what follows is not known: a base
// the table does not hold, or a class that may come after it, ends the
// order. bad is true when no order can be made: for a class that is its own
// base through the table, a class with such a base, or one whose bases C3
// cannot merge, which Python refuses at its definition. A bad order holds
// the class alone and is open.
type order struct {
	keys      []string
	open, bad bool
}

// order is the method order of the class at key, made once. Each base is
// resolved in the file that declares the class: a dotless name in a nested
// class first as a class of the body it is written in, where Python reads
// it, and else as any name is (class). object is left out. A base the table
// does not hold is an opaque entry, one no lookup passes.
func (t *table) order(key string) order {
	if o, ok := t.orders[key]; ok {
		return o
	}
	c := t.classes[key]
	if c == nil {
		return order{bad: true}
	}
	bad := order{keys: []string{key}, open: true, bad: true}
	// A base that leads back to key while its order is made finds it bad.
	t.orders[key] = bad
	var seqs []seq
	var written []string
	for i, b := range c.bases {
		if b == "object" {
			continue
		}
		k, ok := t.base(c, b)
		if !ok {
			op := "\x01" + key + "\x00" + strconv.Itoa(i)
			seqs = append(seqs, seq{keys: []string{op}, open: true})
			written = append(written, op)
			continue
		}
		o := t.order(k)
		if o.bad {
			return bad
		}
		keys := slices.Clone(o.keys)
		if o.open {
			keys = append(keys, "\x01\x01"+k)
		}
		seqs = append(seqs, seq{keys: keys, open: o.open})
		written = append(written, k)
	}
	after, open, ok := merge(append(seqs, seq{keys: written}))
	o := bad
	if ok {
		o = order{keys: append([]string{key}, after...), open: open}
	}
	t.orders[key] = o
	return o
}

// base is the key of base b of class c, when the table holds it (order).
func (t *table) base(c *classInfo, b string) (string, bool) {
	if b == "" {
		return "", false
	}
	if dot := strings.LastIndex(c.path, "."); dot >= 0 && !strings.Contains(b, ".") {
		if k := classKey(c.unit, c.mod+"."+c.path[:dot]+"."+b); t.classes[k] != nil {
			return k, true
		}
	}
	return t.class(c.from, b)
}

// seq is one list C3 merges: the order of one base, or the bases as the
// class writes them. An open seq ends in an opaque entry, a key that starts
// with \x01: a base the table does not hold, or the end of what is known of
// a base's order. No class key starts with \x01.
type seq struct {
	keys []string
	open bool
}

// merge is C3's merge of seqs as far as it is certain, with whether it
// stopped short (open) and false when C3 can take no head. Each step takes
// the first head, in the order of seqs, that is in no seq's tail, and drops
// it from the head of each seq. It stops when that head is opaque, or when
// an open seq may hold it in the part that is not known (certain), as the
// true merge could then take it later.
func merge(seqs []seq) ([]string, bool, bool) {
	var out []string
	for {
		live := seqs[:0]
		for _, s := range seqs {
			if len(s.keys) > 0 {
				live = append(live, s)
			}
		}
		seqs = live
		if len(seqs) == 0 {
			return out, false, true
		}
		h := ""
		for _, s := range seqs {
			if !inTail(seqs, s.keys[0]) {
				h = s.keys[0]
				break
			}
		}
		switch {
		case h == "":
			return nil, false, false
		case strings.HasPrefix(h, "\x01") || !certain(seqs, h):
			return out, true, true
		}
		out = append(out, h)
		for i := range seqs {
			if seqs[i].keys[0] == h {
				seqs[i].keys = seqs[i].keys[1:]
			}
		}
	}
}

// inTail reports whether any seq holds h past its head.
func inTail(seqs []seq, h string) bool {
	for _, s := range seqs {
		if slices.Contains(s.keys[1:], h) {
			return true
		}
	}
	return false
}

// certain reports whether no open seq can hold h in its part that is not
// known: for each open seq that does not hold h, some seq holds h before
// that seq's opaque last entry. Python's order keeps the order of every seq,
// so h written before an opaque base is no class that base inherits.
func certain(seqs []seq, h string) bool {
	for _, s := range seqs {
		if !s.open || slices.Contains(s.keys, h) {
			continue
		}
		last := s.keys[len(s.keys)-1]
		if !slices.ContainsFunc(seqs, func(o seq) bool {
			i, j := slices.Index(o.keys, h), slices.Index(o.keys, last)
			return i >= 0 && j > i
		}) {
			return false
		}
	}
	return true
}

// lookup is the symbol of method m by the order of the class at key: the
// first class there, from index from on, whose own body defines m, and
// whether that class is past the class itself. It is no symbol when the
// order ends first, an opaque entry or a bad order included, or when a
// class before it binds m another way, by an attribute of its body or of
// self or by a nested class, which Python may find first.
func (t *table) lookup(key, m string, from int) (graph.ID, bool, bool) {
	for i, k := range t.order(key).keys {
		c := t.classes[k]
		if len(c.attrs[m]) > 0 {
			return "", false, false
		}
		if i >= from && c.methods[m] {
			id, ok := t.method(k, m)
			return id, ok, i > 0
		}
	}
	return "", false, false
}

// attrClasses are the keys of the classes attribute a of an instance of the
// class at key may be an instance of, each once, in the order read, and
// whether they are uncertain: when every binding of a in each class of the
// order, in its body and in each of its methods, is None or gives a class
// the table holds. A constructor gives its class, uncertain when it is bound
// past the class itself in its order. A body's annotation with no value, as
// the dataclass field store: Store, gives the class it names, and self.a
// set to a parameter gives what the parameter may be (passed), both
// uncertain. Each name resolves in the file of the class that holds the
// binding. Any other binding, one that gives no class, or a method a in one
// of those classes, which may be a property, gives none.
func (t *table) attrClasses(key, a string) ([]string, bool) {
	var keys []string
	unsure := false
	for i, ck := range t.order(key).keys {
		c := t.classes[ck]
		if c.methods[a] {
			return nil, false
		}
		for _, b := range c.attrs[a] {
			var got []string
			switch {
			case b.val == valNone:
				continue
			case b.val == valCtor || b.val == valAnnot:
				if k, ok := t.class(c.from, b.ref); ok {
					got = []string{k}
				}
				unsure = unsure || i > 0 || b.val == valAnnot
			case b.val == valName && b.self:
				got = t.passed(ck, c, b)
				unsure = true
			}
			if len(got) == 0 {
				return nil, false
			}
			for _, k := range got {
				if !slices.Contains(keys, k) {
					keys = append(keys, k)
				}
			}
		}
	}
	return keys, unsure
}

// passed are the keys of the classes the parameter self is set to in bind b
// of class c, at key ck, may be an instance of: the class its annotation
// names in any method, and in __init__, for a parameter with no annotation,
// what the constructor calls pass for it (inject). None for a parameter the
// method binds again or annotates any other way, for the first parameter,
// self itself, or for a method c defines twice.
func (t *table) passed(ck string, c *classInfo, b bind) []string {
	dot := strings.LastIndex(b.scope, ".")
	if dot < 0 {
		return nil
	}
	m := b.scope[dot+1:]
	ps := c.params[m]
	if ps == nil || len(ps.names) == 0 || b.ref == ps.names[0] {
		return nil
	}
	ann, ok := ps.anns[b.ref]
	switch {
	case !ok || ann == "?":
		return nil
	case ann != "":
		if k, ok := t.class(c.from, ann); ok {
			return []string{k}
		}
		return nil
	case m == "__init__":
		return t.injected[ck+"\x00"+b.ref]
	}
	return nil
}

// reach is what a call in one file is followed through past its name: the
// table, the file, and each def's local binds, parameters, and parameter
// annotations by name (annotation), none for a def key the file defines
// twice.
type reach struct {
	t      *table
	from   fileRef
	locals map[string]map[string][]bind
	params map[string]map[string]bool
	anns   map[string]map[string]string
}

// newReach is the reach of the calls of file s through table t.
func newReach(t *table, s scanned) *reach {
	x := &reach{t: t, from: fileRef{unit: s.u, mod: s.mod, imports: s.f.imports},
		locals: map[string]map[string][]bind{}, params: map[string]map[string]bool{}, anns: map[string]map[string]string{}}
	for _, d := range s.f.defs {
		k := d.key()
		if x.params[k] == nil {
			x.params[k] = map[string]bool{}
		}
		for _, p := range d.params {
			x.params[k][p] = true
		}
		_, dup := x.anns[k]
		x.anns[k] = map[string]string{}
		for i, p := range d.params {
			if !dup && i < len(d.anns) {
				x.anns[k][p] = d.anns[i]
			}
		}
	}
	for _, b := range s.f.binds {
		if !b.inClass && !b.self {
			addBind(x.locals, b.scope, b)
		}
	}
	return x
}

// addBind appends b to m[scope][b.name].
func addBind(m map[string]map[string][]bind, scope string, b bind) {
	if m[scope] == nil {
		m[scope] = map[string][]bind{}
	}
	m[scope][b.name] = append(m[scope][b.name], b)
}

// classOf is the key of the class at path in the file.
func (x *reach) classOf(path string) string {
	return classKey(x.from.unit.Path, x.from.mod+"."+path)
}

// past is method m of the first class past the class at path in its order
// that defines it, an uncertain edge (lookup), or none.
func (x *reach) past(path, m string) ([]graph.ID, bool) {
	if id, ok, _ := x.t.lookup(x.classOf(path), m, 1); ok {
		return []graph.ID{id}, true
	}
	return nil, false
}

// localClasses are the keys of the classes local name of def caller may be
// an instance of, each once, in the order read: when name is no parameter
// of caller and every binding of it in caller's body is a constructor of a
// class the table holds. Any other binding gives none.
func (x *reach) localClasses(caller, name string) []string {
	bs := x.locals[caller][name]
	if len(bs) == 0 || x.params[caller][name] {
		return nil
	}
	var keys []string
	for _, b := range bs {
		if b.val != valCtor {
			return nil
		}
		k, ok := x.t.class(x.from, b.ref)
		if !ok {
			return nil
		}
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

// paramClass is the key of the class parameter name of def caller is
// annotated with, as Store in def run(store: Store), when the annotation is
// one dotted name of a class the table holds and caller's body binds name
// nowhere again; none otherwise.
func (x *reach) paramClass(caller, name string) []string {
	a := x.anns[caller][name]
	if a == "" || a == "?" || len(x.locals[caller][name]) > 0 {
		return nil
	}
	if k, ok := x.t.class(x.from, a); ok {
		return []string{k}
	}
	return nil
}

// each is method m by the order of each class at keys (lookup), each symbol
// once, and whether they are uncertain: when there are several keys, or
// when m is defined past one of those classes.
func (x *reach) each(keys []string, m string) ([]graph.ID, bool) {
	unsure := len(keys) > 1
	var ids []graph.ID
	for _, k := range keys {
		if id, ok, past := x.t.lookup(k, m, 0); ok && !slices.Contains(ids, id) {
			ids = append(ids, id)
			unsure = unsure || past
		}
	}
	return ids, unsure
}

package pylite

import (
	"slices"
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

// classInfo is one class of the table: where it is declared and the names
// of the methods its own body defines.
type classInfo struct {
	unit, mod, path string
	methods         map[string]bool
}

// table is every class of the files read in one pass, by classKey. A key
// two files declare, as a module's .py file and its package's __init__.py
// may, maps to nil: no call resolves to either.
type table struct {
	r       Resolver
	classes map[string]*classInfo
}

// newTable is the table of the classes files declare, with the methods of
// each: the defs whose class is its path, in the file that declares it.
func newTable(r Resolver, files []scanned) table {
	t := table{r: r, classes: map[string]*classInfo{}}
	declared := map[string]string{}
	for _, s := range files {
		for _, c := range s.f.classes {
			k := classKey(s.u.Path, s.mod+"."+c.path)
			if rel, seen := declared[k]; seen {
				if rel != s.rel {
					t.classes[k] = nil
				}
				continue
			}
			declared[k] = s.rel
			t.classes[k] = &classInfo{unit: s.u.Path, mod: s.mod, path: c.path, methods: map[string]bool{}}
		}
	}
	for _, s := range files {
		for _, d := range s.f.defs {
			if d.class == "" {
				continue
			}
			k := classKey(s.u.Path, s.mod+"."+d.class)
			if c := t.classes[k]; c != nil && declared[k] == s.rel {
				c.methods[d.name] = true
			}
		}
	}
	return t
}

// class is the key of the class a dotted name in file from names, when the
// table holds it: a class of the file's own module first, else through the
// longest prefix of the name that the file imports. Through import mod the
// rest of the name is under mod; through a from-import of a module (owner
// and IsModule) it is under that module; through any other from-import the
// imported name and the rest are under the import's module. The unit is the
// one the import resolves to (owner).
func (t table) class(from fileRef, name string) (string, bool) {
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
func (t table) imported(from fileRef, im importRef, rest string) (string, bool) {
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
func (t table) method(key, m string) (graph.ID, bool) {
	c := t.classes[key]
	if c == nil || !c.methods[m] {
		return "", false
	}
	return graph.SymID(Lang, c.unit, "method", c.mod+"."+c.path+"."+m), true
}

// reach is what a call in one file is followed through past its name: the
// table, the file, each def's local binds and parameters, and each class's
// attribute binds. A class's attribute binds are those of its body outside
// its defs and those of self.name in its methods, a method's class being
// its key up to the last dot.
type reach struct {
	t      table
	from   fileRef
	locals map[string]map[string][]bind
	attrs  map[string]map[string][]bind
	params map[string]map[string]bool
}

// newReach is the reach of the calls of file s through table t.
func newReach(t table, s scanned) *reach {
	x := &reach{t: t, from: fileRef{unit: s.u, mod: s.mod, imports: s.f.imports},
		locals: map[string]map[string][]bind{}, attrs: map[string]map[string][]bind{}, params: map[string]map[string]bool{}}
	for _, d := range s.f.defs {
		k := d.key()
		if x.params[k] == nil {
			x.params[k] = map[string]bool{}
		}
		for _, p := range d.params {
			x.params[k][p] = true
		}
	}
	for _, b := range s.f.binds {
		switch {
		case b.inClass:
			addBind(x.attrs, b.scope, b)
		case b.self:
			if dot := strings.LastIndex(b.scope, "."); dot >= 0 {
				addBind(x.attrs, b.scope[:dot], b)
			}
		default:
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

// localClass is the key of the class local name of def caller is an
// instance of: when name is no parameter of caller and every binding of it
// in caller's body is a constructor of one class the table holds.
func (x *reach) localClass(caller, name string) (string, bool) {
	bs := x.locals[caller][name]
	if len(bs) == 0 || x.params[caller][name] {
		return "", false
	}
	key := ""
	for _, b := range bs {
		if b.val != valCtor {
			return "", false
		}
		k, ok := x.t.class(x.from, b.ref)
		if !ok || (key != "" && k != key) {
			return "", false
		}
		key = k
	}
	return key, true
}

// attrClasses are the keys of the classes attribute name of class cls may
// be an instance of, each once, in the order of their first binding: when
// every binding of it, in cls's class body and in each of its methods, is
// a constructor of a class the table holds or None. Any other binding, or a
// constructor of a name the table does not hold, gives none.
func (x *reach) attrClasses(cls, name string) []string {
	var keys []string
	for _, b := range x.attrs[cls][name] {
		switch b.val {
		case valNone:
			continue
		case valCtor:
		default:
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

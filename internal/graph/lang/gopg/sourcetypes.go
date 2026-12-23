package gopg

import (
	"go/ast"
	"slices"
)

// maxTypeSteps bounds how far one type or one value is followed, so a
// chain a file could spell without end, or a type declared by itself, is a
// type not known. Past it the source says less, never wrong.
const maxTypeSteps = 32

// texpr is a type as the source spells it, the file it is spelled in, whose
// imports give its names their meaning, and the names that are no package's
// there: type parameters, and what the function around it declares. The
// zero is a type not known.
type texpr struct {
	e      ast.Expr
	in     *srcFile
	params []string
}

// part is e, a part of t's spelling, as a type.
func (t texpr) part(e ast.Expr) texpr { return texpr{e: e, in: t.in, params: t.params} }

// decl is the type of the repository t's name declares, nil for a type
// with no name, a type parameter and a type of another project.
func (t texpr) decl() *srcType {
	switch x := t.e.(type) {
	case *ast.Ident:
		if !slices.Contains(t.params, x.Name) {
			return t.in.pkg.types[x.Name]
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && t.in.imports[id.Name] != nil && !slices.Contains(t.params, id.Name) {
			return t.in.imports[id.Name].types[x.Sel.Name]
		}
	}
	return nil
}

// bare is t with no pointer, parentheses or type arguments around it.
func (t texpr) bare() texpr {
	for {
		switch x := t.e.(type) {
		case *ast.StarExpr:
			t.e = x.X
		case *ast.ParenExpr:
			t.e = x.X
		case *ast.IndexExpr:
			t.e = x.X
		case *ast.IndexListExpr:
			t.e = x.X
		default:
			return t
		}
	}
}

// named is the declared type of the repository t is, or points to, an
// alias followed to what it names; nil for none.
func (t texpr) named() *srcType {
	for range maxTypeSteps {
		t = t.bare()
		d := t.decl()
		if d == nil || !d.spec.Assign.IsValid() {
			return d
		}
		t = texpr{e: d.spec.Type, in: d.in, params: d.params}
	}
	return nil
}

// under is what t is made of: the type its declaration spells, through
// every name of the repository, and t itself where it has none.
func (t texpr) under() texpr {
	for range maxTypeSteps {
		t = t.bare()
		d := t.decl()
		if d == nil {
			return t
		}
		t = texpr{e: d.spec.Type, in: d.in, params: d.params}
	}
	return texpr{}
}

// ranged is the types a range over t gives its key and its value; the
// value is what an index of t gives too. An iterator gives what it yields.
func (t texpr) ranged() (k, v texpr) {
	switch x := t.e.(type) {
	case *ast.IndexExpr:
		if stdName(x.X, "iter", "Seq") {
			return t.part(x.Index), texpr{}
		}
	case *ast.IndexListExpr:
		if stdName(x.X, "iter", "Seq2") && len(x.Indices) == 2 {
			return t.part(x.Indices[0]), t.part(x.Indices[1])
		}
	}
	switch u := t.under(); x := u.e.(type) {
	case *ast.FuncType:
		if takes := u.fields(x.Params); len(takes) == 1 {
			yield := takes[0].under()
			if f, ok := yield.e.(*ast.FuncType); ok {
				gives := append(yield.fields(f.Params), texpr{}, texpr{})
				return gives[0], gives[1]
			}
		}
	case *ast.ArrayType:
		return texpr{}, u.part(x.Elt)
	case *ast.Ellipsis:
		return texpr{}, u.part(x.Elt)
	case *ast.MapType:
		return u.part(x.Key), u.part(x.Value)
	case *ast.ChanType:
		return u.part(x.Value), u.part(x.Value)
	}
	return texpr{}, texpr{}
}

// stdName reports whether e names name of the standard library's package
// pkg, under its own name.
func stdName(e ast.Expr, pkg, name string) bool {
	x, ok := e.(*ast.SelectorExpr)
	if !ok || x.Sel.Name != name {
		return false
	}
	id, ok := x.X.(*ast.Ident)
	return ok && id.Name == pkg
}

// embeds is the types of the repository the struct or the interface t is
// made of embeds.
func (t texpr) embeds() []*srcType {
	u := t.under()
	var list *ast.FieldList
	switch x := u.e.(type) {
	case *ast.StructType:
		list = x.Fields
	case *ast.InterfaceType:
		list = x.Methods
	default:
		return nil
	}
	var out []*srcType
	for _, f := range list.List {
		if len(f.Names) == 0 {
			if d := u.part(f.Type).named(); d != nil {
				out = append(out, d)
			}
		}
	}
	return out
}

// plain reports whether e is a type with no field and no method: one with
// no name that is neither a struct nor an interface, or a number, a string
// or a truth value.
func plain(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType:
		return true
	case *ast.Ident:
		switch x.Name {
		case "bool", "string", "byte", "rune", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
			"float32", "float64", "complex64", "complex128":
			return true
		}
	}
	return false
}

// results is the type of each result of a function of type t.
func (t texpr) results() []texpr {
	u := t.under()
	f, ok := u.e.(*ast.FuncType)
	if !ok || f.Results == nil {
		return nil
	}
	return u.fields(f.Results)
}

// fields is the type of each name of a field list, one for a field with
// none.
func (t texpr) fields(l *ast.FieldList) []texpr {
	var out []texpr
	for _, f := range l.List {
		for range max(len(f.Names), 1) {
			out = append(out, t.part(f.Type))
		}
	}
	return out
}

// member is what name selects of a value of type t: the method, or the
// type of the field. Embedded types are searched as the language does, a
// level at a time, the shallowest first: two of one level are neither, and
// a type of another project on the way may hold the name, so nothing below
// it is an answer.
func member(t texpr, name string) (*srcFunc, texpr) {
	seen := map[*srcType]bool{}
	for level := []texpr{t}; len(level) > 0; {
		var fn *srcFunc
		var field texpr
		var next []texpr
		hits, apart := 0, false
		for _, t := range level {
			d := t.named()
			if d != nil {
				if seen[d] {
					continue
				}
				seen[d] = true
				if m := d.pkg.methods[d.name][name]; m != nil {
					fn, hits = m, hits+1
					continue
				}
			}
			var list *ast.FieldList
			u := t.under()
			switch x := u.e.(type) {
			case *ast.StructType:
				list = x.Fields
			case *ast.InterfaceType:
				list = x.Methods
			default:
				apart = apart || !plain(u.e)
				continue
			}
			for _, f := range list.List {
				if len(f.Names) == 0 {
					next = append(next, u.part(f.Type))
					if recvOrSel(f.Type) == name {
						field, hits = u.part(f.Type), hits+1
					}
				}
				for _, n := range f.Names {
					if n.Name != name {
						continue
					}
					field, hits = u.part(f.Type), hits+1
					if _, ok := u.e.(*ast.InterfaceType); ok && d != nil && d.spec.Type == u.e {
						fn = &srcFunc{kind: "method", qual: d.name + "." + name, pkg: d.pkg, typ: field, abstract: true}
					}
				}
			}
		}
		if hits == 1 {
			return fn, field
		}
		if hits > 1 || apart {
			break
		}
		level = next
	}
	return nil, texpr{}
}

// recvOrSel is the name an embedded type gives its field: Store of
// *b.Store.
func recvOrSel(e ast.Expr) string {
	if x, ok := (texpr{e: e}).bare().e.(*ast.SelectorExpr); ok {
		return x.Sel.Name
	}
	return recvName(e)
}

package gopg

import (
	"go/ast"
	"go/token"
	"slices"
)

// bodyWalk is one function's body as it is walked: the nodes above the one
// it is at, and what each name declared in them holds, the innermost last.
// A name that holds a value of no known type, a constant or a type is there
// too, since it hides the package's.
type bodyWalk struct {
	s      *source
	in     *srcFile
	above  []ast.Node
	scopes []map[string]texpr
	steps  int
	found  []*srcFunc
	seen   map[called]bool
}

// calls is what the body of d calls, by the declarations its callees name,
// each once however often the body calls it: what is written of a call is
// written of the first, and a body of one call ten thousand times over
// would else pay for each what the methods behind an interface cost.
func (s *source) calls(f *srcFile, d *ast.FuncDecl) []*srcFunc {
	if d.Body == nil {
		return nil
	}
	w := &bodyWalk{s: s, in: f}
	w.open()
	for _, n := range fieldNames(d.Type.TypeParams) {
		w.set(n, texpr{})
	}
	if d.Recv != nil && len(d.Recv.List) > 0 {
		for _, n := range recvParams(d.Recv.List[0].Type) {
			w.set(n, texpr{})
		}
		w.enterFunc(d.Recv, d.Type.Params, d.Type.Results)
	} else {
		w.enterFunc(d.Type.Params, d.Type.Results)
	}
	ast.Inspect(d.Body, func(n ast.Node) bool {
		if n == nil {
			w.leave()
		} else {
			w.enter(n)
		}
		return true
	})
	return w.found
}

// called is one declaration a body calls. An interface's method is made
// anew for each call of it (member), so it is told by what names it.
type called struct {
	pkg        *srcPkg
	kind, qual string
}

// call keeps fn as one more declaration the body calls, where it is.
func (w *bodyWalk) call(fn *srcFunc) {
	k := called{pkg: fn.pkg, kind: fn.kind, qual: fn.qual}
	if w.seen[k] {
		return
	}
	if w.seen == nil {
		w.seen = map[called]bool{}
	}
	w.seen[k] = true
	w.found = append(w.found, fn)
}

func (w *bodyWalk) open() { w.scopes = append(w.scopes, nil) }
func (w *bodyWalk) set(name string, typ texpr) {
	top := &w.scopes[len(w.scopes)-1]
	if *top == nil {
		*top = map[string]texpr{}
	}
	(*top)[name] = typ
}

// local is what name, declared in the function, holds; false for a name
// that is not.
func (w *bodyWalk) local(name string) (texpr, bool) {
	for _, s := range slices.Backward(w.scopes) {
		if t, ok := s[name]; ok {
			return t, true
		}
	}
	return texpr{}, false
}

// typ is e, spelled in the body, as a type: what the function declares, its
// type parameters among it, is no type of the package's.
func (w *bodyWalk) typ(e ast.Expr) texpr {
	if e == nil {
		return texpr{}
	}
	var own []string
	ast.Inspect(e, func(n ast.Node) bool {
		sel, isSel := n.(*ast.SelectorExpr)
		if isSel {
			n = sel.X // b of b.Store: the name after it is no local's
		}
		if id, ok := n.(*ast.Ident); ok {
			if _, is := w.local(id.Name); is {
				own = append(own, id.Name)
			}
		}
		return !isSel
	})
	return texpr{e: e, in: w.in, params: own}
}

// enterFunc opens a function's scope with its receiver, parameters and
// results, each type read before any of the names is in force.
func (w *bodyWalk) enterFunc(lists ...*ast.FieldList) {
	names, types := []string{}, []texpr{}
	for _, l := range lists {
		if l == nil {
			continue
		}
		for _, f := range l.List {
			for _, n := range f.Names {
				names, types = append(names, n.Name), append(types, w.typ(f.Type))
			}
		}
	}
	w.open()
	for i, n := range names {
		w.set(n, types[i])
	}
}

// scoped reports whether n holds names of its own.
func scoped(n ast.Node) bool {
	switch n.(type) {
	case *ast.BlockStmt, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.CaseClause, *ast.CommClause, *ast.FuncLit:
		return true
	}
	return false
}

// enter is the walk at n, before what lies in it.
func (w *bodyWalk) enter(n ast.Node) {
	var up ast.Node
	if len(w.above) > 0 {
		up = w.above[len(w.above)-1]
	}
	w.above = append(w.above, n)
	switch x := n.(type) {
	case *ast.FuncLit:
		w.enterFunc(x.Type.Params, x.Type.Results)
		return
	case *ast.CallExpr:
		if fn, _ := w.fun(x.Fun); fn != nil {
			w.call(fn)
		}
	case *ast.TypeSpec:
		w.set(x.Name.Name, texpr{})
	}
	if !scoped(n) {
		return
	}
	w.open()
	switch x := n.(type) {
	case *ast.BlockStmt:
		if r, ok := up.(*ast.RangeStmt); ok && r.Tok == token.DEFINE {
			k, v := w.typeOf(r.X).ranged()
			w.setIdent(r.Key, k)
			w.setIdent(r.Value, v)
		}
	case *ast.CaseClause:
		w.switched(x)
	}
}

// switched gives the name a type switch declares its type in one case: the
// one type the case names; in any other it has the value's, set with it.
func (w *bodyWalk) switched(c *ast.CaseClause) {
	if len(w.above) < 3 {
		return
	}
	sw, ok := w.above[len(w.above)-3].(*ast.TypeSwitchStmt)
	if !ok {
		return
	}
	if a, ok := sw.Assign.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && len(c.List) == 1 {
		w.setIdent(a.Lhs[0], w.typ(c.List[0]))
	}
}

func (w *bodyWalk) setIdent(e ast.Expr, t texpr) {
	if id, ok := e.(*ast.Ident); ok {
		w.set(id.Name, t)
	}
}

// leave is the walk past the last node it came to: what a statement
// declares is in force from here, not in the statement itself.
func (w *bodyWalk) leave() {
	n := w.above[len(w.above)-1]
	w.above = w.above[:len(w.above)-1]
	if scoped(n) {
		w.scopes = w.scopes[:len(w.scopes)-1]
		return
	}
	switch x := n.(type) {
	case *ast.AssignStmt:
		if x.Tok == token.DEFINE {
			types := make([]texpr, len(x.Lhs))
			for i := range x.Lhs {
				types[i] = w.valueOf(x.Rhs, i, len(x.Lhs))
			}
			for i, e := range x.Lhs {
				w.setIdent(e, types[i])
			}
		}
	case *ast.ValueSpec:
		types := make([]texpr, len(x.Names))
		for i := range x.Names {
			if types[i] = w.typ(x.Type); x.Type == nil {
				types[i] = w.valueOf(x.Values, i, len(x.Names))
			}
		}
		for i, n := range x.Names {
			w.set(n.Name, types[i])
		}
	}
}

// valueOf is the type of the i-th of n names the values are given to: its
// own value's, or the i-th result of the one call, or, of a value that
// also says whether it is there, the value's. A constant with no value of its
// own has the spec before it (declareGen), which may name fewer: in
// const ( a = 1; b, c ) the place of c is past that spec's one value.
func (w *bodyWalk) valueOf(values []ast.Expr, i, n int) texpr {
	switch {
	case len(values) == n && i < len(values):
		return w.typeOf(values[i])
	case len(values) != 1:
		return texpr{}
	}
	if c, ok := values[0].(*ast.CallExpr); ok {
		if rs := w.resultsOf(c); i < len(rs) {
			return rs[i]
		}
		return texpr{}
	}
	if i == 0 {
		return w.typeOf(values[0])
	}
	return texpr{}
}

// fun is what a call of e calls: the declaration, or the type of the
// function value e is. The value of a selector is followed once, for the
// one or the other.
func (w *bodyWalk) fun(e ast.Expr) (*srcFunc, texpr) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return w.fun(x.X)
	case *ast.IndexExpr:
		fn, t := w.fun(x.X) // a generic function with its type, or an element
		if fn == nil {
			_, t = t.ranged()
		}
		return fn, t
	case *ast.IndexListExpr:
		return w.fun(x.X)
	case *ast.Ident:
		if _, ok := w.local(x.Name); ok {
			break
		}
		if fn := w.in.pkg.funcs[x.Name]; fn != nil {
			return fn, fn.typ
		}
	case *ast.SelectorExpr:
		if q := w.imported(x.X); q != nil {
			if fn := q.funcs[x.Sel.Name]; fn != nil {
				return fn, fn.typ
			}
			return nil, w.s.varType(q.vars[x.Sel.Name])
		}
		t := w.typeOf(x.X)
		if t.e == nil {
			return nil, texpr{}
		}
		fn, field := member(t, x.Sel.Name)
		if fn != nil {
			return fn, fn.typ
		}
		return nil, field
	}
	return nil, w.typeOf(e)
}

// imported is the package of the repository the name e is of, nil where
// it is none or a local hides it.
func (w *bodyWalk) imported(e ast.Expr) *srcPkg {
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil
	}
	if _, ok := w.local(id.Name); ok {
		return nil
	}
	return w.in.imports[id.Name]
}

// resultsOf is the types of what a call gives: a conversion's is the type
// it names, a builtin's what its argument says.
func (w *bodyWalk) resultsOf(c *ast.CallExpr) []texpr {
	if spelledType(texpr{e: c.Fun, in: w.in}) {
		if t := w.typ(c.Fun); spelledType(t) {
			return []texpr{t}
		}
	}
	if id, ok := c.Fun.(*ast.Ident); ok && len(c.Args) > 0 && w.in.pkg.funcs[id.Name] == nil {
		if _, own := w.local(id.Name); !own {
			switch id.Name {
			case "new", "make":
				return []texpr{w.typ(c.Args[0])}
			case "append":
				return []texpr{w.typeOf(c.Args[0])}
			}
		}
	}
	_, t := w.fun(c.Fun)
	return t.results()
}

// spelledType reports whether t is a type by its spelling: one the
// repository declares, or one with no name.
func spelledType(t texpr) bool {
	b := t.bare()
	switch b.e.(type) {
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.InterfaceType, *ast.StructType:
		return true
	}
	return b.decl() != nil
}

// typeOf is the type of the value e, not known where the source does not
// say it or it is not of the repository.
func (w *bodyWalk) typeOf(e ast.Expr) texpr {
	if w.steps >= maxTypeSteps {
		return texpr{}
	}
	w.steps++
	defer func() { w.steps-- }()
	switch x := e.(type) {
	case *ast.Ident:
		if t, ok := w.local(x.Name); ok {
			return t
		}
		return w.s.varType(w.in.pkg.vars[x.Name])
	case *ast.ParenExpr:
		return w.typeOf(x.X)
	case *ast.StarExpr:
		return w.typeOf(x.X)
	case *ast.SliceExpr:
		return w.typeOf(x.X)
	case *ast.UnaryExpr:
		t := w.typeOf(x.X)
		if x.Op == token.ARROW {
			_, t = t.ranged()
		}
		return t
	case *ast.CompositeLit:
		return w.typ(x.Type)
	case *ast.FuncLit:
		return w.typ(x.Type)
	case *ast.TypeAssertExpr:
		if x.Type == nil {
			return w.typeOf(x.X) // what a type switch declares
		}
		return w.typ(x.Type)
	case *ast.IndexExpr:
		_, v := w.typeOf(x.X).ranged()
		return v
	case *ast.SelectorExpr:
		_, t := w.fun(x)
		return t
	case *ast.CallExpr:
		if rs := w.resultsOf(x); len(rs) > 0 {
			return rs[0]
		}
	}
	return texpr{}
}

// varType is the type of a package's variable, read once: the one it
// states, or its value's.
func (s *source) varType(v *srcVar) texpr {
	if v == nil || v.asked {
		if v == nil {
			return texpr{}
		}
		return v.typ
	}
	v.asked = true // one declared by itself asks again, and is not known
	w := &bodyWalk{s: s, in: v.in}
	if v.typ = w.typ(v.spec.Type); v.spec.Type == nil {
		v.typ = w.valueOf(v.spec.Values, v.i, len(v.spec.Names))
	}
	return v.typ
}

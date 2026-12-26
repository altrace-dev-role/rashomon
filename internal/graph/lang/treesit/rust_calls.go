package treesit

import "strings"

// callsRust reads the calls of a Rust file. The names it takes from other
// modules are read with its items (useRust). What a macro is passed is read
// as code, and what one is defined by, or an attribute holds, is not.
func callsRust(r *reader) {
	c := newCaller(r)
	c.pipesRust()
	c.scopesRust()
	c.sortLocals()
	for i := 0; i < len(c.t); i++ {
		c.reach(i)
		switch {
		case c.is(i, "#") && c.is(i+1, "["):
			i = c.t[i+1].pair
		case c.is(i, "#") && c.is(i+1, "!") && c.is(i+2, "["):
			i = c.t[i+2].pair
		case c.is(i, "macro_rules") && c.is(i+1, "!") && c.in(i+3, "{", "(", "["):
			i = c.t[i+3].pair
		case c.isWord(i):
			c.callRust(i)
		}
	}
}

// pipesRust pairs the bars around each closure's parameters, whose commas
// part no arguments. A bar after a value is an operator or parts patterns.
func (c *caller) pipesRust() {
	open := []int{-1} // the bar open in each bracket, -1 for none
	for i := range c.t {
		n := len(open) - 1
		switch c.text(i) {
		case "(", "[", "{":
			open = append(open, -1)
		case ")", "]", "}":
			open = open[:n]
		case ";":
			open[n] = -1
		case "|":
			if open[n] >= 0 {
				c.skip[open[n]] = i + 1
				open[n] = -1
			} else if i == 0 || c.t[i-1].kind == punct && !c.in(i-1, ")", "]", "}", ">", "?") || c.in(i-1, "move", "return", "else", "in") {
				open[n] = i
			}
		}
	}
}

// scopesRust is the first pass: the names functions, closures and lets
// bind. A let binds its name after its statement, whose value may call a
// function of that name.
func (c *caller) scopesRust() {
	c.levels = append(c.levels, level{})
	for i := range c.t {
		l := c.top()
		switch c.text(i) {
		case "(", "[", "{":
			in := level{block: l.block, owner: len(c.levels) - 1}
			if c.is(i, "{") {
				in.block = extentOf{i, c.t[i].pair}
				c.settle(&l.pending, c.t[i].pair)
				c.settle(&l.body, c.t[i].pair)
			}
			in.names = l.params == i && i > 0
			c.levels = append(c.levels, in)
		case ")", "]", "}":
			c.settle(&l.pending, i)
			c.levels = c.levels[:len(c.levels)-1]
		case ",":
			c.settle(&l.pending, i)
		case ";":
			c.settle(&l.pending, i)
			c.settle(&l.body, i)
			for _, name := range l.lets {
				if l.block.to > 0 {
					c.bind(name, extentOf{i, l.block.to}, 0)
				}
			}
			l.lets = l.lets[:0]
		case "|":
			c.closureRust(i)
		case "let":
			if k := c.after(i+1, "mut"); c.isWord(k) && c.in(k+1, "=", ":", ";") {
				l.lets = append(l.lets, c.text(k))
			}
		case "fn":
			c.functionRust(l, i)
		default:
			if l.names && c.isWord(i) && c.is(i+1, ":") {
				c.locals = append(c.locals, local{name: c.text(i), at: i})
				c.levels[l.owner].body = append(c.levels[l.owner].body, len(c.locals)-1)
			}
		}
	}
}

// functionRust notes where the parameters of the function at i open, and
// binds the name of one no item reader took: it is inside another's body.
func (c *caller) functionRust(l *level, i int) {
	if !c.isWord(i + 1) {
		return // the type of a function
	}
	if !c.named[i+1] {
		c.declare(l, c.text(i+1))
	}
	k := i + 2
	if c.is(k, "<") && c.skip[k] > k {
		k = c.skip[k]
	}
	if c.is(k, "(") {
		l.params = k
	}
}

// closureRust binds the parameters of the closure whose first bar is at i,
// to the end of its body.
func (c *caller) closureRust(i int) {
	for k := i + 1; k < c.skip[i]-1; k++ {
		if c.isWord(k) && !c.is(k, "mut") && c.in(k-1, "|", ",", "mut", "&", "(") {
			c.bind(c.text(k), extentOf{i, 0}, len(c.levels)-1)
		}
	}
}

// selfPath is what a function of the module itself is called on, spelled
// apart from the value self a method is called on.
const selfPath = "self::"

// callRust reads the call of the name at i, where it is one: a bare name, a
// method of self, or the last name of a path. A method of any other value
// has no type here to look it up by.
func (c *caller) callRust(i int) {
	k := i + 1
	if c.is(k, "::") && c.is(k+1, "<") {
		k = c.skip[k+1]
	}
	if k <= i || !c.is(k, "(") || keywordRust(c.text(i)) || c.in(i-1, "fn", "struct", "enum", "union", "trait", "mod") {
		return // a macro has its mark before the bracket
	}
	recv := ""
	switch {
	case c.is(i-1, "."):
		if !c.is(i-2, "self") || c.is(i-3, ".") {
			return
		}
		recv = "self"
	case c.is(i-1, "::"):
		from := i
		for c.is(from-1, "::") {
			if from -= 2; !c.isWord(from) {
				return // the path of a type written out, or one from the root of every crate
			}
		}
		var b strings.Builder
		for ; from < i-1; from++ {
			b.WriteString(c.text(from))
		}
		if recv = b.String(); recv == "self" {
			recv = selfPath
		}
	case c.until[c.text(i)] > i:
		return // a local's, whose value is not followed
	}
	c.f.calls = append(c.f.calls, Call{Name: c.text(i), Recv: recv, At: c.t[i].at, Line: c.t[i].line, Argc: c.arguments(k)})
}

// keywordRust reports whether a word before a parenthesis is the
// language's own and calls nothing.
func keywordRust(s string) bool {
	switch s {
	case "if", "while", "for", "match", "return", "in", "let", "loop", "fn", "as", "move", "ref", "mut", "impl", "where", "dyn",
		"unsafe", "async", "await", "pub", "crate", "super", "self", "Self", "else", "break", "continue", "use", "mod", "const", "static":
		return true
	}
	return false
}

// bindRust keeps the name a use of spec brings in: alias, or the last name
// of the path; for a glob, every name of the module it is of. An alias of _
// is no name.
func (r *reader) bindRust(spec, alias string) {
	if r.named == nil || alias == "_" {
		return
	}
	b := binding{local: alias, spec: spec, scope: r.within}
	if alias == "" {
		b.local = spec[strings.LastIndexByte(spec, ':')+1:]
	}
	if b.local == "*" {
		b.spec = strings.TrimSuffix(strings.TrimSuffix(spec, "*"), "::")
	}
	if b.local != "" && b.spec != "" {
		r.f.binds = append(r.f.binds, b)
	}
}

// calleeRust is the declaration the call c of a file of the module m is of:
// a method of the type the caller is one of, for self and Self, or what the
// path leads to from the module the caller is in. A method called by its
// path may be passed what it is called on, which its declaration does not
// count, so the arguments of that call are not stated.
func calleeRust(x *symIndex, m *module, at *around, c *Call) (sym, bool) {
	d, _ := at.inner("func", "method", "const", "var")
	scope := outer(d.Qual)
	if d.Kind == "method" {
		if c.Recv == "self" || c.Recv == "Self" {
			if c.Recv == "Self" {
				c.Argc = -1
			}
			return x.sym(m.at.stem, within(scope, c.Name), "method")
		}
		scope = outer(scope)
	}
	switch c.Recv {
	case "self", "Self":
		return sym{}, false
	case "":
		return x.pathRust(m, scope, []string{c.Name}, "func")
	}
	s, ok := x.pathRust(m, scope, append(strings.Split(strings.TrimSuffix(c.Recv, "::"), "::"), c.Name), "func", "method")
	if s.kind == "method" {
		c.Argc = -1
	}
	return s, ok
}

// stepRust is one place a path is looked up from: a module of a file, the
// scope of one written in it, and the names left. globbed is whether a glob
// of that module put the first names there: it is not put there twice.
type stepRust struct {
	m       *module
	scope   string
	names   []string
	globbed bool
}

// pathRust is the declaration of one of kinds that names lead to from the
// scope of the module m, through at most maxHops places.
func (x *symIndex) pathRust(m *module, scope string, names []string, kinds ...string) (sym, bool) {
	todo := []stepRust{{m: m, scope: scope, names: names}}
	for n := 0; n < len(todo) && n < maxHops; n++ {
		s := todo[n]
		for s.scope != "" && len(s.names) > 1 && (s.names[0] == "self" || s.names[0] == "super") {
			if s.names[0] == "super" {
				s.scope = outer(s.scope)
			}
			s.names = s.names[1:]
		}
		switch s.names[0] {
		case "crate", "self", "super":
			todo = append(todo, x.filesRust(s.m, s.names)...)
			continue
		}
		if d, ok := x.sym(s.m.at.stem, within(s.scope, strings.Join(s.names, ".")), kinds...); ok {
			return d, true
		}
		if b, ok := s.m.binds[within(s.scope, s.names[0])]; ok {
			todo = append(todo, stepRust{m: s.m, scope: s.scope, names: append(strings.Split(b.spec, "::"), s.names[1:]...), globbed: s.globbed})
			continue
		}
		if s.scope == "" && len(s.names) > 1 && s.m.hasSubmod { // a module this one declares in a file of its own
			for _, f := range x.filesRust(s.m, append([]string{"self"}, s.names...)) {
				if len(f.names) < len(s.names) {
					todo = append(todo, f)
				}
			}
		}
		if !s.globbed && len(todo) < maxHops {
			globs := s.m.globs[s.scope]
			for _, g := range globs[:min(len(globs), maxHops)] {
				if len(todo) >= maxHops {
					break
				}
				var next []string
				if !strings.Contains(g.spec, "::") {
					next = make([]string, 1+len(s.names))
					next[0] = g.spec
					copy(next[1:], s.names)
				} else {
					next = append(strings.Split(g.spec, "::"), s.names...)
				}
				todo = append(todo, stepRust{m: s.m, scope: s.scope, names: next, globbed: true})
			}
		}
	}
	return sym{}, false
}

// filesRust is each file the start of a path from the module m may be, the
// longest first, with the names left to look up in it. The path starts with
// crate, self or super.
func (x *symIndex) filesRust(m *module, names []string) []stepRust {
	rest := names[1:]
	for len(rest) > 0 && rest[0] == "super" {
		rest = rest[1:]
	}
	var out []stepRust
	for _, alts := range x.sp.targets(Import{Spec: strings.Join(names, "::")}, m.at) {
		for k := range alts {
			stem, ok := x.r.first(x.sp, alts[k:k+1])
			// alts drops a name at a time, then gives the crate's own files.
			left := rest[max(len(rest)-k, 0):]
			if in := x.modules[stem]; ok && in != nil && len(left) > 0 {
				out = append(out, stepRust{m: in, names: left})
			}
		}
	}
	return out
}

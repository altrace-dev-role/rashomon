package treesit

import "strings"

// madeJava is what a constructor is called on: a word of the language, which
// no receiver spells.
const madeJava = "new"

// callsJava reads the calls of a Java file. The names it takes from other
// files are read with its imports (bindJava).
func callsJava(r *reader) {
	c := newCaller(r)
	c.scopesJava()
	c.sortLocals()
	name, dot := -1, -1 // the name after type arguments, and the dot before them
	for i := range c.t {
		c.reach(i)
		switch {
		case c.is(i, "<") && c.is(i-1, ".") && c.skip[i] > i:
			name, dot = c.skip[i], i-1
		case !c.isWord(i):
		case i == name:
			c.callJava(i, dot)
		default:
			c.callJava(i, i-1)
		}
	}
}

// scopesJava is the first pass: the variables methods, lambdas and blocks
// bind, and the types and methods written inside a body, which are no
// declarations of the file. A method's name is another than a variable's of
// the same spelling, so it is kept with its parentheses.
func (c *caller) scopesJava() {
	c.levels = append(c.levels, level{})
	for i := 0; i < len(c.t); i++ {
		if c.skip[i] > i {
			i = c.skip[i] - 1 // type arguments bind nothing
			continue
		}
		l := c.top()
		if c.isWord(i) {
			c.wordJava(l, i)
			continue
		}
		switch c.text(i) {
		case "(":
			c.levels = append(c.levels, c.parenJava(l, i))
		case "[":
			c.levels = append(c.levels, level{block: l.block})
		case "{":
			c.levels = append(c.levels, level{block: extentOf{i, c.t[i].pair}})
		case ")", "]", "}":
			c.settle(&l.pending, i)
			c.levels = c.levels[:len(c.levels)-1]
		case ";":
			c.settle(&l.pending, i)
			l.declares = false
		case ",":
			c.settle(&l.pending, i)
			if l.declares && c.isWord(i+1) && c.in(i+2, "=", ",", ";") {
				c.localJava(l, i+1)
			}
		}
	}
}

// wordJava reads the word at i of the level l for the names it binds.
func (c *caller) wordJava(l *level, i int) {
	if c.in(i, "class", "interface", "enum") || c.is(i, "record") && c.in(i+2, "(", "<") {
		if c.isWord(i+1) && !c.named[i+1] {
			c.declare(l, c.text(i+1))
		}
		return
	}
	if keywordJava(c.text(i)) {
		return
	}
	if c.is(i+1, "(") && !c.named[i] && c.declaresJava(i) {
		c.declare(l, c.text(i)+"()")
	}
	if c.is(i+1, "->") {
		c.bind(c.text(i), c.arrowTS(i, i+1), len(c.levels)-1)
	}
	typed := c.in(i-1, ">", "]", "...") || c.isWord(i-1) && !keywordJava(c.text(i-1)) && !c.is(i-1, "permits")
	switch {
	case typed && c.in(i+1, "=", ";", ":", ",", ")", "->", "&&", "||", "?"):
		c.localJava(l, i)
		l.declares = !l.names && c.in(i+1, "=", ",")
	case l.names && c.in(i-1, "(", ",") && c.in(i+1, ",", ")"):
		c.localJava(l, i)
	}
}

// localJava binds the variable named at i: a lambda's parameter to the end
// of its body, any other from here to the end of its block.
func (c *caller) localJava(l *level, i int) {
	if l.names {
		c.bind(c.text(i), l.to, l.owner)
	} else if l.block.to > 0 {
		c.bind(c.text(i), extentOf{i, l.block.to}, 0)
	}
}

// parenJava is the level the parenthesis at i opens in l. What the
// parameters of a lambda, a method or a catch, or the head of a loop or a
// try, bind lasts to the end of the body that follows; what a condition
// binds, to the end of the block around it.
func (c *caller) parenJava(l *level, i int) level {
	out := level{block: l.block, owner: len(c.levels) - 1}
	k := c.t[i].pair + 1
	switch {
	case c.is(k, "->"):
		out.names, out.to = true, c.arrowTS(i, k)
		return out
	case c.in(i-1, "for", "try", "catch"):
	case !c.isWord(i-1) || keywordJava(c.text(i-1)):
		return out
	default:
		out.block = extentOf{i, c.t[i].pair}
		if c.is(k, "throws") {
			k = c.body(k, len(c.t))
		}
	}
	if c.is(k, "{") {
		out.block = extentOf{i, c.t[k].pair}
	}
	return out
}

// declaresJava reports whether the name at i, a parenthesis after it, is a
// method being declared: a body or what it throws follows, or a type stands
// before it and nothing follows. A class made with a body declares none.
func (c *caller) declaresJava(i int) bool {
	k := c.t[i+1].pair + 1
	if c.in(k, "{", "throws") {
		return !c.in(i-1, "new", ".")
	}
	return c.is(k, ";") && (c.is(i-1, "]") || c.isWord(i-1) && !keywordJava(c.text(i-1)))
}

// callJava reads the call of the name at i, where it is one: of a bare name,
// of this, of a name or a path of names, or of a constructor. prev is the
// token before the name, type arguments passed. What a call or an element
// gives has no name to look up.
func (c *caller) callJava(i, prev int) {
	k := i + 1
	if c.is(k, "<") && c.skip[k] > k {
		k = c.skip[k]
	}
	if !c.is(k, "(") {
		return
	}
	from, before := i, prev
	for c.is(before, ".") {
		if from = before - 1; !c.isWord(from) {
			return
		}
		before = from - 1
	}
	made := c.is(before, "new")
	if c.is(before, "@") || !made && k > i+1 {
		return
	}
	var path strings.Builder
	for j := from; j < prev; j++ {
		path.WriteString(c.text(j))
	}
	name, recv := c.text(i), path.String()
	hidden := c.text(from) // a variable's method is not followed, nor a type of a body's own
	switch {
	case made:
		name, recv = within(recv, name), madeJava
	case recv == "" && (keywordJava(name) || c.named[i] || c.declaresJava(i)):
		return
	case recv == "" || recv == "this":
		hidden = name + "()"
	}
	if c.until[hidden] > i {
		return
	}
	c.f.calls = append(c.f.calls, Call{Name: name, Recv: recv, At: c.t[i].at, Line: c.t[i].line, Argc: c.arguments(k)})
}

// keywordJava reports whether a word is the language's own and neither calls
// nor is a type: a primitive's name is a type.
func keywordJava(s string) bool {
	switch s {
	case "if", "for", "while", "switch", "catch", "try", "finally", "do", "else", "case", "default", "return", "throw", "yield",
		"break", "continue", "assert", "synchronized", "new", "this", "super", "instanceof", "class", "interface", "enum",
		"extends", "implements", "throws", "import", "package", "public", "private", "protected", "static", "final", "abstract",
		"native", "transient", "volatile", "strictfp":
		return true
	}
	return false
}

// bindJava keeps the name an import of spec brings in: a type under its last
// name, a static member with the type it is of, or, for a star, every name
// of the package or the type, "static" where they are its members.
func (r *reader) bindJava(spec string, static bool) {
	if r.named == nil || spec == "" {
		return
	}
	of, last := outer(spec), spec[strings.LastIndexByte(spec, '.')+1:]
	b := binding{local: last, spec: spec}
	switch {
	case last == "*":
		b.spec = of
		if static {
			b.name = "static"
		}
	case static:
		b.name, b.spec = last, of
	}
	r.f.binds = append(r.f.binds, b)
}

// calleeJava is the declaration the call c of a file of the module m is of.
// A bare name is a method of a class around it, the innermost first, or one
// a static import brings in; a constructor stands for the class where none
// is written. A method inherited is not looked for.
func calleeJava(x *symIndex, m *module, at *around, c *Call) (sym, bool) {
	d, _ := at.inner("class", "type")
	switch c.Recv {
	case "this":
		return x.sym(m.at.stem, within(d.Qual, c.Name), "method")
	case "":
		return x.bareJava(m, d.Qual, c.Name)
	case madeJava:
		last := c.Name[strings.LastIndexByte(c.Name, '.')+1:]
		for _, t := range x.typesJava(m, d.Qual, c.Name) {
			if s, ok := x.sym(t.stem, within(t.qual, last), "method"); ok {
				return s, true
			}
			if s, ok := x.sym(t.stem, t.qual, "class"); ok {
				return s, true
			}
		}
		return sym{}, false
	}
	for _, t := range x.typesJava(m, d.Qual, c.Recv) {
		if s, ok := x.sym(t.stem, within(t.qual, c.Name), "method"); ok {
			return s, true
		}
	}
	return sym{}, false
}

// bareJava is the method a bare name calls from the class scope of m.
func (x *symIndex) bareJava(m *module, scope, name string) (sym, bool) {
	for ; scope != ""; scope = outer(scope) {
		if s, ok := x.sym(m.at.stem, within(scope, name), "method"); ok {
			return s, true
		}
	}
	if b, ok := m.binds[name]; ok && b.name != "" {
		t, _ := x.typeNamed(m, b.spec)
		return x.sym(t.stem, within(t.qual, name), "method")
	}
	for _, b := range m.stars {
		if b.name != "static" {
			continue
		}
		if t, ok := x.typeNamed(m, b.spec); ok {
			if s, ok := x.sym(t.stem, within(t.qual, name), "method"); ok {
				return s, true
			}
		}
	}
	return sym{}, false
}

// typeAt is where a type may be declared: a module, and its name there.
type typeAt struct{ stem, qual string }

// typesJava is each place the type name, or a path of names, may be declared
// for a use in the class scope of m, in the order the language looks: the
// classes around it, the file, its imports, its package, and the packages it
// takes every name of. An import hides the package's type of its name, one
// of a library too, and the package's hides a star's.
func (x *symIndex) typesJava(m *module, scope, name string) []typeAt {
	var out []typeAt
	for ; scope != ""; scope = outer(scope) {
		out = append(out, typeAt{m.at.stem, within(scope, name)})
	}
	out = append(out, typeAt{m.at.stem, name})
	head, _, _ := strings.Cut(name, ".")
	if b, ok := m.binds[head]; ok {
		spec := b.spec + name[len(head):]
		if b.name != "" {
			spec = within(b.spec, name)
		}
		if t, ok := x.typeNamed(m, spec); ok {
			out = append(out, t)
		}
		return out
	}
	if t := x.topOf(m, m.at.pkg, head); t != nil {
		return append(out, typeAt{t.at.stem, name})
	}
	for _, b := range m.stars {
		if t, ok := x.typeNamed(m, within(b.spec, name)); ok {
			out = append(out, t)
		}
	}
	if head != name { // the whole name, its package written out
		if t, ok := x.typeNamed(m, name); ok {
			out = append(out, t)
		}
	}
	return out
}

// typeNamed is the type whose whole name is spec, as m sees it. Where the
// package ends and the types start the name does not say: the longest
// package that holds the next name is taken. A name past maxSpecBytes or of
// more than maxSegments parts is no type's: each part is one more package as
// long as the name, looked up for every use of it.
func (x *symIndex) typeNamed(m *module, spec string) (typeAt, bool) {
	if len(spec) > maxSpecBytes || strings.Count(spec, ".") >= maxSegments {
		return typeAt{}, false
	}
	for n := strings.LastIndexByte(spec, '.'); n > 0; n = strings.LastIndexByte(spec[:n], '.') {
		top, _, _ := strings.Cut(spec[n+1:], ".")
		if t := x.topOf(m, spec[:n], top); t != nil {
			return typeAt{t.at.stem, spec[n+1:]}, true
		}
	}
	return typeAt{}, false
}

// topOf is the module that declares the type name at the top of the package
// pkg, one of m's own unit before another's, or nil. A package's modules are
// walked once, at the first name asked of it.
func (x *symIndex) topOf(m *module, pkg, name string) *module {
	mods := x.byPkg[pkg]
	if len(mods) == 0 {
		return nil
	}
	in, ok := x.tops[pkg]
	if !ok {
		in = map[string][]*module{}
		for _, o := range mods {
			for _, t := range o.types {
				in[t] = append(in[t], o)
			}
		}
		x.tops[pkg] = in
	}
	for _, o := range in[name] {
		if o.at.unit == m.at.unit {
			return o
		}
	}
	if len(in[name]) > 0 {
		return in[name][0]
	}
	return nil
}

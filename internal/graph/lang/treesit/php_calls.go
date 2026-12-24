package treesit

import (
	"slices"
	"strings"
)

// The receivers a PHP call is written with that are words of the language
// and no class: an object's own method, its class's, and a class made.
const (
	thisPHP = "this"
	selfPHP = "self"
	madePHP = "new"
)

// innerPHP is the local that lasts as long as the body of a class the file
// does not declare: one with no name, or one written inside a function.
const innerPHP = "class"

// callsPHP reads the calls of a PHP file. The names it takes from other
// files are read with its imports (usePHP, includesPHP). A variable has its
// sigil, so none hides a function or a class, and one that is called has no
// name to look up. What an attribute holds is not run where it stands.
func callsPHP(r *reader) {
	c := newCaller(r)
	clear(c.skip) // an angle bracket only compares: a type has no arguments
	c.scopesPHP()
	c.sortLocals()
	for i := 0; i < len(c.t); i++ {
		c.reach(i)
		switch {
		case c.is(i, "#") && c.is(i+1, "["):
			i = c.t[i+1].pair
		case c.isWord(i) && !strings.HasPrefix(c.text(i), "$"):
			c.callPHP(i)
		}
	}
}

// scopesPHP is the first pass: the bodies of the classes the file does not
// declare, where this and self are another's, and the functions written
// inside a body. Such a function is the file's once its body has run, so its
// name, kept with its parentheses, is no other file's anywhere in this one.
func (c *caller) scopesPHP() {
	inner := 0 // where the last body of an undeclared class ends
	for i := range c.t {
		if c.in(i-1, "::", "->", "?->", "function", "const") {
			continue // a member of that name
		}
		switch {
		case c.is(i, "class") && !c.named[i+1] && !c.is(i+1, ":"):
			if open := c.find(i+1, len(c.t), "{", ";", ")", "class"); c.is(open, "{") {
				c.bind(innerPHP, extentOf{open, c.t[open].pair}, 0)
				inner = max(inner, c.t[open].pair)
			}
		case c.is(i, "function") && i >= inner:
			if k := c.after(i+1, "&"); c.isWord(k) && !c.named[k] && c.is(k+1, "(") {
				c.bind(c.text(k)+"()", extentOf{0, len(c.t)}, 0)
			}
		}
	}
}

// startPHP is the first token of the name that ends at i, its namespace and
// the mark before it included. The parts of a name touch: the word in
// "return \f()" is none of it.
func (c *caller) startPHP(i int) int {
	for c.is(i-1, `\`) && c.t[i-1].end == c.t[i].at {
		if !c.isWord(i-2) || c.t[i-2].end != c.t[i-1].at {
			return i - 1
		}
		i -= 2
	}
	return i
}

// callPHP reads the call of the name at i, where it is one: of a function, a
// method of this, a static method of a class it names, or a class made, with
// parentheses or without. What a call, a property or a variable gives has no
// name to look up.
func (c *caller) callPHP(i int) {
	open := c.is(i+1, "(")
	from := c.startPHP(i)
	made := c.is(from-1, "new")
	if c.named[i] || !open && (!made || c.in(i+1, `\`, "::")) {
		return
	}
	name, recv := c.src[c.t[from].at:c.t[i].end], ""
	switch {
	case c.in(from-1, "->", "?->"):
		if !c.is(from-2, "$this") || c.is(from-3, "new") {
			return
		}
		recv = thisPHP
	case c.is(from-1, "::"):
		if recv = c.classPHP(from - 2); recv == "" {
			return
		}
	case keywordPHP(name), c.is(from-1, "function"), c.is(from-1, "&") && c.is(from-2, "function"):
		return
	case made:
		recv = madePHP
	case c.until[name+"()"] > i:
		return
	}
	own := recv == thisPHP || recv == selfPHP || made && (name == "self" || name == "static")
	if own && c.until[innerPHP] > i {
		return
	}
	argc := 0 // of one made with no parentheses
	if open {
		argc = c.arguments(i + 1)
	}
	c.f.calls = append(c.f.calls, Call{Name: name, Recv: recv, At: c.t[i].at, Line: c.t[i].line, Argc: argc})
}

// classPHP is the class whose name ends at i, before the two colons of a
// static call: selfPHP for the class around it, "" for one the text does not
// name, a value's or the parent's.
func (c *caller) classPHP(i int) string {
	if !c.isWord(i) {
		return ""
	}
	from := c.startPHP(i)
	name := c.src[c.t[from].at:c.t[i].end]
	switch {
	case name == "self", name == "static", name == "$this":
		return selfPHP
	case name == "parent", strings.HasPrefix(name, "$"), c.in(from-1, "::", "->", "?->"):
		return ""
	}
	return name
}

// keywordPHP reports whether a word before a parenthesis, or after new, is
// the language's own and neither calls nor is a class.
func keywordPHP(s string) bool {
	switch s {
	case "if", "elseif", "else", "for", "foreach", "while", "switch", "case", "catch", "match", "return", "echo", "print",
		"isset", "unset", "empty", "list", "array", "eval", "exit", "die", "require", "require_once", "include", "include_once",
		"fn", "function", "use", "class", "new", "clone", "throw", "yield", "declare", "instanceof", "and", "or", "xor":
		return true
	}
	return false
}

// calleePHP is the declaration the call c of a file of the module m is of: a
// method of the class around it, a static method of a class it names, the
// constructor of one made or, where none is written, the class, or a
// function. A method inherited, or a trait's, is not looked for.
func calleePHP(x *symIndex, m *module, at *around, c *Call) (sym, bool) {
	d, _ := at.inner("class", "type")
	own := typeAt{m.at.stem, d.Qual}
	class, member, made := c.Recv, c.Name, c.Recv == madePHP
	switch {
	case class == "":
		return x.functionPHP(m, c.Name)
	case class == thisPHP, class == selfPHP:
		return x.sym(own.stem, within(own.qual, member), "method")
	case made:
		class, member = c.Name, "__construct"
	}
	places := []typeAt{own}
	if class != "self" && class != "static" {
		places = x.classesPHP(m, class)
	}
	for _, t := range places {
		if s, ok := x.sym(t.stem, within(t.qual, member), "method"); ok {
			return s, true
		}
		if s, ok := x.sym(t.stem, t.qual, "class"); ok && made {
			return s, true
		}
	}
	return sym{}, false
}

// wholePHP is the namespace and the last part of name as the module m spells
// it: one that starts at the root as it stands, one whose first part a use
// brings in from there, and any other in m's own namespace. A function's
// name of one part is brought in by a use of a function alone.
func wholePHP(m *module, name string, function bool) (ns, last string) {
	head, _, parted := strings.Cut(name, `\`)
	b, bound := m.binds[head]
	switch {
	case parted && head == "":
		name = name[1:]
	case bound && b.name == "" && (parted || !function):
		name = b.spec + name[len(head):]
	case bound && b.name != "" && !parted && function:
		return b.spec, b.name
	case m.at.pkg != "":
		name = m.at.pkg + `\` + name
	}
	k := strings.LastIndexByte(name, '\\')
	return name[:max(k, 0)], name[k+1:]
}

// classesPHP is each place the class name may be declared for a use in m:
// the file, then its namespace, or, for a class of none, the files m
// requires.
func (x *symIndex) classesPHP(m *module, name string) []typeAt {
	ns, last := wholePHP(m, name, false)
	var out []typeAt
	if ns == m.at.pkg {
		out = append(out, typeAt{m.at.stem, last})
	}
	if ns != "" {
		if t := x.classPHP(m, ns, last); t != nil {
			out = append(out, typeAt{t.at.stem, last})
		}
		return out
	}
	for _, o := range x.requiredPHP(m, "") {
		if o.at.pkg == "" {
			out = append(out, typeAt{o.at.stem, last})
		}
	}
	return out
}

// classPHP is the module that declares the class name of the namespace ns.
// Of two, the one a use of it would load by the layout (targetsPHP) is
// taken before one that only states the namespace.
func (x *symIndex) classPHP(m *module, ns, name string) *module {
	t := x.topOf(m, ns, name)
	if all := x.tops[ns][name]; len(all) > 1 {
		for _, alts := range x.sp.targets(Import{Spec: ns + `\` + name}, m.at) {
			for _, stem := range alts {
				if o := x.modules[stem]; o != nil && slices.Contains(all, o) {
					return o
				}
			}
		}
	}
	return t
}

// functionPHP is the function name calls from m: one of the file, of the
// namespace it is spelled in, or, for a function of none, of the files m
// requires. A name of one part that no use brings in is the namespace's
// function or, where it has none, the one of no namespace.
func (x *symIndex) functionPHP(m *module, name string) (sym, bool) {
	ns, last := wholePHP(m, name, true)
	if ns == m.at.pkg {
		if s, ok := x.sym(m.at.stem, last, "func"); ok {
			return s, true
		}
	}
	if ns != "" {
		x.functionsPHP()
		if t := x.topOf(m, ns, last+"()"); t != nil {
			return x.sym(t.at.stem, last, "func")
		}
		if strings.Contains(name, `\`) || m.binds[name].name != "" {
			return sym{}, false
		}
	}
	for _, o := range x.requiredPHP(m, "") {
		if o.at.pkg != "" {
			continue
		}
		if s, ok := x.sym(o.at.stem, last, "func"); ok {
			return s, true
		}
	}
	return sym{}, false
}

// functionsPHP adds to tops, once and for every namespace, the modules that
// declare each function, by its name with parentheses, which no class has.
// No namespace starts with the mark that parts one, so a key of tops that
// does is PHP's own: that mark alone says this has been done.
func (x *symIndex) functionsPHP() {
	if _, done := x.tops[`\`]; done {
		return
	}
	x.tops[`\`] = nil
	var all []sym
	for _, s := range x.syms {
		if s.kind == "func" {
			all = append(all, s)
		}
	}
	slices.SortFunc(all, func(a, b sym) int { return strings.Compare(a.stem, b.stem) })
	for _, s := range all {
		o := x.modules[s.stem]
		if o.at.pkg == "" {
			continue
		}
		x.topOf(o, o.at.pkg, "") // makes the namespace's map at the first name asked of it
		in := x.tops[o.at.pkg]
		in[s.qual+"()"] = append(in[s.qual+"()"], o)
	}
}

// requiredPHP is m and the modules it requires, and those they do, the
// nearest first and at most maxHops. A star that names no file, a namespace
// whose every name is taken, is told by its name, which is not by. It is
// worked out once for a module and kept in tops, by the mark functionsPHP
// tells of and the module's path.
func (x *symIndex) requiredPHP(m *module, by string) []*module {
	key := `\` + m.at.stem
	if in, ok := x.tops[key]; ok {
		return in[""]
	}
	out := []*module{m}
	for n := 0; n < len(out); n++ {
		for _, b := range out[n].stars {
			if len(out) >= maxHops {
				break
			}
			if b.name != by {
				continue
			}
			stem, ok := x.moduleTS(out[n].at, b.spec)
			if o := x.modules[stem]; ok && o != nil && !slices.Contains(out, o) {
				out = append(out, o)
			}
		}
	}
	x.tops[key] = map[string][]*module{"": out}
	return out
}

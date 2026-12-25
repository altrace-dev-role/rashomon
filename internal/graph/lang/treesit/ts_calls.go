package treesit

import (
	"path"
	"strings"
)

// callsTS reads the calls of a TypeScript or JavaScript file, and the names
// it takes from other modules and gives to them.
func callsTS(r *reader) {
	c := newCaller(r)
	c.scopesTS()
	c.sortLocals()
	types := false // the next brace holds an interface's members, which call nothing
	for i := 0; i < len(c.t); i++ {
		c.reach(i)
		switch {
		case c.is(i, "interface") && c.isWord(i+1):
			types = true
		case c.is(i, ";"):
			types = false
		case types && c.is(i, "{"):
			i, types = c.t[i].pair, false
		case c.isWord(i):
			c.callTS(i)
		}
	}
}

// scopesTS is the first pass: the names bound inside functions and blocks,
// and, outside every bracket, what the module imports and exports. A name a
// block declares is the block's from its first token.
func (c *caller) scopesTS() {
	c.levels = append(c.levels, level{})
	for i := range c.t {
		l := c.top()
		if len(l.pending) > 0 && c.t[i].first && c.breaksTS(i) {
			c.settle(&l.pending, i)
		}
		if c.isWord(i) {
			c.wordTS(l, i)
			continue
		}
		switch c.text(i) {
		case "(":
			c.levels = append(c.levels, c.parenTS(l, i))
		case "[", "{":
			c.levels = append(c.levels, c.bracketTS(l, i))
		case ")", "]", "}":
			c.settle(&l.pending, i)
			c.levels = c.levels[:len(c.levels)-1]
		case ";":
			c.settle(&l.pending, i)
			l.declares = false
		case ",":
			c.settle(&l.pending, i)
			if l.declares && c.isWord(i+1) && c.in(i+2, "=", ":", ",", ";") {
				c.declare(l, c.text(i+1))
			}
		}
	}
}

// wordTS reads the word at i of the level l for the names it binds.
func (c *caller) wordTS(l *level, i int) {
	if len(c.levels) == 1 {
		c.moduleTS(i)
	}
	if l.names && !(l.brace && c.is(i+1, ":")) &&
		(c.in(i-1, "(", ",", "...", "[", "{", "public", "private", "protected", "readonly", "override") || l.brace && c.is(i-1, ":")) {
		c.bind(c.text(i), l.to, l.owner)
	}
	if c.is(i+1, "=>") {
		c.bind(c.text(i), c.arrowTS(i, i+1), len(c.levels)-1)
	}
	switch c.text(i) {
	case "const", "let", "var":
		if c.is(i-1, "as") {
			return // as const, and the word after it is another statement's
		}
		l.declares = c.isWord(i+1) || c.in(i+1, "{", "[")
		if c.isWord(i+1) && !c.is(i+1, "enum") {
			c.declare(l, c.text(i+1))
		}
	case "function", "class":
		if k := c.after(i+1, "*"); c.isWord(k) && !c.named[k] {
			c.declare(l, c.text(k))
		}
	}
}

// arrowTS is the scope of the parameters at from of the arrow at k. One
// whose body is an expression has no end yet.
func (c *caller) arrowTS(from, k int) extentOf {
	if c.is(k+1, "{") {
		return extentOf{from, c.t[k+1].pair}
	}
	return extentOf{from, 0}
}

// parenTS is the level the parenthesis at i opens in l: the parameters of a
// function, of an arrow, of a method or of a catch, by what follows them, or
// no names.
func (c *caller) parenTS(l *level, i int) level {
	out := level{block: l.block, owner: len(c.levels) - 1}
	k := c.t[i].pair + 1
	if c.is(k, ":") {
		k = c.returnTS(k + 1)
	}
	switch {
	case c.is(k, "=>"):
		out.names, out.to = true, c.arrowTS(i, k)
	case !c.is(k, "{"):
	case c.is(i-1, "for"):
		out.block = extentOf{i, c.t[k].pair}
	case !c.in(i-1, "if", "while", "switch", "with"):
		out.names, out.to = true, extentOf{i, c.t[k].pair}
	}
	return out
}

// bracketTS is the level the bracket or brace at i opens in l: a pattern
// whose words are names, or a block, which declares its own unless it is a
// namespace's.
func (c *caller) bracketTS(l *level, i int) level {
	out := level{block: l.block, owner: l.owner}
	switch {
	case l.names && (c.in(i-1, "(", ",", "...", "[", "{") || l.brace && c.is(i-1, ":")):
		out.names, out.to = true, l.to
	case c.in(i-1, "const", "let", "var") || l.declares && c.is(i-1, ","):
		out.names, out.to = l.block.to > 0, l.block
	case c.is(i, "{") && !c.namespaceAt(i):
		out.block = extentOf{i, c.t[i].pair}
	}
	out.brace = out.names && c.is(i, "{")
	return out
}

// namespaceAt reports whether the brace at i opens a namespace.
func (c *caller) namespaceAt(i int) bool {
	k := i - 1
	for c.isWord(k) && c.is(k-1, ".") {
		k -= 2
	}
	return c.isWord(k) && c.in(k-1, "namespace", "module")
}

// returnTS is the token after the type at k that a function says it gives.
func (c *caller) returnTS(k int) int {
	for {
		k = c.after(k, "|", "&", "keyof", "typeof", "readonly", "asserts", "unique")
		if k >= len(c.t) || c.t[k].kind == punct && !c.in(k, "(", "[", "{") {
			return k
		}
		k = c.past(k)
		for c.is(k, ".") && c.isWord(k+1) {
			k += 2
		}
		if c.is(k, "<") && c.skip[k] > k {
			k = c.skip[k]
		}
		for c.is(k, "[") {
			k = c.past(k)
		}
		if !c.in(k, "|", "&", "is") {
			return k
		}
		k++
	}
}

// callTS reads the call of the name at i, where it is one: called, or made
// with new, on nothing, on this or on one name. What a call or a longer
// chain gives has no name to look up.
func (c *caller) callTS(i int) {
	name, recv := c.text(i), ""
	if c.in(i-1, ".", "?.") {
		if !c.isWord(i-2) || c.in(i-3, ".", "?.") {
			return
		}
		recv = c.text(i - 2)
	} else if keywordTS(name) || c.named[i] || c.in(i-1, "function", "class", "@") || c.is(i-1, "*") && c.is(i-2, "function") {
		return
	}
	made := c.is(i-1, "new") || recv != "" && c.is(i-3, "new")
	k := i + 1
	if c.is(k, "?.") || c.is(k, "!") && c.is(k+1, "(") {
		k++
	}
	if c.is(k, "<") && c.skip[k] > k && c.is(c.skip[k], "(") {
		k = c.skip[k]
	}
	argc := 0 // of one made with no parentheses
	switch {
	case c.is(k, "("):
		if recv == "" && !made && c.declaresTS(i, k) {
			return
		}
		argc = c.arguments(k)
	case !made || c.is(k, "."):
		return
	}
	head := name
	if recv != "" {
		head = recv
	}
	if c.until[head] > i {
		return // a local's, whose value is not followed
	}
	c.f.calls = append(c.f.calls, Call{Name: name, Recv: recv, At: c.t[i].at, Line: c.t[i].line, Argc: argc})
}

// declaresTS reports whether the name at i, with the parenthesis at open
// after it, is a member being declared: a body follows, or it stands where a
// member does and a type follows.
func (c *caller) declaresTS(i, open int) bool {
	k := c.t[open].pair + 1
	if !c.is(k, ":") {
		return c.is(k, "{")
	}
	if c.in(i-1, "{", "}", ";", ",") || c.t[i].first && (i == 0 || c.t[i-1].kind != punct || c.in(i-1, ")", "]", ">")) {
		return true
	}
	return !c.in(i-1, "case", "?") && c.is(c.returnTS(k+1), "{")
}

// keywordTS reports whether a word before a parenthesis is the language's
// own and calls nothing.
func keywordTS(s string) bool {
	switch s {
	case "if", "for", "while", "switch", "catch", "with", "return", "typeof", "await", "async", "yield", "function", "super",
		"import", "require", "new", "delete", "void", "in", "of", "instanceof", "do", "else", "case", "throw", "this", "extends",
		"const", "let", "var", "as", "is", "keyof", "infer", "satisfies", "default", "export":
		return true
	}
	return false
}

// moduleTS reads what the word at i, outside every bracket, says of the
// module's names.
func (c *caller) moduleTS(i int) {
	switch c.text(i) {
	case "import":
		c.importTS(i)
	case "export":
		c.exportTS(i)
	case "require":
		c.requireTS(i)
	case "module", "exports":
		if !c.is(i-1, ".") {
			c.commonTS(i)
		}
	}
}

// importTS reads the import at i: a default, a namespace, a list of names,
// or a module set to a name.
func (c *caller) importTS(i int) {
	k := i + 1
	if c.is(k, "type") && !c.in(k+1, "from", ",", "=") {
		k++
	}
	var got []binding
	for !c.isStr(k) {
		switch {
		case c.is(k, "{"):
			got = append(got, c.listTS(k, "as")...)
			k = c.past(k)
		case c.is(k, "*") && c.is(k+1, "as") && c.isWord(k+2):
			got = append(got, binding{local: c.text(k + 2)})
			k += 3
		case c.is(k, "=") && c.is(k+1, "require") && c.is(k+2, "(") && len(got) == 1:
			got[0].name = ""
			k += 3
		case c.is(k, ","), c.is(k, "from") && c.isStr(k+1):
			k++
		case c.isWord(k) && !c.is(k, "import"):
			got = append(got, binding{local: c.text(k), name: "default"})
			k++
		default:
			return
		}
	}
	for _, b := range got {
		b.spec = c.t[k].text
		c.f.binds = append(c.f.binds, b)
	}
}

// listTS is the names the brace at open lists, each with the one it is
// given after the word or the mark sep. An entry of any other form is none.
func (c *caller) listTS(open int, sep string) []binding {
	var out []binding
	end := c.t[open].pair
	for i := open + 1; i < end; i = c.past(i) {
		if !c.in(i-1, "{", ",") {
			continue
		}
		if sep == "as" && c.is(i, "type") && c.isWord(i+1) && !c.is(i+1, "as") {
			i++
		}
		switch {
		case !c.isWord(i):
		case c.in(i+1, ",", "}"), sep == ":" && c.is(i+1, "="):
			out = append(out, binding{local: c.text(i), name: c.text(i)})
		case c.is(i+1, sep) && c.isWord(i+2) && c.in(i+3, ",", "}", "="):
			out = append(out, binding{local: c.text(i + 2), name: c.text(i)})
		}
	}
	return out
}

// exportTS reads the export at i: a list of names, every name of a module,
// or the name the default is. Any other export is of a declaration, which
// has its own name.
func (c *caller) exportTS(i int) {
	k := i + 1
	if c.is(k, "type") && c.in(k+1, "{", "*") {
		k++
	}
	switch {
	case c.is(k, "{"):
		from := c.past(k)
		spec := ""
		if c.is(from, "from") && c.isStr(from+1) {
			spec = c.t[from+1].text
		}
		for _, b := range c.listTS(k, "as") {
			b.spec = spec
			c.f.exports = append(c.f.exports, b)
		}
	case c.is(k, "*") && c.is(k+1, "from") && c.isStr(k+2):
		c.f.exports = append(c.f.exports, binding{local: "*", spec: c.t[k+2].text})
	case c.is(k, "*") && c.is(k+1, "as") && c.isWord(k+2) && c.isStr(k+4):
		c.f.exports = append(c.f.exports, binding{local: c.text(k + 2), spec: c.t[k+4].text})
	case c.is(k, "default"):
		k = c.after(k+1, "async", "abstract")
		if c.in(k, "function", "class") {
			k = c.after(k+1, "*")
			if !c.isWord(k) || c.is(k, "extends") {
				return
			}
		} else if !c.endsTS(k + 1) {
			return
		}
		if c.isWord(k) {
			c.f.exports = append(c.f.exports, binding{local: "default", name: c.text(k)})
		}
	}
}

// endsTS reports whether a value that ends before token k ends its
// statement there.
func (c *caller) endsTS(k int) bool {
	return k >= len(c.t) || c.is(k, ";") || c.t[k].first && c.breaksTS(k)
}

// requireTS reads a name or a pattern set to the module require names at i,
// or to one name of it.
func (c *caller) requireTS(i int) {
	if !c.is(i+1, "(") || !c.isStr(i+2) || !c.is(i-1, "=") {
		return
	}
	spec, name, k := c.t[i+2].text, "", c.past(i+1)
	if c.is(k, ".") && c.isWord(k+1) {
		name = c.text(k + 1)
		k += 2
	}
	if c.in(k, ".", "?.", "(", "[") {
		return // what it gives when used is no module
	}
	switch to := i - 2; {
	case c.isWord(to) && c.in(to-1, "const", "let", "var", ","):
		c.f.binds = append(c.f.binds, binding{local: c.text(to), name: name, spec: spec})
	case c.is(to, "}") && name == "":
		for _, b := range c.listTS(c.t[to].pair, ":") {
			b.spec = spec
			c.f.binds = append(c.f.binds, b)
		}
	}
}

// commonTS reads what a CommonJS module sets its exports to at i: one name,
// a list of them, or one export to a name.
func (c *caller) commonTS(i int) {
	if c.is(i, "module") {
		if i += 2; !c.is(i-1, ".") || !c.is(i, "exports") {
			return
		}
	}
	local := "default"
	if c.is(i+1, ".") && c.isWord(i+2) {
		local = c.text(i + 2)
		i += 2
	}
	switch {
	case !c.is(i+1, "="):
	case c.isWord(i+2) && c.endsTS(i+3):
		c.f.exports = append(c.f.exports, binding{local: local, name: c.text(i + 2)})
	case c.is(i+2, "{") && local == "default":
		for _, b := range c.listTS(i+2, ":") {
			c.f.exports = append(c.f.exports, binding{local: b.name, name: b.local})
		}
	}
}

// calleeTS is the declaration the call c of a file of the module m is of.
// this is the class around it; a bare name is one of a namespace around it,
// of the file, or one it imports; and a name of a name is one of a module
// it imports whole, or a static method of a class.
func calleeTS(x *symIndex, m *module, at *around, c *Call) (sym, bool) {
	switch c.Recv {
	case "this":
		d, ok := at.inner("class")
		if !ok {
			return sym{}, false
		}
		return x.sym(m.at.stem, within(d.Qual, c.Name), "method")
	case "":
		if d, ok := at.inner("func", "class", "type"); ok {
			for scope := d.Qual; scope != ""; scope = outer(scope) {
				if s, ok := x.sym(m.at.stem, within(scope, c.Name), "func", "class"); ok {
					return s, true
				}
			}
		}
		if s, ok := x.sym(m.at.stem, c.Name, "func", "class"); ok {
			return s, true
		}
		b, ok := m.binds[c.Name]
		if !ok {
			return sym{}, false
		}
		if b.name == "" {
			b.name = "default" // a module called is what it exports whole
		}
		return x.exportTS(m, b)
	}
	b, ok := m.binds[c.Recv]
	if !ok {
		return x.sym(m.at.stem, within(c.Recv, c.Name), "func", "class", "method")
	}
	if b.name == "" {
		b.name = c.Name
		return x.exportTS(m, b)
	}
	if s, ok := x.exportTS(m, b); ok && s.kind == "class" {
		return x.sym(s.stem, within(s.qual, c.Name), "method")
	}
	return sym{}, false
}

// exportTS is the function or the class that b, a name the module m takes
// from another, is there: the declaration of that name, or the one it is
// given on from, through at most maxHops modules.
func (x *symIndex) exportTS(m *module, b binding) (sym, bool) {
	type step struct {
		from *module
		b    binding
	}
	todo := []step{{m, b}}
	for n := 0; n < len(todo) && n < maxHops; n++ {
		m, b := todo[n].from, todo[n].b
		if b.spec != "" {
			stem, ok := x.moduleTS(m.at, b.spec)
			if m = x.modules[stem]; !ok || m == nil {
				continue
			}
			if e, ok := m.exports[b.name]; ok {
				if e.name != "" {
					todo = append(todo, step{m, e})
				}
				continue
			}
		}
		if s, ok := x.sym(m.at.stem, b.name, "func", "class"); ok {
			return s, true
		}
		if b.spec == "" { // given under this name, and taken from another
			if from, ok := m.binds[b.name]; ok && from.name != "" {
				todo = append(todo, step{m, from})
			}
			continue
		}
		if b.name == "default" {
			continue // a star gives every name but this one
		}
		for _, s := range m.stars[:min(len(m.stars), maxHops)] { // no more are followed
			if len(todo) < maxHops {
				todo = append(todo, step{m, binding{name: b.name, spec: s.spec}})
			}
		}
	}
	return sym{}, false
}

// moduleTS is the path of the module spec names from a file at at: by the
// rules of an import (targets), or, for a package of the repository, its
// index or the file under it, in its directory or its src. A path past
// maxSpecBytes names none, as an import of it ends nowhere (imported), and a
// package's name is looked for in its first maxSegments parts (named): each
// part is one more prefix as long as the path, tried for every call.
func (x *symIndex) moduleTS(at place, spec string) (string, bool) {
	if len(spec) > maxSpecBytes {
		return "", false
	}
	head := spec
	if strings.Count(spec, "/") >= maxSegments {
		head = strings.Join(segments(spec, "/"), "/")
	}
	for name := head; name != "." && name != "/" && name != ""; name = path.Dir(name) {
		if u, ok := x.r.Names[name]; ok {
			sub := strings.TrimPrefix(spec[len(name):], "/")
			return x.r.first(x.sp, []string{path.Join(u, sub), path.Join(u, "src", sub)})
		}
	}
	for _, alts := range x.sp.targets(Import{Spec: spec}, at) {
		if stem, ok := x.r.first(x.sp, alts); ok {
			return stem, true
		}
	}
	return "", false
}

package treesit

import "strings"

// readPHP reads a PHP file.
func readPHP(r *reader) error {
	r.blockPHP(0, len(r.t))
	r.includesPHP()
	return nil
}

// includesPHP reads the files a file requires by a path it spells whole,
// with or without its own directory before it.
func (r *reader) includesPHP() {
	for i := range r.t {
		if !r.in(i, "require", "require_once", "include", "include_once") {
			continue
		}
		k := r.after(i+1, "(")
		if r.is(k, "__DIR__") && r.is(k+1, ".") {
			k += 2
		}
		if r.isStr(k) && r.in(k+1, ";", ")") && !strings.Contains(r.t[k].text, "$") {
			r.f.Imports = append(r.f.Imports, Import{Spec: r.t[k].text, Line: r.t[k].line})
			if r.named != nil {
				r.f.binds = append(r.f.binds, binding{local: "*", spec: r.t[k].text})
			}
		}
	}
}

// blockPHP reads the statements from i to end. What a condition or a loop
// holds is declared where the condition stands, so its braces are passed
// one at a time.
func (r *reader) blockPHP(i, end int) {
	for i < end {
		i = max(i+1, r.statementPHP(i, end))
	}
}

// leadPHP is the token after a declaration's attributes and modifiers.
func (r *reader) leadPHP(i int) int {
	for {
		switch {
		case r.is(i, "#") && r.is(i+1, "["):
			i = r.past(i + 1)
		case r.in(i, "public", "private", "protected", "static", "abstract", "final", "readonly", "var"):
			i++
		default:
			return i
		}
	}
}

// statementPHP reads the statement at from and is the token after it.
func (r *reader) statementPHP(from, end int) int {
	i := r.leadPHP(from)
	if i >= end {
		return end
	}
	x := extent{from: r.t[from].at, name: i + 1}
	switch r.text(i) {
	case "{", "}", "else", "try", "finally", "do":
		return i + 1
	case "if", "elseif", "foreach", "for", "while", "switch", "catch", "declare":
		if r.is(i+1, "(") {
			return r.past(i + 1)
		}
	case "namespace":
		name, k := r.namePHP(i + 1)
		if r.is(k, "{") || r.is(k, ";") {
			r.f.Package = name
			return k + 1
		}
	case "use":
		return r.usePHP(i+1, end)
	case "const":
		return r.constPHP(x, end, "")
	case "class", "interface", "trait", "enum":
		if r.isWord(i+1) && !r.is(i-1, "::") {
			return r.typePHP(x, end, r.is(i, "class"))
		}
	case "function":
		if k := r.after(i+1, "&"); r.isWord(k) && r.is(k+1, "(") {
			x.name = k
			return r.functionPHP(x, end, "", "func")
		}
	}
	return r.through(i, end)
}

// namePHP is the qualified name at i and the token after it. A name past
// maxSpecBytes is none, "", and the token after it the same.
func (r *reader) namePHP(i int) (string, int) {
	var name spelling
	for from := i; r.is(i, `\`) || r.isWord(i) && (i == from || !r.isWord(i-1)); i++ {
		name.add(r.text(i))
	}
	return strings.TrimPrefix(name.String(), `\`), i
}

// usePHP reads the names a use statement imports, one of a group with the
// group's prefix. The word that says they are functions or constants stands
// before them all or, in a group, before one. A group with no prefix (PHP
// has none, and a prefix past maxSpecBytes reads as none) imports nothing,
// nor does a part of a group that names nothing: either would be kept as the
// other half alone, a name the statement does not import.
func (r *reader) usePHP(i, end int) int {
	stop := r.through(i, end)
	from, of := r.after(i, "function", "const"), ""
	if from > i {
		of = r.text(i)
	}
	for _, p := range r.commas(from, stop-1) {
		name, k := r.namePHP(p[0])
		if !r.is(k, "{") {
			r.importPHP(name, of, p[0], k)
			continue
		}
		if name == "" {
			continue
		}
		for _, g := range r.parts(k, false) {
			at, each := r.after(g[0], "function", "const"), of
			if at > g[0] {
				each = r.text(g[0])
			}
			if sub, as := r.namePHP(at); sub != "" {
				r.importPHP(name+sub, each, g[0], as)
			}
		}
	}
	return stop
}

// importPHP keeps the import of name, read at token at, and what the file
// calls it: the name after the word as, where that word is token as, or the
// last part of its own. Where of says it is a function, the binding is of
// that name in the namespace before it; a constant is never called. A name
// the file's imports do not keep (imports) is bound to nothing.
func (r *reader) importPHP(name, of string, at, as int) {
	if !r.imports(name, r.t[at].line) || r.named == nil || of == "const" {
		return
	}
	k := strings.LastIndexByte(name, '\\')
	b := binding{local: name[k+1:], spec: name}
	if of == "function" {
		b.name, b.spec = b.local, name[:max(k, 0)]
	}
	if r.is(as, "as") && r.isWord(as+1) {
		b.local = r.text(as + 1)
	}
	if b.local != "" {
		r.f.binds = append(r.f.binds, b)
	}
}

// constPHP reads the constants of the statement whose keyword is before
// x.name.
func (r *reader) constPHP(x extent, end int, scope string) int {
	stop := r.through(x.name, end)
	for _, p := range r.commas(x.name, stop-1) {
		if k := r.find(p[0], p[1], "="); k > p[0] && r.isWord(k-1) {
			r.add("const", scope, r.text(k-1), extent{x.from, k - 1, p[1] - 1}, params{}, true)
		}
	}
	return stop
}

// typePHP reads the class, interface, trait or enumeration named at x.name
// and its members.
func (r *reader) typePHP(x extent, end int, class bool) int {
	open := r.find(x.name+1, end, "{")
	if open < 0 {
		return end
	}
	name, kind := r.text(x.name), "type"
	if class {
		kind = "class"
	}
	x.last = r.t[open].pair
	r.add(kind, "", name, x, params{}, true)
	in := r.under("", name, x.name)
	for i := open + 1; i < x.last; {
		i = max(i+1, r.memberPHP(i, x.last, in))
	}
	return x.last + 1
}

// memberPHP reads the member at from and is the token after it.
func (r *reader) memberPHP(from, end int, scope string) int {
	i := r.leadPHP(from)
	if i >= end {
		return end
	}
	x := extent{from: r.t[from].at, name: i + 1}
	switch {
	case r.is(i, "const"):
		return r.constPHP(x, end, scope)
	case r.is(i, "function"):
		if x.name = r.after(i+1, "&"); r.isWord(x.name) && r.is(x.name+1, "(") {
			return r.functionPHP(x, end, scope, "method")
		}
	}
	// A property ends at a semicolon, or with the braces of its hooks; so
	// does the use of a trait.
	for ; i < end; i = r.past(i) {
		if r.is(i, ";") {
			return i + 1
		}
		if r.is(i, "{") {
			return r.past(i)
		}
	}
	return end
}

// functionPHP reads the function named at x.name. A call may pass more
// arguments than it names.
func (r *reader) functionPHP(x extent, end int, scope, kind string) int {
	open := x.name + 1
	p := r.params(open, false, r.paramPHP)
	p.max = -1
	body := -1
	x.last = end - 1
	for i := r.past(open); i < end; i++ {
		if r.is(i, "{") {
			body, x.last = i, r.t[i].pair
			break
		}
		if r.is(i, ";") {
			x.last = i
			break
		}
	}
	r.add(kind, scope, r.text(x.name), x, p, body >= 0)
	return x.last + 1
}

// paramPHP reads one parameter: the first variable of it.
func (r *reader) paramPHP(lo, hi int) param {
	var p param
	for i := lo; i < hi; i = r.past(i) {
		switch {
		case r.is(i, "..."):
			p.rest = true
		case p.name == "" && r.isWord(i) && strings.HasPrefix(r.text(i), "$"):
			p.name = r.text(i)[1:]
		case r.is(i, "=") && !p.rest:
			p.opt = true
		}
	}
	if p.rest {
		p.name = "..." + p.name
	}
	return p
}

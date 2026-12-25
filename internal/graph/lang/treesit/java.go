package treesit

// modifiersJava is the words that may stand before a declaration.
var modifiersJava = []string{"public", "private", "protected", "static", "final", "abstract", "sealed", "strictfp", "default",
	"synchronized", "native", "transient", "volatile"}

// readJava reads a Java file: its package, its imports, its types.
func readJava(r *reader) error {
	for i := 0; i < len(r.t); {
		at := r.decorators(i)
		if !r.in(at, "package", "import") {
			i = max(i+1, r.memberJava(i, len(r.t), "", ""))
			continue
		}
		end := r.through(at, len(r.t))
		var name spelling
		for k := r.after(at+1, "static"); k < end && !r.is(k, ";"); k++ {
			name.add(r.text(k))
		}
		if spec := name.String(); r.is(at, "package") {
			r.f.Package = spec
		} else if r.imports(spec, r.t[at].line) {
			r.bindJava(spec, r.is(at+1, "static"))
		}
		i = end
	}
	return nil
}

// memberJava reads the declaration at from, in the type named owner by the
// word in ("" at the file's top), and is the token after it.
func (r *reader) memberJava(from, end int, scope, in string) int {
	i, fixed := from, 0
	for i < end {
		if k := r.decorators(i); k > i {
			i = k
			continue
		}
		if r.is(i, "non") && r.is(i+1, "-") {
			i += 3
			continue
		}
		if !r.in(i, modifiersJava...) {
			break
		}
		if r.in(i, "static", "final") {
			fixed++
		}
		i++
	}
	if i >= end {
		return end
	}
	x := extent{from: r.t[from].at, name: i + 1}
	switch {
	case r.is(i, ";"):
		return i + 1
	case r.is(i, "{"):
		return r.past(i)
	case r.in(i, "class", "interface", "enum") && r.isWord(i+1):
		return r.typeJava(x, end, scope, r.text(i))
	case r.is(i, "record") && r.isWord(i+1) && r.in(i+2, "(", "<"):
		return r.typeJava(x, end, scope, "record")
	case r.is(i, "@") && r.is(i+1, "interface") && r.isWord(i+2):
		x.name = i + 2
		return r.typeJava(x, end, scope, "@interface")
	}
	return r.typedJava(x, r.angle(i), end, scope, fixed == 2 || in == "interface" || in == "@interface")
}

// typeJava reads the type named at x.name, of the kind the word kw says,
// and what it holds.
func (r *reader) typeJava(x extent, end int, scope, kw string) int {
	name := r.text(x.name)
	open := r.body(x.name+1, end)
	if open < 0 {
		return r.through(x.name, end)
	}
	kind := "type"
	if kw == "class" || kw == "record" {
		kind = "class"
	}
	x.last = r.t[open].pair
	r.add(kind, scope, name, x, params{}, true)
	if !r.nest(open) {
		return x.last + 1
	}
	defer r.unnest()
	i := open + 1
	if kw == "enum" { // its constants come first, and what one holds is its own
		i = r.through(i, x.last)
	}
	in := r.under(scope, name, x.name)
	for i < x.last {
		i = max(i+1, r.memberJava(i, x.last, in, kw))
	}
	return x.last + 1
}

// typedJava reads a method, a constructor or a field from its type, at i:
// the name is the last before a parenthesis, an equals sign or the end.
// Of the fields only a constant is a declaration.
func (r *reader) typedJava(x extent, i, end int, scope string, fixed bool) int {
	name := -1
	for i < end {
		switch {
		case r.isWord(i):
			name = i
		case r.is(i, "(") && name >= 0:
			return r.methodJava(x, name, i, end, scope)
		case r.is(i, "{"): // a record's constructor, which names no parameter
			return r.past(i)
		case r.in(i, "=", ";", ","):
			next := r.through(i, end)
			if name >= 0 && fixed && scope != "" {
				r.add("const", scope, r.text(name), extent{x.from, name, next - 1}, params{}, true)
			}
			return next
		}
		if k := r.angle(i); k > i {
			i = k
			continue
		}
		i = r.past(i)
	}
	return end
}

// methodJava reads the method or constructor named at name whose
// parameters open at open.
func (r *reader) methodJava(x extent, name, open, end int, scope string) int {
	p := r.params(open, true, r.paramJava)
	x.name = name
	b := r.body(r.past(open), end)
	if b >= 0 { // the next semicolon may be the file's length away (bodyCpp)
		x.last = r.t[b].pair
	} else {
		x.last = r.through(open, end) - 1
	}
	if scope != "" {
		r.add("method", scope, r.text(name), x, p, b >= 0)
	}
	return x.last + 1
}

// paramJava reads one parameter: its name is the last.
func (r *reader) paramJava(lo, hi int) param {
	var p param
	for i := lo; i < hi; {
		if k := max(r.decorators(i), r.angle(i)); k > i {
			i = k
			continue
		}
		switch {
		case r.isWord(i):
			p.name = r.text(i)
		case r.is(i, "..."):
			p.rest = true
		}
		i = r.past(i)
	}
	p.out = p.name == "this"
	if p.rest {
		p.name = "..." + p.name
	}
	return p
}

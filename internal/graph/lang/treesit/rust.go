package treesit

import "strings"

// readRust reads a Rust file.
func readRust(r *reader) error {
	r.itemsRust(0, len(r.t), "", false)
	return nil
}

// itemsRust reads the items from i to end. member is whether they are those
// of a type: an impl's or a trait's.
func (r *reader) itemsRust(i, end int, scope string, member bool) {
	if !r.nest(i) {
		return
	}
	defer r.unnest()
	for i < end {
		i = max(i+1, r.itemRust(i, end, scope, member))
	}
}

// itemRust reads the item at from and is the token after it.
func (r *reader) itemRust(from, end int, scope string, member bool) int {
	i := r.leadRust(from, end)
	if i >= end {
		return end
	}
	x := extent{from: r.t[from].at, name: i + 1}
	switch r.text(i) {
	case "use":
		next := r.through(i, end)
		r.within = strings.TrimSuffix(scope, ".")
		r.useRust(i+1, next-1, "")
		return next
	case "mod":
		return r.modRust(x, end, scope)
	case "fn":
		return r.fnRust(x, end, scope, member)
	case "struct", "enum", "union", "trait":
		if r.isWord(i + 1) {
			return r.typeRust(x, end, scope, r.is(i, "trait"))
		}
	case "impl":
		return r.implRust(i, end, scope)
	case "const", "static":
		return r.constRust(x, end, scope, r.is(i, "static"))
	case "type":
		x.last = r.through(i, end) - 1
		if r.isWord(i+1) && !member {
			r.add("type", scope, r.text(i+1), x, params{}, true)
		}
		return x.last + 1
	case "extern":
		if open := r.body(i, end); open >= 0 && r.isStr(i+1) {
			r.itemsRust(open+1, r.t[open].pair, scope, false)
			return r.t[open].pair + 1
		}
	}
	// A macro is named by a path as well as by a name (diesel::table!): the
	// mark is looked for after the path's last name.
	m := i
	if r.is(m, "::") {
		m++
	}
	for r.isWord(m) && r.is(m+1, "::") && r.isWord(m+2) {
		m += 2
	}
	if r.is(m+1, "!") {
		return r.macroRust(m+2, end)
	}
	return r.through(i, end)
}

// leadRust is the token after an item's attributes, visibility and the
// qualifiers of its function.
func (r *reader) leadRust(i, end int) int {
	for i < end {
		switch {
		case r.is(i, "#"):
			i++
			if r.is(i, "!") {
				i++
			}
			i = r.past(i)
		case r.is(i, "pub"):
			i++
			if r.is(i, "(") {
				i = r.past(i)
			}
		case r.in(i, "unsafe", "async", "default"),
			r.is(i, "const") && r.in(i+1, "fn", "unsafe", "async", "extern"):
			i++
		case r.is(i, "extern") && (r.is(i+1, "fn") || r.isStr(i+1) && r.is(i+2, "fn")):
			i++
			if r.isStr(i) {
				i++
			}
		default:
			return i
		}
	}
	return end
}

// macroRust is the token after a macro's use or its rules, which start at i
// with a name or a bracket.
func (r *reader) macroRust(i, end int) int {
	if r.isWord(i) {
		i++
	}
	braces := r.is(i, "{")
	i = r.past(i)
	if !braces && r.is(i, ";") {
		i++
	}
	return min(i, end)
}

// useRust reads one tree of a use from i to end, prefix the path before it:
// a path to each name it brings in, a glob's with its star, and the name it
// has here (bindRust). A path past maxSpecBytes brings nothing in, nor does
// what its braces hold, and a tree is not read once the file's imports have
// no room for another (imports).
func (r *reader) useRust(i, end int, prefix string) {
	if !r.nest(i) {
		return
	}
	defer r.unnest()
	if r.spelled >= maxSourceBytes {
		return
	}
	line := 0
	spec, alias := prefix, ""
	var own spelling // what the tree's tokens spell after spec
	for ; i < end; i++ {
		switch {
		case r.is(i, "{"):
			if spec += own.String(); !own.over && len(spec) <= maxSpecBytes {
				for _, p := range r.parts(i, false) {
					r.useRust(p[0], p[1], spec)
				}
			}
			return
		case r.is(i, "as"):
			alias = r.text(i + 1)
			i = end
			continue
		case r.is(i, "self") && prefix != "" && spec == prefix && own.b.Len() == 0:
			spec = strings.TrimSuffix(prefix, "::") // use a{self}, which rustc refuses, has none
		default:
			own.add(r.text(i))
		}
		if line == 0 {
			line = r.t[i].line
		}
	}
	if spec += own.String(); line > 0 && !own.over && r.imports(spec, line) {
		r.bindRust(spec, alias)
	}
}

// modRust reads a module: one in another file is an import of it, and one
// here is the scope of what it holds.
func (r *reader) modRust(x extent, end int, scope string) int {
	i := x.name
	if r.is(i+1, "{") {
		r.itemsRust(i+2, r.t[i+1].pair, r.under(scope, r.text(i), i), false)
		return r.t[i+1].pair + 1
	}
	if r.isWord(i) {
		r.imports("self::"+r.text(i), r.t[i].line)
	}
	return r.through(i, end)
}

// fnRust reads the function named at x.name.
func (r *reader) fnRust(x extent, end int, scope string, member bool) int {
	i := r.angle(x.name + 1)
	if !r.isWord(x.name) || !r.is(i, "(") {
		return r.through(x.name, end)
	}
	p := r.params(i, true, r.paramRust)
	open := r.body(r.past(i), end)
	if open >= 0 { // the next semicolon may be the file's length away (bodyCpp)
		x.last = r.t[open].pair
	} else {
		x.last = r.through(i, end) - 1
	}
	kind := "func"
	if member {
		kind = "method"
	}
	r.add(kind, scope, r.text(x.name), x, p, open >= 0)
	return x.last + 1
}

// paramRust reads one parameter; the one a method is called on is none, and
// a pattern has no name of its own.
func (r *reader) paramRust(lo, hi int) param {
	i := r.leadRust(lo, hi)
	for r.in(i, "&", "mut", "ref") {
		i++
	}
	if i >= hi {
		return param{out: true}
	}
	if r.is(i, "self") {
		return param{out: true}
	}
	if !r.isWord(i) || !r.is(i+1, ":") {
		return param{name: "_"}
	}
	return param{name: r.text(i)}
}

// typeRust reads a struct, an enumeration, a union or a trait, a trait's
// methods with it.
func (r *reader) typeRust(x extent, end int, scope string, trait bool) int {
	name := r.text(x.name)
	open := r.body(x.name+1, end)
	if open >= 0 {
		x.last = r.t[open].pair
	} else {
		x.last = r.through(x.name, end) - 1
	}
	r.add("type", scope, name, x, params{}, true)
	if trait && open >= 0 {
		r.itemsRust(open+1, x.last, r.under(scope, name, x.name), true)
	}
	return x.last + 1
}

// implRust reads what an impl declares under the type it is for: the last
// name of the path after for, or of the only path.
func (r *reader) implRust(i, end int, scope string) int {
	open := r.body(i+1, end)
	if open < 0 {
		return r.through(i, end)
	}
	name := ""
	for k := r.angle(i + 1); k < open && !r.is(k, "where"); {
		switch {
		case r.is(k, "for"):
			name = ""
		case r.isWord(k) && !r.in(k, "dyn", "mut", "const", "unsafe"):
			name = r.text(k)
		}
		if j := r.angle(k); j > k {
			k = j
			continue
		}
		k = r.past(k)
	}
	if name != "" {
		r.itemsRust(open+1, r.t[open].pair, r.under(scope, name, i), true)
	}
	return r.t[open].pair + 1
}

// constRust reads a constant or a static.
func (r *reader) constRust(x extent, end int, scope string, static bool) int {
	kind := "const"
	if static {
		kind = "var"
	}
	x.name = r.after(x.name, "mut", "ref")
	x.last = r.through(x.name, end) - 1
	if r.isWord(x.name) && !r.is(x.name, "_") {
		r.add(kind, scope, r.text(x.name), x, params{}, true)
	}
	return x.last + 1
}

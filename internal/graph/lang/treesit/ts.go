package treesit

import "strings"

// readTS reads a TypeScript or JavaScript file.
func readTS(r *reader) error {
	r.importsTS()
	r.blockTS(0, len(r.t), "")
	return nil
}

// importsTS reads each module a file names: after from, after import, and
// as the one argument of import or require, at any depth.
func (r *reader) importsTS() {
	for i := range r.t {
		k := i + 1
		switch {
		case !r.in(i, "from", "import", "require") || r.is(i-1, "."):
			continue
		case !r.is(i, "from") && r.is(k, "("):
			k++
		case r.is(i, "require"):
			continue
		}
		if r.isStr(k) && !strings.Contains(r.t[k].text, "${") && r.t[k].text != "" {
			r.f.Imports = append(r.f.Imports, Import{Spec: r.t[k].text, Line: r.t[k].line})
		}
	}
}

// blockTS reads the statements from i to end.
func (r *reader) blockTS(i, end int, scope string) {
	if !r.nest(i) {
		return
	}
	defer r.unnest()
	for i < end {
		i = max(i+1, r.statementTS(i, end, scope))
	}
}

// decorators is the token after the decorators at i.
func (r *reader) decorators(i int) int {
	for r.is(i, "@") && !r.is(i+1, "interface") {
		i += 2
		for r.is(i, ".") {
			i += 2
		}
		if r.is(i, "(") {
			i = r.past(i)
		}
	}
	return i
}

// statementTS reads the statement at from and is the token after it.
func (r *reader) statementTS(from, end int, scope string) int {
	i := r.decorators(from)
	name := ""
	for r.in(i, "export", "declare", "abstract", "default", "async") {
		if r.is(i, "default") {
			name = "default"
		}
		if r.is(i, "async") && !r.is(i+1, "function") {
			break
		}
		i++
	}
	if i >= end {
		return end
	}
	x := extent{from: r.t[from].at, name: i}
	switch r.text(i) {
	case "function":
		return r.functionTS(x, end, scope, name)
	case "class":
		return r.classTS(x, end, scope, name)
	case "interface", "enum":
		return r.typeTS(x, i+1, end, scope)
	case "const", "let", "var":
		if r.is(i+1, "enum") {
			return r.typeTS(x, i+2, end, scope)
		}
		return r.varsTS(x, end, scope)
	case "type":
		if k := r.angle(i + 2); r.isWord(i+1) && r.is(k, "=") {
			next := r.endTS(i, end)
			r.add("type", scope, r.text(i+1), extent{x.from, i + 1, next - 1}, params{}, true)
			return next
		}
	case "namespace", "module":
		if r.isWord(i+1) && !r.t[i+1].first {
			return r.namespaceTS(x, end, scope)
		}
	}
	if name != "" {
		if p, last, ok := r.valueTS(i, end, false); ok {
			r.add("func", scope, name, extent{x.from, i, last}, p, true)
		}
	} else {
		r.exportsTS(x, end)
	}
	return r.endTS(i, end)
}

// exportsTS reads a function set as one of a CommonJS module's exports.
func (r *reader) exportsTS(x extent, end int) {
	i := x.name
	if r.is(i, "module") && r.is(i+1, ".") {
		i += 2
	}
	if !r.is(i, "exports") || !r.is(i+1, ".") || !r.isWord(i+2) || !r.is(i+3, "=") {
		return
	}
	if p, last, ok := r.valueTS(i+4, end, false); ok {
		r.add("func", "", r.text(i+2), extent{x.from, i + 2, last}, p, true)
	}
}

// functionTS reads the function whose keyword is at x.name.
func (r *reader) functionTS(x extent, end int, scope, name string) int {
	i := r.after(x.name+1, "*")
	if r.isWord(i) {
		name, x.name = r.text(i), i
		i++
	}
	i = r.angle(i)
	if !r.is(i, "(") || name == "" {
		return r.endTS(i, end)
	}
	p, last, body := r.callableTS(i, end)
	x.last = last
	r.add("func", scope, name, x, p, body)
	return last + 1
}

// callableTS reads a function from the parenthesis of its parameters: what
// they are, the last token of the function, and whether it has a body.
func (r *reader) callableTS(open, end int) (p params, last int, body bool) {
	p = r.params(open, true, r.paramTS)
	j := r.past(open)
	if r.is(j, ":") {
		j = r.typeEndTS(j + 1)
	}
	switch {
	case j < end && r.is(j, "{"):
		return p, r.t[j].pair, true
	case j < end && r.is(j, ";"):
		return p, j, false
	}
	return p, min(j, end) - 1, false
}

// modifiersTS is the words that may stand before a member's name.
var modifiersTS = []string{"public", "private", "protected", "static", "readonly", "abstract", "override", "async", "declare",
	"accessor", "get", "set"}

// paramTS reads one parameter: its name and marks, never its type or its
// default. A pattern shows its brackets alone.
func (r *reader) paramTS(lo, hi int) param {
	i := r.after(r.decorators(lo), "public", "private", "protected", "readonly", "override")
	if i >= hi {
		return param{name: r.text(hi - 1)}
	}
	p := param{opt: r.find(i, hi, "=") >= 0}
	if r.is(i, "...") {
		p.name, p.rest, p.opt = "...", true, false
		i++
	}
	switch r.text(i) {
	case "{":
		p.name += "{}"
	case "[":
		p.name += "[]"
	case "this":
		p.out = r.is(i+1, ":")
		p.name += "this"
	default:
		p.name += r.text(i)
	}
	p.opt = p.opt || r.is(r.past(i), "?")
	return p
}

// valueTS reads the function that is the value at v: a function expression
// or an arrow, false for any other value. whole is whether the statement the
// value is in ends at end, and need not be read to find where it does: a
// statement of many names, each set to an arrow, would be read once for each.
func (r *reader) valueTS(v, end int, whole bool) (p params, last int, ok bool) {
	i := v
	if r.is(i, "async") && !r.is(i+1, "=>") {
		i++
	}
	if r.is(i, "function") {
		i = r.after(i+1, "*")
		if r.isWord(i) {
			i++
		}
		if i = r.angle(i); !r.is(i, "(") {
			return p, 0, false
		}
		p, last, ok = r.callableTS(i, end)
		return p, last, ok && !r.is(last+1, "(") // called where it stands, the value is what it gives
	}
	i = r.angle(i)
	switch {
	case r.isWord(i) && r.is(i+1, "=>"):
		p = listed([]param{{name: r.text(i)}})
		i++
	case r.is(i, "("):
		k := r.past(i)
		if r.is(k, ":") {
			k = r.typeEndTS(k + 1)
		}
		if !r.is(k, "=>") {
			return p, 0, false
		}
		p = r.params(i, true, r.paramTS)
		i = k
	default:
		return p, 0, false
	}
	i++
	if r.is(i, "{") {
		return p, r.t[i].pair, true
	}
	if !whole {
		end = r.endTS(i, end)
	}
	last = r.commaTS(i, end) - 1
	if r.is(last, ";") {
		last--
	}
	return p, last, true
}

// varsTS reads the names a const, let or var statement declares: one whose
// value is a function is that function, one whose value is a class that
// class, and the names of a pattern are none.
func (r *reader) varsTS(x extent, end int, scope string) int {
	kind := "var"
	if r.is(x.name, "const") {
		kind = "const"
	}
	stop := r.endTS(x.name, end)
	for i := x.name + 1; i < stop; {
		d := extent{x.from, i, i}
		if i > x.name+1 {
			d.from = r.t[i].at
		}
		k := r.past(i)
		if r.is(k, "!") {
			k++
		}
		if r.is(k, ":") {
			k = r.typeEndTS(k + 1)
		}
		name := ""
		if r.isWord(i) {
			name = r.text(i)
		}
		p, last, isFunc := params{}, 0, false
		if r.is(k, "=") {
			p, last, isFunc = r.valueTS(k+1, stop, true)
		}
		switch {
		case name != "" && isFunc:
			d.last = last
			r.add("func", scope, name, d, p, true)
			k = last + 1
		case name != "" && r.is(k, "=") && r.is(k+1, "class"):
			k = r.classTS(extent{d.from, k + 1, 0}, stop, scope, name)
		default:
			k = r.commaTS(k, stop)
			d.last = k - 1
			if name != "" {
				r.add(kind, scope, name, d, params{}, true)
			}
		}
		if !r.is(k, ",") {
			break
		}
		i = k + 1
	}
	return stop
}

// commaTS is the comma from i to end that starts another name of the
// statement, or end: a comma between type arguments starts none.
func (r *reader) commaTS(i, end int) int {
	for ; i < end; i = r.past(i) {
		if k := r.angle(i); k > i && r.is(k, "(") {
			i = k // the type arguments of a call
		}
		if r.is(i, ",") && (r.isWord(i+1) && (i+2 >= end || r.in(i+2, "=", ":", ",", ";")) || r.in(i+1, "{", "[")) {
			return i
		}
	}
	return end
}

// typeTS reads an interface or an enumeration named at i.
func (r *reader) typeTS(x extent, i, end int, scope string) int {
	open := r.body(i+1, end)
	if !r.isWord(i) || open < 0 {
		return r.endTS(x.name, end)
	}
	r.add("type", scope, r.text(i), extent{x.from, i, r.t[open].pair}, params{}, true)
	return r.t[open].pair + 1
}

// namespaceTS reads a namespace and what it holds.
func (r *reader) namespaceTS(x extent, end int, scope string) int {
	i := x.name + 1
	var q qualified
	q.seg(".", r.text(i))
	k := i + 1
	for r.is(k, ".") && r.isWord(k+1) {
		q.seg(".", r.text(k+1))
		k += 2
	}
	if !r.is(k, "{") {
		return r.endTS(x.name, end)
	}
	if q.over { // refused, and what it holds is not read under half a name
		r.tooLong(i)
		return r.t[k].pair + 1
	}
	name := q.String()
	r.add("type", scope, name, extent{x.from, i, r.t[k].pair}, params{}, true)
	r.blockTS(k+1, r.t[k].pair, r.under(scope, name, i))
	return r.t[k].pair + 1
}

// classTS reads the class whose keyword is at x.name, under the name of its
// own or, for one that has none, name.
func (r *reader) classTS(x extent, end int, scope, name string) int {
	i := x.name + 1
	if r.isWord(i) && !r.in(i, "extends", "implements") {
		if name == "" || name == "default" {
			name = r.text(i)
		}
		x.name = i
	}
	open := r.body(i, end)
	if open < 0 || name == "" {
		return r.endTS(i, end)
	}
	x.last = r.t[open].pair
	r.add("class", scope, name, x, params{}, true)
	in := r.under(scope, name, x.name)
	for m := open + 1; m < x.last; {
		m = max(m+1, r.memberTS(m, x.last, in))
	}
	return x.last + 1
}

// memberTS reads the member at from and is the token after it: a method,
// an accessor or a field whose value is a function is a method.
func (r *reader) memberTS(from, end int, scope string) int {
	i := r.decorators(from)
	accessor := false
	for i < end && r.in(i, modifiersTS...) && !r.in(i+1, "(", "=", ":", ";", "?", "!", "}", "<", ",") {
		accessor = accessor || r.in(i, "get", "set")
		i++
	}
	if i >= end || r.in(i, ";", "{") {
		return r.past(min(i, end-1))
	}
	i = r.after(i, "*")
	name := r.text(i)
	if r.isStr(i) {
		name = r.t[i].text
	}
	named := r.t[i].pair < 0 && plain(name)
	k := r.angle(r.after(r.past(i), "?", "!"))
	x := extent{from: r.t[from].at, name: i}
	if r.is(k, "(") {
		p, last, body := r.callableTS(k, end)
		if accessor {
			p = params{}
		}
		if x.last = last; named {
			r.add("method", scope, name, x, p, body)
		}
		return last + 1
	}
	if r.is(k, ":") {
		k = r.typeEndTS(k + 1)
	}
	if r.is(k, "=") {
		if p, last, ok := r.valueTS(k+1, end, false); ok && named {
			x.last = last
			r.add("method", scope, name, x, p, true)
			return last + 1
		}
	}
	return r.endTS(max(i, k-1), end)
}

// typeEndTS is the token after the type at i.
func (r *reader) typeEndTS(i int) int {
	if !r.nest(i) {
		return i
	}
	defer r.unnest()
	for {
		i = r.after(i, "|", "&", "keyof", "typeof", "readonly", "unique", "infer", "asserts", "new", "abstract", "-")
		if i >= len(r.t) {
			return len(r.t)
		}
		takes := false // an arrow after it is the type's own
		switch {
		case r.is(i, "<"):
			i = max(i+1, r.angle(i))
			continue
		case r.in(i, "(", "[", "{"):
			takes = r.is(i, "(")
			i = r.past(i)
		case r.t[i].kind == punct:
			return i
		default:
			if i++; r.is(i-1, "import") && r.is(i, "(") {
				i = r.past(i)
			}
			for r.is(i, ".") && r.isWord(i+1) {
				i += 2
			}
			i = r.angle(i)
		}
		for r.is(i, "[") && !r.t[i].first {
			i = r.past(i)
		}
		switch {
		case r.in(i, "|", "&", "is"), takes && r.is(i, "=>"):
			i++
		case r.is(i, "extends"):
			if i = r.typeEndTS(i + 1); !r.is(i, "?") {
				return i
			}
			if i = r.typeEndTS(i + 1); !r.is(i, ":") {
				return i
			}
			i++
		default:
			return i
		}
	}
}

// endTS is the token after the statement at i: past its semicolon, or the
// first of a line where the language puts one in.
func (r *reader) endTS(i, end int) int {
	for j := i; j < end; j = r.past(j) {
		if r.is(j, ";") {
			return j + 1
		}
		if j > i && r.t[j].first && r.breaksTS(j) {
			return j
		}
	}
	return end
}

// breaksTS reports whether token j, the first of its line, starts another
// statement: the one before it ends a value and j continues none.
func (r *reader) breaksTS(j int) bool {
	switch p := r.t[j-1]; {
	case p.kind == punct && !r.in(j-1, ")", "]", "}", "++", "--", ">"),
		r.in(j-1, "extends", "implements", "keyof", "typeof", "new", "in", "of", "as", "await", "instanceof"),
		r.in(j-1, "const", "let", "var") && !r.is(j-2, "as"):
		return false
	}
	if r.t[j].kind == punct {
		return r.in(j, "{", "@", "}")
	}
	return !r.in(j, "in", "instanceof", "as", "satisfies", "extends", "implements", "is")
}

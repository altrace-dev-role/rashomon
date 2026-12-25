package treesit

import (
	"slices"
	"strings"
)

// readCpp reads a C or C++ file.
func readCpp(r *reader) error {
	r.blockCpp(0, len(r.t), "", "")
	return nil
}

// blockCpp reads the declarations from i to end; class is the name of the
// class they are of, "" outside one.
func (r *reader) blockCpp(i, end int, scope, class string) {
	if !r.nest(i) {
		return
	}
	defer r.unnest()
	for i < end {
		i = max(i+1, r.declarationCpp(i, end, scope, class))
	}
}

// declarationCpp reads the declaration at from and is the token after it.
func (r *reader) declarationCpp(from, end int, scope, class string) int {
	i := r.aloneCpp(from, end)
	if i > from {
		return i
	}
	for r.is(i, "template") {
		i = max(i+1, r.angle(i+1))
	}
	i = r.after(i, "inline", "export")
	if i >= end {
		return end
	}
	x := extent{from: r.t[from].at, name: i + 1}
	switch r.text(i) {
	case ";", "}":
		return i + 1
	case "namespace":
		return r.namespaceCpp(i, end, scope)
	case "extern":
		if r.isStr(i+1) && r.is(i+2, "{") {
			r.blockCpp(i+3, r.t[i+2].pair, scope, class)
			return r.t[i+2].pair + 1
		}
		if r.isStr(i + 1) {
			i += 2
		}
	case "public", "private", "protected", "signals", "slots":
		if r.is(i+1, ":") {
			return i + 2
		}
		return i + 1
	case "using":
		if r.isWord(i+1) && r.is(i+2, "=") {
			x.last = r.through(i, end) - 1
			r.add("type", scope, r.text(i+1), x, params{}, true)
		} else if class == "" { // a class's own using is of its members alone
			r.usingCpp(i, r.through(i, end)-1)
		}
		return r.through(i, end)
	case "friend":
		if k := r.find(i, end, "{", ";"); r.is(k, "{") {
			return r.past(k)
		}
		return r.through(i, end)
	case "static_assert":
		return r.through(i, end)
	case "typedef":
		return r.typedefCpp(x, i, end, scope)
	case "class", "struct", "union", "enum":
		if next := r.typeCpp(x, i, end, scope); next > i {
			return next
		}
	}
	return r.declaredCpp(x, i, end, scope, class)
}

// usingCpp keeps what the using at i, which ends at the semicolon last,
// brings in where calls are read: one name, under its last part, or every
// name of a namespace. One of any other form brings in none.
func (r *reader) usingCpp(i, last int) {
	if r.named == nil || !r.is(last, ";") || !r.isWord(last-1) {
		return
	}
	k, local := i+1, r.text(last-1)
	if r.is(k, "namespace") {
		k, local = k+1, "*"
	}
	var spec strings.Builder
	for ; k < last; k++ {
		if !r.is(k, "::") && (!r.isWord(k) || r.isWord(k+1)) {
			return
		}
		spec.WriteString(r.text(k))
	}
	r.f.binds = append(r.f.binds, binding{local: local, spec: strings.TrimPrefix(spec.String(), "::")})
}

// aloneCpp is the token after the macros at i that stand alone on their
// lines before a declaration, or i. Such a macro may open a namespace or
// close one, and is no part of what follows. Before anything else the name
// may be the type a function gives, and stays.
func (r *reader) aloneCpp(i, end int) int {
	k := i
	for k+1 < end && r.isWord(k) && r.t[k].first && r.t[k+1].first && strings.ToUpper(r.text(k)) == r.text(k) {
		k++
	}
	if r.in(k, "class", "enum", "export", "extern", "friend", "inline", "namespace", "static_assert", "struct", "template",
		"typedef", "union", "using") {
		return k
	}
	return i
}

// namespaceCpp reads what a namespace holds; one with no name adds none.
func (r *reader) namespaceCpp(i, end int, scope string) int {
	open := r.find(i, end, "{", ";", "=")
	if open < 0 || !r.is(open, "{") {
		return r.through(i, end)
	}
	var name qualified
	for k := i + 1; k < open; k++ {
		if r.isWord(k) && !r.is(k, "inline") {
			name.seg(".", r.text(k))
		}
	}
	switch {
	case name.over: // refused, and what it holds is not read under half a name
		r.tooLong(i)
		return r.t[open].pair + 1
	case name.parts > 0:
		scope = r.under(scope, name.String(), i)
	}
	r.blockCpp(open+1, r.t[open].pair, scope, "")
	return r.t[open].pair + 1
}

// typeCpp reads the definition of the class, structure, union or
// enumeration whose keyword is at i, or passes one only named. It is i for
// a keyword that opens the type of a function or a variable.
func (r *reader) typeCpp(x extent, i, end int, scope string) int {
	k, name := i+1, -1
	if r.is(i, "enum") {
		k = r.after(k, "class", "struct")
	}
	for k < end && !r.in(k, "{", ":", ";") {
		switch {
		case r.is(k, "["), r.is(k, "(") && r.in(k-1, "alignas", "__attribute__", "__declspec"):
			k = r.past(k) // an attribute
			continue
		case r.isWord(k) && !r.is(k, "final"):
			name = k
		case r.angle(k) > k:
			k = r.angle(k)
			continue
		case !r.isWord(k) && !r.is(k, "::"):
			return i
		}
		k++
	}
	open := r.body(k, end)
	switch {
	case k >= end:
		return end
	case r.is(k, ";") && name == k-1 && name == i+1:
		return k + 1 // named and not defined
	case open < 0:
		return i
	}
	last := r.t[open].pair
	if name >= 0 {
		kind, class := "type", ""
		if r.is(i, "class") {
			kind = "class"
		}
		r.add(kind, scope, r.text(name), extent{x.from, name, last}, params{}, true)
		if !r.is(i, "enum") {
			class = r.text(name)
			r.blockCpp(open+1, last, r.under(scope, class, name), class)
		}
	}
	if r.is(last+1, ";") {
		return last + 2
	}
	if r.isWord(last+1) && !r.t[last+1].first || r.is(last+1, "*") {
		return r.through(last+1, end)
	}
	return last + 1
}

// typedefCpp reads the name a typedef gives: the last before its end, or,
// of a pointer to a function, the one after the star. The structure it
// defines may have a name of its own.
func (r *reader) typedefCpp(x extent, i, end int, scope string) int {
	next := r.through(i, end)
	name := -1
	for k := i + 1; k < next-1; k = r.past(k) {
		if r.isWord(k) {
			name = k
		}
		if r.is(k, "(") && r.is(k+1, "*") && r.isWord(k+2) {
			name = k + 2
			break
		}
	}
	if tag := i + 2; r.in(i+1, "class", "enum", "struct", "union") && r.isWord(tag) && r.is(tag+1, "{") {
		r.add("type", scope, r.text(tag), extent{x.from, tag, next - 1}, params{}, true)
	}
	if name >= 0 {
		r.add("type", scope, r.text(name), extent{x.from, name, next - 1}, params{}, true)
	}
	return next
}

// declaredCpp reads a function or a variable: the name before the first
// parenthesis is a function's, the name before an equals sign or the end a
// variable's. A name with neither a type nor its class's spelling before a
// parenthesis is a macro's use, and passed with its braces.
func (r *reader) declaredCpp(x extent, i, end int, scope, class string) int {
	start, name, constant := i, -1, false
	for i < end {
		switch {
		case r.is(i, "operator"):
			return r.operatorCpp(x, start, i, end, scope)
		case r.in(i, "decltype", "alignas", "__attribute__", "__declspec", "noexcept", "explicit") && r.is(i+1, "("):
			i = r.past(i + 1)
			continue
		case r.in(i, "public", "private", "protected") && r.is(i+1, ":"):
			return i // a macro's use with no end stood before it
		case r.isWord(i):
			name = i
			constant = constant || r.in(i, "const", "constexpr", "constinit")
		// The name stands before the parenthesis, or before the arguments a
		// specialization names its template by: parse<int>(.
		case r.is(i, "(") && name >= 0 && (name == i-1 || r.angle(name+1) == i) && !r.in(i+1, "*", "&"):
			return r.functionCpp(x, start, name, i, end, scope, class)
		case r.in(i, "=", ";", "{", ",", "(", ":"):
			next := r.through(i, end)
			if name > start && !r.is(i, "(") && (class == "" || constant) {
				kind := "var"
				if constant {
					kind = "const"
				}
				r.add(kind, scope, r.text(name), extent{x.from, name, next - 1}, params{}, true)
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

// operatorCpp reads the operator whose keyword is at i: its name is the
// keyword and the marks after it, or the type it converts to, by that type's
// last name: what qualifies the type is no part of the operator's name, and a
// colon may stand in no id. The class the keyword is qualified by (A of
// A::operator==) is its scope, as a function's is, so that two classes'
// operators are two; start is where the declaration's own tokens start.
func (r *reader) operatorCpp(x extent, start, i, end int, scope string) int {
	var name qualified
	name.add("operator")
	k := i + 1
	if r.is(k, "(") && r.is(r.past(k), "(") {
		name.add("()")
		k = r.past(k)
	}
	for ; k < end && !r.is(k, "("); k++ {
		if r.is(k, "::") || r.isWord(k) && r.is(k+1, "::") {
			continue
		}
		name.add(r.text(k))
	}
	if k >= end {
		return end
	}
	q, _ := r.qualifiersCpp(i, start)
	if name.over || q.over {
		r.tooLong(i)
		return r.macroCpp(k, end)
	}
	if q.parts > 0 {
		scope += q.String() + "."
	}
	x.name = i
	return r.bodyCpp(x, k, end, scope, name.String(), "method")
}

// qualifiersCpp is the names the token at first is qualified by, the
// outermost first, the arguments of a template's name passed, and the token
// of the outermost, first where there is none; start is where the
// declaration's own tokens start.
func (r *reader) qualifiersCpp(first, start int) (qualified, int) {
	var before []string // the nearest first
	for r.is(first-1, "::") {
		k := first - 2
		for d := 0; r.is(k, ">") || d > 0; k-- { // the arguments of a template's name
			if r.is(k, ">") {
				d++
			} else if r.is(k, "<") {
				d--
			}
			if d == 0 && r.is(k, "<") {
				k--
				break
			}
			if k <= start {
				break
			}
		}
		if !r.isWord(k) {
			break
		}
		first = k
		if len(before) <= maxSegments { // one more than may be: the name is then over
			before = append(before, r.text(k))
		}
	}
	var q qualified
	for _, part := range slices.Backward(before) {
		q.seg(".", part)
	}
	return q, first
}

// functionCpp reads the function named at name whose parameters open at
// open: a method where its class is around it or before its name.
func (r *reader) functionCpp(x extent, start, name, open, end int, scope, class string) int {
	text, first, kind := r.text(name), name, "func"
	if class != "" {
		kind = "method"
	}
	if r.is(name-1, "~") {
		text, first = "~"+text, name-1
	}
	q, outer := r.qualifiersCpp(first, start) // the names its own is qualified by
	if outer < first {
		first, kind = outer, "method"
	}
	if q.over {
		r.tooLong(name)
		return r.macroCpp(open, end)
	}
	qual := ""
	if q.parts > 0 {
		qual = q.String() + "."
	}
	own := text == class || "~"+class == text || qual != "" && sameLast(qual, text)
	if first <= start && !own {
		return r.macroCpp(open, end)
	}
	if qual == "" && r.valuesCpp(open) {
		return r.through(open, end)
	}
	x.name = name
	return r.bodyCpp(x, open, end, scope+qual, text, kind)
}

// sameLast reports whether the last name of qual, a dot after each, is
// text's, a destructor's mark aside: a constructor's or a destructor's.
func sameLast(qual, text string) bool {
	if text != "" && text[0] == '~' {
		text = text[1:]
	}
	n := len(qual) - 1 - len(text)
	return n >= 0 && qual[n:len(qual)-1] == text && (n == 0 || qual[n-1] == '.')
}

// macroCpp is the token after the use of a macro whose arguments open at
// open, with the braces it may take.
func (r *reader) macroCpp(open, end int) int {
	k := r.past(open)
	if k < end && r.in(k, "{", ";") {
		k = r.past(k)
	}
	return k
}

// valuesCpp reports whether the parentheses at open hold a value, and so
// make an object and declare no function.
func (r *reader) valuesCpp(open int) bool {
	for _, p := range r.parts(open, true) {
		if r.t[p[0]].kind > word {
			return true
		}
	}
	return false
}

// bodyCpp reads a function from its parameters to its end: a semicolon, or
// its body, past what a constructor sets before it.
func (r *reader) bodyCpp(x extent, open, end int, scope, name, kind string) int {
	p := r.params(open, true, r.paramCpp)
	k := r.past(open)
	for k < end && !r.in(k, "{", ";", ":", ",") {
		k = max(k+1, r.past(k))
	}
	if r.is(k, ":") {
		for k++; k < end && !r.is(k, ";"); {
			for k < end && !r.in(k, "(", "{", ";") {
				k = max(k+1, r.angle(k))
			}
			if k = r.past(k); !r.in(k, ",", "...") {
				break
			}
			k++
		}
	}
	// The next semicolon is looked for where there is no body alone: after
	// one it may be the file's length away, from each function of the file.
	body := r.is(k, "{")
	if body {
		x.last = r.t[k].pair
	} else {
		x.last = r.through(k, end) - 1
	}
	r.add(kind, scope, name, x, p, body)
	return x.last + 1
}

// builtinCpp is the words that are a type, or part of one, and never a
// parameter's name.
var builtinCpp = []string{"bool", "char", "const", "double", "float", "int", "long", "short", "signed", "size_t", "unsigned",
	"void", "volatile", "wchar_t"}

// paramCpp reads one parameter: the last name of it, where something before
// it is a type; one with a type alone is shown as an underscore.
func (r *reader) paramCpp(lo, hi int) param {
	if r.is(lo, "...") {
		return param{name: "...", rest: true}
	}
	if hi == lo+1 && r.is(lo, "void") {
		return param{out: true}
	}
	p := param{name: "_"}
	typed := false
	for i := lo; i < hi; {
		switch {
		case r.is(i, "="):
			p.opt = true
			return p
		case r.is(i, "...") && !p.rest:
			p.rest = true
		case r.is(i, "(") && r.in(i+1, "*", "&") && r.isWord(i+2):
			p.name = r.text(i + 2)
			typed = false
		case r.isWord(i) && typed && !r.is(i-1, "::") && !slices.Contains(builtinCpp, r.text(i)):
			p.name = r.text(i)
		case r.isWord(i):
			typed = typed || !r.in(i, "const", "volatile", "struct", "class", "enum")
		}
		if k := r.angle(i); k > i {
			i = k
			continue
		}
		i = r.past(i)
	}
	return p
}

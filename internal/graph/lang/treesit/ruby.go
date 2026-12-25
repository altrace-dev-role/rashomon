package treesit

import "strings"

// opened is one open block of a Ruby file: the token that opened it, the
// names declared in it, and the declaration its end closes.
type opened struct {
	at    int
	scope string
	decl  int  // the declaration it ends, or -1
	from  int  // where that one starts, to tell it from one it reopened
	span  int  // its place in the file's spans, or -1
	def   bool // a def or in one, where nothing is declared
	loop  bool // a loop whose do, if it writes one, is its own
}

// rubyReader walks a Ruby file, the blocks open at each token before it.
type rubyReader struct {
	*reader
	open []opened
}

// readRuby reads a Ruby file by pairing each end with the word that opened
// its block: a file whose blocks do not pair is refused.
func readRuby(r *reader) error {
	w := &rubyReader{reader: r}
	for i := 0; i < len(r.t); {
		if r.t[i].kind != word || r.in(i-1, ".", "&.", "::") {
			i++
			continue
		}
		next, err := w.word(i)
		if err != nil {
			return err
		}
		i = max(i+1, next)
	}
	if len(w.open) > 0 {
		return ParseError{Line: r.t[w.open[0].at].line, Why: "a block opened at this line has no end"}
	}
	return nil
}

// scope is the names around the next declaration, and whether a def is. The
// innermost block says both, a def around it by what it was opened with
// (push): asked of every block open, each word of a file whose blocks nest
// would cost how deep it stands.
func (w *rubyReader) scope() (scope string, def bool) {
	if n := len(w.open); n > 0 {
		return w.open[n-1].scope, w.open[n-1].def
	}
	return "", false
}

// push opens a block at token at whose declarations are under scope.
func (w *rubyReader) push(at int, scope string) *opened {
	_, def := w.scope()
	w.open = append(w.open, opened{at: at, scope: scope, decl: -1, span: -1, def: def})
	return &w.open[len(w.open)-1]
}

// word reads the word at i and is the token to go on from.
func (w *rubyReader) word(i int) (int, error) {
	scope, def := w.scope()
	switch w.text(i) {
	case "end":
		return i + 1, w.end(i)
	case "class", "module":
		return w.typeRuby(i, scope, def), nil
	case "def":
		return w.defRuby(i, scope, def), nil
	case "if", "unless":
		if w.starts(i) {
			w.push(i, scope)
		}
	case "while", "until":
		if w.starts(i) {
			w.push(i, scope).loop = true
		}
	case "for":
		w.push(i, scope).loop = true
	case "case", "begin":
		w.push(i, scope)
	case "do":
		if n := len(w.open) - 1; n >= 0 && w.open[n].loop && w.reaches(w.open[n].at+1, i) {
			w.open[n].loop = false
			break
		}
		w.push(i, scope)
	case "require", "require_relative":
		w.requires(i)
	default:
		if c := w.text(i)[0]; 'A' <= c && c <= 'Z' && w.is(i+1, "=") && w.t[i].first && !def {
			w.add("const", scope, w.text(i), extent{w.t[i].at, i, w.lineEnd(i)}, params{}, true)
		}
	}
	return i + 1, nil
}

// reaches reports whether the statement at i goes on to token j: no
// semicolon stands between them, and each line between continues one.
func (w *rubyReader) reaches(i, j int) bool {
	for i = w.past(i); i <= j; i = w.past(i) {
		if w.is(i, ";") {
			return false
		}
		if !w.t[i].first || w.in(i, ".", "&.", "&&", "||") || w.in(i-1, "and", "or", "not") {
			continue
		}
		if p := w.t[i-1]; p.kind != punct || w.in(i-1, ")", "]", "}") {
			return false
		}
	}
	return true
}

// starts reports whether the word at i starts an expression, and so opens a
// block: after a value on its line it is a modifier of what stands there.
func (w *rubyReader) starts(i int) bool {
	if i == 0 || w.t[i].first {
		return true
	}
	p := w.t[i-1]
	if p.kind == punct {
		return !w.in(i-1, ")", "]", "}")
	}
	return w.in(i-1, "then", "do", "else", "and", "or", "not", "begin", "ensure")
}

// lineEnd is the last token of i's line, a bracket's lines among it.
func (w *rubyReader) lineEnd(i int) int {
	j := w.past(i)
	for j < len(w.t) && !w.t[j].first && !w.is(j, ";") {
		j = w.past(j)
	}
	return j - 1
}

// spanned is the place in the file's spans of the declaration just added, -1
// where none are kept. A span is a copy of its declaration, so the end that
// closes the block has both to widen.
func (w *rubyReader) spanned() int {
	if w.named == nil {
		return -1
	}
	return len(w.f.spans) - 1
}

// end closes the innermost block with the end at i, whose partner is then the
// word that opened it. Only the end is told: a word paired with a token after
// it would be passed as a bracket is (past), here and by the contracts' reader.
func (w *rubyReader) end(i int) error {
	n := len(w.open) - 1
	if n < 0 {
		return ParseError{Line: w.t[i].line, Why: "an end at this line closes no block"}
	}
	o := w.open[n]
	if o.decl >= 0 {
		if d := &w.f.Decls[o.decl]; d.From == o.from {
			d.End, d.To = w.t[i].line, w.t[i].end
		}
	}
	if o.span >= 0 && o.span < len(w.f.spans) {
		w.f.spans[o.span].End, w.f.spans[o.span].To = w.t[i].line, w.t[i].end
	}
	w.t[i].pair = o.at
	w.open = w.open[:n]
	return nil
}

// typeRuby reads a class or a module, or opens the class of an object,
// whose methods are declared under the names around it.
func (w *rubyReader) typeRuby(i int, scope string, def bool) int {
	if w.is(i+1, "<<") {
		w.push(i, scope)
		return i + 2
	}
	k := i + 1
	if w.is(k, "::") { // a name from the root, whatever stands around it
		scope = ""
		k++
	}
	var q qualified
	q.seg(".", w.text(k))
	for w.is(k+1, "::") && w.isWord(k+2) {
		q.seg(".", w.text(k+2))
		k += 2
	}
	name := q.String()
	o := w.push(i, scope)
	if q.over {
		w.tooLong(i)
	}
	if !plain(name) || def {
		return k + 1
	}
	kind := "type"
	if w.is(i, "class") {
		kind = "class"
	}
	o.scope = w.under(scope, name, k)
	o.decl, o.from, o.span = w.add(kind, scope, name, extent{w.t[i].at, k, k}, params{}, true), w.t[i].at, w.spanned()
	return k + 1
}

// defRuby reads a def: its name, a class method's without the object it is
// of, its parameters, and whether it ends on its own line.
func (w *rubyReader) defRuby(i int, scope string, def bool) int {
	k := i + 1
	for w.in(k+1, ".", "::") && w.t[k+1].at == w.t[k].end {
		k += 2
	}
	at := k
	var marks qualified
	marks.add(w.text(k))
	k++
	for marks.b.Len() > 0 && !w.isWord(at) && k < len(w.t) && w.t[k].at == w.t[k-1].end && !w.is(k, "(") {
		marks.add(w.text(k)) // an operator of more than one mark: [], ==, <=>
		k++
	}
	if marks.over {
		w.tooLong(at)
	}
	name := marks.String() // "" for one over, which is then not declared
	if w.isWord(at) && w.is(k, "=") && w.t[k].at == w.t[k-1].end {
		name += "="
		k++
	}
	kind := "func"
	if scope != "" {
		kind = "method"
	}
	p, k := w.paramsRuby(k)
	x := extent{from: w.t[i].at, name: min(at, len(w.t)-1), last: max(k-1, i)}
	if w.is(k, "=") { // the body is one expression, and has no end
		x.last = w.lineEnd(k)
		if !def && plain(name) {
			w.add(kind, scope, name, x, p, true)
		}
		return k + 1
	}
	o := w.push(i, scope)
	o.def = true
	if !def && plain(name) {
		o.decl, o.from, o.span = w.add(kind, scope, name, x, p, true), x.from, w.spanned()
	}
	return k
}

// paramsRuby reads the parameters at k, in parentheses or up to the line's
// end, and is them and the token after them. A keyword of the caller's is
// no argument by place, so a list with one is not counted.
func (w *rubyReader) paramsRuby(k int) (params, int) {
	var list [][2]int
	next := k
	switch {
	case w.is(k, "("):
		list, next = w.parts(k, false), w.past(k)
	case k < len(w.t) && !w.t[k].first && !w.in(k, ";", "="):
		next = w.lineEnd(k) + 1
		list = w.commas(k, next)
	}
	var ps []param
	keys := false
	for _, p := range list {
		one := w.paramRuby(p[0], p[1])
		keys = keys || strings.HasSuffix(one.name, ":") || strings.HasPrefix(one.name, "**")
		ps = append(ps, one)
	}
	out := listed(ps)
	out.has = !keys
	return out, next
}

// paramRuby reads one parameter.
func (w *rubyReader) paramRuby(lo, hi int) param {
	name := w.text(lo)
	switch {
	case w.in(lo, "*", "**"):
		if lo+1 < hi {
			name += w.text(lo + 1)
		}
		return param{name: name, rest: true}
	case w.is(lo, "&"):
		if lo+1 < hi {
			name += w.text(lo + 1)
		}
		return param{name: name, uncounted: true}
	case w.is(lo, "..."):
		return param{name: name, rest: true}
	case w.is(lo, "("):
		return param{name: "()"}
	}
	return param{name: name, opt: strings.HasSuffix(name, ":") && hi > lo+1 || w.find(lo, hi, "=") >= 0}
}

// requires reads a file named by a string: one beside the file as a path
// that starts with a dot.
func (w *rubyReader) requires(i int) {
	k := w.after(i+1, "(")
	if !w.isStr(k) || w.t[k].text == "" || strings.Contains(w.t[k].text, "#{") {
		return
	}
	spec := w.t[k].text
	if w.is(i, "require_relative") && !strings.HasPrefix(spec, ".") {
		spec = "./" + spec
	}
	w.f.Imports = append(w.f.Imports, Import{Spec: spec, Line: w.t[k].line})
	if w.named != nil { // what it declares at its top is this file's to name
		w.f.binds = append(w.f.binds, binding{local: "*", spec: spec})
	}
}

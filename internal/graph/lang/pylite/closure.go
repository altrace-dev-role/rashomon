package pylite

import "strings"

// maxNestDepth is how many defs may be open inside one def's body. CPython
// refuses a file indented past 100 levels (MAXINDENT), so a file past this
// is no program, and it is refused as one whose brackets nest too deep is.
const maxNestDepth = 128

// lexFrame is one def nested in a def's body, a scope of its own: its
// parameters and their annotations as readDef reads them, and the scope
// around it, by lexScope. Scope 0 is the outer def, which has no frame; scope
// n is frames[n-1] of the file's scan, so a scope's number is one def's in
// the file. bound is every name the scope binds, its parameters among them
// (seal). A frame writes no record: a nested def is its outer def's body.
type lexFrame struct {
	params, anns []string
	parent       int
	bound        map[string]bool
}

// openDef is a nested def whose body is open: its scope and the indent of
// its def line.
type openDef struct{ lexScope, indent int }

// lexWalk is the nested defs open at a line of an outer def's body,
// innermost last, at most maxNestDepth. until is the last line of the
// statement being read: a line inside an open bracket may be indented less
// than the def that holds it and ends no body.
type lexWalk struct {
	open  []openDef
	until int
}

// top is the scope of the innermost def open, 0 for the outer def.
func (w *lexWalk) top() int {
	if n := len(w.open); n > 0 {
		return w.open[n-1].lexScope
	}
	return 0
}

// line reads the body line lines[i] of the def caller, indented by indent,
// and is the last line read.
func (w *lexWalk) line(f *fileScan, lines []string, i, indent int, caller string) (int, error) {
	if i > w.until {
		for n := len(w.open); n > 0 && indent <= w.open[n-1].indent; n-- {
			w.open = w.open[:n-1]
		}
		w.until = stmtEnd(lines, i)
	}
	if m := pats().def.FindStringSubmatchIndex(lines[i]); m != nil {
		return w.nested(f, lines, i, indent, m, caller)
	}
	return w.statement(f, lines, i, caller)
}

// maxDeclared is how many names the global and nonlocal statements of one
// file's defs may bind, each counted once in a scope and once in each scope
// around it a nonlocal reaches (rebound). A file of defs nested as deep as
// maxNestDepth lets would otherwise keep that many binds for each name it
// states, so a file past this is refused as one whose defs nest too deep is:
// a bind left out could let a rule resolve what it must not.
const maxDeclared = 1 << 16

// statement reads the bindings and the calls of the statement at lines[i]
// into the innermost scope open, and is the last line read. A call that spans
// lines ends the reading of its first line, so the reading goes on after its
// close, on the line it closes on, until no call there spans lines. The lines
// between are the call's arguments, whose own calls are not read. A name a
// global or a nonlocal statement states again in its scope binds nothing
// more (fresh), and a file that states more than maxDeclared is refused. An
// import that goes on past its first line is one statement to its last line
// (readBinds), no further than the logical line goes (until): its names are
// bound once, where it starts, and each line after is read for its calls and
// for what binds anywhere, never as an import of its own. Read as one, a body
// of lines that each start an import and end in a backslash would be joined
// again from every line: the square of its length, in bytes and in binds.
func (w *lexWalk) statement(f *fileScan, lines []string, i int, caller string) (int, error) {
	binds, calls := len(f.binds), len(f.calls)
	last := min(readBinds(f, lines, i, caller, false), w.until)
	end, from := i, 0
	for {
		next, after := readCalls(f, lines, end, from, caller)
		if next == end && end < last {
			next, after = end+1, 0
		}
		if next == end {
			break
		}
		end, from = next, after
	}
	for k := i + 1; k <= end; k++ {
		c, _, _ := strings.Cut(lines[k], "#")
		readInner(f, c, k, caller, false)
	}
	w.tag(f, binds, calls)
	switch firstWord(strings.TrimSpace(lines[i])) {
	case "global", "nonlocal":
		f.binds = f.binds[:binds+f.fresh(f.binds[binds:])]
	}
	if w.top() != 0 && firstWord(strings.TrimSpace(lines[i])) == "nonlocal" {
		w.rebound(f, f.binds[binds:])
	}
	if len(f.declared) > maxDeclared {
		return end, parseError{line: i + 1, why: "global and nonlocal statements bind more names than a file is read for"}
	}
	return end, nil
}

// fresh moves to the front of binds, those of a global or a nonlocal
// statement, each one the file's statements of the two kinds have not made
// before (declare), and is how many they are.
func (f *fileScan) fresh(binds []bind) int {
	n := 0
	for _, b := range binds {
		if f.declare(b) {
			binds[n] = b
			n++
		}
	}
	return n
}

// declare reports whether b is the first bind of its name and value in its
// scope that a global or a nonlocal statement of the file makes, whatever its
// line, and keeps that it is made. A rule reads that a scope binds a name
// another way, not how often, so the first says all the later ones would.
// Past maxDeclared none is the first, and statement refuses the file.
func (f *fileScan) declare(b bind) bool {
	b.line = 0
	if f.declared[b] || len(f.declared) > maxDeclared {
		return false
	}
	if f.declared == nil {
		f.declared = map[bind]bool{}
	}
	f.declared[b] = true
	return true
}

// tag puts the binds and the calls read since the two counts in the
// innermost scope open. Their caller stays the outer def, whose edges they
// are.
func (w *lexWalk) tag(f *fileScan, binds, calls int) {
	for k := binds; k < len(f.binds); k++ {
		f.binds[k].lexScope = w.top()
	}
	for k := calls; k < len(f.calls); k++ {
		f.calls[k].lexScope = w.top()
	}
}

// rebound records the names of a nonlocal statement, binds, in every scope
// around the one that states it: any of them may hold the name, and a value
// set to it here is one no rule reads there. A scope keeps each name once
// (declare), however many statements of the defs in it state the name.
func (w *lexWalk) rebound(f *fileScan, binds []bind) {
	names := append([]bind(nil), binds...)
	for at := f.frames[w.top()-1].parent; len(f.declared) <= maxDeclared; at = f.frames[at-1].parent {
		for _, b := range names {
			if b.lexScope = at; f.declare(b) {
				f.binds = append(f.binds, b)
			}
		}
		if at == 0 {
			return
		}
	}
}

// nested reads the def nested at lines[i], m the match of its def pattern:
// its name is a binding of the scope around it, and the calls of its header
// are that scope's, since a default is evaluated there. Its parameters are
// its own scope's alone, and so is a body on its def line. A default's call may
// span lines, and the header goes on after its close. The header is cut from
// its last line once read, so that line is then the body's.
func (w *lexWalk) nested(f *fileScan, lines []string, i, indent int, m []int, caller string) (int, error) {
	name := lines[i][m[4]:m[5]]
	d, colon, err := readDef(lines, i, name, m[1]-1)
	if err != nil {
		return i, err
	}
	if len(w.open) >= maxNestDepth {
		return i, parseError{line: i + 1, why: "defs nest deeper than Python reads"}
	}
	binds, calls := len(f.binds), len(f.calls)
	f.binds = append(f.binds, bind{scope: caller, name: name, line: i + 1})
	last := lines[colon]
	lines[colon] = last[:d.body]
	for k, from := i, m[1]-1; k <= colon; {
		if end, after := readCalls(f, lines, k, from, caller); end > k {
			k, from = end, after
		} else {
			k, from = k+1, 0
		}
	}
	w.tag(f, binds, calls)
	f.frames = append(f.frames, lexFrame{params: d.params, anns: d.anns, parent: w.top()})
	w.open = append(w.open, openDef{lexScope: len(f.frames), indent: indent})
	lines[colon] = strings.Repeat(" ", d.body) + last[d.body:]
	if code(lines[colon]) == "" {
		return colon, nil
	}
	return w.statement(f, lines, colon, caller)
}

// inline reads the body a def of the module or of a class writes on the line
// its header ends on, lines[colon] from column body on, as def a(x): return
// b(x): the statement there is the def caller's, its calls and its bindings
// with it, and inline is the last line it takes, colon where the line holds
// no body. The header is cut from the line first, as nested cuts a nested
// def's, so that no default of it is read as the body's.
func (w *lexWalk) inline(f *fileScan, lines []string, colon, body int, caller string) (int, error) {
	rest := lines[colon][body:]
	if code(rest) == "" {
		return colon, nil
	}
	lines[colon] = strings.Repeat(" ", body) + rest
	return w.statement(f, lines, colon, caller)
}

// seal fills each frame's bound, once the file is read, and lets go of what
// was kept only to read it.
func (f *fileScan) seal() {
	f.declared = nil
	for i := range f.frames {
		f.frames[i].bound = map[string]bool{}
		for _, p := range f.frames[i].params {
			f.frames[i].bound[p] = true
		}
	}
	for _, b := range f.binds {
		if b.lexScope != 0 && !b.self {
			f.frames[b.lexScope-1].bound[b.name] = true
		}
	}
}

// outers reports whether name, read in scope at, is the outer def's: no
// nested def from there out binds it.
func (f *fileScan) outers(at int, name string) bool {
	for ; at != 0; at = f.frames[at-1].parent {
		if f.frames[at-1].bound[name] {
			return false
		}
	}
	return true
}

// returnClass is the one class a header's text after its parameters says a
// call gives, as Context in -> Context, -> Optional[Context] and
// -> Context | None; "" for any other annotation, a string among them, whose
// inside is blanked, and for none. What a coroutine gives is no call's
// value, so an async def has none (readDef).
func returnClass(text string) string {
	s, ok := strings.CutPrefix(strings.TrimSpace(text), "->")
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if head, rest, ok := strings.Cut(s, "["); ok {
		head = strings.TrimSpace(head)
		inner, closed := strings.CutSuffix(rest, "]")
		if !closed || head != "Optional" && !strings.HasSuffix(head, ".Optional") {
			return ""
		}
		s = inner
	}
	one := ""
	for _, p := range strings.Split(s, "|") {
		switch p = strings.TrimSpace(p); {
		case p == "None":
		case one != "" || !pats().dotted.MatchString(p):
			return ""
		default:
			one = p
		}
	}
	return one
}

// between is the code from lines[i][from] to before lines[end][to], its
// lines joined by a space.
func between(lines []string, i, from, end, to int) string {
	if i == end {
		return lines[i][from:to]
	}
	var b strings.Builder
	b.WriteString(strings.TrimSuffix(code(lines[i][from:]), `\`))
	for _, l := range lines[i+1 : end] {
		b.WriteString(" " + strings.TrimSuffix(code(l), `\`))
	}
	b.WriteString(" " + lines[end][:to])
	return b.String()
}

// withCall is the name called by the with item that ends where before does,
// the text of a line up to an as: with f() as x, and each item after a
// comma. It is false for an async with, whose value is awaited, and for an
// item that is not one call of one dotted name.
func withCall(before string) (string, bool) {
	if firstWord(strings.TrimSpace(before)) != "with" {
		return "", false
	}
	s := strings.TrimSpace(before)
	if !strings.HasSuffix(s, ")") {
		return "", false
	}
	depth, open := 0, -1
	for k := len(s) - 1; k >= 0 && open < 0; k-- {
		switch s[k] {
		case ')', ']', '}':
			depth++
		case '(', '[', '{':
			if depth--; depth == 0 {
				open = k
			}
		}
	}
	if open < 0 {
		return "", false
	}
	head := strings.TrimSpace(s[:open])
	from := len(head)
	for from > 0 && (nameByte(head[from-1]) || head[from-1] == '.') {
		from--
	}
	name, lead := head[from:], strings.TrimSpace(head[:from])
	if !pats().dotted.MatchString(name) || reserved(name) {
		return "", false
	}
	return name, lead == "with" || strings.HasSuffix(lead, ",") || strings.HasSuffix(lead, "(")
}

// retRef is what one def's return annotation names (returnClass), and the
// file the name is looked up in.
type retRef struct {
	from fileRef
	ann  string
}

// returning keeps what def d of file s returns, by the key a class of its
// name would have. Two defs of one key, as the overloads of one function,
// keep an annotation only where every one of them says the same.
func (t *table) returning(s scanned, d def) {
	k := classKey(s.u.Path, s.mod+"."+d.key())
	if was, ok := t.returns[k]; ok && was.ann != d.ret {
		d.ret = ""
	}
	t.returns[k] = retRef{from: fileRef{unit: s.u, mod: s.mod, imports: s.f.imports}, ann: d.ret}
}

// returned is the class the def at key says it returns, when the table
// holds it.
func (t *table) returned(key string) (string, bool) {
	r := t.returns[key]
	if r.ann == "" {
		return "", false
	}
	return t.class(r.from, r.ann)
}

// lexKey is one scope a name is bound in: a def by its key, or a def nested
// in one by its lexScope, which is one def's in the file.
type lexKey struct {
	caller   string
	lexScope int
}

// holder is the scope that binds name for code in scope at of def caller, by
// Python's rule for a closure: the scope itself, then each def around it out
// to caller. It is false when none does, and the name is the module's.
func (x *reach) holder(caller string, at int, name string) (lexKey, bool) {
	for {
		k := lexKey{lexScope: at}
		if at == 0 {
			k.caller = caller
		}
		if len(x.locals[k][name]) > 0 || x.params[k][name] {
			return k, true
		}
		if at == 0 {
			return k, false
		}
		at = x.frames[at-1].parent
	}
}

// shadows reports whether a scope around code in scope at of def caller binds
// name, by holder's walk, counting a parameter and every bind that is not
// loose. A loose bind is a name scan read where a binding stands and that the
// scope does not set, as f in d[f(x)] = v and the parameter of a lambda: it
// keeps the other rules from resolving, and it must not take from f(y) on
// the next line its call of the module's f.
func (x *reach) shadows(caller string, at int, name string) bool {
	for {
		k := lexKey{lexScope: at}
		if at == 0 {
			k.caller = caller
		}
		if x.params[k][name] || x.sets[k][name] {
			return true
		}
		if at == 0 {
			return false
		}
		at = x.frames[at-1].parent
	}
}

// localClasses are the keys of the classes local name, read in scope at of
// def caller, may be an instance of, each once, in the order read, and
// whether one is a guess (boundTo): when name is no parameter of the scope
// that binds it (holder) and every binding of it there is a constructor of a
// class the table holds, or a call a def's annotation says gives one. Any
// other binding gives none, and neither do more than maxClasses of them. A
// name's bindings are read at its first call and kept (local): read again at
// each, a def of K of them and C calls would cost K times C.
func (x *reach) localClasses(caller string, at int, name string) ([]string, bool) {
	in, ok := x.holder(caller, at, name)
	if !ok || x.params[in][name] {
		return nil, false
	}
	was, ok := x.local[in][name]
	if !ok {
		was = x.classesBound(caller, x.locals[in][name])
		if x.local[in] == nil {
			x.local[in] = map[string]classes{}
		}
		x.local[in][name] = was
	}
	return was.keys, was.unsure
}

// classesBound is localClasses for the bindings of one name in one scope of
// def caller.
func (x *reach) classesBound(caller string, binds []bind) classes {
	var c classes
	for _, b := range binds {
		k, guess, ok := x.boundTo(caller, b)
		if !ok || !c.add(k) {
			return classes{}
		}
		c.unsure = c.unsure || guess
	}
	return c
}

// paramClass is the key of the class parameter name, read in scope at of def
// caller, is annotated with in the scope that binds it (holder), as Store in
// def run(store: Store), when the annotation is one dotted name of a class
// the table holds and that scope binds name nowhere again; none otherwise.
func (x *reach) paramClass(caller string, at int, name string) []string {
	in, _ := x.holder(caller, at, name)
	a := x.anns[in][name]
	if a == "" || a == "?" || len(x.locals[in][name]) > 0 {
		return nil
	}
	if k, ok := x.t.class(x.from, a); ok {
		return []string{k}
	}
	return nil
}

// given is the class a call of ref, made in scope at of def caller, says it
// returns: of a def of the module or one it imports, or, for self.m and
// cls.m in a method, of the first m in the order of the method's class. A
// name some scope binds is none of these.
func (x *reach) given(caller string, at int, ref string) (string, bool) {
	head, _, _ := strings.Cut(ref, ".")
	k, bound := x.holder(caller, at, head)
	if m, ok := selfName(ref); ok {
		dot := strings.LastIndex(caller, ".")
		if dot < 0 || bound && k.lexScope != 0 {
			return "", false
		}
		return x.t.methodGives(x.classOf(caller[:dot]), m)
	}
	if bound {
		return "", false
	}
	key, ok := x.t.find(x.from, ref, func(k string) bool { _, ok := x.t.returns[k]; return ok })
	if !ok {
		return "", false
	}
	return x.t.returned(key)
}

// methodGives is the class method m says it returns, of the first class in
// the order of the one at key that defines m, none where a class before it
// binds m another way (lookup).
func (t *table) methodGives(key, m string) (string, bool) {
	for _, k := range t.order(key).keys {
		c := t.classes[k]
		if c == nil || len(c.attrs[m]) > 0 {
			return "", false
		}
		if c.methods[m] {
			return t.returned(classKey(c.unit, c.mod+"."+c.path+"."+m))
		}
	}
	return "", false
}

// boundTo is the class bind b of def caller sets its name to, and whether
// that is a guess: a class constructed is none, and what a def's annotation
// says it returns, or a with statement binds, which is what the value's
// __enter__ gives, is one.
func (x *reach) boundTo(caller string, b bind) (key string, guess, ok bool) {
	if b.val != valCtor && b.val != valWith {
		return "", false, false
	}
	if k, ok := x.t.class(x.from, b.ref); ok {
		return k, b.val == valWith, true
	}
	k, ok := x.given(caller, b.lexScope, b.ref)
	return k, true, ok
}

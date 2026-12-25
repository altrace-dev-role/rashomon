package pylite

import (
	"strings"
	"unicode"
)

// valKind is what one binding sets its name to, as far as scan reads it.
// Its zero value is valOther, a value no rule follows.
type valKind int

const (
	// valOther is any value scan does not read, and every binding that
	// names no value: a loop target, an as name, a parameter, an import, a
	// global or nonlocal, an augmented or a walrus assignment, a target of
	// a tuple or of a chain.
	valOther valKind = iota
	// valCtor is a call of one dotted name with nothing after its close, as
	// Store() or shop.Store(a, b) spanning lines: ref is the name called.
	valCtor
	// valNone is the word None.
	valNone
	// valName is one bare name, as store: ref is that name.
	valName
	// valAnnot is a name a class body annotates and sets to no value, as
	// the dataclass field store: Store: ref is the annotation's dotted
	// name. Any other annotation alone is valOther.
	valAnnot
	// valWith is what a with statement binds of a call of one dotted name,
	// as with Store() as s: ref is the name called (withCall).
	valWith
)

// bind is one binding of name read in a body. scope is the key of the def
// whose body holds it, a nested def's lines being the outer def's as scan
// reads them, or the class path when inClass: a line of a class body
// outside its defs. self is a binding of self.name. val and ref are what it
// is set to (valKind); line is its 1-based line. A rule that reads binds
// must see every one of a name, so a form scan cannot read is kept as
// valOther and never left out. lexScope is the def nested in scope that binds
// the name, 0 for scope itself (lexFrame). loose is a name the statement
// spells where a binding stands and does not set in scope: a name an
// assignment's target reads (targets), or a lambda's parameter, which is the
// lambda's own. It keeps a rule from resolving, as any bind does, and hides
// no def of the module (reach.shadows).
type bind struct {
	scope    string
	inClass  bool
	self     bool
	name     string
	val      valKind
	ref      string
	line     int
	lexScope int
	loose    bool
}

// classDef is one class scan reads at module level or in a class body: its
// dotted path in the module, its 1-based line, and its bases in the order
// written (readBases). A class in a def's body is part of that body, as
// scan reads it, and no classDef.
type classDef struct {
	path  string
	line  int
	bases []string
}

// readBases is the bases of the class whose base list opens at
// lines[i][open], with the index of the line the list closes on: each
// dotted name the list holds, a subscript cut off (Generic[T] is Generic),
// and "" for any other base, which no class of the table is. A keyword, as
// metaclass=M, and a ** part are no base and are left out. A comment on a
// line the list spans is cut before the list is split. It is false when the
// list does not close.
func readBases(lines []string, i, open int) ([]string, int, bool) {
	_, end, _, ok := group(lines, i, open)
	if !ok {
		return nil, i, false
	}
	cut := make([]string, end-i+1)
	for j := range cut {
		cut[j], _, _ = strings.Cut(lines[i+j], "#")
	}
	text, _, _, closed := group(cut, 0, open)
	if !closed {
		// blank leaves a # only where a comment opens, so the cut list
		// closes; were it not to, its bases would be hidden.
		return []string{""}, end, true
	}
	var out []string
	for _, p := range splitTop(text) {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "**") || len(assignEqs(p)) > 0 {
			continue
		}
		if k := strings.IndexByte(p, '['); k >= 0 {
			p = strings.TrimSpace(p[:k])
		}
		if !pats().dotted.MatchString(p) {
			p = ""
		}
		out = append(out, p)
	}
	return out, end, true
}

// compoundWords are the words that open a compound statement whose header
// ends at a colon, with a statement after it allowed on the same line.
var compoundWords = []string{"if", "elif", "else", "try", "except", "finally", "with", "for", "while", "async"}

// readBinds records the bindings of the statement on lines[i] in scope (a
// class path when inClass), and is the index of the last line it read. A
// statement with a call spanning lines is read here on its first line only,
// and readInner reads the forms that bind anywhere on the lines after it. An
// import is read as one logical line (importLine) and the line returned is
// its last: the caller goes on after it, so the lines a backslash joins are
// joined once, and not once more from each of them.
func readBinds(f *fileScan, lines []string, i int, scope string, inClass bool) int {
	c, _, _ := strings.Cut(lines[i], "#")
	add := func(self bool, name string, val valKind, ref string) {
		f.binds = append(f.binds, bind{scope: scope, inClass: inClass, self: self, name: name, val: val, ref: ref, line: i + 1})
	}
	other := func(text string) {
		eachTarget(text, func(self bool, name string) { add(self, name, valOther, "") })
	}
	readInner(f, c, i, scope, inClass)
	trim := strings.TrimSpace(c)
	switch w := firstWord(trim); w {
	case "global", "nonlocal", "case":
		other(trim[len(w):])
		return i
	case "import", "from":
		stmt, end := importLine(lines, i)
		other(stmt)
		return end
	case "class":
		if m := pats().class.FindStringSubmatch(c); m != nil {
			add(false, m[2], valOther, "")
		}
		return i
	}
	for _, s := range statements(c) {
		text := c[s[0]:s[1]]
		eqs := assignEqs(text)
		if len(eqs) == 0 {
			if name, _, ok := strings.Cut(text, ":"); ok && inClass && pats().bare.MatchString(strings.TrimSpace(name)) {
				if a := annotation(text); a != "?" {
					add(false, strings.TrimSpace(name), valAnnot, a)
				} else {
					add(false, strings.TrimSpace(name), valOther, "")
				}
			}
			continue
		}
		if len(eqs) == 1 {
			if m := pats().target.FindStringSubmatch(text[:eqs[0]]); m != nil {
				val, ref := classify(lines, i, s[0]+eqs[0]+1, s[1])
				add(m[1] != "", m[2], val, ref)
				continue
			}
		}
		targets(text[:eqs[len(eqs)-1]], func(self bool, name string, loose bool) {
			f.binds = append(f.binds, bind{scope: scope, inClass: inClass, self: self, name: name, line: i + 1, loose: loose})
		})
	}
	return i
}

// targets calls fn on each name the targets of an assignment name, text being
// the statement up to its last =, as eachTarget does, and says of each whether
// it is loose: read there and not set. A name is set where it stands as a
// target of its own, alone or in a tuple, a list or a chain. It is loose where
// a dot or an opening bracket follows it, as d in d[k] = v and o in o.a = v;
// inside the brackets of a subscript or of a call, or of a display, as f and x
// in d[f(x)] = v; in an annotation, past a colon outside brackets; and from
// the word lambda on, where a default of a lambda's parameter is the = the
// text was cut at (assignEqs) and what follows is the lambda's parameters.
func targets(text string, fn func(self bool, name string, loose bool)) {
	read, lambda := readOnly(text), false
	for _, m := range pats().word.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[4]:m[5]]
		rest := strings.TrimLeft(text[m[5]:], " \t")
		lambda = lambda || name == "lambda"
		fn(m[2] >= 0, name, lambda || read[m[4]] || rest != "" && strings.IndexByte(".[(", rest[0]) >= 0)
	}
}

// readOnly is, for each byte of an assignment's targets, whether a name there
// is one the targets read (targets): inside a bracket that follows a name or a
// closing bracket, which is a subscript's or a call's and no tuple's or list's,
// inside a brace, or past a colon outside brackets, up to the next = there.
func readOnly(text string) []bool {
	out := make([]bool, len(text))
	var open []bool
	ann, prev := false, byte(0)
	for k := 0; k < len(text); k++ {
		in := ann || len(open) > 0 && open[len(open)-1]
		out[k] = in
		switch c := text[k]; c {
		case '(', '[', '{':
			open = append(open, in || c == '{' || nameByte(prev) || prev == ')' || prev == ']')
		case ')', ']', '}':
			open = open[:max(len(open)-1, 0)]
		case ':':
			ann = ann || len(open) == 0
		case '=':
			ann = ann && len(open) > 0
		}
		if text[k] != ' ' && text[k] != '\t' {
			prev = text[k]
		}
	}
	return out
}

// readInner records, as valOther in scope, each binding on line i's code c
// that may stand anywhere in a statement: a for target (a comprehension's
// included), an as name, a lambda's parameters, and a walrus or augmented
// assignment. The one name a with statement binds of a call is a valWith. A
// lambda's parameters, and the names its defaults read, are loose: they are
// bound in the lambda alone, and scan keeps no scope for one.
// readCalls skips the lines a call's arguments span, and lexWalk.statement
// reads them here.
func readInner(f *fileScan, c string, i int, scope string, inClass bool) {
	add := func(self bool, name string) {
		f.binds = append(f.binds, bind{scope: scope, inClass: inClass, self: self, name: name, line: i + 1})
	}
	for _, m := range pats().forIn.FindAllStringSubmatch(c, -1) {
		eachTarget(m[1], add)
	}
	// The line's first word is read once, and not again for each as on it.
	stmt := strings.TrimLeftFunc(c, unicode.IsSpace)
	from, with := len(c)-len(stmt), firstWord(stmt) == "with"
	for _, m := range pats().asName.FindAllStringSubmatchIndex(c, -1) {
		target := c[m[2]:m[3]]
		if with && pats().bare.MatchString(target) {
			if ref, ok := withCall(c[from:m[0]]); ok {
				f.binds = append(f.binds, bind{scope: scope, inClass: inClass, name: target, val: valWith, ref: ref, line: i + 1})
				continue
			}
		}
		eachTarget(target, add)
	}
	for _, m := range pats().lambda.FindAllStringSubmatch(c, -1) {
		eachTarget(m[1], func(self bool, name string) {
			f.binds = append(f.binds, bind{scope: scope, inClass: inClass, self: self, name: name, line: i + 1, loose: true})
		})
	}
	for _, m := range pats().rebind.FindAllStringSubmatch(c, -1) {
		add(m[1] != "", m[2])
	}
}

// eachTarget calls fn on each name in text that a binding there may set:
// self.name as that attribute, and any other name not right after a dot.
// It may name more than the binding sets (a subscript's index, a keyword),
// never fewer, which only keeps a rule from resolving. The one rule a bind
// resolves, that a name a scope binds hides the module's (reach.shadows),
// reads past the names known to be more: the loose ones.
func eachTarget(text string, fn func(self bool, name string)) {
	for _, m := range pats().word.FindAllStringSubmatch(text, -1) {
		fn(m[1] != "", m[2])
	}
}

// firstWord is s's leading run of name runes.
func firstWord(s string) string {
	if k := strings.IndexFunc(s, func(r rune) bool { return !nameRune(r) }); k >= 0 {
		return s[:k]
	}
	return s
}

// statements is the [from, to) column range on code c of each simple
// statement: c split at each ; outside brackets, and a compound statement's
// header (if x:, else:, with a as b:, for a in b:) left out up to the colon
// that ends it, so a statement after that colon on the line is read as one.
// A colon of := ends no header. Whether a statement opens a compound one is
// asked once where it starts: asked again at each colon, a line of one long
// word and then colons is read as often as it holds colons.
func statements(c string) [][2]int {
	var out [][2]int
	depth, from, header := 0, 0, compound(c)
	for k := 0; k < len(c); k++ {
		switch c[k] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ':':
			if depth == 0 && header && (k+1 == len(c) || c[k+1] != '=') {
				from, header = k+1, compound(c[k+1:])
			}
		case ';':
			if depth == 0 {
				out = append(out, [2]int{from, k})
				from, header = k+1, compound(c[k+1:])
			}
		}
	}
	return append(out, [2]int{from, len(c)})
}

// compound reports whether s opens with a word of compoundWords. It reads no
// further than that word.
func compound(s string) bool {
	w := firstWord(strings.TrimLeftFunc(s, unicode.IsSpace))
	for _, k := range compoundWords {
		if w == k {
			return true
		}
	}
	return false
}

// assignEqs are the columns in statement s of each = that assigns: outside
// brackets, and no part of ==, !=, <=, >=, := or an augmented operator. A
// lambda's default is one too, which reads the statement's targets as a
// chain's, every one valOther.
func assignEqs(s string) []int {
	var out []int
	depth := 0
	for k := 0; k < len(s); k++ {
		switch s[k] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '=':
			if depth != 0 || (k+1 < len(s) && s[k+1] == '=') {
				continue
			}
			if k > 0 && strings.IndexByte("=!<>:+-*/%&|^@", s[k-1]) >= 0 {
				continue
			}
			out = append(out, k)
		}
	}
	return out
}

// classify is what the value from column at to column to on lines[i] sets
// a name to: None, one bare name, a constructor (a call of one dotted name
// whose close, on whatever line, has no code after it), or valOther.
func classify(lines []string, i, at, to int) (valKind, string) {
	rhs := lines[i][at:to]
	v := strings.TrimSpace(rhs)
	switch {
	case v == "None":
		return valNone, ""
	case pats().bare.MatchString(v):
		return valName, v
	}
	m := pats().ctor.FindStringSubmatchIndex(rhs)
	if m == nil {
		return valOther, ""
	}
	name := rhs[m[2]:m[3]]
	if reserved(name) || strings.HasSuffix(name, ".") || strings.Contains(name, "..") {
		return valOther, ""
	}
	_, end, closeAt, ok := group(lines, i, at+m[1]-1)
	if !ok {
		return valOther, ""
	}
	rest := lines[end][closeAt+1:]
	if end == i {
		rest = lines[i][closeAt+1 : max(to, closeAt+1)]
	}
	if code(rest) != "" {
		return valOther, ""
	}
	return valCtor, name
}

// stmtEnd is the index of the last line of the logical line that starts at
// lines[i]: it goes on past a line while a bracket or a string is open
// (strung) or the line's code ends in a backslash. The lines are read after
// blank (blank.go), so no bracket of a string or a comment counts. A string
// in one quote goes on only to a line that closes it first of all, the lines
// between blank: where another line follows, the string did not close and
// ended at its own line, as blank reads it.
func stmtEnd(lines []string, i int) int {
	depth, open := 0, ""
	for j := i; j < len(lines); j++ {
		c := code(lines[j])
		if len(open) == 1 && c != "" && c[0] != open[0] {
			return j - 1
		}
		depth += strings.Count(c, "(") + strings.Count(c, "[") + strings.Count(c, "{")
		depth -= strings.Count(c, ")") + strings.Count(c, "]") + strings.Count(c, "}")
		if open = strung(c, open); depth <= 0 && open == "" && !strings.HasSuffix(c, `\`) {
			return j
		}
	}
	return len(lines) - 1
}

// strung is the quotes of the string still open at the end of c, a line's
// code read after blank, open being those open at its start, "" for none.
// Blank leaves of a string its quotes alone, so a quote here opens a string
// or closes one: three of a kind open one that three of that kind close, on
// whatever line, and one opens one that the next of its kind closes.
func strung(c, open string) string {
	for k := 0; k < len(c); k++ {
		switch {
		case open != "":
			if strings.HasPrefix(c[k:], open) {
				k, open = k+len(open)-1, ""
			}
		case c[k] == '\'' || c[k] == '"':
			open = c[k : k+1]
			if k+2 < len(c) && c[k+1] == c[k] && c[k+2] == c[k] {
				open, k = c[k:k+3], k+2
			}
		}
	}
	return open
}

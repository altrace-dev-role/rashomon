package pylite

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// def is one function definition. class is the dotted path of the classes
// whose bodies hold it, innermost last, and empty for a module def: a def in
// a class body is a method of that class. end is the 1-based last line of
// its body (scan): the last line a body line or a call in it reaches, or the
// line of the colon that ends its header (readDef) when no line follows in
// its body. params is each parameter's name with its stars stripped, self
// and cls included, the names a call in the body cannot take for a local's.
// anns is each parameter's annotation in the order of params (annotation),
// and pos is how many of params, from the first, a positional argument can
// take: those before a bare * or a starred parameter. ret is the class its
// return annotation names (returnClass), and body the column after the colon
// that ends its header. None of the four reaches a record.
type def struct {
	name   string
	class  string
	sig    string
	min    int
	max    string
	line   int
	end    int
	params []string
	anns   []string
	pos    int
	ret    string
	body   int
}

// key is the def's name inside its class path, as Store.get or get: the
// name a call's caller carries, so a method shares no key with a module def
// of its name.
func (d def) key() string { return qualify(d.class, d.name) }

// qualify is name inside the dotted class path outer, or name alone when
// outer is empty.
func qualify(outer, name string) string {
	if outer == "" {
		return name
	}
	return outer + "." + name
}

// scope is one class whose body is open: its dotted path and the indent of
// its class line.
type scope struct {
	path   string
	indent int
}

// constDef is one module-level constant, NAME = something, by its name and
// its line: what it is set to is not kept.
type constDef struct {
	name string
	line int
}

// importRef is one imported name: from module import attr, or import
// module (attr ""), or a star import (attr "", see readFrom). A relative
// module keeps its leading dots until parse resolves it against the file's
// package.
type importRef struct {
	module string
	attr   string
}

// call is one call by name inside a def; caller is that def's key. args
// are its arguments as a class's constructor call passes them (readArgs),
// which no record carries. lexScope is the def nested in caller whose body
// makes the call, 0 for caller's own (lexFrame): its names are read there
// first, and the edge stays caller's.
type call struct {
	caller   string
	name     string
	argc     int
	line     int
	args     []arg
	lexScope int
}

// arg is one argument of a call: its keyword when it is passed as kw=, and
// what it is (valKind), a constructor or one bare name by ref, else
// valOther.
type arg struct {
	kw  string
	val valKind
	ref string
}

// fileScan is what scan reads from one file. classes and binds are read
// for the reach of a call on a local or an attribute (reach.go) and write
// no record of their own, and neither do frames, the defs nested in a def's
// body (closure.go). declared is the names the global and nonlocal statements
// of a def's body have bound, each once in a scope (declare), kept while the
// file is read.
type fileScan struct {
	defs     []def
	consts   []constDef
	imports  map[string]importRef
	calls    []call
	classes  []classDef
	binds    []bind
	frames   []lexFrame
	declared map[bind]bool
}

// importedModules is the distinct modules imported, sorted.
func (f fileScan) importedModules() []string {
	seen := map[string]bool{}
	for _, im := range f.imports {
		seen[im.module] = true
	}
	out := make([]string, 0, len(seen))
	for m := range seen {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

// patternSet is the line patterns, built on first use and never at init
// (RES-2).
type patternSet struct {
	once                              sync.Once
	def, class, cnst, call, from, imp *regexp.Regexp
	// The binding forms readBinds and readInner read (binds.go).
	target, bare, ctor, word, forIn, asName, lambda, rebind *regexp.Regexp
	// A base readBases keeps, and the method call after super() (readCalls).
	dotted, superDot *regexp.Regexp
}

var patterns patternSet

// pyName is the pattern of a name: a letter of any script or an underscore,
// then letters, marks, digits and underscores (nameRune). pyDotted is one with
// dots in it, and pyApart what stands before a name that is no part of a longer
// one and no attribute: a boundary of ASCII alone reads préparer() as a call of
// parer. pyTypeParams is the pattern of the type parameters that may follow a
// name, a bracket in them one deep (T: list[int]), with the white space after.
const (
	pyName       = `[\p{L}_][\p{L}\p{M}\p{Nd}_]*`
	pyDotted     = `[\p{L}_][\p{L}\p{M}\p{Nd}_.]*`
	pyApart      = `(?:^|[^\p{L}\p{M}\p{Nd}_.])`
	pyTypeParams = `(?:\[(?:[^\[\]]|\[[^\[\]]*\])*\]\s*)?`
)

// maxNameBytes is the longest name a file is read for: of a def or of a class,
// the classes around it included, of an import, of an annotation, and of
// whatever is looked up in the table (find). Each is written again for every
// def in the class, or every call through the name, so a name of a file's
// length and as many defs as fit beside it would cost their product. It is
// several times the longest name people write.
const maxNameBytes = 512

// pats is the built pattern set.
func pats() *patternSet {
	patterns.once.Do(func() {
		// A def's or a class's name is any letters Python takes for one, and
		// its type parameters (PEP 695: def first[T](xs), class Box[T]:) stand
		// between the name and what the pattern ends at, on the name's line.
		patterns.def = regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+(` + pyName + `)\s*` + pyTypeParams + `\(`)
		patterns.class = regexp.MustCompile(`^(\s*)class\s+(` + pyName + `)\s*` + pyTypeParams + `[(:]`)
		patterns.cnst = regexp.MustCompile(`^([A-Z_][A-Z0-9_]*)\s*(?::[^=]+)?=\s*(.+?)\s*$`)
		patterns.call = regexp.MustCompile(pyApart + `(` + pyDotted + `)\s*\(`)
		patterns.from = regexp.MustCompile(`^from\s+(\.+(?:[A-Za-z_][A-Za-z0-9_.]*)?|[A-Za-z_][A-Za-z0-9_.]*)\s+import\s+(.+)$`)
		patterns.imp = regexp.MustCompile(`^import\s+([A-Za-z_][A-Za-z0-9_.]*)(?:\s+as\s+([A-Za-z_][A-Za-z0-9_]*))?\s*$`)
		patterns.target = regexp.MustCompile(`^\s*(self\.)?(` + pyName + `)\s*(?::.*)?$`)
		patterns.bare = regexp.MustCompile(`^` + pyName + `$`)
		patterns.ctor = regexp.MustCompile(`^\s*(` + pyDotted + `)\s*\(`)
		patterns.word = regexp.MustCompile(pyApart + `(self\.)?(` + pyName + `)`)
		patterns.forIn = regexp.MustCompile(`\bfor\s+(.+?)\s+in\b`)
		patterns.asName = regexp.MustCompile(`\bas\s+(\([^)]*\)|\[[^\]]*\]|` + pyDotted + `)`)
		patterns.lambda = regexp.MustCompile(`\blambda\b([^:]*):`)
		patterns.rebind = regexp.MustCompile(pyApart + `(self\.)?(` + pyName + `)\s*(?::=|(?:\*\*|//|>>|<<|[-+*/%@&|^])=)`)
		patterns.dotted = regexp.MustCompile(`^` + pyName + `(?:\.` + pyName + `)*$`)
		patterns.superDot = regexp.MustCompile(`^\s*\.\s*(` + pyName + `)\s*\(`)
	})
	return &patterns
}

// scan reads src line by line, a module-level import as one logical line
// (importLine). A def's body is every following line more indented than the
// def, or inside an open bracket; calls are read from bodies only. The body
// rule comes before the test for a def: a def nested in a body is part of
// that body, so it is no symbol, the calls in it and after it are the outer
// def's, and an import indented in it is not the module's. A line the
// statement before it goes on to (stmtEnd) is the body's too, however little
// it is indented: the close of a string or of a bracket at the margin ends no
// def and no class. A nested def is a
// scope of its own for the names read in it (lexWalk). A class's body is
// every following line more indented than its class line, its bases read past when they span lines; a
// def in it is a method of the innermost class open at its line, and a class
// in a def's body is part of that body. A def's end is the last line its
// body takes, the lines of a call in it and of a def nested in it included;
// a blank or comment line is no body line, so it moves no end. A def's
// header is read to the colon that ends it, on whatever line that is
// (readDef): no line of it is a body line or a statement of its own. A body
// line is read for the bindings it makes before its calls (readBinds; a
// nested def's header for its name, lexWalk.nested), and so is a
// statement of a class body outside its defs, whose lines past its first
// are then passed over (stmtEnd). Each class at module level or in a class
// body is kept by its path, with its bases (classDef, readBases). A def's name
// or a class's path past maxNameBytes refuses the file.
func scan(src string) (fileScan, error) {
	f := fileScan{imports: map[string]importRef{}}
	lines := strings.Split(src, "\n")
	cur := ""
	curIndent := -1
	var walk lexWalk
	var classes []scope
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if cur != "" && i <= walk.until {
			// A line of the statement before it is the body's wherever it stands.
			indent = max(indent, curIndent+1)
		}
		if cur != "" && indent > curIndent {
			end, err := walk.line(&f, lines, i, indent, cur)
			if err != nil {
				return fileScan{}, err
			}
			i = end
			f.defs[len(f.defs)-1].end = i + 1
			continue
		}
		cur = ""
		for len(classes) > 0 && indent <= classes[len(classes)-1].indent {
			classes = classes[:len(classes)-1]
		}
		outer := ""
		if len(classes) > 0 {
			outer = classes[len(classes)-1].path
		}
		if m := pats().def.FindStringSubmatch(line); m != nil {
			d, end, err := readDef(lines, i, m[2], len(m[0])-1)
			if err != nil {
				return fileScan{}, err
			}
			d.class = outer
			cur, curIndent, walk = d.key(), len(m[1]), lexWalk{until: stmtEnd(lines, i)}
			if i, err = walk.inline(&f, lines, end, d.body, cur); err != nil {
				return fileScan{}, err
			}
			d.end = max(d.end, i+1)
			f.defs = append(f.defs, d)
			continue
		}
		if m := pats().class.FindStringSubmatch(line); m != nil {
			cd := classDef{path: qualify(outer, m[2]), line: i + 1}
			if len(cd.path) > maxNameBytes {
				return fileScan{}, parseError{line: i + 1, why: "a class's name is longer than a file is read for"}
			}
			if strings.HasSuffix(m[0], "(") {
				bases, end, ok := readBases(lines, i, len(m[0])-1)
				if !ok {
					// A list that does not close is a base no class is.
					bases = []string{""}
				}
				cd.bases, i = bases, end
			}
			classes = append(classes, scope{path: cd.path, indent: len(m[1])})
			f.classes = append(f.classes, cd)
			continue
		}
		if importStart(trim) {
			stmt, end := importLine(lines, i)
			for _, one := range strings.Split(stmt, ";") {
				readImport(f.imports, strings.TrimSpace(one))
			}
			i = end
			continue
		}
		if len(classes) > 0 {
			// A line of a class body outside its defs: an indented line,
			// which no module constant is.
			readBinds(&f, lines, i, outer, true)
			i = stmtEnd(lines, i)
			continue
		}
		if m := pats().cnst.FindStringSubmatch(line); m != nil {
			f.consts = append(f.consts, constDef{name: m[1], line: i + 1})
		}
	}
	f.seal()
	return f, nil
}

// importStart reports whether a statement's first word is from or import.
func importStart(s string) bool {
	if k := strings.IndexFunc(s, func(r rune) bool { return !nameRune(r) }); k >= 0 {
		s = s[:k]
	}
	return s == "from" || s == "import"
}

// importLine is the import statement that starts at lines[i], read as
// Python reads it, one logical line, with the index of the last physical
// line it takes. A comment ends its physical line, so a backslash inside a
// comment joins nothing; a backslash that ends the code joins the next line,
// and so does a bracket still open. Inside the bracket an import holds only
// names, commas, as, backslashes and the closing bracket, so a line with any
// other character ends the statement before that line. The lines are read
// after blank (blank.go), so an import-like line inside a string is spaces
// here and starts nothing. The lines read are taken whether or not they make
// an import, so no line is read twice and the scan stays linear in the lines.
func importLine(lines []string, i int) (string, int) {
	var b strings.Builder
	depth, j := 0, i
	for ; j < len(lines); j++ {
		c := code(lines[j])
		if depth > 0 && strings.IndexFunc(c, notName) >= 0 {
			break
		}
		depth += strings.Count(c, "(") - strings.Count(c, ")")
		joined := strings.HasSuffix(c, `\`)
		b.WriteString(strings.TrimSuffix(c, `\`))
		b.WriteByte(' ')
		if !joined && depth <= 0 {
			return strings.TrimSpace(b.String()), j
		}
	}
	return strings.TrimSpace(b.String()), j - 1
}

// code is a physical line of an import or of a def's header without its
// comment, trimmed.
func code(line string) string {
	c, _, _ := strings.Cut(line, "#")
	return strings.TrimSpace(c)
}

// nameRune is a rune a Python name holds past its first.
func nameRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r)
}

// notName is a rune no import holds inside its bracket: anything but a
// name's runes, a comma, a backslash, the closing bracket and white space.
func notName(r rune) bool {
	return !nameRune(r) && r != ',' && r != '\\' && r != ')' && !unicode.IsSpace(r)
}

// readImport records what one statement stmt of an import's line imports, and
// nothing for any other statement a semicolon puts on it. A module whose name
// is past maxNameBytes is one no file is.
func readImport(imports map[string]importRef, stmt string) {
	if m := pats().from.FindStringSubmatch(stmt); m != nil && len(m[1]) <= maxNameBytes {
		readFrom(imports, m[1], m[2])
	} else if m := pats().imp.FindStringSubmatch(stmt); m != nil && len(m[1]) <= maxNameBytes {
		name := m[1]
		if m[2] != "" {
			name = m[2]
		}
		imports[name] = importRef{module: m[1]}
	}
}

// readFrom records from module import a, b as c. A star import binds no one
// name the scan can list, so it is kept under * and its module, a key no
// name can take, with no attribute: it writes its module's imports edge, no
// references edge, and no call resolves through it. A part that is not one
// name, or one name as another, imports nothing, and neither does a name past
// maxNameBytes.
func readFrom(imports map[string]importRef, module, names string) {
	names = strings.Trim(strings.TrimSpace(names), "()")
	for _, part := range strings.Split(names, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part == "*" {
			imports["*"+module] = importRef{module: module}
			continue
		}
		attr, alias, has := strings.Cut(part, " as ")
		attr = strings.TrimSpace(attr)
		if alias = strings.TrimSpace(alias); !has {
			alias = attr
		}
		if !pats().bare.MatchString(attr) || !pats().bare.MatchString(alias) || len(attr) > maxNameBytes {
			continue
		}
		imports[alias] = importRef{module: module, attr: attr}
	}
}

// readDef reads a def starting at lines[i] with its parameter list opening
// at column open, possibly over several lines, and returns the def and the
// index of the line its header ends on (header). A list that does not
// close, a header with no colon after the close, or a name past maxNameBytes
// is a parse refusal at the def's line.
func readDef(lines []string, i int, name string, open int) (def, int, error) {
	if len(name) > maxNameBytes {
		return def{}, 0, parseError{line: i + 1, why: "a def's name is longer than a file is read for"}
	}
	text, end, closeAt, ok := group(lines, i, open)
	if !ok {
		return def{}, 0, parseError{line: i + 1, why: "a def's parameters do not close"}
	}
	colon, col, ok := header(lines, end, closeAt)
	if !ok {
		return def{}, 0, parseError{line: i + 1, why: "a def with no colon after its parameters"}
	}
	params := splitTop(text)
	d := def{name: name, line: i + 1, end: colon + 1, max: "0", body: col + 1}
	if firstWord(strings.TrimSpace(lines[i])) != "async" {
		d.ret = returnClass(between(lines, end, closeAt+1, colon, col))
	}
	var shown []string
	total, stop := 0, -1
	for _, p := range params {
		p = strings.TrimSpace(p)
		if strings.HasPrefix(p, "*") && stop < 0 {
			stop = len(d.params)
		}
		switch {
		case p == "" || p == "/" || p == "*":
		case strings.HasPrefix(p, "*"):
			d.max = "*"
			if n := paramName(strings.TrimLeft(p, "*")); n != "" {
				d.params = append(d.params, n)
				d.anns = append(d.anns, "?")
			}
		default:
			shown = append(shown, paramName(p))
			d.params = append(d.params, paramName(p))
			d.anns = append(d.anns, annotation(p))
			if p == "self" || p == "cls" {
				continue
			}
			total++
			if !strings.Contains(p, "=") {
				d.min++
			}
		}
	}
	if d.max != "*" {
		d.max = strconv.Itoa(total)
	}
	d.pos = len(d.params)
	if stop >= 0 {
		d.pos = stop
	}
	d.sig = "(" + strings.Join(shown, ", ") + ")"
	return d, colon, nil
}

// header is the index of the line a def's header ends on, with the column
// there of the colon that ends it: the first colon outside every bracket
// after its parameters close at lines[end][closeAt], on the logical line they close on. That line goes on
// past its physical line while a bracket is open, or when its code ends in
// a backslash (code), as importLine joins an import, so a return annotation
// may span lines; every bracket kind counts alike, as in group. The lines
// are read after blank (blank.go), so no colon or bracket of a string or a
// comment is seen here. It is false when the logical line ends with no such
// colon, the file's last line included.
func header(lines []string, end, closeAt int) (line, col int, ok bool) {
	depth := 0
	for j, from := end, closeAt+1; j < len(lines); j, from = j+1, 0 {
		line := lines[j]
		for k := from; k < len(line); k++ {
			switch line[k] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			case ':':
				if depth == 0 {
					return j, k, true
				}
			}
		}
		if depth <= 0 && !strings.HasSuffix(code(line), `\`) {
			return 0, 0, false
		}
	}
	return 0, 0, false
}

// paramName is one parameter's name as a def writes it: the text before the
// first colon or equals sign, so neither an annotation nor a default reaches
// a signature.
func paramName(p string) string {
	if k := strings.IndexAny(p, ":="); k >= 0 {
		p = p[:k]
	}
	return strings.TrimSpace(p)
}

// annotation is what parameter p, as a def writes it, is annotated with:
// "" when it has none, the dotted name it is when it is one, as Store in
// store: Store = None, and "?" for any other, as Optional[Store], a union,
// or a string (blanked), which no class is, and for one past maxNameBytes. A
// starred parameter's is "?" too (readDef).
func annotation(p string) string {
	k := strings.IndexAny(p, ":=")
	if k < 0 || p[k] == '=' {
		return ""
	}
	a := p[k+1:]
	if eqs := assignEqs(a); len(eqs) > 0 {
		a = a[:eqs[0]]
	}
	if a = strings.TrimSpace(a); len(a) <= maxNameBytes && pats().dotted.MatchString(a) {
		return a
	}
	return "?"
}

// readCalls records every call on lines[i] from column from on (and the
// lines a call's arguments span) inside caller, and returns the last line
// index read and, where that is past i, the column on it after the close that
// ends the span: what follows there is not read. A call's pattern takes one
// byte before the name, and the open paren of the call before may be that
// byte, as in print(add(2, 3)); one pass over the line has consumed it, so
// each search runs on its own from that paren. A super() with nothing in its
// parens and .name( right after its close is also a call of super().name,
// with that call's arguments.
func readCalls(f *fileScan, lines []string, i, from int, caller string) (end, after int) {
	line := lines[i]
	end = i
	span := func(e, closeAt int) {
		if e > end {
			end, after = e, closeAt+1
		} else if e == end && e > i {
			after = max(after, closeAt+1)
		}
	}
	for pos := from; ; {
		m := pats().call.FindStringSubmatchIndex(line[pos:])
		if m == nil {
			break
		}
		name := line[pos+m[2] : pos+m[3]]
		open := pos + m[1] - 1
		pos = open
		if reserved(name) {
			continue
		}
		text, e, closeAt, ok := group(lines, i, open)
		if !ok {
			continue
		}
		span(e, closeAt)
		f.calls = append(f.calls, call{caller: caller, name: name, argc: argc(text), line: i + 1, args: readArgs(text)})
		if name != "super" || strings.TrimSpace(text) != "" {
			continue
		}
		// super().name( is one more call, of name past the caller's class:
		// the call pattern takes no name right after a dot.
		rest := lines[e][closeAt+1:]
		if m := pats().superDot.FindStringSubmatchIndex(rest); m != nil {
			if args, e2, close2, ok := group(lines, e, closeAt+m[1]); ok {
				f.calls = append(f.calls, call{caller: caller, name: "super()." + rest[m[2]:m[3]], argc: argc(args), line: e + 1})
				span(e2, close2)
			}
		}
	}
	return end, after
}

// argc is the count of arguments in text, a call's text inside its parens.
func argc(text string) int {
	n := 0
	for _, a := range splitTop(text) {
		if strings.TrimSpace(a) != "" {
			n++
		}
	}
	return n
}

// readArgs is each argument in text, a call's text inside its parens, in
// order (arg): kw= read as a keyword when kw is one name, so a lambda's
// default is no keyword. A call that passes *x or **x may pass any
// parameter in any place, so it gives none.
func readArgs(text string) []arg {
	var out []arg
	for _, a := range splitTop(text) {
		a = strings.TrimSpace(a)
		switch {
		case a == "":
			continue
		case strings.HasPrefix(a, "*"):
			return nil
		}
		var g arg
		if eqs := assignEqs(a); len(eqs) > 0 {
			if kw := strings.TrimSpace(a[:eqs[0]]); pats().bare.MatchString(kw) {
				g.kw, a = strings.Clone(kw), strings.TrimSpace(a[eqs[0]+1:])
			}
		}
		g.val, g.ref = argValue(a)
		g.ref = strings.Clone(g.ref)
		out = append(out, g)
	}
	return out
}

// argValue is what argument a is: one bare name, a constructor (a call of
// one dotted name with nothing after its close), or valOther.
func argValue(a string) (valKind, string) {
	if pats().bare.MatchString(a) {
		return valName, a
	}
	m := pats().ctor.FindStringSubmatchIndex(a)
	if m == nil {
		return valOther, ""
	}
	name := a[m[2]:m[3]]
	if reserved(name) || strings.HasSuffix(name, ".") || strings.Contains(name, "..") {
		return valOther, ""
	}
	if _, _, closeAt, ok := group([]string{a}, 0, m[1]-1); !ok || strings.TrimSpace(a[closeAt+1:]) != "" {
		return valOther, ""
	}
	return valCtor, name
}

// splitTop splits text on commas at bracket depth zero that no lambda holds.
// A lambda at depth zero is open from its word to the first colon at depth
// zero after it, and a comma while one is open is that lambda's own, between
// its parameters: so a lambda as a default or as an argument is one part. A
// lambda in a lambda's parameters opens inside it and closes at its own
// colon first, so open counts the lambdas not yet closed. A comma after a
// lambda's colon, in its body, splits as any other.
func splitTop(text string) []string {
	var out []string
	depth, open := 0, 0
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case 'l':
			if depth == 0 && lambdaAt(text, i) {
				open++
				i += len("lambda") - 1
			}
		case ':':
			if depth == 0 && open > 0 {
				open--
			}
		case ',':
			if depth == 0 && open == 0 {
				out = append(out, text[start:i])
				start = i + 1
			}
		}
	}
	return append(out, text[start:])
}

// lambdaAt reports whether the word lambda starts at text[i]: the six
// letters, with no byte of a name right before them or right after.
func lambdaAt(text string, i int) bool {
	if !strings.HasPrefix(text[i:], "lambda") {
		return false
	}
	if i > 0 && nameByte(text[i-1]) {
		return false
	}
	k := i + len("lambda")
	return k >= len(text) || !nameByte(text[k])
}

// nameByte is a byte a Python name may hold: a letter, a digit, an
// underscore, or any byte of a character past ASCII.
func nameByte(b byte) bool {
	return b == '_' || b >= 0x80 || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z') || ('0' <= b && b <= '9')
}

// reserved is a keyword or statement word that precedes a parenthesis.
func reserved(name string) bool {
	switch name {
	case "if", "elif", "while", "for", "return", "and", "or", "not", "in", "is", "with", "assert", "yield", "await", "lambda", "except", "del", "print":
		return true
	}
	return false
}

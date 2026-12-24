package treesit

import "strings"

// selfRuby is the receiver that is the object, or the class, around a call.
const selfRuby = "self"

// callerRuby is caller for a language whose blocks close with a word. stmt
// is, by token, where the statement it is in ends: at the first token of the
// next line, a semicolon, or what closes the block or the bracket around it.
type callerRuby struct {
	*caller
	stmt []int
}

// callsRuby reads the calls of a Ruby file. The files it requires are read
// with its imports (requires). A bare name with no parentheses may be a
// variable or a call, and is read as neither.
func callsRuby(r *reader) {
	c := &callerRuby{caller: newCaller(r)}
	clear(c.skip) // an angle bracket compares, or names a superclass
	c.pairRuby()
	c.scopesRuby()
	c.sortLocals()
	for i := range c.t {
		c.reach(i)
		if c.isWord(i) {
			c.callRuby(i)
		}
	}
}

// pairRuby gives the word that opens each block the end that closes it, so
// that past passes a block as it does a bracket, and fills stmt. The calls
// are the last read of the tokens: no other reader sees these pairs.
func (c *callerRuby) pairRuby() {
	for i := range c.t {
		if p := c.t[i].pair; p >= 0 && p < i && c.is(i, "end") {
			c.t[p].pair = i
		}
	}
	n := len(c.t)
	c.stmt = make([]int, n+1)
	c.stmt[n] = n
	for i := n - 1; i >= 0; i-- {
		closes := c.t[i].pair >= 0 && c.t[i].pair < i
		if c.stmt[i] = i; !closes && !c.t[i].first && !c.is(i, ";") {
			c.stmt[i] = c.stmt[c.past(i)]
		}
	}
}

// scopesRuby is the first pass: the names a def's parameters, a block's, a
// rescue and an assignment bind, each to the end of the def or the block it
// is in. A name bound outside of both is seen by no def, and is not kept.
func (c *callerRuby) scopesRuby() {
	var open []int // where each def and block around the token ends
	for i := range c.t {
		for len(open) > 0 && open[len(open)-1] <= i {
			open = open[:len(open)-1]
		}
		to := c.t[i].pair
		switch {
		case c.in(i-1, ".", "&.", "::"): // a member of that name
		case c.is(i, "def"):
			if to < i { // its body is one expression
				to = c.stmt[i+1]
			}
			c.defParamsRuby(i, to)
			open = append(open, to)
		case c.in(i, "do", "{") && to > i:
			if c.is(i+1, "|") {
				c.bindRuby(i+2, c.find(i+2, to, "|"), to) // of one never closed, none
			}
			open = append(open, to)
		case c.is(i, "->") && c.is(i+1, "("):
			if end := c.t[i+1].pair; c.in(end+1, "do", "{") {
				c.bindRuby(i+2, end, max(c.t[end+1].pair, end))
			}
		case len(open) == 0:
		case c.is(i, "rescue"):
			if k := c.find(i+1, c.stmt[i+1], "=>", "rescue"); c.is(k, "=>") && c.isWord(k+1) {
				c.bind(c.text(k+1), extentOf{k + 1, open[len(open)-1]}, 0)
			}
		case c.assignsRuby(i): // the value is read before the name is bound
			c.bind(c.text(i), extentOf{c.stmt[i+1], open[len(open)-1]}, 0)
		}
	}
}

// assignsRuby reports whether the word at i is a variable being given a
// value. The lexer reads the operator =~ as two tokens.
func (c *callerRuby) assignsRuby(i int) bool {
	if !c.isWord(i) || !c.is(i+1, "=") || c.named[i] || c.is(i-1, "def") {
		return false
	}
	if c.is(i+2, "~") && c.t[i+2].at == c.t[i+1].end {
		return false
	}
	first := c.text(i)[0]
	return letter(first) && !('A' <= first && first <= 'Z')
}

// defParamsRuby binds, up to the token to, the parameters of the def at i, in
// parentheses or up to its line's end. The parts of its name touch.
func (c *callerRuby) defParamsRuby(i, to int) {
	k := i + 2
	for k < len(c.t) && c.t[k].at == c.t[k-1].end && !c.in(k, "(", ";") {
		k++
	}
	switch {
	case c.is(k, "("):
		c.bindRuby(k+1, c.t[k].pair, to)
	case k < len(c.t) && !c.is(k, "="):
		c.bindRuby(k, c.stmt[k], to)
	}
}

// bindRuby binds, up to the token to, each parameter named from lo to before
// hi, those of a pattern in parentheses among them.
func (c *callerRuby) bindRuby(lo, hi, to int) {
	for j := lo; j < hi; {
		starts := j == lo || c.in(j-1, ",", "(", "*", "**", "&", ";")
		if starts && c.is(j, "(") {
			j++
			continue
		}
		if starts && c.isWord(j) {
			c.bind(strings.TrimSuffix(c.text(j), ":"), extentOf{lo, to}, 0)
		}
		j = c.past(j)
	}
}

// callRuby reads the call of the name at i, where it is one: a name with a
// parenthesis that touches it, bare, of self or of a constant, or a class
// made, with parentheses or without. A symbol, a variable with a sigil and a
// hash's key hold their marks and are no names of a method.
func (c *callerRuby) callRuby(i int) {
	name := c.text(i)
	open := c.is(i+1, "(") && c.t[i+1].at == c.t[i].end
	if !open && (name != "new" || !c.is(i-1, ".")) || c.named[i] {
		return
	}
	if strings.IndexByte(":@$", name[0]) >= 0 || strings.HasSuffix(name, ":") {
		return
	}
	recv, from := "", i
	if c.in(i-1, ".", "&.", "::") {
		if recv, from = c.recvRuby(i - 1); from < 0 {
			return
		}
	} else if keywordRuby(name) || c.until[name] > i {
		return
	}
	if c.is(from-1, "def") {
		return // one written inside a body, which is not declared
	}
	argc := -1
	switch {
	case open:
		argc = c.argumentsRuby(i + 1)
	case c.stmt[i+1] == i+1 || c.in(i+1, ",", ".", "&."):
		argc = 0
	}
	c.f.calls = append(c.f.calls, Call{Name: name, Recv: recv, At: c.t[i].at, Line: c.t[i].line, Argc: argc})
}

// recvRuby is what the dot, or the two colons, at dot stand after, and the
// token it starts at: self, or a path of constants, its names parted by dots
// and one before them where it starts at the root. The token is -1 for a
// value, whose class the text does not tell.
func (c *callerRuby) recvRuby(dot int) (string, int) {
	j := dot - 1
	if c.is(dot, "&.") {
		return "", -1
	}
	if c.is(j, selfRuby) {
		return selfRuby, j
	}
	for constRuby(c.text(j)) && c.is(j-1, "::") && c.isWord(j-2) && c.t[j-2].end == c.t[j-1].at {
		j -= 2
	}
	if !constRuby(c.text(j)) || c.in(j-1, ".", "&.") {
		return "", -1
	}
	var path strings.Builder
	from := j
	if c.is(j-1, "::") {
		from = j - 1
		if k := from - 1; k >= 0 && c.t[k].end == c.t[from].at && (c.t[k].kind != punct || c.in(k, ")", "]", "}")) {
			return "", -1
		}
		path.WriteByte('.')
	}
	for k := j; k < dot; k += 2 {
		if k > j {
			path.WriteByte('.')
		}
		path.WriteString(c.text(k))
	}
	return path.String(), from
}

// constRuby reports whether s names a constant, as a class and a module are.
func constRuby(s string) bool { return s != "" && 'A' <= s[0] && s[0] <= 'Z' }

// argumentsRuby is how many arguments the parenthesis at open holds, -1 where
// one is spread. The pairs written with no braces are one hash, and a block
// passed is no argument. It reads what the parenthesis itself holds alone.
func (c *callerRuby) argumentsRuby(open int) int {
	n, keys, end := 0, 0, c.t[open].pair
	for from := open + 1; from < end; {
		if c.in(from, "*", "**", "...") {
			return -1
		}
		key := c.isWord(from) && strings.HasSuffix(c.text(from), ":") || c.isStr(from) && c.is(from+1, ":")
		i := from
		for ; i < end && !c.is(i, ","); i = c.past(i) {
			key = key || c.is(i, "=>")
		}
		switch {
		case key:
			keys = 1
		case !c.is(from, "&"):
			n++
		}
		from = i + 1
	}
	return n + keys
}

// keywordRuby reports whether a word before a parenthesis is the language's
// own and calls no method a file declares.
func keywordRuby(s string) bool {
	switch s {
	case "if", "unless", "while", "until", "elsif", "else", "case", "when", "in", "then", "do", "for", "and", "or", "not",
		"return", "yield", "super", "break", "next", "redo", "retry", "begin", "rescue", "ensure", "end", "class", "module",
		"def", "alias", "undef", "defined?", "self", "nil", "true", "false", "BEGIN", "END":
		return true
	}
	return false
}

// calleeRuby is the declaration the call c of a file of the module m is of: a
// method of the class or the module around it, a function of the file or of
// one it requires, a method of a constant or, of a class made, its
// initialize or, where none is written, the class. A method inherited, or one
// a module mixes in, is not looked for.
func calleeRuby(x *symIndex, m *module, at *around, c *Call) (sym, bool) {
	d, _ := at.inner("class", "type")
	files := x.requiredPHP(m, "") // by the language's own targets, which are Ruby's here
	switch c.Recv {
	case "":
		if s, ok := x.sym(m.at.stem, within(d.Qual, c.Name), "method"); ok {
			return s, true
		}
		return x.firstRuby(files, c.Name, "func")
	case selfRuby:
		if d.Qual == "" {
			return sym{}, false
		}
		return x.memberRuby(files[:1], d.Qual, c.Name)
	}
	scope, recv := d.Qual, c.Recv
	if rest, ok := strings.CutPrefix(recv, "."); ok {
		scope, recv = "", rest
	}
	for ; ; scope = outer(scope) {
		qual := within(scope, recv)
		if s, ok := x.memberRuby(files, qual, c.Name); ok {
			return s, true
		}
		// A class nearer hides one further out, whether it has the method or not.
		if _, ok := x.firstRuby(files, qual, "class"); ok || scope == "" {
			return sym{}, false
		}
	}
}

// memberRuby is what name calls on the class or the module qual of files.
func (x *symIndex) memberRuby(files []*module, qual, name string) (sym, bool) {
	if name != "new" {
		return x.firstRuby(files, within(qual, name), "method")
	}
	if s, ok := x.firstRuby(files, within(qual, "initialize"), "method"); ok {
		return s, true
	}
	return x.firstRuby(files, qual, "class")
}

// firstRuby is the declaration qual, of the kind given, of the first of files
// that has it.
func (x *symIndex) firstRuby(files []*module, qual, kind string) (sym, bool) {
	for _, m := range files {
		if s, ok := x.sym(m.at.stem, qual, kind); ok {
			return s, true
		}
	}
	return sym{}, false
}

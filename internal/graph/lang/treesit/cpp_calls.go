package treesit

import (
	"slices"
	"strings"
)

// thisCpp is the receiver that is the object around a call.
const thisCpp = "this"

// includedCpp is the name of the binding that takes in all a header
// declares, which tells it from a using directive's.
const includedCpp = "#include"

// maxTailCpp is how many tokens and brackets may stand between a function's
// parameters and its body: qualifiers, macros, and the type it says it gives.
const maxTailCpp = 32

// callerCpp is caller for C and C++. opener is, by token, the angle bracket
// the one there closes, 0 for a token that closes none.
type callerCpp struct {
	*caller
	opener []int
	friend bool // the statement being read names a friend, which binds nothing
}

// callsCpp reads the calls of a C or C++ file. A name it uses may be of any
// header it includes. What an attribute holds is not run.
func callsCpp(r *reader) {
	for _, im := range r.f.Imports {
		r.f.binds = append(r.f.binds, binding{local: "*", name: includedCpp, spec: im.Spec})
	}
	c := &callerCpp{caller: newCaller(r), opener: make([]int, len(r.t))}
	for i, k := range c.skip {
		if c.is(i-1, "operator") {
			c.skip[i] = 0 // the operator's own name
		} else if k > i {
			c.opener[k-1] = i
		}
	}
	c.scopesCpp()
	c.sortLocals()
	for i := 0; i < len(c.t); i++ {
		c.reach(i)
		switch {
		case c.in(i, "__attribute__", "__declspec") && c.is(i+1, "("):
			i = c.t[i+1].pair
		case c.is(i, "[") && c.is(i+1, "["):
			i = c.t[i].pair
		case c.isWord(i):
			c.callCpp(i)
		}
	}
}

// scopesCpp is the first pass: the variables that parameters, lambdas,
// catches, loops and blocks bind, each to the end of the block it is in.
// What stands outside every block is the file's, and is not kept.
func (c *callerCpp) scopesCpp() {
	c.levels = append(c.levels, level{})
	for i := 0; i < len(c.t); i++ {
		if c.skip[i] > i {
			i = c.skip[i] - 1 // template arguments bind nothing
			continue
		}
		l := c.top()
		if c.isWord(i) {
			c.wordCpp(l, i)
			continue
		}
		switch c.text(i) {
		case "(":
			c.friend = false
			c.levels = append(c.levels, c.parenCpp(l, i))
		case "[":
			k := i - 1
			for c.in(k, "&", "&&") {
				k--
			}
			c.levels = append(c.levels, level{block: l.block, names: c.is(k, "auto")})
		case "{":
			block := extentOf{i, c.t[i].pair}
			if c.spaceCpp(i) {
				block = l.block
			}
			c.levels = append(c.levels, level{block: block})
		case ")", "]", "}":
			c.levels = c.levels[:len(c.levels)-1]
		case ";":
			l.declares, c.friend = false, false
		case ",":
			if k := c.after(i+1, "*", "&"); l.declares && c.isWord(k) && c.in(k+1, "=", ",", ";", "[", "{") {
				c.localCpp(l, k)
			}
		}
	}
}

// spaceCpp reports whether the brace at i opens a namespace, or a block of
// C declarations, whose names are the file's.
func (c *callerCpp) spaceCpp(i int) bool {
	if c.isStr(i-1) && c.is(i-2, "extern") {
		return true
	}
	for k := i - 1; c.isWord(k) || c.is(k, "::"); k-- {
		if c.is(k, "namespace") {
			return true
		}
	}
	return false
}

// wordCpp reads the word at i of the level l for the name it binds.
func (c *callerCpp) wordCpp(l *level, i int) {
	switch {
	case c.is(i, "friend"):
		c.friend = true
	case keywordCpp(c.text(i)):
	case l.names && c.in(i-1, "[", ","):
		c.localCpp(l, i)
	case c.is(i-1, "*") && c.is(i-2, "(") && c.is(i+1, ")") && c.is(i+2, "("): // a pointer to a function
		c.localCpp(&c.levels[len(c.levels)-2], i)
	case c.is(i+1, "("):
		if !c.named[i] && !c.friend && c.directCpp(i) {
			c.localCpp(l, i)
		}
	case c.is(i+1, "{") && c.in(i-2, "class", "struct", "union"): // a macro before a type's name
	case c.in(i+1, "=", ";", ",", ")", "[", "{", ":") && c.typedCpp(i):
		c.localCpp(l, i)
		l.declares = l.params == 0 && c.in(i+1, "=", ",", "[", "{")
	}
}

// localCpp binds the variable named at i to the end of the block of l.
func (c *callerCpp) localCpp(l *level, i int) {
	if l.block.to > 0 {
		c.bind(c.text(i), extentOf{i, l.block.to}, 0)
	}
}

// typeEndCpp reports whether a type may end at token k.
func (c *callerCpp) typeEndCpp(k int) bool {
	return c.is(k, ">") && c.opener[k] > 0 || c.isWord(k) && !keywordCpp(c.text(k))
}

// typedCpp reports whether a type stands before the name at i, the marks of
// a pointer or a reference passed. A product reads as one too: what it takes
// is a variable all the same.
func (c *callerCpp) typedCpp(i int) bool {
	k := i - 1
	for c.in(k, "*", "&", "&&", "const", "volatile", "restrict", "__restrict", "...") {
		k--
	}
	return c.typeEndCpp(k)
}

// directCpp reports whether the name at i, a parenthesis after it, is being
// declared: an object made from values, or a function. After a star it is
// where the type is the language's own or starts the statement, for a
// product no one takes is not written; else it is called.
func (c *callerCpp) directCpp(i int) bool {
	k := i - 1
	for c.in(k, "*", "&") {
		k--
	}
	return c.typeEndCpp(k) && (k == i-1 || slices.Contains(builtinCpp, c.text(k)) || c.in(k-1, ";", "{", "}", "const"))
}

// parenCpp is the level the parenthesis at i opens in l. What a function's
// or a lambda's parameters bind lasts to the end of its body, or of the
// parentheses where it has none; what the head of a statement does, to the
// end of the block that follows or, with none, of the one around it.
func (c *callerCpp) parenCpp(l *level, i int) level {
	k := c.t[i].pair + 1
	if c.in(i-1, "for", "if", "while", "switch", "catch", "constexpr") {
		if c.is(k, "{") {
			return level{block: extentOf{i, c.t[k].pair}}
		}
		return level{block: l.block}
	}
	out := level{block: extentOf{i, k - 1}, params: i}
	if open := c.tailCpp(i); open >= 0 {
		out.block.to = c.t[open].pair
	}
	return out
}

// tailCpp is the brace that opens the body of the function whose parameters
// open at i, or -1.
func (c *callerCpp) tailCpp(i int) int {
	k := c.t[i].pair + 1
	for range maxTailCpp {
		switch {
		case c.is(k, "{"):
			return k
		case c.is(k, ":") && (c.named[i-1] || c.in(i-2, ";", "{", "}")):
			return c.fieldsCpp(k + 1)
		case c.is(k, "<") && c.skip[k] > k:
			k = c.skip[k]
		case c.isWord(k), c.in(k, "->", "::", "*", "&", "&&", "(", "["):
			k = c.past(k)
		default:
			return -1
		}
	}
	return -1
}

// fieldsCpp passes what a constructor sets before its body, from k, and is
// the brace of the body, or -1. The name of a field set is no function's, so
// each is kept as one that calls nothing.
func (c *callerCpp) fieldsCpp(k int) int {
	for k < len(c.t) {
		for k < len(c.t) && !c.in(k, "(", "{", ";", "}") {
			k = max(k+1, c.skip[k])
		}
		if c.in(k, "(", "{") && c.isWord(k-1) {
			c.named[k-1] = true
		}
		if k = c.past(k); !c.in(k, ",", "...") {
			break
		}
		k = c.after(k, ",", "...")
	}
	if c.is(k, "{") {
		return k
	}
	return -1
}

// callCpp reads the call of the name at i, where it is one: of this, of a
// path of names, or of a bare name, a class made among them. What another
// value gives has no name to look up.
func (c *callerCpp) callCpp(i int) {
	name, open := c.text(i), i+1
	if c.is(open, "<") && c.skip[open] > open {
		open = c.skip[open]
	}
	if !c.is(open, "(") || c.named[i] || keywordCpp(name) || slices.Contains(builtinCpp, name) {
		return
	}
	if c.is(i-1, "template") || c.is(i-1, "~") && c.in(i-2, ".", "->", "::") {
		return
	}
	recv, from := "", i
	switch {
	case c.is(i-1, "->") && c.is(i-2, thisCpp):
		recv, from = thisCpp, i-2
	case c.in(i-1, ".", "->"):
		return
	case c.is(i-1, "::"):
		if recv, from = c.pathCpp(i - 1); from < 0 || c.in(from-1, ".", "->") {
			return
		}
	case c.until[name] > i:
		return
	}
	if c.directCpp(from) || c.declaresCpp(from, c.t[open].pair+1) {
		return
	}
	c.f.calls = append(c.f.calls, Call{Name: name, Recv: recv, At: c.t[i].at, Line: c.t[i].line, Argc: c.argumentsCpp(open)})
}

// declaresCpp reports whether the name that starts at from, whose
// parentheses end before token k, is declared by what follows them: a body,
// a qualifier, or, where it starts its statement, the fields a constructor
// sets. An arrow follows a call too, and so does a choice's colon.
func (c *callerCpp) declaresCpp(from, k int) bool {
	return c.in(k, "{", "const", "volatile", "override", "final", "noexcept") || c.is(k, ":") && c.in(from-1, ";", "{", "}")
}

// pathCpp is the names before the two colons at k, template arguments left
// out and a dot between two, with one before them where the path starts at
// the root; and the token it starts at, -1 for a type the text only works
// out.
func (c *callerCpp) pathCpp(k int) (string, int) {
	var names []string
	for {
		j := k - 1
		if c.is(j, ">") && c.opener[j] > 0 {
			j = c.opener[j] - 1
		}
		if c.is(j, ")") {
			return "", -1
		}
		root := !c.isWord(j) || keywordCpp(c.text(j))
		if !root {
			names = append(names, c.text(j))
		}
		if root || !c.is(j-1, "::") {
			slices.Reverse(names)
			if root {
				return "." + strings.Join(names, "."), k
			}
			return strings.Join(names, "."), j
		}
		k = j - 1
	}
}

// argumentsCpp is how many arguments the parenthesis at open holds, -1 where
// one is a pack, whose mark stands after it.
func (c *callerCpp) argumentsCpp(open int) int {
	for i := open + 1; i < c.t[open].pair; i = c.past(i) {
		if c.is(i, "...") {
			return -1
		}
	}
	return c.arguments(open)
}

// keywordCpp reports whether a word is the language's own and neither calls,
// is a type, nor stands before a name being declared.
func keywordCpp(s string) bool {
	switch s {
	case "if", "else", "for", "while", "do", "switch", "case", "default", "catch", "try", "return", "break", "continue", "goto",
		"throw", "new", "delete", "co_return", "co_await", "co_yield", "and", "or", "not", "this",
		"sizeof", "alignof", "_Alignof", "alignas", "_Alignas", "decltype", "typeof", "__typeof__", "typeid", "noexcept", "requires",
		"static_assert", "_Static_assert", "static_cast", "dynamic_cast", "reinterpret_cast", "const_cast",
		"__attribute__", "__declspec", "asm", "__asm__", "operator", "const", "volatile", "constexpr",
		"class", "struct", "union", "enum", "typename", "template", "namespace", "using", "typedef", "friend",
		"public", "private", "protected":
		return true
	}
	return false
}

// calleeCpp is the declaration the call c of a file of the module m is of: a
// method of the class around it for this, and else the one its name or its
// path leads to. A method inherited is not looked for.
func calleeCpp(x *symIndex, m *module, at *around, c *Call) (sym, bool) {
	scope := "" // the class and the namespaces around the call
	if n := len(at.open); n > 0 {
		d := at.open[n-1]
		if scope = d.Qual; d.Kind != "class" && d.Kind != "type" {
			scope = outer(scope)
		}
	}
	files := x.requiredPHP(m, includedCpp) // by the language's own targets, which are headers here
	if c.Recv == thisCpp {
		return x.firstRuby(files, within(scope, c.Name), "method")
	}
	if rest, ok := strings.CutPrefix(c.Recv, "."); ok {
		return x.memberCpp(files, within(rest, c.Name), c)
	}
	name := within(c.Recv, c.Name)
	for ; ; scope = outer(scope) {
		if s, ok := x.memberCpp(files, within(scope, name), c); ok {
			return s, true
		}
		if scope == "" {
			break
		}
	}
	head, _, _ := strings.Cut(name, ".")
	if b, ok := m.binds[head]; ok {
		return x.memberCpp(files, strings.ReplaceAll(b.spec, "::", ".")+name[len(head):], c)
	}
	for _, b := range m.stars {
		if b.name == includedCpp {
			continue
		}
		if s, ok := x.memberCpp(files, within(strings.ReplaceAll(b.spec, "::", "."), name), c); ok {
			return s, true
		}
	}
	return sym{}, false
}

// memberCpp is what a call of qual, a whole name, is of in files: a function
// or a method, or, of a class made, its constructor or, where none is
// written, the class. The compiler writes constructors of its own, so the
// arguments one is made with are held to no count.
func (x *symIndex) memberCpp(files []*module, qual string, c *Call) (sym, bool) {
	for _, m := range files {
		if s, ok := x.sym(m.at.stem, qual, "func", "method"); ok {
			return s, true
		}
	}
	s, ok := x.firstRuby(files, within(qual, c.Name), "method")
	if !ok {
		s, ok = x.firstRuby(files, qual, "class")
	}
	if ok {
		c.Argc = -1
	}
	return s, ok
}

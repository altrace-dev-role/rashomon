package treesit

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// value reports whether the last token ends a value, so that a slash after
// it divides and an angle bracket compares; operand is the names of the
// language that ask for a value after them.
func (l *lexer) value(operand []string) bool {
	switch p := l.last(); p.kind {
	case word:
		return !slices.Contains(operand, p.text)
	case punct:
		return p.text == ")" || p.text == "]" || p.text == "}"
	}
	return true
}

// spaced reports whether the byte before this place is white space and the
// n-th after it is not: how an argument of a call without parentheses
// stands, and an operator's right side does not.
func (l *lexer) spaced(n int) bool {
	at := func(i int) bool { return i < 0 || i >= len(l.src) || strings.IndexByte(" \t\r\n", l.src[i]) >= 0 }
	return at(l.i-1) && !at(l.i+n)
}

// operandTS is the names of TypeScript a value follows.
var operandTS = []string{"return", "typeof", "case", "do", "else", "in", "of", "instanceof", "new", "delete", "void", "throw",
	"yield", "await", "default", "extends"}

// openTS reads a regular expression, an element of markup, or the name that
// is a dollar alone.
func openTS(l *lexer) bool {
	switch l.src[l.i] {
	case '/':
		return l.regex(l.valueTS())
	case '<':
		return l.jsx && !l.valueTS() && l.element()
	case '$':
		l.name()
		return true
	}
	return false
}

// valueTS is value for TypeScript, where a statement follows the
// parenthesis that closes a condition. A mark written after a value on the
// value's line is the value's own and ends it as the value does: the ! that
// says it is not null, and ++ and --, so the slash of total! / count(x)
// divides. The same mark after anything else, or first on its line, comes
// before a value, as the ! of x = !/a/.test(s) does. After a dot any name is
// an attribute's, a word of the language among them, so x.default / 2 divides.
func (l *lexer) valueTS() bool {
	all := l.t
	for n := len(all); l.names(n-1, "!", "++", "--") && !all[n-1].first; n-- {
		l.t = all[:n-1]
	}
	k := l.before()
	head := l.names(k, "if", "for", "while", "with", "await") && !l.names(k-1, ".", "?.")
	attribute := l.last().kind == word && l.names(len(l.t)-2, ".", "?.")
	value := !head && (attribute || l.value(operandTS))
	l.t = all
	return value
}

// element reads one element of markup standing as a value: its text is
// none of the code's, and each expression in its braces is. It is false,
// the lexer where it was, for a list of type parameters and for an element
// that does not close; no other of the file is looked for after one of
// those.
func (l *lexer) element() bool {
	if l.i+1 >= len(l.src) || !letter(l.src[l.i+1]) && l.src[l.i+1] != '>' || l.typeParams() {
		return false
	}
	was := *l
	l.put(other, "", l.i+1, false)
	depth := l.tag()
	for depth > 0 && l.i < len(l.src) && l.deep == 0 {
		switch l.src[l.i] {
		case '<':
			l.to(l.i + 1)
			depth += l.tag()
		case '{':
			l.braced()
		default:
			l.to(l.i + 1)
		}
	}
	if l.deep > 0 {
		return true // the file is refused, and nothing after this place is read
	}
	if depth > 0 {
		*l = was
		l.jsx = false
		return false
	}
	l.first = false
	l.put(other, "", l.i, false)
	return true
}

// typeParams reports whether the angle bracket here opens a list of type
// parameters, which a file with markup writes with a comma or a bound.
func (l *lexer) typeParams() bool {
	name, rest := cutWord(l.src[l.i+1:])
	rest = strings.TrimLeft(rest, " \t0123456789")
	return name != "" && (strings.HasPrefix(rest, ",") || strings.HasPrefix(rest, "extends "))
}

// tag reads the tag whose angle bracket was just passed, and is what it
// adds to the depth: 1 for one that opens an element, 0 for one that is a
// whole element, -1 for one that closes one. The type arguments after the name
// of one, as of <Select<string> v={x} />, are passed whole: the bracket that
// closes them does not close the tag.
func (l *lexer) tag() int {
	adds := 1
	if l.i < len(l.src) && l.src[l.i] == '/' {
		adds = -1
		l.to(l.i + 1)
	}
	for l.i < len(l.src) && (letter(l.src[l.i]) || digit(l.src[l.i]) || l.src[l.i] == '.') {
		l.to(l.i + 1)
	}
	l.to(l.typeArgs(l.i))
	for l.i < len(l.src) && l.deep == 0 {
		switch c := l.src[l.i]; {
		case c == '>':
			l.to(l.i + 1)
			return adds
		case c == '/' && l.at(">"):
			l.to(l.i + 2)
			return 0
		case c == '{':
			l.braced()
		case c == '"' || c == '\'':
			k := strings.IndexByte(l.src[l.i+1:], c)
			if k < 0 {
				k = len(l.src)
			}
			l.to(l.i + 1 + k + 1)
		default:
			l.to(l.i + 1)
		}
	}
	return 1
}

// maxTypeArgs is how many bytes the type arguments of a tag may take. They are
// looked for after each tag's name, so a file of tags that each open a list and
// close none is not read to its end from every one.
const maxTypeArgs = 1024

// typeArgs is the byte after the angle bracket that closes the one at byte i,
// and i where none opens there or none closes it within maxTypeArgs. The
// bracket of an arrow closes nothing, and neither does one in quotes.
func (l *lexer) typeArgs(i int) int {
	if i >= len(l.src) || l.src[i] != '<' {
		return i
	}
	s := l.src[i:min(i+maxTypeArgs, len(l.src))]
	for j, depth := 0, 0; j < len(s); j++ {
		switch c := s[j]; {
		case c == '<':
			depth++
		case c == '>' && s[j-1] != '=':
			if depth--; depth == 0 {
				return i + j + 1
			}
		case c == '"' || c == '\'':
			k := strings.IndexByte(s[j+1:], c)
			if k < 0 {
				return i
			}
			j += k + 1
		}
	}
	return i
}

// braced reads the braces at this place and the code in them.
func (l *lexer) braced() {
	if !l.enter(l.line) {
		return
	}
	defer l.unnest()
	k := len(l.t)
	l.put(punct, "{", l.i+1, false)
	for depth := 0; ; {
		for ; k < len(l.t); k++ {
			switch {
			case l.t[k].kind == punct && l.t[k].text == "{":
				depth++
			case l.t[k].kind == punct && l.t[k].text == "}":
				depth--
			}
		}
		if depth <= 0 || l.i >= len(l.src) || l.deep > 0 {
			return
		}
		l.step()
	}
}

// prefixedPython reads a string with a prefix, "f" and "t" the ones whose
// strings hold fields.
func prefixedPython(l *lexer, j int) bool {
	if j >= len(l.src) || l.src[j] != '"' && l.src[j] != '\'' || j-l.i > 2 {
		return false
	}
	field := ""
	for _, c := range strings.ToLower(l.src[l.i:j]) {
		switch c {
		case 'f', 't':
			field = "{"
		case 'r', 'b', 'u':
		default:
			return false
		}
	}
	return l.stringAt(j, l.src[j], field)
}

// openRust reads a character, or passes a lifetime.
func openRust(l *lexer) bool {
	if l.src[l.i] != '\'' {
		return false
	}
	return l.character(l.i)
}

// character reads the character whose quote is at byte q, or passes the
// lifetime there.
func (l *lexer) character(q int) bool {
	rest := l.src[q+1:]
	if strings.HasPrefix(rest, `\`) && len(rest) > 2 {
		if k := strings.IndexByte(rest[2:], '\''); k >= 0 && k <= len("u{10FFFF}") {
			l.put(other, "", q+1+2+k+1, false)
			return true
		}
	}
	if _, n := utf8.DecodeRuneInString(rest); n > 0 && strings.HasPrefix(rest[n:], "'") {
		l.put(other, "", q+1+n+1, false)
		return true
	}
	j := q + 1
	for j < len(l.src) && (letter(l.src[j]) || digit(l.src[j])) {
		j++
	}
	l.to(j)
	return true
}

// prefixedRust reads a raw string, a byte string, a byte or a raw name.
func prefixedRust(l *lexer, j int) bool {
	name := l.src[l.i:j]
	if !slices.Contains([]string{"r", "b", "br", "c", "cr", "rb"}, name) || j >= len(l.src) {
		return false
	}
	if !strings.Contains(name, "r") {
		switch l.src[j] {
		case '"':
			return l.stringAt(j, '"', "")
		case '\'':
			return name == "b" && l.character(j)
		}
		return false
	}
	q := j
	for q < len(l.src) && l.src[q] == '#' {
		q++
	}
	if q < len(l.src) && l.src[q] == '"' {
		return l.raw(q+1, `"`+l.src[j:q])
	}
	if name != "r" || q != j+1 || q == len(l.src) || !letter(l.src[q]) {
		return false
	}
	for q < len(l.src) && (letter(l.src[q]) || digit(l.src[q])) {
		q++
	}
	l.put(word, l.src[l.i:q], q, false) // its mark kept, so that it is no keyword
	return true
}

// raw reads the string whose inside starts at byte from and closes at cl,
// no byte of it an escape.
func (l *lexer) raw(from int, cl string) bool {
	e := len(l.src)
	if k := strings.Index(l.src[from:], cl); k >= 0 {
		e = from + k
	}
	l.put(str, l.src[from:e], e+len(cl), false)
	return true
}

// prefixedCpp reads a raw string or one of wide characters.
func prefixedCpp(l *lexer, j int) bool {
	if j >= len(l.src) || l.src[j] != '"' && l.src[j] != '\'' {
		return false
	}
	name, isRaw := strings.CutSuffix(l.src[l.i:j], "R")
	if name != "" && name != "L" && name != "u" && name != "U" && name != "u8" {
		return false
	}
	if !isRaw {
		return l.stringAt(j, l.src[j], "")
	}
	k := strings.IndexByte(l.src[j:min(j+18, len(l.src))], '(')
	if k < 0 {
		return false
	}
	return l.raw(j+k+1, ")"+l.src[j+1:j+k]+`"`)
}

// attributePHP reports whether the # here opens an attribute.
func attributePHP(l *lexer) bool { return strings.HasPrefix(l.src[l.i:], "#[") }

// openPHP leaves the code at its closing mark, which ends a statement, or
// reads a here-document.
func openPHP(l *lexer) bool {
	rest := l.src[l.i:]
	if strings.HasPrefix(rest, "?>") {
		l.put(punct, ";", l.i+2, false)
		l.markup()
		return true
	}
	if !strings.HasPrefix(rest, "<<<") {
		return false
	}
	at := l.i + 3 + len(rest[3:]) - len(strings.TrimLeft(rest[3:], " \t"))
	quote := byte(0)
	if at < len(l.src) && (l.src[at] == '\'' || l.src[at] == '"') {
		quote = l.src[at]
		at++
	}
	name, _ := cutWord(l.src[min(at, len(l.src)):])
	if name == "" {
		return false
	}
	from := lineEnd(l.src, at) + 1
	for s := from; s < len(l.src); s = lineEnd(l.src, s) + 1 {
		in := len(l.src[s:]) - len(strings.TrimLeft(l.src[s:], " \t"))
		if w, _ := cutWord(l.src[s+in:]); w == name {
			l.put(str, l.src[from:max(from, s-1)], s+in+len(name), quote != '\'')
			return true
		}
	}
	l.put(str, "", len(l.src), false)
	return true
}

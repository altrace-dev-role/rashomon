package treesit

import (
	"slices"
	"strings"
)

// kind is what a token is.
type kind uint8

const (
	punct kind = iota // an operator or a bracket
	word              // a name or a keyword
	str               // a string literal, its text the bytes between its quotes
	other             // a number or a regular expression: a value and no name
)

// token is one token of a file. Comments, white space and the directives of
// a preprocessor are none.
type token struct {
	kind    kind
	text    string
	at, end int  // its bytes in the file, a string's quotes included
	line    int  // the 1-based line it starts on
	col     int  // the bytes before it on its line
	first   bool // the first token of its line, and the line continues no other
	fields  bool // a string whose language reads fields in it
	// paren is a parenthesis's as the lexer passes it (put): of one that
	// closes, the one it closes, and of one that opens, the one open around
	// it; each by its index and one, 0 for none. It stands here, in the room
	// the two bytes before it leave, so that a token is no larger for it.
	paren int32
	pair  int // a bracket's partner, by index
}

// lexer splits a file into tokens by its language's lexical rules (spec).
// It knows no grammar: it is right about where a string, a comment and a
// name start and end, which is what keeps a bracket or a keyword inside one
// from being read as code.
type lexer struct {
	sp      *spec
	src     string
	i, line int
	bol     int // where the current line starts
	first   bool
	t       []token
	imports []Import  // what a preprocessor includes
	docs    []heredoc // here-documents opened on this line
	conds   []cond    // the conditionals of a preprocessor this place is in
	jsx     bool      // the file may hold elements of markup as values
	plain   bool      // a field of the file did not close, so none is read
	// A field read since this was last cleared ran to the file's end and did
	// not close (field): its end is the file's, as a field's that closes at
	// the file's last byte is, and only this tells the two apart.
	unclosed bool
	nesting        // of code in strings and markup; past the cap the lexer stops
	paren    int32 // the innermost parenthesis open at this place, by its token's index and one, 0 for none
	// A regular expression that did not close (regex): no closing slash was
	// found from an earlier slash to byte dry, and none opens before byte bare.
	dry, bare int
	// counted is the last place a field was read from (field), and kept what
	// searches of the file have found, nil before the first.
	counted lineAt
	kept    *kept
}

// lineAt is a byte of a file, the line it is on and where that line starts.
type lineAt struct{ at, line, bol int }

// heredoc is one here-document: the word that closes it.
type heredoc struct{ word string }

// bom is the byte order mark an editor may write before a file's first byte.
// Its bytes are past ASCII, as a name's may be, and so are passed before any
// token is read: a first word they led would be no keyword.
const bom = "\xef\xbb\xbf"

// lex is the tokens of src and what its preprocessor includes. jsx is
// whether the file may hold elements of markup. Its error is a ParseError
// where strings and markup hold code in one another past maxNestDepth.
func lex(sp *spec, src string, jsx bool) ([]token, []Import, error) {
	l := &lexer{sp: sp, src: src, line: 1, first: true, jsx: jsx}
	if strings.HasPrefix(src, bom) {
		l.i, l.bol = len(bom), len(bom) // no part of the first token, which starts its line after it
	}
	if rest := src[l.i:]; sp.markup {
		l.markup()
	} else if strings.HasPrefix(rest, "#!") && !strings.HasPrefix(rest, "#![") {
		l.to(lineEnd(src, l.i))
	}
	for l.i < len(l.src) && l.deep == 0 {
		l.step()
	}
	return l.t, l.imports, l.refused()
}

// step reads one token, one comment or one byte of white space.
func (l *lexer) step() {
	c := l.src[l.i]
	switch {
	case c == '\n':
		l.newline()
	case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
		l.i++
	case c == '\\' && l.at("\n"), c == '\\' && l.at("\r\n"):
		first := l.first
		l.to(l.i + 1 + strings.IndexByte(l.src[l.i:], '\n'))
		l.first = first
	case l.sp.directives && c == '#' && l.first:
		l.directive()
	case l.comment():
	case l.sp.open != nil && l.sp.open(l):
	case l.quote(c):
	case l.wordStart(l.i):
		l.name()
	case '0' <= c && c <= '9':
		l.number()
	default:
		l.operator()
	}
}

// at reports whether s follows the byte the lexer is at.
func (l *lexer) at(s string) bool { return strings.HasPrefix(l.src[l.i+1:], s) }

// to moves to byte j, counting the lines passed.
func (l *lexer) to(j int) {
	j = min(j, len(l.src))
	if n := strings.Count(l.src[l.i:j], "\n"); n > 0 {
		l.line += n
		l.bol = l.i + strings.LastIndexByte(l.src[l.i:j], '\n') + 1
	}
	l.i = j
}

// newline ends a line, and skips the bodies of the here-documents it opened.
func (l *lexer) newline() {
	l.to(l.i + 1)
	l.first = true
	for _, d := range l.docs {
		for l.i < len(l.src) {
			e := lineEnd(l.src, l.i)
			last := strings.TrimSpace(l.src[l.i:e]) == d.word
			l.to(e + 1)
			if last {
				break
			}
		}
	}
	l.docs = l.docs[:0]
}

// put appends a token spanning the lexer's place to byte end, and moves
// there. A token read before the first of its line has none before it. A
// parenthesis is paired as it is put: one that opens keeps the one open
// around it and is then the innermost open, and one that closes keeps the
// innermost open, which it closes. The parentheses open are so a list held in
// the tokens themselves, and a lexer set back to an earlier place (element)
// or to fewer tokens (endBranch) finds it as it was there.
func (l *lexer) put(k kind, text string, end int, fields bool) {
	end = min(end, len(l.src))
	var paren int32
	switch {
	case k == punct && text == "(":
		paren, l.paren = l.paren, int32(len(l.t)+1)
	case k == punct && text == ")" && l.paren > 0:
		paren, l.paren = l.paren, l.t[l.paren-1].paren
	}
	l.t = append(l.t, token{kind: k, text: text, at: l.i, end: end, line: l.line, col: l.i - l.bol, first: l.first, fields: fields, pair: -1, paren: paren})
	l.to(end)
	l.first = false
}

// last is the token before this place, the zero token at the start.
func (l *lexer) last() token {
	if len(l.t) == 0 {
		return token{}
	}
	return l.t[len(l.t)-1]
}

// before is the token before the parenthesis the last token closes, by
// index, or -1 where the last token closes none. The parenthesis is the one
// put paired the last token with, so this is one look: a walk back over what
// the parentheses hold would read a file of them, each closed around the
// last and each followed by a slash, once for every slash.
func (l *lexer) before() int {
	if n := len(l.t) - 1; n >= 0 && l.t[n].kind == punct && l.t[n].text == ")" && l.t[n].paren > 0 {
		return int(l.t[n].paren) - 2
	}
	return -1
}

// names reports whether token i is one of the names or operators texts.
func (l *lexer) names(i int, texts ...string) bool {
	return i >= 0 && l.t[i].kind <= word && slices.Contains(texts, l.t[i].text)
}

// comment skips a comment, false where none starts.
func (l *lexer) comment() bool {
	rest := l.src[l.i:]
	for _, p := range l.sp.line {
		if !strings.HasPrefix(rest, p) || l.sp.noComment != nil && l.sp.noComment(l) {
			continue
		}
		e := lineEnd(l.src, l.i)
		if l.sp.markup {
			if k := strings.Index(l.src[l.i:e], "?>"); k >= 0 {
				e = l.i + k
			}
		}
		l.to(e)
		return true
	}
	if !l.sp.block || !strings.HasPrefix(rest, "/*") {
		return false
	}
	depth, j := 1, l.i+2
	for j < len(l.src) && depth > 0 {
		switch {
		case strings.HasPrefix(l.src[j:], "*/"):
			depth--
			j += 2
		case l.sp.nested && strings.HasPrefix(l.src[j:], "/*"):
			depth++
			j += 2
		default:
			j++
		}
	}
	l.to(j)
	return true
}

// quote reads the string that opens at c, false where none does.
func (l *lexer) quote(c byte) bool {
	if strings.IndexByte(l.sp.quotes, c) < 0 {
		return false
	}
	return l.stringAt(l.i, c, l.sp.fieldIn(c))
}

// stringAt reads the string whose opening quote c is at byte q, the
// lexer's place or, past a prefix, after it; field opens a field in it, ""
// where it has none. A field that does not close is text, and so is every
// one after it: the first shows the file is not what it seems.
func (l *lexer) stringAt(q int, c byte, field string) bool {
	cl, multi := string(c), l.sp.multi || c == '`'
	if triple := strings.Repeat(cl, 3); l.sp.triple && strings.HasPrefix(l.src[q:], triple) {
		cl, multi = triple, true
	}
	if l.plain {
		field = ""
	}
	from := q + len(cl)
	e := l.closing(from, cl, multi, field, trail{})
	if field != "" && e == len(l.src) && l.deep == 0 {
		l.plain, field = true, ""
		e = l.closing(from, cl, multi, field, trail{})
	}
	l.put(str, l.src[from:e], endOf(l.src, e, cl), field != "")
	return true
}

// endOf is the byte after a string that closes at e, or e where the file or
// the line ended first.
func endOf(src string, e int, cl string) int {
	if strings.HasPrefix(src[e:], cl) {
		return e + len(cl)
	}
	return e
}

// closing is where the string whose inside starts at j closes: at cl, at
// the line's end for one that spans no line, or at the file's. A field
// (field opens it) is skipped whole, the strings in it included. A reading
// that keeps its trail ends at the file's end where one lost before it was.
func (l *lexer) closing(j int, cl string, multi bool, field string, t trail) int {
	for j < len(l.src) {
		switch {
		case t.passed(j):
			return len(l.src)
		case strings.HasPrefix(l.src[j:], "\\\r\n"):
			j += 3
		case l.src[j] == '\\':
			j += 2
		case strings.HasPrefix(l.src[j:], cl):
			return j
		case field == "{" && strings.HasPrefix(l.src[j:], "{{"):
			j += 2
		case field != "" && strings.HasPrefix(l.src[j:], field):
			j = l.field(j+len(field), field)
		case l.src[j] == '\n' && !multi:
			return j
		default:
			j++
		}
	}
	return min(j, len(l.src))
}

// field is the byte after the brace that closes the field whose inside
// starts at j and which open opened. What it holds is code and is read as
// such, by a lexer of its own whose tokens go nowhere: a brace in a string,
// a comment or a regular expression closes nothing. A field that does not
// close ends at the file's end, and unclosed says so.
func (l *lexer) field(j int, open string) int {
	if !l.enter(l.line) {
		return len(l.src)
	}
	defer l.unnest()
	if open == "{" {
		return l.fieldText(j)
	}
	l.keep()
	in := *l
	in.t, in.docs, in.first, in.paren = nil, nil, false, 0
	// The lines before the field are counted on from the field before it: a
	// string of many would be counted from its start again for each.
	if c := l.counted; c.at > in.i && c.at <= j {
		in.i, in.line, in.bol = c.at, c.line, c.bol
	}
	in.to(j)
	l.counted = lineAt{in.i, in.line, in.bol}
	for depth, k := 1, 0; in.i < len(in.src) && in.deep == 0; {
		in.step()
		for ; k < len(in.t); k++ {
			if in.t[k].kind != punct {
				continue
			}
			switch in.t[k].text {
			case "{":
				depth++
			case "}":
				depth--
			}
			if depth == 0 {
				l.plain, l.jsx = in.plain, in.jsx
				return in.t[k].end
			}
		}
	}
	l.deep, l.unclosed = in.deep, true
	return len(l.src)
}

// fieldText is field for a language that gives a value's format in its
// field, where a mark that opens a comment or a quote in code opens none.
func (l *lexer) fieldText(j int) int {
	for depth := 1; j < len(l.src); {
		switch c := l.src[j]; c {
		case '{':
			depth++
			j++
		case '}':
			depth--
			j++
			if depth == 0 {
				return j
			}
		case '\'', '"', '`':
			j = endOf(l.src, l.closing(j+1, string(c), true, l.sp.fieldIn(c), trail{}), string(c))
		default:
			j++
		}
	}
	l.unclosed = true
	return len(l.src)
}

// wordStart reports whether a name starts at byte i: a letter, an
// underscore, a byte past ASCII, or a sigil of the language before one.
func (l *lexer) wordStart(i int) bool {
	c := l.src[i]
	if letter(c) {
		return true
	}
	return strings.IndexByte(l.sp.sigils, c) >= 0 && i+1 < len(l.src) && (letter(l.src[i+1]) || l.src[i+1] == c)
}

// name reads a name, or the string a prefix of its language opens.
func (l *lexer) name() {
	j := l.i + 1
	for j < len(l.src) && (letter(l.src[j]) || digit(l.src[j]) || l.src[j] == '$' && strings.IndexByte(l.sp.sigils, '$') >= 0 ||
		j == l.i+1 && l.src[j] == l.src[l.i] && !letter(l.src[j])) {
		j++
	}
	if l.sp.prefixed != nil && l.sp.prefixed(l, j) {
		return
	}
	if l.sp.marks && j < len(l.src) && (l.src[j] == '?' || l.src[j] == '!') && !strings.HasPrefix(l.src[j+1:], "=") {
		j++
	}
	if l.sp.marks && j < len(l.src) && l.src[j] == ':' && !strings.HasPrefix(l.src[j+1:], ":") && l.last().text != "?" {
		j++ // a key, and no keyword it spells
	}
	l.put(word, l.src[l.i:j], j, false)
}

// number reads a number: its digits, letters and points, and an apostrophe
// between two of its digits where the language groups them so.
func (l *lexer) number() {
	j := l.i + 1
	for j < len(l.src) {
		c := l.src[j]
		next := j+1 < len(l.src) && (letter(l.src[j+1]) || digit(l.src[j+1]))
		if !(letter(c) || digit(c) || c == '.' && next && digit(l.src[j+1]) || c == '\'' && l.sp.directives && next) {
			break
		}
		j++
	}
	l.put(other, "", j, false)
}

// operators are the operators read as one token, longest first; any other
// byte is one of its own. ">>" is two, as it closes two lists of type
// arguments.
var operators = []string{"...", "===", "!==", "<=>", "?->", "=>", "->", "::", "?.", "&.", "&&", "||", "==", "!=", "<=", ">=", "<<",
	"+=", "-=", "*=", "/=", "|=", "++", "--", "**"}

// operator reads an operator, or one byte.
func (l *lexer) operator() {
	for _, op := range operators {
		if strings.HasPrefix(l.src[l.i:], op) {
			l.put(punct, op, l.i+len(op), false)
			return
		}
	}
	l.put(punct, l.src[l.i:l.i+1], l.i+1, false)
}

// regex reads the regular expression that opens at this place, false where
// the slash divides: after a value, or with no closing slash on its line.
//
// A line of slashes that close nothing would be read to its end from each of
// them, so what one reading finds is kept for the next. A reading that ends
// with its line leaves two marks: dry, the byte it ended at, and bare, the
// first bracket of a class it met, or dry where it met none. Before bare no
// slash closes one and a later reading meets that same bracket, so no slash
// before bare opens a regular expression. From a bracket on, a class is open
// or shut by that bracket alone, whatever slash the reading started at: a
// later reading before dry that comes to a bracket would go on as the one
// that set dry did, to the line's end, and stops there with its answer. The
// lexer moves back only as a whole (element), its marks with it, so a mark is
// always of a reading that started before this place.
func (l *lexer) regex(value bool) bool {
	if value || l.i < l.bare {
		return false
	}
	class, known, bare := false, l.i < l.dry, 0
	j := l.i + 1
	for ; j < len(l.src) && l.src[j] != '\n'; j++ {
		switch c := l.src[j]; {
		case c == '\\':
			j++
		case c == '[' || c == ']':
			if bare == 0 {
				bare = j
			}
			if known {
				l.bare = bare
				return false
			}
			class = c == '['
		case c == '/' && !class:
			for j++; j < len(l.src) && letter(l.src[j]); j++ {
			}
			l.put(other, "", j, false)
			return true
		}
	}
	l.dry = min(j, len(l.src))
	if l.bare = bare; bare == 0 {
		l.bare = l.dry
	}
	return false
}

// markup skips the text around a language's code to where the code opens.
func (l *lexer) markup() {
	k := strings.Index(l.src[l.i:], "<?")
	if k < 0 {
		l.to(len(l.src))
		return
	}
	at := l.i + k + len("<?")
	for _, open := range [2]string{"php", "="} {
		if strings.HasPrefix(l.src[at:], open) {
			at += len(open)
			break
		}
	}
	l.to(at)
	l.first = true
}

// cutWord is the leading name of s and what follows it.
func cutWord(s string) (name, rest string) {
	j := 0
	for j < len(s) && (letter(s[j]) || j > 0 && digit(s[j])) {
		j++
	}
	return s[:j], s[j:]
}

// lineEnd is the index of the line end at or after i, or the file's end.
func lineEnd(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}
	if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
		return i + k
	}
	return len(s)
}

func letter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_' || c >= 0x80
}

func digit(c byte) bool { return '0' <= c && c <= '9' }

// pairs gives each bracket its partner. It is nil, or the refusal of a
// closing bracket nothing opened, or of the first bracket never closed.
func pairs(t []token) error {
	var open []int
	for i := range t {
		if t[i].kind != punct || len(t[i].text) != 1 {
			continue
		}
		switch t[i].text {
		case "(", "[", "{":
			open = append(open, i)
		case ")", "]", "}":
			n := len(open) - 1
			if n < 0 || t[open[n]].text != opener(t[i].text) {
				return ParseError{Line: t[i].line, Why: "a bracket closed at this line was not opened"}
			}
			t[i].pair, t[open[n]].pair = open[n], i
			open = slices.Delete(open, n, n+1)
		}
	}
	if len(open) > 0 {
		return ParseError{Line: t[open[0]].line, Why: "a bracket opened at this line is not closed"}
	}
	return nil
}

func opener(closer string) string {
	switch closer {
	case ")":
		return "("
	case "]":
		return "["
	}
	return "{"
}

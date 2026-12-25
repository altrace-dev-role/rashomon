package treesit

import "strings"

// operandRuby is the names of Ruby a value follows.
var operandRuby = []string{"if", "unless", "while", "until", "and", "or", "not", "return", "when", "in", "then", "do", "else",
	"elsif", "case", "puts", "yield"}

// operatorsRuby is the operators that name a method, a longer one before
// one it starts with.
var operatorsRuby = []string{"[]=", "[]", "<=>", "===", "==", "=~", "!~", "!=", "**", "<<", ">>", "<=", ">=", "+@", "-@",
	"+", "-", "*", "/", "%", "<", ">", "!", "&", "|", "^", "~", "`"}

// openRuby reads what Ruby opens in ways of its own: a block of comment, a
// symbol, a character, a global named by a mark, a list or a string after a
// percent sign, a regular expression, a here-document, and the end of the
// program. Where a method's name is due, an operator is that name.
func openRuby(l *lexer) bool {
	rest := l.src[l.i:]
	if strings.IndexByte("/%<`", rest[0]) >= 0 && l.named() {
		l.operator()
		return true
	}
	value := !l.first && l.value(operandRuby) && !l.headed() // a line's end ends a value
	free := !value || l.last().kind == word && l.spaced(1)
	switch rest[0] {
	case '=':
		return l.commentRuby(rest)
	case ':':
		return l.symbol(rest)
	case '?':
		return !value && l.characterRuby(rest)
	case '$':
		return l.global(rest)
	case '/':
		return free && l.regexRuby(!value)
	case '%':
		return free && l.percent(rest)
	case '<':
		return (!value || l.spaced(2)) && l.document(rest)
	case '_':
		if l.first && strings.HasPrefix(rest, "__END__") && lineEnd(l.src, l.i)-l.i <= len("__END__\r") {
			l.to(len(l.src))
			return true
		}
	}
	return false
}

// named reports whether a method's name is due: after def, undef or a dot,
// and twice after alias.
func (l *lexer) named() bool {
	n := len(l.t)
	return l.names(n-1, "def", "alias", "undef", ".", "&.") || l.names(n-2, "alias")
}

// headed reports whether the last token closes the parameters of a def,
// after which its body starts.
func (l *lexer) headed() bool {
	k := l.before()
	return k > 0 && (l.names(k-1, "def") || l.names(k-1, ".", "::") && l.names(k-3, "def"))
}

// commentRuby skips a block of comment, which opens and closes at the start
// of a line.
func (l *lexer) commentRuby(rest string) bool {
	if !l.first || l.i != l.bol || !strings.HasPrefix(rest, "=begin") {
		return false
	}
	k := strings.Index(rest, "\n=end")
	if k < 0 {
		l.to(len(l.src))
	} else {
		l.to(lineEnd(l.src, l.i+k+1))
	}
	return true
}

// characterRuby reads one character after a question mark, an escaped one
// with its backslash.
func (l *lexer) characterRuby(rest string) bool {
	n := 2
	if strings.HasPrefix(rest, `?\`) {
		n = 3
	}
	if len(rest) < n || len(rest) > n && (letter(rest[n]) || digit(rest[n])) {
		return false
	}
	l.put(other, "", l.i+n, false)
	return true
}

// global reads a global variable whose name is a mark or a number: $' and
// $1.
func (l *lexer) global(rest string) bool {
	if len(rest) < 2 || letter(rest[1]) || strings.IndexByte(" \t\r\n", rest[1]) >= 0 {
		return false
	}
	j := 2
	if rest[1] == '-' {
		j = min(3, len(rest))
	}
	for digit(rest[1]) && j < len(rest) && digit(rest[j]) {
		j++
	}
	l.put(word, rest[:j], l.i+j, false)
	return true
}

// symbol reads a symbol: a name with its colon, so that no keyword it
// spells is one, or an operator with it. A colon that ends a key in quotes
// opens none of the second kind.
func (l *lexer) symbol(rest string) bool {
	if len(rest) < 2 || l.i > 0 && l.src[l.i-1] == ':' {
		return false
	}
	if !letter(rest[1]) {
		if p := l.last(); p.kind == str && p.end == l.i {
			return false
		}
		for _, op := range operatorsRuby {
			if strings.HasPrefix(rest[1:], op) {
				l.put(word, rest[:1+len(op)], l.i+1+len(op), false)
				return true
			}
		}
		return false
	}
	j := 2
	for j < len(rest) && (letter(rest[j]) || digit(rest[j])) {
		j++
	}
	if j < len(rest) && strings.IndexByte("?!=", rest[j]) >= 0 && !strings.HasPrefix(rest[j+1:], ">") {
		j++
	}
	l.put(word, rest[:j], l.i+j, false)
	return true
}

// regexRuby reads the regular expression at this place, over lines only
// where over: a slash after a name may still divide. A slash in a field of
// it does not end it, and one in brackets does. A field that runs to the
// file's end is text, and so is every one after it, as a string's is
// (stringAt): read as code again at each slash, the rest of a file of lines
// that open one and close none would be read once more for every line of it.
// That a field ran to the file's end is field's own word (unclosed), never
// read from where the search for the slash ended: a slash that closes nothing
// is looked for to the file's end too, past fields that close, as is one on
// a last line with no newline after it. What such a reading passed is kept
// (slash), so that the slashes in it are not each read from to the file's end.
func (l *lexer) regexRuby(over bool) bool {
	field := l.sp.field
	if l.plain {
		field = ""
	}
	e := l.slash(over, field)
	if field != "" && l.unclosed && l.deep == 0 {
		l.plain = true
		e = l.slash(over, "")
	}
	if e >= len(l.src) || l.src[e] != '/' {
		return false
	}
	for e++; e < len(l.src) && letter(l.src[e]); e++ {
	}
	l.put(other, "", e, false)
	return true
}

// slash is where the regular expression at this place closes, as closing says.
// A reading that finds no slash is kept as lost, unless it changed how the
// next one reads: by a field that did not close, or by one past the cap.
func (l *lexer) slash(over bool, field string) int {
	t, plain := l.keep().trail(over, field != "", l.src), l.plain
	l.unclosed = false
	e := l.closing(l.i+1, "/", over, field, t)
	found := e < len(l.src) && l.src[e] == '/'
	t.s.lost[t.n] = !found && !l.unclosed && l.plain == plain && l.deep == 0
	return e
}

// percent reads %w[...] and its like: the brackets pair within it.
func (l *lexer) percent(rest string) bool {
	j := 1
	if j < len(rest) && strings.IndexByte("wWiIqQrsx", rest[j]) >= 0 {
		j++
	}
	if j >= len(rest) || letter(rest[j]) || digit(rest[j]) || strings.IndexByte(" \t\r\n=", rest[j]) >= 0 {
		return false
	}
	open, cl := rest[j], rest[j]
	if k := strings.IndexByte("([{<", open); k >= 0 {
		cl = ")]}>"[k]
	}
	depth, k := 1, j+1
	for ; k < len(rest) && depth > 0; k++ {
		switch {
		case rest[k] == '\\':
			k++
		case rest[k] == cl:
			depth--
		case rest[k] == open:
			depth++
		}
	}
	k = min(k, len(rest))
	l.put(str, rest[j+1:max(j+1, k-1)], l.i+k, false)
	return true
}

// document reads the word that opens a here-document. The token holds the
// text that starts on the next line; the lexer passes it at the line's end.
func (l *lexer) document(rest string) bool {
	if !strings.HasPrefix(rest, "<<") {
		return false
	}
	j := 2
	if j < len(rest) && (rest[j] == '~' || rest[j] == '-') {
		j++
	}
	quote := ""
	if j < len(rest) && (rest[j] == '\'' || rest[j] == '"') {
		quote = rest[j : j+1]
		j++
	}
	name, _ := cutWord(rest[j:])
	if name == "" || j == 2 && (name[0] < 'A' || name[0] > 'Z') {
		return false
	}
	text := ""
	if from := lineEnd(l.src, l.i+j) + 1; len(l.docs) == 0 && from < len(l.src) {
		text = l.src[from:l.keep().line(l.src, name, from)]
	}
	l.docs = append(l.docs, heredoc{word: name})
	l.put(str, text, l.i+j+len(name)+len(quote), quote != "'")
	return true
}

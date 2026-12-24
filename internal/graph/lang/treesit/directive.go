package treesit

import "strings"

// cond is a conditional this place is in: the first token of the branch
// being read, whether a branch before it was read, and the parenthesis open
// where the branch starts (lexer.paren), which is the one open again where
// the branch's tokens are taken back.
type cond struct {
	from  int
	later bool
	paren int32
}

// directive reads a line of the preprocessor with the lines it continues
// on (directiveEnd): an include is an import. Of a conditional each branch
// is read that stands alone (whole), but none of an "#if 0". Where one does
// not, only the first is, so that a bracket two branches share is counted
// once. A conditional inside maxNestDepth others is refused as code that
// nests as deep is (nesting): the end of each branch reads again the tokens
// read since the branch began (whole), so a token would be read once for
// every conditional around it, and a file of them, each inside the last, by
// its square.
func (l *lexer) directive() {
	e := directiveEnd(l.src, l.i)
	name, rest := cutWord(strings.TrimLeft(l.src[l.i+1:e], " \t"))
	line := l.line
	l.to(e)
	switch name {
	case "include":
		if spec := included(rest); spec != "" {
			l.imports = append(l.imports, Import{Spec: spec, Line: line})
		}
	case "if", "ifdef", "ifndef":
		if len(l.conds) >= maxNestDepth {
			l.deep = line
			return
		}
		value, _, _ := strings.Cut(rest, "/") // before a comment
		if name != "if" || strings.TrimSpace(value) != "0" || l.skipBranch(true) {
			l.conds = append(l.conds, cond{from: len(l.t), paren: l.paren})
		}
	case "else", "elif":
		if l.endBranch() {
			l.conds[len(l.conds)-1] = cond{from: len(l.t), later: true, paren: l.paren}
		} else {
			l.conds = l.conds[:max(0, len(l.conds)-1)]
			l.skipBranch(false)
		}
	case "endif":
		l.endBranch()
		l.conds = l.conds[:max(0, len(l.conds)-1)]
	}
}

// directiveEnd is where the directive that starts at byte i ends: at its
// line's end, past each line end a backslash takes, and past a comment in it
// that closes on a later line, which the preprocessor reads as one space:
// the directive then goes on to the end of the line the comment closes on.
// The lines of such a comment are none of the code's, so a bracket or a
// quote in them opens nothing. A comment that does not close ends with the
// file. A quote on the line holds no comment, and what follows two slashes
// is one to the line's end.
func directiveEnd(src string, i int) int {
	quote, rest := byte(0), false
	for j := i; j < len(src); j++ {
		switch c := src[j]; {
		case c == '\n':
			return j
		case c == '\\' && strings.HasPrefix(src[j+1:], "\n"):
			j++
		case c == '\\' && strings.HasPrefix(src[j+1:], "\r\n"):
			j += 2
		case rest:
		case quote != 0:
			if c == '\\' {
				j++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '/' && strings.HasPrefix(src[j+1:], "/"):
			rest = true
		case c == '/' && strings.HasPrefix(src[j+1:], "*"):
			k := strings.Index(src[j+2:], "*/")
			if k < 0 {
				return len(src)
			}
			j += 2 + k + 1
		}
	}
	return len(src)
}

// endBranch ends the branch being read, and takes back what a later one
// gave where it does not stand alone. It reports whether the branch after
// it may be read.
func (l *lexer) endBranch() bool {
	n := len(l.conds) - 1
	if n < 0 {
		return false
	}
	c := l.conds[n]
	if l.whole(c.from) {
		return true
	}
	if c.later {
		l.t, l.paren = l.t[:c.from], c.paren
	}
	return c.later
}

// whole reports whether the tokens from index from stand alone: they start
// where a declaration or a statement may, end where one does, and pair
// their brackets among themselves.
func (l *lexer) whole(from int) bool {
	last := len(l.t) - 1
	return last < from || (from == 0 || l.names(from-1, ";", "{", "}", ":")) && l.names(last, ";", "}") && pairs(l.t[from:]) == nil
}

// skipBranch skips the lines of a conditional's branch that is not read, up
// to the branch after it where next, else to the conditional's end. It
// reports whether it stopped at a branch.
func (l *lexer) skipBranch(next bool) bool {
	for depth := 0; l.i < len(l.src); {
		l.to(lineEnd(l.src, l.i) + 1)
		text := strings.TrimLeft(l.src[l.i:lineEnd(l.src, l.i)], " \t")
		if !strings.HasPrefix(text, "#") {
			continue
		}
		name, _ := cutWord(strings.TrimLeft(text[1:], " \t"))
		switch {
		case strings.HasPrefix(name, "if"):
			depth++
		case name == "endif" && depth > 0:
			depth--
		case name == "endif", next && depth == 0 && (name == "else" || name == "elif"):
			l.to(lineEnd(l.src, l.i))
			return name != "endif"
		}
	}
	return false
}

// included is what an include names: a path in quotes as it is, one in
// angle brackets with them, "" for neither.
func included(rest string) string {
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "<") {
		if k := strings.IndexByte(rest, '>'); k > 0 {
			return rest[:k+1]
		}
	}
	if strings.HasPrefix(rest, `"`) {
		if k := strings.IndexByte(rest[1:], '"'); k > 0 {
			return rest[1 : k+1]
		}
	}
	return ""
}

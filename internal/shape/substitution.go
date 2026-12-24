// This file is mayWrite's reading of where a command or process substitution
// opens and of the `$((` that opens arithmetic instead (verb.go's writesIn is
// its one caller): the helpers that tell the two apart, moved here whole when
// verb.go passed Law 10's five hundred lines.

package shape

import "strings"

// maxArithDepth is how many `(` deep the text after a `$((` is read for the
// `))` that closes it (arithmeticAt, parenText). Each `$((` on a line is read
// to its own close, so one nested in the next cost the line's length for each
// of them: 12,000 of them took Derive seconds (RT6-1b M3). Arithmetic as it is
// written nests a few deep; past this depth the `$((` reads as one that does
// not close, a substitution, which may write: the over-claim.
const maxArithDepth = 32

// opensSubstitution reports a token at j that opens a command or process
// substitution: an unquoted `$`, `<` or `>` with a `(` glued after it. A `$`
// with two glued `(` opens arithmetic, `$((n+1))`, which runs nothing, when
// arithmeticAt holds; otherwise it opens a substitution of a subshell. The
// command inside is not classed.
func opensSubstitution(toks []token, j int) bool {
	t := toks[j]
	if !gluedParen(toks, j+1) {
		return false
	}
	if t.meta {
		return t.text == "<" || t.text == ">"
	}
	return strings.HasSuffix(t.text, "$") && !(gluedParen(toks, j+2) && arithmeticAt(parenText(toks[j+3:])))
}

// holdsSubstitution reports text that holds a `$(` opening a command
// substitution: any `$(` but the `$((` of arithmetic. A `$(` nested inside
// arithmetic is followed by a byte other than `(`, so it still counts.
func holdsSubstitution(s string) bool {
	for k := 0; k < len(s); k++ {
		if !strings.HasPrefix(s[k:], "$(") {
			continue
		}
		if !strings.HasPrefix(s[k+2:], "(") || !arithmeticAt(s[k+3:]) {
			return true
		}
	}
	return false
}

// arithmeticAt reports whether s, the text after a `$((`, is arithmetic: the
// `)` that matches the second `(` is followed by a glued `)`. Bash and zsh
// read a `$((` that does not close as `))`, such as `$((rm x) )`, as a
// command substitution of a subshell. comsub.go's arithEnd is the stricter,
// tokenizer-side form of the same rule. Text that opens more than
// maxArithDepth deep is read no further and is no arithmetic.
func arithmeticAt(s string) bool {
	depth := 1
	for k := 0; k < len(s) && depth <= maxArithDepth; k++ {
		switch s[k] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return strings.HasPrefix(s[k+1:], ")")
			}
		}
	}
	return false
}

// parenText rebuilds the line from toks as far as arithmeticAt reads it: an
// operator as written, any other word as one placeholder byte, since an
// unquoted ( or ) is always an operator token, and a blank where two tokens
// were apart. toks are those after a `$((`, and arithmeticAt reads no further
// than the `)` that matches its second `(` and the one byte after it, so the
// text stops with the token that holds that byte: rebuilt to the end of the
// line for each `$((` on it, a line of them cost its length squared. It stops
// as well with the token that opens past maxArithDepth, where arithmeticAt
// stops reading: a `$((` nested in each one before it has its close at the
// line's far end, and rebuilt that far for each, they cost the same square.
func parenText(toks []token) string {
	var b strings.Builder
	depth, closed := 1, false
	for k, t := range toks {
		if k > 0 && !t.glued {
			b.WriteByte(' ')
		}
		if !t.meta {
			b.WriteByte('w')
		} else {
			b.WriteString(t.text)
		}
		if closed || depth > maxArithDepth {
			break // this token gave the byte after the matching `)`, or opened too deep
		}
		if !t.meta {
			continue
		}
		for n := 0; n < len(t.text) && !closed; n++ {
			switch t.text[n] {
			case '(':
				depth++
			case ')':
				depth--
				closed = depth == 0
			}
		}
	}
	return b.String()
}

// gluedParen reports a meta `(` at j glued to the token before it.
func gluedParen(toks []token, j int) bool {
	return j < len(toks) && toks[j].meta && toks[j].glued && toks[j].text == "("
}

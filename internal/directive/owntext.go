package directive

import "strings"

// The scanner of a typed line's own text, moved here from clause.go
// unchanged (Law 10): ownText and the fence and tag readers it calls,
// which drop fenced code and tagged blocks before clauses cuts a piece.

// ownText is the person's own text in a typed line (4.2): the pieces left
// once fenced code and every block wrapped in a tag (a paste, a
// cross-session message, command output) are dropped. A dropped block ends
// a clause, so no clause joins the words on its two sides, and a fence or a
// tag that never closes drops everything after its opening (addendum 1,
// 2c). A code span is kept whole, so a tag inside one is not a block. Lines
// that open with ">" are left out by clauses; double-quoted spans stay in
// the quote and out of the class tests (senseOf).
func ownText(s string) []string {
	var out []string
	var gt gtScan
	start := 0
	for i := 0; i < len(s); {
		switch {
		case (i == 0 || s[i-1] == '\n') && fenceMark(s[i:]) != "":
			out = appendPiece(out, s[start:i])
			i = pastFence(s, i)
			start = i
		case s[i] == '`':
			if k := strings.IndexAny(s[i+1:], "`\n"); k >= 0 && s[i+1+k] == '`' {
				i += k + 2
			} else {
				i++
			}
		case s[i] == '<' && i+1 < len(s) && isLetter(s[i+1]):
			end, ok := pastTag(s, i, &gt)
			if !ok {
				i++
				continue
			}
			out = appendPiece(out, s[start:i])
			i = end
			start = i
		default:
			i++
		}
	}
	return appendPiece(out, s[start:])
}

func appendPiece(out []string, s string) []string {
	if strings.TrimSpace(s) == "" {
		return out
	}
	return append(out, s)
}

// fenceMark is the fence that opens the line s starts, after spaces: ```
// or ~~~, else "".
func fenceMark(s string) string {
	t := strings.TrimLeft(s, " \t")
	for _, m := range []string{"```", "~~~"} {
		if strings.HasPrefix(t, m) {
			return m
		}
	}
	return ""
}

// pastFence is the place just past the fenced block whose opening line
// starts at i: past the line that closes it, or the end of s.
func pastFence(s string, i int) int {
	m := fenceMark(s[i:])
	for j := lineEnd(s, i); j < len(s); {
		k := lineEnd(s, j)
		if fenceMark(s[j:k]) == m {
			return k
		}
		j = k
	}
	return len(s)
}

// lineEnd is the place just past the line feed of the line that holds i,
// or len(s).
func lineEnd(s string, i int) int {
	if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
		return i + k + 1
	}
	return len(s)
}

// pastTag is the place just past the block that the tag at i opens: past
// its closing tag, past the tag itself when it closes itself, or the end of
// s when no closing tag follows. false when s at i is no opening tag: a
// name that is not ended by a space, a slash or ">", or no ">" on its line.
// g is the pass's memory of where that ">" or the line's end is (gtScan).
func pastTag(s string, i int, g *gtScan) (int, bool) {
	j := i + 1
	for j < len(s) && isNameByte(s[j]) {
		j++
	}
	name := s[i+1 : j]
	if j >= len(s) || !tagEnds(s, j) {
		return 0, false
	}
	gt := g.next(s, j)
	if gt == len(s) || s[gt] != '>' {
		return 0, false
	}
	end := gt + 1
	if s[end-2] == '/' {
		return end, true
	}
	depth := 1
	for k := end; ; {
		lt := strings.IndexByte(s[k:], '<')
		if lt < 0 {
			return len(s), true
		}
		k += lt + 1
		n := k
		closing := strings.HasPrefix(s[k:], "/")
		if closing {
			n++
		}
		if !strings.HasPrefix(s[n:], name) || !tagEnds(s, n+len(name)) {
			continue
		}
		if !closing {
			depth++
			continue
		}
		if depth--; depth == 0 {
			if e := strings.IndexByte(s[n:], '>'); e >= 0 {
				return n + e + 1, true
			}
			return len(s), true
		}
	}
}

// gtScan is where the first ">" or line feed of one ownText pass's text is,
// kept from one pastTag to the next: it is at past-1 for every place from
// from up to it, and len(s) stands for none. Each "<name " with no ">" on
// its line asked anew and read to the line's end, so a line of n of them
// was read n times over (W8-A4); with the answer kept, a pass reads each
// byte for it once. The zero value holds no answer.
type gtScan struct{ from, past int }

// next is the place of the first ">" or line feed of s at or after j, and
// len(s) when there is none.
func (g *gtScan) next(s string, j int) int {
	if j < g.from || j >= g.past {
		k := strings.IndexAny(s[j:], ">\n")
		if k < 0 {
			k = len(s) - j
		}
		g.from, g.past = j, j+k+1
	}
	return g.past - 1
}

// tagEnds reports whether a tag's name ends at k: s ends there, or a space,
// a tab, a slash or ">" follows.
func tagEnds(s string, k int) bool {
	return k >= len(s) || s[k] == '>' || s[k] == ' ' || s[k] == '\t' || s[k] == '/'
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

func isNameByte(b byte) bool {
	return isLetter(b) || b >= '0' && b <= '9' || b == '-' || b == '_' || b == ':' || b == '.'
}

package directive

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
)

// This file is the reader's pure half (CTX-COMPACT1 4.2 to 4.6): from the
// typed lines of the live chain, ReadTyped's list, to the directives that
// still stand. It names no record field, so the one function a later
// transcript adapter replaces is the pass, and this file stays.

// class is what 4.4 makes of one clause.
type class int

const (
	classNone class = iota
	classRule
	classAddressed
	classReported
	classRevoke
	classBounded
	classCorrection
	classDirective
)

// addressedWide is the design's first form of ADDRESSED, where write and
// reply address another reader whatever follows them. The form that ships
// is the PM's (10b, item 2): they address another reader only before "to".
// The scratch run lists the hits of both, and the labels close the list.
var addressedWide bool

// openers are the words a clause may open with before its heading phrase or
// its addressing verb, at most one of them (4.4).
var openers = [][]string{
	{"please"}, {"and"}, {"also"}, {"so"}, {"ok"}, {"but"}, {"again"},
	{"you", "must"}, {"you", "should"}, {"you", "need", "to"}, {"you", "have", "to"},
	{"make", "sure", "you"}, {"make", "sure", "to"}, {"be", "sure", "to"},
	{"i", "want", "you", "to"}, {"i", "need", "you", "to"},
}

// addressing are ADDRESSED's verbs (M1).
var addressing = []string{"tell", "ask", "write", "draft", "reply", "say", "send"}

// speech are REPORTED's verbs (M2).
var speech = []string{"said", "says", "told", "tells", "wrote", "writes", "asked", "asks", "wants", "suggested", "mentioned"}

// revoking are REVOKE's phrases.
var revoking = [][]string{
	{"forget", "that"}, {"forget", "what", "i", "said"}, {"ignore", "that"}, {"ignore", "what", "i", "said"},
	{"scratch", "that"}, {"never", "mind"}, {"disregard", "that"}, {"cancel", "that"},
	{"i", "take", "that", "back"}, {"i", "changed", "my", "mind"}, {"change", "of", "plan"},
	{"not", "anymore"}, {"no", "longer"}, {"you", "can", "stop"}, {"you", "dont", "have", "to"},
}

// bounding are BOUNDED's phrases: a clause that holds one never stands.
var bounding = [][]string{
	{"for", "now"}, {"for", "the", "moment"}, {"this", "time"}, {"just", "this", "once"},
	{"for", "this", "task"}, {"for", "this", "step"}, {"for", "this", "commit"}, {"for", "this", "pr"},
	{"for", "this", "file"}, {"today"}, {"tonight"}, {"right", "now"}, {"not", "yet"}, {"for", "the", "next"},
}

// correcting are CORRECTION's phrases; a clause-final "remember?" is one
// too, tested apart.
var correcting = [][]string{
	{"do", "you", "not", "remember"}, {"dont", "you", "remember"}, {"i", "already", "told", "you"},
	{"i", "told", "you"}, {"i", "already", "said"}, {"as", "i", "said"}, {"like", "i", "said"},
	{"how", "many", "times"}, {"for", "the", "last", "time"}, {"once", "again"}, {"i", "repeat"}, {"you", "keep"},
}

// standingAnywhere are DIRECTIVE's phrases that may sit anywhere in the
// clause: the standing phrases, the second-person ones and the retained
// fact.
var standingAnywhere = [][]string{
	{"from", "now", "on"}, {"from", "here", "on"}, {"going", "forward"},
	{"for", "the", "rest", "of", "this", "session"}, {"for", "the", "rest", "of", "the", "session"},
	{"until", "i", "say", "otherwise"}, {"until", "i", "tell", "you", "otherwise"}, {"unless", "i", "say", "otherwise"},
	{"no", "matter", "what"}, {"at", "all", "times"}, {"every", "single", "time"}, {"as", "a", "rule"},
	{"every", "time", "you"}, {"each", "time", "you"}, {"whenever", "you"}, {"any", "time", "you"},
	{"before", "every"}, {"after", "every"}, {"before", "each"}, {"after", "each"},
	{"in", "every"}, {"on", "every"}, {"for", "every"},
	{"remember", "that"}, {"keep", "in", "mind"},
}

// standingHeading are DIRECTIVE's phrases that count only heading the
// clause, after its list marker and at most one opener.
var standingHeading = [][]string{
	{"always"}, {"never"}, {"do", "not", "ever"}, {"dont", "ever"}, {"under", "no", "circumstances"},
}

// replacing are the words by which a directive replaces an earlier one that
// shares one content term with it (4.5).
var replacing = [][]string{{"instead"}, {"rather", "than"}, {"actually"}, {"correction"}}

// abbreviations are the words whose dot ends no sentence (4.3).
var abbreviations = []string{"e.g", "i.e", "etc", "vs", "cf", "mr", "mrs", "ms", "dr"}

// notTerms are words that state a clause's force or its persons and never
// what it is about. They are left out before the tree's tokenizer counts
// content terms, so that "always X" and "never X" share X and nothing more
// (M3), and "you must" adds no term.
var notTerms = []string{"always", "never", "ever", "do", "dont", "not", "you", "your", "i", "me", "my", "we", "us", "our"}

// clause is one clause of own text: the words as typed, and rule when it is
// a whole line that opens with "rule:" (4.4).
type clause struct {
	said string
	rule bool
}

// sense is what the class tests read of one clause: its class, its content
// terms besides its phrase and opener, whether it says do not, and whether
// it holds a replacing word.
type sense struct {
	class     class
	terms     map[string]bool
	neg       bool
	replacing bool
}

// stand is a clause that stands so far, with what the effects of 4.5 read,
// and the index of the typed line it came from.
type stand struct {
	d      Directive
	terms  map[string]bool
	neg    bool
	prompt int
}

// standingOf is 4.5 and 4.6: the typed lines' clauses in line order, each
// with its effect, and what still stands at the end, in line order. An
// ADDRESSED clause leaves itself and every later clause of its typed line
// out.
func standingOf(ts []Typed) []Directive {
	ts = slices.Clone(ts)
	slices.SortStableFunc(ts, func(a, b Typed) int { return a.Line - b.Line })
	var ss []stand
	for pi, t := range ts {
		for at, c := range promptClauses(t.Text) {
			sn := senseOf(c)
			if sn.class == classAddressed {
				break
			}
			ss = apply(ss, sn, Directive{Said: c.said, Line: t.Line, At: at}, pi)
		}
	}
	out := make([]Directive, len(ss))
	for i, s := range ss {
		out[i] = s.d
	}
	return out
}

// apply is one clause's effect on what stands (4.5).
//   - A REVOKE removes every standing clause that shares two content terms
//     with it, or, with fewer than two terms of its own, every one stated
//     earlier in its typed line or in the typed line before it.
//   - A DIRECTIVE or a RULE line replaces an earlier directive that shares
//     one term with it when it holds a replacing word, three terms, or two
//     terms at the opposite polarity (M3).
//   - A CORRECTION restates the newest standing directive that shares two
//     terms with it, else none.
//   - The same clause stated twice, case and spaces folded, is one, the
//     newer.
func apply(ss []stand, sn sense, d Directive, prompt int) []stand {
	switch sn.class {
	case classRevoke:
		return slices.DeleteFunc(ss, func(s stand) bool {
			if len(sn.terms) < 2 {
				return s.prompt == prompt || s.prompt == prompt-1
			}
			return shared(s.terms, sn.terms) >= 2
		})
	case classRule, classDirective, classCorrection:
	default:
		return ss
	}
	key := fold(d.Said)
	ss = slices.DeleteFunc(ss, func(s stand) bool { return fold(s.d.Said) == key })
	if sn.class == classCorrection {
		d.Kind = KindCorrection
		for i := len(ss) - 1; i >= 0; i-- {
			if ss[i].d.Kind == KindDirective && shared(ss[i].terms, sn.terms) >= 2 {
				d.Restates, d.RestatesAt = ss[i].d.Line, ss[i].d.At
				break
			}
		}
	} else {
		d.Kind = KindDirective
		ss = slices.DeleteFunc(ss, func(s stand) bool {
			if s.d.Kind != KindDirective {
				return false
			}
			n := shared(s.terms, sn.terms)
			return (sn.replacing && n >= 1) || n >= 3 || (s.neg != sn.neg && n >= 2)
		})
	}
	return append(ss, stand{d: d, terms: sn.terms, neg: sn.neg, prompt: prompt})
}

// senseOf is 4.4's class of one clause, tested in the design's order on
// the clause with its list marker and double-quoted spans left out.
func senseOf(c clause) sense {
	unq := strings.TrimSpace(unquoted(c.said[listMarker(c.said):]))
	ws := wordsOf(unq)
	if c.rule {
		if len(ws) < 2 {
			return sense{}
		}
		return sense{class: classRule, terms: termsOf(ws, [2]int{0, 1}), neg: negative(ws), replacing: holds(ws, replacing)}
	}
	op := afterOpener(ws)
	if addressed(ws, op) {
		return sense{class: classAddressed}
	}
	question := strings.HasSuffix(unq, "?")
	remember := question && len(ws) > 0 && ws[len(ws)-1] == "remember"
	st, stn := standingAt(ws, op)
	cr, crn := find(ws, correcting)
	if remember && cr < 0 {
		cr, crn = len(ws)-1, 1
	}
	if p := earliest(st, cr); p > 0 && reported(ws[:p]) {
		return sense{class: classReported}
	}
	if rv, rvn := find(ws, revoking); rv >= 0 {
		return sense{class: classRevoke, terms: termsOf(ws, [2]int{rv, rv + rvn})}
	}
	if holds(ws, bounding) {
		return sense{class: classBounded}
	}
	if cr >= 0 {
		if t := termsOf(ws, [2]int{cr, cr + crn}); len(t) >= 2 {
			return sense{class: classCorrection, terms: t}
		}
		return sense{}
	}
	if st >= 0 && !question {
		if t := termsOf(ws, [2]int{0, op}, [2]int{st, st + stn}); len(t) >= 2 {
			return sense{class: classDirective, terms: t, neg: negative(ws), replacing: holds(ws, replacing)}
		}
	}
	return sense{}
}

// addressed is ADDRESSED's test (M1): after at most one opener, a verb that
// addresses another reader, whose object is not me or us.
func addressed(ws []string, op int) bool {
	if op >= len(ws) || !slices.Contains(addressing, ws[op]) {
		return false
	}
	obj := op + 1
	if !addressedWide && (ws[op] == "write" || ws[op] == "reply") {
		if wordAt(ws, obj) != "to" {
			return false
		}
		obj++
	}
	o := wordAt(ws, obj)
	return o != "me" && o != "us"
}

// reported is REPORTED's test (M2) on the words before the phrase: a speech
// verb whose word before is not i or we.
func reported(ws []string) bool {
	for j, w := range ws {
		if slices.Contains(speech, w) && (j == 0 || ws[j-1] != "i" && ws[j-1] != "we") {
			return true
		}
	}
	return false
}

// standingAt is the place and length of DIRECTIVE's phrase in ws: a heading
// phrase at op, else the first phrase that may sit anywhere; -1 for none.
func standingAt(ws []string, op int) (int, int) {
	for _, p := range standingHeading {
		if hasAt(ws, op, p) {
			return op, len(p)
		}
	}
	return find(ws, standingAnywhere)
}

// negative is the polarity of 4.5's closed pairs: always against never, do
// against do not, dont and never.
func negative(ws []string) bool {
	for i, w := range ws {
		if w == "never" || w == "dont" || (w == "do" && wordAt(ws, i+1) == "not") || hasAt(ws, i, []string{"under", "no", "circumstances"}) {
			return true
		}
	}
	return false
}

// termsOf is the content terms of ws by the tree's tokenizer
// (engine.Tokens), with the words in each cut range left out and the words
// of notTerms dropped.
func termsOf(ws []string, cut ...[2]int) map[string]bool {
	var keep []string
	for i, w := range ws {
		if inCut(i, cut) || slices.Contains(notTerms, w) {
			continue
		}
		keep = append(keep, w)
	}
	out := map[string]bool{}
	for _, t := range engine.Tokens(strings.Join(keep, " ")) {
		out[t] = true
	}
	return out
}

func inCut(i int, cut [][2]int) bool {
	for _, c := range cut {
		if i >= c[0] && i < c[1] {
			return true
		}
	}
	return false
}

// shared is how many terms a and b have in common.
func shared(a, b map[string]bool) int {
	n := 0
	for t := range a {
		if b[t] {
			n++
		}
	}
	return n
}

// fold is a clause with case and runs of spaces folded, for "the same
// clause stated twice".
func fold(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// earliest is the smaller of two places that are not -1, or -1.
func earliest(a, b int) int {
	switch {
	case a < 0:
		return b
	case b < 0:
		return a
	}
	return min(a, b)
}

// wordsOf is s lower-cased and cut into words: runs of ASCII letters and
// digits, with apostrophes dropped first, so "don't" reads as dont.
func wordsOf(s string) []string {
	s = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(s, "'", ""), "’", ""))
	return strings.FieldsFunc(s, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
}

// find is the place of the first run of ws equal to one of ps, and the
// run's length; -1 when there is none.
func find(ws []string, ps [][]string) (int, int) {
	for i := range ws {
		for _, p := range ps {
			if hasAt(ws, i, p) {
				return i, len(p)
			}
		}
	}
	return -1, 0
}

// holds reports whether ws holds one of ps.
func holds(ws []string, ps [][]string) bool {
	at, _ := find(ws, ps)
	return at >= 0
}

func hasAt(ws []string, i int, p []string) bool {
	if i < 0 || i+len(p) > len(ws) {
		return false
	}
	for k, w := range p {
		if ws[i+k] != w {
			return false
		}
	}
	return true
}

func wordAt(ws []string, i int) string {
	if i < len(ws) {
		return ws[i]
	}
	return ""
}

// afterOpener is the place of the first word after at most one opener.
func afterOpener(ws []string) int {
	for _, p := range openers {
		if hasAt(ws, 0, p) {
			return len(p)
		}
	}
	return 0
}

// promptClauses is every clause of one typed line's own text, in order.
func promptClauses(s string) []clause {
	var out []clause
	for _, piece := range ownText(s) {
		out = append(out, clauses(piece)...)
	}
	return out
}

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
			end, ok := pastTag(s, i)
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
func pastTag(s string, i int) (int, bool) {
	j := i + 1
	for j < len(s) && isNameByte(s[j]) {
		j++
	}
	name := s[i+1 : j]
	if j >= len(s) || !tagEnds(s, j) {
		return 0, false
	}
	gt := strings.IndexAny(s[j:], ">\n")
	if gt < 0 || s[j+gt] != '>' {
		return 0, false
	}
	end := j + gt + 1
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

// tagEnds reports whether a tag's name ends at k: s ends there, or a space,
// a tab, a slash or ">" follows.
func tagEnds(s string, k int) bool {
	return k >= len(s) || s[k] == '>' || s[k] == ' ' || s[k] == '\t' || s[k] == '/'
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

func isNameByte(b byte) bool {
	return isLetter(b) || b >= '0' && b <= '9' || b == '-' || b == '_' || b == ':' || b == '.'
}

// clauses cuts one piece of own text into its clauses (4.3), in order. A
// line that opens with ">" is left out (4.2), and a line that opens with
// "rule:" in any case is one clause whole, never cut at its sentence ends
// (4.4, RULE).
func clauses(piece string) []clause {
	var out []clause
	for _, line := range strings.Split(piece, "\n") {
		t := strings.TrimLeft(line, " \t")
		switch {
		case strings.HasPrefix(t, ">"):
		case len(t) >= 5 && strings.EqualFold(t[:5], "rule:"):
			out = append(out, clause{said: strings.TrimSpace(line), rule: true})
		default:
			out = append(out, splitLine(line)...)
		}
	}
	return out
}

// splitLine cuts one line at ". ", "! ", "? " and ";": never inside a
// double-quoted span or a code span, never at a dot after a word of the
// closed abbreviation list, and never at the list marker that opens the
// line, which the clause keeps as typed. A clause is quoted whole: trimmed
// of spaces, never re-cased.
func splitLine(line string) []clause {
	var out []clause
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, clause{said: s})
		}
	}
	start, quoted, code := 0, false, false
	for i := listMarker(line); i < len(line); i++ {
		switch c := line[i]; {
		case c == '`' && !quoted:
			code = !code
		case code:
		case c == '"':
			quoted = !quoted
		case strings.HasPrefix(line[i:], "“"):
			quoted = true
		case strings.HasPrefix(line[i:], "”"):
			quoted = false
		case quoted:
		case c == ';':
			add(line[start:i])
			start = i + 1
		case (c == '.' || c == '!' || c == '?') && i+1 < len(line) && line[i+1] == ' ' && !(c == '.' && abbreviated(line[:i])):
			add(line[start : i+1])
			start = i + 2
		}
	}
	add(line[start:])
	return out
}

// abbreviated reports whether the text before a dot ends in a word of the
// closed abbreviation list.
func abbreviated(before string) bool {
	j := len(before)
	for j > 0 && (isLetter(before[j-1]) || before[j-1] == '.') {
		j--
	}
	return slices.Contains(abbreviations, strings.ToLower(before[j:]))
}

// listMarker is the length of the list marker that opens s after spaces: a
// dash, a star or a plus and a space, or digits and a dot or a closing
// bracket and a space (4.3); 0 when there is none.
func listMarker(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i+1 < len(s) && (s[i] == '-' || s[i] == '*' || s[i] == '+') && s[i+1] == ' ' {
		return i + 2
	}
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j > i && j+1 < len(s) && (s[j] == '.' || s[j] == ')') && s[j+1] == ' ' {
		return j + 2
	}
	return 0
}

// unquoted is s with every double-quoted span, straight or curly, put out
// as one space: words typed for another reader (M1). An apostrophe is no
// quotation mark, and a quote that never closes runs to the end.
func unquoted(s string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(s); {
		switch {
		case s[i] == '"':
			quoted = !quoted
			b.WriteByte(' ')
			i++
		case strings.HasPrefix(s[i:], "“"):
			quoted = true
			b.WriteByte(' ')
			i += len("“")
		case strings.HasPrefix(s[i:], "”"):
			quoted = false
			b.WriteByte(' ')
			i += len("”")
		case quoted:
			i++
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

package treesit

import (
	"container/heap"
	"slices"
	"strings"
)

// What the readers of this package look for from many places of one file, kept
// so that it is looked for once. Each answer here is the one a search from
// that place gives, and each was such a search before: a file of the places
// alone was then read once for every one of them, the square of its length.

// kept is what the lexer of a file has found of it, shared with the lexers it
// reads a field by (lexer.field), whose tokens go nowhere: a field's text would
// otherwise be searched from again by each of them.
type kept struct {
	words   map[string][]int // by the word a line holds alone, the bytes such lines start at
	slashes [4]search        // of regexRuby: over lines or not, and with fields or none
}

// keep is l's kept, made at the first use.
func (l *lexer) keep() *kept {
	if l.kept == nil {
		l.kept = &kept{}
	}
	return l.kept
}

// line is the first byte of the first line at or after the line that starts at
// from that holds word alone, white space around it aside, or the end of src.
func (k *kept) line(src, word string, from int) int {
	if k.words == nil {
		k.words = map[string][]int{}
		for s := 0; s < len(src); s = lineEnd(src, s) + 1 {
			if w, rest := cutWord(strings.TrimSpace(src[s:lineEnd(src, s)])); w != "" && rest == "" {
				k.words[w] = append(k.words[w], s)
			}
		}
	}
	at := k.words[word]
	if n, _ := slices.BinarySearch(at, from); n < len(at) {
		return at[n]
	}
	return len(src)
}

// search is what readings of one kind for a closing slash have passed: at is,
// by byte, the last reading that stood there outside every field, and lost
// whether a reading found none. A reading that comes to a byte a lost one stood
// at would go on as that one did, so it is lost too. Reading 0 is none.
type search struct {
	at   []int32
	lost []bool
}

// trail is one reading of a search, the zero trail one that keeps nothing.
type trail struct {
	s *search
	n int32
}

// trail starts a reading of the kind over and fields say, of src.
func (k *kept) trail(over, fields bool, src string) trail {
	n := 0
	if over {
		n++
	}
	if fields {
		n += 2
	}
	s := &k.slashes[n]
	if s.at == nil {
		s.at, s.lost = make([]int32, len(src)), make([]bool, 1)
	}
	s.lost = append(s.lost, false)
	return trail{s, int32(len(s.lost) - 1)}
}

// passed reports whether a reading lost before stood at byte j, and keeps that
// this one does.
func (t trail) passed(j int) bool {
	if t.s == nil {
		return false
	}
	if t.s.lost[t.s.at[j]] {
		return true
	}
	t.s.at[j] = t.n
	return false
}

// spots is the tokens a call's or an annotation's arguments are searched for,
// in the order written. An argument may hold a call of its own, so a walk of
// each one's tokens would read the innermost once for every call around it.
type spots struct {
	methods []int // the key "method" with a string set under it
	texts   []int // the strings annotationText takes
	verbs   []int // Spring's RequestMethod, with a name after it
}

// spotted is the spots of the file, found at the first use.
func (r *reader) spotted() *spots {
	if r.spots != nil {
		return r.spots
	}
	r.spots = &spots{}
	for k := range r.t {
		if (r.is(k, "method") || r.isStr(k) && r.t[k].text == "method") && r.is(k+1, ":") && r.isStr(k+2) {
			r.spots.methods = append(r.spots.methods, k)
		}
		if r.is(k, "RequestMethod") && r.isWord(k+2) {
			r.spots.verbs = append(r.spots.verbs, k)
		}
		if !r.isStr(k) {
			continue
		}
		n := k - 1
		if r.is(n, "{") && r.in(n-1, "=", ":") {
			n--
		}
		if !r.in(n, "=", ":") || r.in(n-1, "value", "path", "topics") {
			r.spots.texts = append(r.spots.texts, k)
		}
	}
	return r.spots
}

// firstOf is the first of at from lo to before hi, or -1.
func firstOf(at []int, lo, hi int) int {
	if n, _ := slices.BinarySearch(at, lo); n < len(at) && at[n] < hi {
		return at[n]
	}
	return -1
}

// lastOf is the last of at from lo to before hi, or -1.
func lastOf(at []int, lo, hi int) int {
	if n, _ := slices.BinarySearch(at, hi); n > 0 && at[n-1] >= lo {
		return at[n-1]
	}
	return -1
}

// span is the bytes one thing of a file runs over, from its first to before
// to, by its number id. Of two that hold a byte the one of less rank is its,
// and of two of one rank the one of the lower number.
type span struct{ from, to, rank, id int }

// sweep answers which of spans a byte is in for bytes asked in order: each
// span is taken up once and dropped once. A byte before the last one asked
// starts the sweep again.
type sweep struct {
	spans  []span // by where they start
	next   int    // the first not taken up
	last   int    // the byte last asked
	inside held
}

// newSweep is the sweep of spans, which it sorts.
func newSweep(spans []span) *sweep {
	slices.SortFunc(spans, func(a, b span) int { return a.from - b.from })
	return &sweep{spans: spans}
}

// innermost is the sweep whose answer is, by its place in decls, the smallest
// declaration of one of kinds that holds a byte.
func innermost(decls []Decl, kinds ...string) *sweep {
	var spans []span
	for k, d := range decls {
		if slices.Contains(kinds, d.Kind) {
			spans = append(spans, span{d.From, d.To, d.To - d.From, k})
		}
	}
	return newSweep(spans)
}

// at is the number of the span the byte b is in, or -1.
func (s *sweep) at(b int) int {
	if b < s.last {
		s.next, s.inside = 0, s.inside[:0]
	}
	s.last = b
	for ; s.next < len(s.spans) && s.spans[s.next].from <= b; s.next++ {
		if s.spans[s.next].to > b {
			heap.Push(&s.inside, s.spans[s.next])
		}
	}
	for len(s.inside) > 0 && s.inside[0].to <= b {
		heap.Pop(&s.inside)
	}
	if len(s.inside) == 0 {
		return -1
	}
	return s.inside[0].id
}

// held is the spans taken up and not dropped, as a heap: the one that is a
// byte's is first.
type held []span

func (h held) Len() int { return len(h) }
func (h held) Less(i, j int) bool {
	return h[i].rank < h[j].rank || h[i].rank == h[j].rank && h[i].id < h[j].id
}
func (h held) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *held) Push(x any)   { *h = append(*h, x.(span)) }
func (h *held) Pop() any {
	n := len(*h) - 1
	x := (*h)[n]
	*h = (*h)[:n]
	return x
}

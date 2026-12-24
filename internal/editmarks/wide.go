package editmarks

// A suppression often ends the line of code it suppresses, so it is looked for
// past the head: a window of wideBytes passes over the whole line, however
// long, and no line is held whole.
const (
	wideBytes = 256
	// wideAhead is how much of a full window is left for the next one: more
	// than the longest word and its boundary byte, so none is cut in two.
	wideAhead = 32
	// wideBack is how much of what was searched the next window keeps, where
	// a word's opener and the blanks after it are looked for.
	wideBack = 16
)

// wide is the window over the current line.
type wide struct {
	buf   [wideBytes]byte
	n     int       // the bytes held
	from  int       // the first a word may start at; those before it are context
	hit   uint64    // the rows the line has counted for already, by index
	first [4]uint64 // the first bytes of the language's words, a bit each
}

// firstBytes is the set of bytes a word read in language l starts with: the
// one test most bytes of a line end at.
func firstBytes(l lang) (set [4]uint64) {
	for i := range table {
		r := &table[i]
		if r.lang != l && r.lang != langAny {
			continue
		}
		for _, w := range r.words {
			set[w[0]>>6] |= 1 << (w[0] & 63)
		}
	}
	return set
}

// putWide adds one decoded byte to the window, searching and moving it on
// when it is full.
func (s *lineScan) putWide(c byte) {
	w := &s.wide
	w.buf[w.n] = c
	w.n++
	if w.n < wideBytes {
		return
	}
	s.search(wideBytes - wideAhead)
	w.n = copy(w.buf[:], w.buf[wideBytes-wideAhead-wideBack:])
	w.from = wideBack
}

// endWide searches what is left of the line and empties the window.
func (s *lineScan) endWide() {
	s.search(s.wide.n)
	s.wide.n, s.wide.from, s.wide.hit = 0, 0, 0
}

// search looks for a word at each byte of the window from its first unsearched
// one up to to.
func (s *lineScan) search(to int) {
	w := &s.wide
	for i := w.from; i < to; i++ {
		if c := w.buf[i]; w.first[c>>6]&(1<<(c&63)) != 0 {
			s.matchWord(i)
		}
	}
}

// matchWord counts the line for each id one of whose words stands at i in the
// window, once a line.
func (s *lineScan) matchWord(i int) {
	before, at := s.wide.buf[:i], s.wide.buf[i:s.wide.n]
	for k := range table {
		r := &table[k]
		if (r.lang != s.l.lang && r.lang != langAny) || s.wide.hit&(1<<k) != 0 {
			continue
		}
		for _, p := range r.words {
			if len(at) >= len(p) && string(at[:len(p)]) == p && opened(r.open, before) && bounded(r.bound, p, at[len(p):]) {
				s.net[k] += s.sign
				s.wide.hit |= 1 << k
				break
			}
		}
	}
}

// opened reports whether before, what stands before a word, satisfies o.
func opened(o opener, before []byte) bool {
	n := len(before)
	if o == 0 {
		return n == 0 || !identByte(before[n-1])
	}
	for n > 0 && (before[n-1] == ' ' || before[n-1] == '\t') {
		n--
	}
	if o == openHash {
		return n > 0 && before[n-1] == '#'
	}
	if n < 2 {
		return false
	}
	last := string(before[n-2 : n])
	return last == "//" || last == "/*" || last == "**"
}

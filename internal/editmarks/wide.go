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
	// the byte before a word is looked for. An opener may lie further back than
	// that, past any run of blanks, so it is carried (wide.open).
	wideBack = 16
	// wideStep is how far the window moves on.
	wideStep = wideBytes - wideAhead - wideBack
)

// wide is the window over the current line.
type wide struct {
	buf   [wideBytes]byte
	n     int       // the bytes held
	open  opener    // the opener with only blanks between it and the window, or 0
	prev  byte      // the byte before the window, 0 at the line's start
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
	w.open, w.prev = w.openerOf(w.buf[:wideStep]), w.buf[wideStep-1]
	w.n = copy(w.buf[:], w.buf[wideStep:])
	w.from = wideBack
}

// endWide searches what is left of the line and empties the window.
func (s *lineScan) endWide() {
	s.search(s.wide.n)
	s.wide.n, s.wide.from, s.wide.hit = 0, 0, 0
	s.wide.open, s.wide.prev = 0, 0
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
			if len(at) >= len(p) && string(at[:len(p)]) == p && s.wide.opened(r.open, before) && bounded(r.bound, p, at[len(p):]) {
				s.net[k] += s.sign
				s.wide.hit |= 1 << k
				break
			}
		}
	}
}

// opened reports whether before, what the window holds before a word,
// satisfies o.
func (w *wide) opened(o opener, before []byte) bool {
	if n := len(before); o == 0 {
		return n == 0 || !identByte(before[n-1])
	}
	return w.openerOf(before) == o
}

// openerOf is the opener that before, the window's first bytes, ends in,
// blanks after it aside, or 0. Where before is blanks alone it is the one that
// stands before the window, and an opener of two bytes may lie across the
// window's start.
func (w *wide) openerOf(before []byte) opener {
	n := len(before)
	for n > 0 && (before[n-1] == ' ' || before[n-1] == '\t') {
		n--
	}
	if n == 0 {
		return w.open
	}
	prev := w.prev
	if n > 1 {
		prev = before[n-2]
	}
	switch last := before[n-1]; {
	case last == '#':
		return openHash
	case prev == '/' && (last == '/' || last == '*'), prev == '*' && last == '*':
		return openSlash
	}
	return 0
}

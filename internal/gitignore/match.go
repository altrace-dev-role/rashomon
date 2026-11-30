package gitignore

import "strings"

// The matcher follows gitignore(5): "An asterisk "*" matches anything except
// a slash. The character "?" matches any one character except "/"." and the
// four rules on "**", with brackets as git's wildmatch.c reads them by this
// draft's memory (to be checked in the Q12 hardening). It matches bytes, as
// wildmatch does: "?" takes one byte, never one UTF-8 character of several.
// The page points to "fnmatch(3) and the FNM_PATHNAME flag", so no wildcard
// ever matches '/'; a basename holds none, so its answer is the same.

type tokKind uint8

const (
	tokByte  tokKind = iota // one byte, itself
	tokAny                  // "?": one byte, not '/'
	tokClass                // brackets: one byte of the set, not '/'
	tokStar                 // "*": any run of bytes without '/'
	tokDirs                 // "**/": zero or more whole folders
	tokRest                 // a trailing "**": everything inside
)

type token struct {
	kind  tokKind
	lit   byte      // tokByte: the byte, case kept
	fold  byte      // tokByte: the byte in ASCII lower case
	class *classSet // tokClass: the bytes that match, negation applied
}

// classSet is a set of bytes.
type classSet [4]uint64

func (cs *classSet) add(ch byte) {
	cs[ch>>6] |= 1 << (ch & 63)
}

func (cs *classSet) has(ch byte) bool {
	return cs[ch>>6]&(1<<(ch&63)) != 0
}

// program is one compiled pattern with git's two fast forms recorded.
type program struct {
	toks     []token
	literal  bool   // no wildcard: the subject must equal head
	suffix   bool   // "*" then bytes only: git's ENDSWITH form
	head     string // the leading run of plain bytes, case kept
	headFold string // the same in ASCII lower case
	tail     string // suffix form: the bytes after "*", case kept
	tailFold string // the same in ASCII lower case
}

func byteToken(ch byte) token {
	return token{kind: tokByte, lit: ch, fold: lowerByte(ch)}
}

// compile turns one pattern body, with no "!", no trailing '/' and, for a
// pattern with a separator, no leading '/', into tokens.
func compile(body []byte) (program, string) {
	toks := make([]token, 0, len(body))
	for idx := 0; idx < len(body); idx++ {
		ch := body[idx]
		switch ch {
		case '\\':
			// "Put a backslash ("\") in front of the first hash for patterns
			// that begin with a hash": a backslash keeps the next byte as
			// itself, anywhere in the pattern.
			idx++
			if idx == len(body) {
				return program{}, "pattern ends in a lone backslash"
			}
			if body[idx] == '/' {
				return program{}, "escaped slash"
			}
			toks = append(toks, byteToken(body[idx]))
		case '?':
			toks = append(toks, token{kind: tokAny})
		case '[':
			cs, closeAt, why := parseClass(body, idx)
			if why != "" {
				return program{}, why
			}
			toks = append(toks, token{kind: tokClass, class: cs})
			idx = closeAt
		case '*':
			stars := 1
			for idx+stars < len(body) && body[idx+stars] == '*' {
				stars++
			}
			if stars == 1 {
				toks = append(toks, token{kind: tokStar})
				continue
			}
			if stars > 2 {
				return program{}, "three or more asterisks in a row"
			}
			// "A leading "**" followed by a slash means match in all
			// directories.", "A trailing "/**" matches everything inside."
			// and "A slash followed by two consecutive asterisks then a slash
			// matches zero or more directories." The page also says "Other
			// consecutive asterisks are considered regular asterisks", but git
			// first compares the pattern's plain head, by this draft's memory
			// of dir.c, which can make "foo**/bar" act as "foo" then
			// "**/bar"; so a "**" that is not a whole path segment is refused
			// (added by this draft).
			segStart := idx == 0 || body[idx-1] == '/'
			after := idx + 2
			switch {
			case segStart && after == len(body):
				toks = append(toks, token{kind: tokRest})
			case segStart && body[after] == '/':
				toks = append(toks, token{kind: tokDirs})
				after++
			default:
				return program{}, "\"**\" that is not a whole path segment"
			}
			idx = after - 1
		default:
			toks = append(toks, byteToken(ch))
		}
	}
	return finish(toks), ""
}

// parseClass reads the brackets opening at body[open] and returns the set and
// the index of the closing ']'. The page names only "The range notation" and
// points to fnmatch(3); the loop ports wildmatch.c as this draft remembers it
// (to be checked in the Q12 hardening): '!' or '^' first negates; a first ']'
// is a member; a backslash keeps the next byte; "x-y" is a range unless '-'
// comes first, right after a range, or last. Refused, all added by this
// draft: a POSIX class, an equivalence class or a collating element; a '/'
// inside, since git's separator test sees it; an upper-case letter without
// its lower-case twin, the one bracket case where git's ASCII folding was not
// read on disk and could differ between the two readings.
func parseClass(body []byte, open int) (*classSet, int, string) {
	const unclosed = "unclosed bracket"
	const slash = "slash inside brackets"
	idx := open + 1
	negated := false
	if idx < len(body) && (body[idx] == '!' || body[idx] == '^') {
		negated = true
		idx++
	}
	var members classSet
	var prev byte
	hasPrev := false
	for first := true; ; first = false {
		if idx >= len(body) {
			return nil, 0, unclosed
		}
		ch := body[idx]
		if ch == ']' && !first {
			break
		}
		switch {
		case ch == '\\':
			idx++
			if idx >= len(body) {
				return nil, 0, unclosed
			}
			ch = body[idx]
			if ch == '/' {
				return nil, 0, slash
			}
			members.add(ch)
			prev, hasPrev = ch, true
		case ch == '-' && hasPrev && idx+1 < len(body) && body[idx+1] != ']':
			idx++
			high := body[idx]
			if high == '\\' {
				idx++
				if idx >= len(body) {
					return nil, 0, unclosed
				}
				high = body[idx]
			}
			if high == '/' {
				return nil, 0, slash
			}
			for member := int(prev); member <= int(high); member++ {
				members.add(byte(member))
			}
			hasPrev = false
		case ch == '[' && idx+1 < len(body) && strings.IndexByte(":=.", body[idx+1]) >= 0:
			return nil, 0, "POSIX class, equivalence class or collating element in brackets"
		case ch == '/':
			return nil, 0, slash
		default:
			members.add(ch)
			prev, hasPrev = ch, true
		}
		idx++
	}
	for upper := byte('A'); upper <= 'Z'; upper++ {
		if members.has(upper) && !members.has(lowerByte(upper)) {
			return nil, 0, "upper-case letter in brackets without its lower-case twin"
		}
	}
	matchSet := members
	if negated {
		for word := range matchSet {
			matchSet[word] = ^matchSet[word]
		}
	}
	// A range may span '/', but a path's separator never matches.
	matchSet[0] &^= 1 << '/'
	return &matchSet, idx, ""
}

// finish records git's fast forms: a pattern with no wildcard compares whole,
// and "*" followed by plain bytes only is a suffix test.
func finish(toks []token) program {
	pg := program{toks: toks}
	headLen := 0
	for headLen < len(toks) && toks[headLen].kind == tokByte {
		headLen++
	}
	pg.head, pg.headFold = byteRun(toks[:headLen])
	pg.literal = headLen == len(toks)
	if len(toks) > 0 && toks[0].kind == tokStar && allBytes(toks[1:]) {
		pg.suffix = true
		pg.tail, pg.tailFold = byteRun(toks[1:])
	}
	return pg
}

func allBytes(toks []token) bool {
	for idx := range toks {
		if toks[idx].kind != tokByte {
			return false
		}
	}
	return true
}

func byteRun(toks []token) (string, string) {
	kept := make([]byte, len(toks))
	folded := make([]byte, len(toks))
	for idx := range toks {
		kept[idx], folded[idx] = toks[idx].lit, toks[idx].fold
	}
	return string(kept), string(folded)
}

// matches reports whether subject matches. With fold set, subject is already
// in ASCII lower case and the pattern's folded bytes are compared.
func (pg *program) matches(subject string, fold bool) bool {
	head, tail := pg.head, pg.tail
	if fold {
		head, tail = pg.headFold, pg.tailFold
	}
	switch {
	case pg.literal:
		return subject == head
	case pg.suffix:
		cut := len(subject) - len(tail)
		return cut >= 0 && subject[cut:] == tail && strings.IndexByte(subject[:cut], '/') < 0
	case !strings.HasPrefix(subject, head):
		return false
	}
	return run(pg.toks, subject, fold)
}

// run simulates the pattern's NFA over subject in one pass. A state is a
// token position; "**/" has a second state for "inside a folder name", which
// only a '/' leaves. Time is at most positions times bytes.
func run(toks []token, subject string, fold bool) bool {
	words := (len(toks) + 64) / 64
	buf := make([]uint64, 4*words)
	cur, curMid := buf[:words], buf[words:2*words]
	nxt, nxtMid := buf[2*words:3*words], buf[3*words:]
	bitPut(cur, 0)
	closeOver(toks, cur)
	for at := 0; at < len(subject); at++ {
		ch := subject[at]
		clear(nxt)
		clear(nxtMid)
		live := false
		for pos := range toks {
			norm, mid := bitHas(cur, pos), bitHas(curMid, pos)
			if !norm && !mid {
				continue
			}
			tok := &toks[pos]
			switch tok.kind {
			case tokByte:
				want := tok.lit
				if fold {
					want = tok.fold
				}
				if norm && ch == want {
					bitPut(nxt, pos+1)
					live = true
				}
			case tokAny:
				if norm && ch != '/' {
					bitPut(nxt, pos+1)
					live = true
				}
			case tokClass:
				if norm && tok.class.has(ch) {
					bitPut(nxt, pos+1)
					live = true
				}
			case tokStar:
				if norm && ch != '/' {
					bitPut(nxt, pos)
					live = true
				}
			case tokDirs:
				if ch == '/' {
					bitPut(nxt, pos)
				} else {
					bitPut(nxtMid, pos)
				}
				live = true
			case tokRest:
				bitPut(nxt, pos)
				live = true
			}
		}
		if !live {
			return false
		}
		closeOver(toks, nxt)
		cur, nxt = nxt, cur
		curMid, nxtMid = nxtMid, curMid
	}
	return bitHas(cur, len(toks))
}

// closeOver adds the moves that take no byte: "*", "**/" at a folder start
// and a trailing "**" may each match nothing. Positions only move forward, so
// one ascending pass is enough.
func closeOver(toks []token, states []uint64) {
	for pos := range toks {
		if !bitHas(states, pos) {
			continue
		}
		switch toks[pos].kind {
		case tokStar, tokDirs, tokRest:
			bitPut(states, pos+1)
		}
	}
}

func bitHas(states []uint64, pos int) bool {
	return states[pos>>6]&(1<<(uint(pos)&63)) != 0
}

func bitPut(states []uint64, pos int) {
	states[pos>>6] |= 1 << (uint(pos) & 63)
}

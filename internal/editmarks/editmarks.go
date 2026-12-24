// Package editmarks computes the edit marks of an Edit, a MultiEdit or a Write
// (store.EditMarks): for each id of a fixed table, how many more lines of the
// new text than of the old one are one of its markers. The integrity checks of
// internal/verify read them (test_removed, skip_added, assertions_removed,
// suppression_added), and generated_edited reads the one id that is no row of
// the table (GeneratedHeader).
//
// A mark holds ids and counts, and never a byte of the edit: the only strings
// in it are the ids and the basis, and a count is a number of lines. The
// producer reads the text in place in the tool input, through a window of
// fixed size however long the line, and it allocates only for an edit that
// moves an id.
package editmarks

import (
	"strings"
	"sync"

	glang "github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// headBytes is how much of a line, after its leading blanks, is decoded for
// matching: more than the longest prefix and its boundary byte.
const headBytes = 48

// The keys read of an Edit's input and of one of a MultiEdit's edits; the file
// path and the edits array are read of the first alone.
func inputKeys() *jsonscan.KeySet {
	keysOnce.Do(func() {
		keysOnce.input = jsonscan.NewKeySet("file_path", "edits", "old_string", "new_string")
		keysOnce.edit = jsonscan.NewKeySet("old_string", "new_string")
		keysOnce.write = jsonscan.NewKeySet("file_path", "content")
	})
	return keysOnce.input
}

// editKeys is the key set of one edit of a MultiEdit.
func editKeys() *jsonscan.KeySet {
	inputKeys()
	return keysOnce.edit
}

// writeKeys is the key set of a Write's input.
func writeKeys() *jsonscan.KeySet {
	inputKeys()
	return keysOnce.write
}

// keysOnce holds the three key sets, built on the first call and never at init
// (RES-2).
var keysOnce struct {
	sync.Once
	input, edit, write *jsonscan.KeySet
}

// The slots of inputKeys' spans.
const (
	keyPath = iota
	keyEdits
	keyOld
	keyNew
)

// Of is the marks of one Edit or MultiEdit call whose tool_input is input,
// nil for any other tool (a Write's are OfWrite's), for a file in no language
// of the table, for an input it cannot read, and for an edit that moves no id.
// An id's mark is the net of its lines over all the edits: Added where the new
// text has more of them, Removed where it has fewer, so a line that is the
// same on both sides moves nothing.
//
// A suppression is read in every such file, and a test definition, a skip and
// an assertion only in a test-like one. That filter is cheap and generous (a
// path naming test, spec or e2e): the fold's own path class decides what
// counts, so a source file this keeps is read and then ignored there, and no
// test path is dropped here.
//
// input must be valid JSON, as a hook payload's tool_input is once its
// payload has been read. A replace_all edit counts one occurrence: how many
// the file held is not in the input.
func Of(tool string, input []byte) *store.EditMarks {
	if tool != "Edit" && tool != "MultiEdit" {
		return nil
	}
	root := jsonscan.ValueSpan(input)
	var top [4]jsonscan.Span
	if jsonscan.Field(input, root, inputKeys(), top[:]) != nil {
		return nil
	}
	l, ok := langOf(top[keyPath], input)
	if !ok {
		return nil
	}
	var net [len(table)]int
	readable := true
	if tool == "MultiEdit" {
		if top[keyEdits].Kind == jsonscan.Array {
			_ = jsonscan.Elements(input, top[keyEdits], func(el jsonscan.Span) bool {
				var e [2]jsonscan.Span
				readable = jsonscan.Field(input, el, editKeys(), e[:]) == nil && pair(input, e[0], e[1], l, &net)
				return readable
			})
		}
	} else {
		readable = pair(input, top[keyOld], top[keyNew], l, &net)
	}
	if !readable {
		return nil
	}
	return marksOf(&net)
}

// OfWrite is the marks of a Write whose tool_input is input: the content's
// lines against before, the counts of the file it replaced (Count), empty for
// a file that was not there. A nil before is a file nobody read: the mark then
// holds the content's whole counts, on the basis that says so. nil where the
// content is not a string, the file is in no language of the table, or no id
// moves.
func OfWrite(input []byte, before map[string]int) *store.EditMarks {
	var top [2]jsonscan.Span
	if jsonscan.Field(input, jsonscan.ValueSpan(input), writeKeys(), top[:]) != nil || top[1].Kind != jsonscan.String {
		return nil
	}
	l, ok := langOf(top[0], input)
	if !ok {
		return nil
	}
	var net [len(table)]int
	scan(body(input, top[1]), l, 1, &net)
	basis := BasisWriteUnread
	if before != nil {
		basis = BasisWrite
		for i := range table {
			net[i] -= before[table[i].id]
		}
	}
	return basisMarks(&net, basis)
}

// Reads reports whether path is a file in a language of the table.
func Reads(path string) bool {
	_, ok := fileOf([]byte(path))
	return ok
}

// Count is how many lines of content, the bytes of the file at path, count
// for each id of the table, without the ids no line does. Never nil.
func Count(path string, content []byte) map[string]int {
	counts := map[string]int{}
	l, ok := fileOf([]byte(path))
	if !ok {
		return counts
	}
	var net [len(table)]int
	s := newLineScan(l, 1, &net)
	for _, c := range content {
		if c == '\n' {
			s.end()
		} else {
			s.put(c)
		}
	}
	s.end()
	for i, n := range net {
		if n > 0 {
			counts[table[i].id] = n
		}
	}
	return counts
}

// Generated reports whether head, the first bytes of a file, holds one of the
// phrases generators write in their headers.
func Generated(head []byte) bool {
	text := string(head)
	for _, h := range [...]string{"Code generated", "DO NOT EDIT", "@generated", "AUTO-GENERATED", "Generated by",
		"This file is automatically generated"} {
		if strings.Contains(text, h) {
			return true
		}
	}
	return false
}

// marksOf is net as an edit's mark, nil where every id nets zero.
func marksOf(net *[len(table)]int) *store.EditMarks { return basisMarks(net, Basis) }

// basisMarks is marksOf on a named basis.
func basisMarks(net *[len(table)]int, basis string) *store.EditMarks {
	var m *store.EditMarks
	for i, n := range net {
		if n == 0 {
			continue
		}
		if m == nil {
			m = &store.EditMarks{Added: map[string]int{}, Removed: map[string]int{}, Basis: basis, Version: Version}
		}
		if n > 0 {
			m.Added[table[i].id] = n
		} else {
			m.Removed[table[i].id] = -n
		}
	}
	return m
}

// pair subtracts the lines of the old text from net and adds those of the new
// one; an absent or null value reads as empty, and one that is neither that
// nor a string is an edit no tool makes, which pair leaves unread (false).
func pair(in []byte, from, to jsonscan.Span, l file, net *[len(table)]int) bool {
	for _, s := range [2]jsonscan.Span{from, to} {
		if k := s.Kind; k != jsonscan.Absent && k != jsonscan.Null && k != jsonscan.String {
			return false
		}
	}
	scan(body(in, from), l, -1, net)
	scan(body(in, to), l, 1, net)
	return true
}

// body is the raw bytes between the quotes of a string span, still escaped.
func body(in []byte, s jsonscan.Span) []byte {
	if s.Kind != jsonscan.String {
		return nil
	}
	raw := s.Raw(in)
	if len(raw) < 2 {
		return nil
	}
	return raw[1 : len(raw)-1]
}

// file is what a path says of how its lines are read: its language, and
// whether the ids that count at a line's head are read in it.
type file struct {
	lang  lang
	heads bool
}

// langOf is fileOf the path the span holds.
func langOf(path jsonscan.Span, in []byte) (file, bool) { return fileOf(body(in, path)) }

// fileOf is the file at path p by its extension, and false for one in no
// language of the table. Heads are read in a test-like path alone.
func fileOf(p []byte) (file, bool) {
	l := glang.MarkedOf(p)
	if l == glang.NotMarked {
		return file{}, false
	}
	if !containsFold(p, "test") && !containsFold(p, "spec") && !containsFold(p, "e2e") {
		return file{lang: l}, true
	}
	return file{lang: l, heads: true}, true
}

// containsFold reports whether b holds the lower case word w, in any case.
func containsFold(b []byte, w string) bool {
	for i := 0; i+len(w) <= len(b); i++ {
		if strings.EqualFold(string(b[i:i+len(w)]), w) {
			return true
		}
	}
	return false
}

// lineScan reads the lines of one text, keeping each line's head, the first
// headBytes decoded bytes after its blanks, and a window that passes over the
// whole of it (wide).
type lineScan struct {
	l    file
	sign int
	net  *[len(table)]int
	head [headBytes]byte
	n    int
	lead bool // still in the line's leading blanks
	wide wide
}

func newLineScan(l file, sign int, net *[len(table)]int) lineScan {
	return lineScan{l: l, sign: sign, net: net, lead: true, wide: wide{first: firstBytes(l.lang)}}
}

// scan adds sign to the net of the id of each line of raw that is a marker of
// file l. raw is the JSON-escaped body of a string: "\n" ends a line, in
// that spelling or as "\u000a", and the other escapes are decoded.
func scan(raw []byte, l file, sign int, net *[len(table)]int) {
	s := newLineScan(l, sign, net)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' || i+1 == len(raw) {
			s.put(c)
			continue
		}
		i++
		switch e := raw[i]; e {
		case 'n':
			s.end()
		case 't':
			s.put('\t')
		case 'r':
			s.put('\r')
		case 'b':
			s.put('\b')
		case 'f':
			s.put('\f')
		case 'u':
			r, ok := hex4(raw, i+1)
			if !ok {
				s.put(e)
				break
			}
			i += 4
			switch {
			case r == '\n': // "\u000a" ends a line as "\n" does
				s.end()
			case r < utf8Self:
				s.put(byte(r))
			default:
				s.put(nonASCII)
			}
		default: // \" \\ \/
			s.put(e)
		}
	}
	s.end()
}

const (
	utf8Self = 0x80 // below it a rune is one byte
	// nonASCII stands for a decoded rune above ASCII: no prefix holds one, so
	// only that it is neither a blank nor an identifier byte matters.
	nonASCII = 0xff
)

// hex4 is the four hex digits at raw[i:] as a rune value.
func hex4(raw []byte, i int) (rune, bool) {
	if i+4 > len(raw) {
		return 0, false
	}
	var r rune
	for _, c := range raw[i : i+4] {
		switch {
		case c >= '0' && c <= '9':
			c -= '0'
		case c >= 'a' && c <= 'f':
			c = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			c = c - 'A' + 10
		default:
			return 0, false
		}
		r = r<<4 | rune(c)
	}
	return r, true
}

// put adds one decoded byte to the current line.
func (s *lineScan) put(c byte) {
	s.putWide(c)
	if s.lead {
		if c == ' ' || c == '\t' {
			return
		}
		s.lead = false
	}
	if s.n < len(s.head) {
		s.head[s.n] = c
		s.n++
	}
}

// end closes the current line, counting it where its head is a marker and
// where it holds a suppression.
func (s *lineScan) end() {
	if s.l.heads && s.n > 0 {
		s.match(s.head[:s.n])
	}
	s.n, s.lead = 0, true
	s.endWide()
}

// match counts line, a head, once for each id it is a marker of.
func (s *lineScan) match(line []byte) {
	for i := range table {
		r := &table[i]
		if r.lang != s.l.lang {
			continue
		}
		for _, p := range r.prefixes {
			if len(line) >= len(p) && string(line[:len(p)]) == p && bounded(r.bound, p, line[len(p):]) {
				s.net[i] += s.sign
				break
			}
		}
	}
}

// bounded reports whether rest, what follows the prefix or word p, satisfies
// b. A word boundary is asked only of a prefix that ends in an identifier
// byte: after "pytest.skip(" anything may follow.
func bounded(b boundary, p string, rest []byte) bool {
	switch b {
	case boundWord:
		return !identByte(p[len(p)-1]) || len(rest) == 0 || !identByte(rest[0])
	case boundGoTest:
		if len(rest) > 0 && rest[0] >= 'a' && rest[0] <= 'z' {
			return false
		}
		return !(len(rest) >= len("Main(") && string(rest[:len("Main(")]) == "Main(")
	case boundCall:
		if len(rest) > 0 && identByte(rest[0]) {
			return false
		}
		for len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
			rest = rest[1:]
		}
		return len(rest) == 0 || !strings.ContainsRune("=.,+-*/|&?:", rune(rest[0]))
	}
	return true
}

func identByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

package scip

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

// source is one file as it stands beside what an index says of it.
type source struct {
	doc     document
	text    string
	lines   []int // the byte each line starts at
	decls   []treesit.Decl
	calls   map[int]int
	module  string // the symbol of the file itself
	current bool   // the document describes the file as it stands

	// What is looked for from many places, kept: a bundle is one line of
	// every name it holds.
	named  map[name]int                      // the first of decls of a name, on its line
	quals  map[string]int                    // the first of decls of a qualified name
	around func(at int) (treesit.Decl, bool) // the smallest of decls that holds a byte
	marks  map[int][]mark                    // the places kept of a long line
}

// name is a name and the line it stands on, counted from one.
type name struct {
	line int
	text string
}

// mark is one place of a line: how many characters stand before it, counted as
// the document counts them, and how many bytes.
type mark struct{ col, at int }

// markEvery is how many bytes of a line stand between two of its marks.
const markEvery = 256

// bom is the byte order mark an editor may write before a file's first byte. A
// compiler drops it as it reads, so no document counts it, and treesit reads
// the same declarations with it and without.
const bom = "\xef\xbb\xbf"

// read is the source of a document's file, false for a file treesit
// refuses.
func read(rt *os.Root, d document) (*source, bool) {
	b, err := rootio.ReadRegular(rt, filepath.FromSlash(d.path), maxSourceBytes)
	if err != nil {
		return nil, false
	}
	b, d.text = bytes.TrimPrefix(b, []byte(bom)), strings.TrimPrefix(d.text, bom)
	f, err := treesit.Scan(d.path, b)
	if err != nil {
		return nil, false
	}
	s := newSource(d, string(b), f.Decls)
	for _, o := range d.occs {
		if o.def && !local(o.symbol) && o.at.empty() {
			s.module = o.symbol
			break
		}
	}
	if s.current = s.describes(); s.current {
		s.calls = treesit.Calls(d.path, b)
	}
	return s, true
}

// newSource is the text of a document's file and its declarations, with what
// finds a place and a declaration of it.
func newSource(d document, text string, decls []treesit.Decl) *source {
	s := &source{doc: d, text: text, lines: []int{0}, decls: decls, named: map[name]int{}, quals: map[string]int{},
		around: treesit.Around(decls), marks: map[int][]mark{}}
	for i := range len(text) {
		if text[i] == '\n' {
			s.lines = append(s.lines, i+1)
		}
	}
	for i, d := range decls {
		first(s.named, name{d.Line, bare(d)}, i)
		first(s.quals, d.Qual, i)
	}
	for i, d := range decls { // after each whole name, which stands before the last part of a dotted one
		first(s.named, name{d.Line, last(bare(d))}, i)
	}
	return s
}

// first puts v at k unless one stands there.
func first[K comparable](m map[K]int, k K, v int) {
	if _, ok := m[k]; !ok {
		m[k] = v
	}
}

// bare is a declaration's name without the mark of a private one, which
// spelling leaves out of a place too.
func bare(d treesit.Decl) string { return strings.TrimPrefix(d.Name, "#") }

// last is the last part of a dotted name: namespace A.B is one declaration to
// treesit, and to a compiler a place for A and a place for B.
func last(name string) string { return name[strings.LastIndexByte(name, '.')+1:] }

// empty reports whether the span holds nothing, as that of a file's own
// symbol does.
func (p span) empty() bool { return p.line == p.endLine && p.col == p.endCol }

// describes reports whether the document describes the file as it stands:
// by its text where it holds one; else each place it names is a whole name
// of the file, each definition spells what it defines, and each name the
// file declares is one of its places. An edit that moves, renames, adds or
// takes away a declaration fails one of them.
func (s *source) describes() bool {
	if s.doc.text != "" {
		return s.doc.text == s.text
	}
	named := map[name]bool{}
	for _, o := range s.doc.occs {
		if o.at.empty() {
			continue
		}
		a, b, ok := s.bytes(o.at)
		if !ok || !s.whole(a, b) {
			return false
		}
		text := s.spelling(a, b)
		if want, ok := defined(o); ok && want != text {
			return false
		}
		named[name{o.at.line + 1, text}] = true
	}
	for _, d := range s.decls {
		whole := bare(d)
		if named[name{d.Line, whole}] {
			continue
		}
		text := last(whole)
		if !named[name{d.Line, text}] && strings.Contains(s.line(d.Line), whole) {
			return false
		}
		named[name{d.Line, whole}] = true // settled, so the line is searched for it once
	}
	return true
}

// spelling is the name the source has from a to b, without the marks around it.
func (s *source) spelling(a, b int) string { return strings.Trim(s.text[a:b], "#'\"`") }

// spells reports whether the bytes from a to b, where the document has a
// reference to symbol, still say so: by the document's text where it holds one,
// else by spelling the symbol's own name, or for a constructor the name of what
// it makes. One spelled otherwise is another name the file gives the symbol, or
// an edit since that moved nothing, and the document cannot say which.
func (s *source) spells(symbol string, a, b int) bool {
	if s.doc.text != "" {
		return true
	}
	ds, ok := descriptors(symbol)
	if !ok {
		return false
	}
	n, text := len(ds)-1, s.spelling(a, b)
	made := n > 0 && ds[n-1].kind == '#' && (ds[n].name == "<constructor>" || ds[n].name == inits)
	return text == written(ds, n) || made && text == plain(ds[n-1].name)
}

// names reports whether the bytes from a to b, where the document has the
// module of the file rel, still name it. A path from this file is followed, and
// has to end at rel, its suffix aside, or at the directory rel is the index of.
// Any other name, a package's among them, does not say which file it is, and is
// taken as the document has it.
func (s *source) names(rel string, a, b int) bool {
	text := s.spelling(a, b)
	if s.doc.text != "" || text != "." && text != ".." && !strings.HasPrefix(text, "./") && !strings.HasPrefix(text, "../") {
		return true
	}
	stem := func(p string) string { return strings.TrimSuffix(strings.TrimSuffix(p, path.Ext(p)), ".d") }
	at, file := path.Join(path.Dir(s.doc.path), text), stem(rel)
	return at == rel || at == file || stem(at) == file || path.Join(at, "index") == file
}

// defined is the name a definition's place spells, false for a symbol that
// is none of the source's own: an indexer numbers the members of a literal.
func defined(o occurrence) (string, bool) {
	if !o.def || local(o.symbol) {
		return "", false
	}
	ds, ok := descriptors(o.symbol)
	if !ok {
		return "", false
	}
	if strings.IndexByte("#.(", ds[len(ds)-1].kind) < 0 {
		return "", false
	}
	return written(ds, len(ds)-1), true
}

// inits is the name a Java compiler gives a constructor.
const inits = "<init>"

// written is the name of ds[i] as the source spells it where it is declared: a
// Java constructor has the name of its class.
func written(ds []descriptor, i int) string {
	if i > 0 && ds[i].name == inits && ds[i-1].kind == '#' {
		i--
	}
	return plain(ds[i].name)
}

// plain is a descriptor's name as the source spells it: an indexer marks a
// constructor, <constructor>, and an accessor, <get>size.
func plain(name string) string {
	if strings.HasPrefix(name, "<") {
		if k := strings.IndexByte(name, '>'); k == len(name)-1 {
			return name[1:k]
		} else if k > 0 {
			name = name[k+1:]
		}
	}
	return strings.TrimPrefix(name, "#")
}

// whole reports whether the bytes from a to b cut no name of the file.
func (s *source) whole(a, b int) bool {
	cut := func(i int) bool { return i > 0 && i < len(s.text) && letter(s.text[i-1]) && letter(s.text[i]) }
	return a < b && !cut(a) && !cut(b)
}

// line is the text of a line, counted from one.
func (s *source) line(n int) string {
	if n < 1 || n > len(s.lines) {
		return ""
	}
	from := s.lines[n-1]
	if n == len(s.lines) {
		return s.text[from:]
	}
	return s.text[from:s.lines[n]]
}

// bytes is the span's bytes in the file, false for one that is not in it.
func (s *source) bytes(p span) (from, to int, ok bool) {
	from, ok = s.offset(p.line, p.col)
	if !ok {
		return 0, 0, false
	}
	to, ok = s.offset(p.endLine, p.endCol)
	return from, to, ok && from <= to
}

// offset is the byte at character col of a line, both from zero, the
// character counted as the document counts them.
func (s *source) offset(line, col int) (int, bool) {
	if line < 0 || line >= len(s.lines) || col < 0 {
		return 0, false
	}
	at, text := s.lines[line], s.line(line+1)
	if s.doc.enc == encUTF8 {
		return at + col, col <= len(text)
	}
	from := s.before(line, col, text)
	i := from.at
	for col -= from.col; ; {
		if col == 0 {
			return at + i, true
		}
		if i >= len(text) || col < 0 {
			return 0, false // past the line, or inside a character
		}
		size, cols := s.char(text[i:])
		i, col = i+size, col-cols
	}
}

// char is the bytes and the characters of the first character of text, as the
// document counts them.
func (s *source) char(text string) (size, cols int) {
	c, n := utf8.DecodeRuneInString(text)
	if c > 0xffff && s.doc.enc != encUTF32 {
		return n, 2
	}
	return n, 1
}

// before is the last place kept of a line, text, at or before character col.
// The places of a long line are kept when it is first asked of, one each
// markEvery bytes, so that no character of it is counted from its start.
func (s *source) before(line, col int, text string) mark {
	if len(text) <= markEvery {
		return mark{}
	}
	marks := s.marks[line]
	if marks == nil {
		marks = []mark{{}}
		for at := (mark{}); at.at < len(text); {
			if at.at-marks[len(marks)-1].at >= markEvery {
				marks = append(marks, at)
			}
			size, cols := s.char(text[at.at:])
			at = mark{at.col + cols, at.at + size}
		}
		s.marks[line] = marks
	}
	k, found := slices.BinarySearchFunc(marks, col, func(m mark, col int) int { return m.col - col })
	if !found {
		k--
	}
	return marks[k]
}

// at is the declaration whose name, or the last part of it, stands on a line,
// counted from zero.
func (s *source) at(line int, text string) (treesit.Decl, bool) {
	i, ok := s.named[name{line + 1, text}]
	if !ok {
		return treesit.Decl{}, false
	}
	return s.decls[i], true
}

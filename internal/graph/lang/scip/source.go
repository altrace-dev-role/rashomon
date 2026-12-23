package scip

import (
	"os"
	"path/filepath"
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
}

// read is the source of a document's file, false for a file treesit
// refuses.
func read(rt *os.Root, d document) (*source, bool) {
	b, err := rootio.ReadRegular(rt, filepath.FromSlash(d.path), maxSourceBytes)
	if err != nil {
		return nil, false
	}
	f, err := treesit.Scan(d.path, b)
	if err != nil {
		return nil, false
	}
	s := &source{doc: d, text: string(b), lines: []int{0}, decls: f.Decls}
	for i := range b {
		if b[i] == '\n' {
			s.lines = append(s.lines, i+1)
		}
	}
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
	type name struct {
		line int
		text string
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
		text := strings.Trim(s.text[a:b], "#'\"`")
		if want, ok := defined(o); ok && want != text {
			return false
		}
		named[name{o.at.line + 1, text}] = true
	}
	for _, d := range s.decls {
		text := strings.TrimPrefix(d.Name, "#")
		if !named[name{d.Line, text}] && strings.Contains(s.line(d.Line), text) {
			return false
		}
	}
	return true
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
	d := ds[len(ds)-1]
	if strings.IndexByte("#.(", d.kind) < 0 {
		return "", false
	}
	return plain(d.name), true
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
	for i := 0; ; {
		if col == 0 {
			return at + i, true
		}
		if i >= len(text) || col < 0 {
			return 0, false // past the line, or inside a character
		}
		c, n := utf8.DecodeRuneInString(text[i:])
		i += n
		col--
		if c > 0xffff && s.doc.enc != encUTF32 {
			col--
		}
	}
}

// at is the declaration whose name stands on a line, counted from zero.
func (s *source) at(line int, name string) (treesit.Decl, bool) {
	for _, d := range s.decls {
		if d.Line == line+1 && strings.TrimPrefix(d.Name, "#") == name {
			return d, true
		}
	}
	return treesit.Decl{}, false
}

// around is the smallest declaration that holds byte i.
func (s *source) around(i int) (treesit.Decl, bool) {
	var best treesit.Decl
	found := false
	for _, d := range s.decls {
		if d.From <= i && i < d.To && (!found || d.To-d.From < best.To-best.From) {
			best, found = d, true
		}
	}
	return best, found
}

package scip

import (
	"path"
	"strings"
)

// span is a range of a document: lines and characters from zero, the end
// not in it. A character is counted in the document's encoding.
type span struct{ line, col, endLine, endCol int }

// occurrence is one place a document names a symbol.
type occurrence struct {
	symbol string
	def    bool // it defines the symbol here
	at     span
}

// implements is one relationship a document states: the symbol from is an
// implementation of to.
type implements struct{ from, to string }

// document is one source file as its indexer saw it. text is its content
// where the indexer kept it.
type document struct {
	path  string
	text  string
	enc   int
	occs  []occurrence
	impls []implements
}

// The ways a document counts characters (PositionEncoding). An index that
// states none is read as UTF-16, the way of the indexers that predate the
// field.
const (
	encUTF8  = 1
	encUTF32 = 3
)

// The field numbers read, by the message they are of.
const (
	indexDocuments = 2

	docPath        = 1
	docOccurrences = 2
	docSymbols     = 3
	docText        = 5
	docEncoding    = 6

	occRange  = 1
	occSymbol = 2
	occRoles  = 3
	occLine   = 8
	occLines  = 9

	symSymbol    = 1
	symRelations = 4

	relSymbol         = 1
	relImplementation = 3

	roleDefinition = 1
)

// parseIndex reads the documents of an index, their paths under dir, the
// directory the index lies in. A document whose path leaves dir is passed:
// it names no file of the project. The words an index holds of a symbol,
// its documentation and its signature, are not read.
func parseIndex(b []byte, dir string) ([]document, error) {
	var out []document
	err := each(b, func(f field) error {
		if f.num != indexDocuments || !f.bytes {
			return nil
		}
		d, err := parseDocument(f.b)
		if err != nil {
			return err
		}
		rel := path.Clean(strings.ReplaceAll(d.path, `\`, "/"))
		if d.path == "" || path.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, "../") {
			return nil
		}
		d.path = path.Join(dir, rel)
		out = append(out, d)
		return nil
	})
	return out, err
}

func parseDocument(b []byte) (document, error) {
	var d document
	err := each(b, func(f field) error {
		switch f.num {
		case docPath:
			d.path = string(f.b)
		case docText:
			d.text = string(f.b)
		case docEncoding:
			d.enc = small(f.n)
		case docOccurrences:
			o, err := parseOccurrence(f.b)
			if err != nil {
				return err
			}
			d.occs = append(d.occs, o)
		case docSymbols:
			return d.symbol(f.b)
		}
		return nil
	})
	return d, err
}

func parseOccurrence(b []byte) (occurrence, error) {
	var o occurrence
	var at []int
	err := each(b, func(f field) error {
		switch f.num {
		case occRange:
			var err error
			at, err = numbers(at, f)
			return err
		case occLine, occLines:
			ns, err := places(f.b)
			at = ns
			if f.num == occLine {
				at = ns[:3]
			}
			return err
		case occSymbol:
			o.symbol = symbolOf(f.b)
		case occRoles:
			o.def = f.n&roleDefinition != 0
		}
		return nil
	})
	switch len(at) {
	case 3:
		o.at = span{at[0], at[1], at[0], at[2]}
	case 4:
		o.at = span{at[0], at[1], at[2], at[3]}
	default:
		if err == nil {
			err = errWire
		}
	}
	return o, err
}

// places is the four numbers of a range that is a message of its own, a
// number left out being zero.
func places(b []byte) ([]int, error) {
	out := make([]int, 4)
	err := each(b, func(f field) error {
		if f.num <= len(out) {
			out[f.num-1] = small(f.n)
		}
		return nil
	})
	return out, err
}

// symbol reads what a document says of one symbol: what it implements.
func (d *document) symbol(b []byte) error {
	var from string
	var to []string
	err := each(b, func(f field) error {
		switch f.num {
		case symSymbol:
			from = symbolOf(f.b)
		case symRelations:
			target, implementation := "", false
			err := each(f.b, func(g field) error {
				switch g.num {
				case relSymbol:
					target = symbolOf(g.b)
				case relImplementation:
					implementation = g.n != 0
				}
				return nil
			})
			if implementation {
				to = append(to, target)
			}
			return err
		}
		return nil
	})
	for _, t := range to {
		d.impls = append(d.impls, implements{from, t})
	}
	return err
}

// descriptor is one part of a symbol's name: the name and the mark that
// says what it is, '/' a namespace or a file, '#' a type, '.' a term, '('
// a method, and '[', ')', ':' and '!' what no record is written of. at is
// the byte of the symbol it starts at: what stands before is the symbol of
// what holds it.
type descriptor struct {
	name string
	kind byte
	at   int
}

// maxSymbolBytes is how long a symbol is read: past a file's path and the
// longest name treesit gives a declaration (1024 bytes), so one over it is of
// no declaration here.
const maxSymbolBytes = 4096

// symbolOf is the symbol b spells, or for one past maxSymbolBytes a symbol of
// the document alone: its place still counts as one the document names
// (source.describes), and no record is written of it.
func symbolOf(b []byte) string {
	if len(b) > maxSymbolBytes {
		return localPrefix
	}
	return string(b)
}

// localPrefix is what the symbol of a document alone starts with.
const localPrefix = "local "

// local reports whether a symbol is of its document alone.
func local(symbol string) bool { return strings.HasPrefix(symbol, localPrefix) }

// descriptors is the parts of a symbol's name, false for a symbol that is
// not spelled as the format has it. Before them stand the indexer, and the
// package's manager, name and version, each ended by one space; a space of
// their own is written twice.
func descriptors(symbol string) ([]descriptor, bool) {
	i := 0
	for n := 0; n < 4; n++ {
		for {
			k := strings.IndexByte(symbol[i:], ' ')
			if k < 0 {
				return nil, false
			}
			i += k + 1
			if !strings.HasPrefix(symbol[i:], " ") {
				break
			}
			i++
		}
	}
	ds, ok := parts(symbol[i:])
	for k := range ds {
		ds[k].at += i
	}
	return ds, ok
}

// parts is the descriptors s spells, one after the other.
func parts(s string) ([]descriptor, bool) {
	var out []descriptor
	for whole := len(s); s != ""; {
		at := whole - len(s)
		if s[0] == '(' || s[0] == '[' {
			name, rest, ok := spelled(s[1:])
			closer := map[byte]string{'(': ")", '[': "]"}[s[0]]
			if !ok || !strings.HasPrefix(rest, closer) {
				return nil, false
			}
			kind := s[0]
			if kind == '(' {
				kind = ')' // a parameter, as '(' is a method
			}
			out, s = append(out, descriptor{name, kind, at}), rest[1:]
			continue
		}
		name, rest, ok := spelled(s)
		if !ok || rest == "" {
			return nil, false
		}
		switch rest[0] {
		case '/', '#', '.', ':', '!':
			out, s = append(out, descriptor{name, rest[0], at}), rest[1:]
		case '(':
			k := strings.Index(rest, ").")
			if k < 0 {
				return nil, false
			}
			out, s = append(out, descriptor{name, '(', at}), rest[k+2:]
		default:
			return nil, false
		}
	}
	return out, len(out) > 0
}

// spelled is the name s starts with and what follows it: letters, digits
// and the marks _ + - $, or any text between backticks, one of its own
// written twice.
func spelled(s string) (name, rest string, ok bool) {
	if strings.HasPrefix(s, "`") {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] != '`' {
				b.WriteByte(s[i])
				continue
			}
			if !strings.HasPrefix(s[i+1:], "`") {
				return b.String(), s[i+1:], true
			}
			b.WriteByte('`')
			i++
		}
		return "", "", false
	}
	i := 0
	for i < len(s) && (letter(s[i]) || strings.IndexByte("+-$", s[i]) >= 0) {
		i++
	}
	return s[:i], s[i:], i > 0
}

// letter reports whether c may stand in a name of the source.
func letter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c >= 0x80
}

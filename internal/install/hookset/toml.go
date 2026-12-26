package hookset

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// A reader of a TOML file's statements: enough to say where each starts and
// ends and what it names, whatever strings and arrays over several lines hold,
// and to refuse what is not TOML. It keeps no value.

// ErrTOML reports a file that does not read as TOML.
var ErrTOML = errors.New("hookset: not TOML this can edit")

// A stmt is one statement: a table's header, or a key and its value.
type stmt struct {
	path            []string // the table's name, or the table's and the key's
	head            bool
	list            bool // a header in double brackets
	start, end      int  // from the first byte of its line to past its line's break
	value, valueEnd int
}

// reader is a position in a file.
type reader struct {
	src []byte
	pos int
}

func (r *reader) fail(what string) error {
	return fmt.Errorf("%w: line %d: %s", ErrTOML, 1+bytes.Count(r.src[:min(r.pos, len(r.src))], []byte("\n")), what)
}

func (r *reader) more() bool { return r.pos < len(r.src) }

func (r *reader) sees(s string) bool { return r.more() && bytes.HasPrefix(r.src[r.pos:], []byte(s)) }

// pass moves over bytes while ok holds.
func (r *reader) pass(ok func(c byte) bool) {
	for r.more() && ok(r.src[r.pos]) {
		r.pos++
	}
}

func (r *reader) indent() { r.pass(func(c byte) bool { return c == ' ' || c == '\t' }) }

func (r *reader) comment() {
	if r.sees("#") {
		r.pass(func(c byte) bool { return c != '\n' })
	}
}

// gaps passes white space, line breaks and comments.
func (r *reader) gaps() {
	for r.more() && strings.IndexByte(" \t\r\n#", r.src[r.pos]) >= 0 {
		if r.comment(); r.more() {
			r.pos++
		}
	}
}

// finish passes what may follow a statement on its line, and the line's break.
func (r *reader) finish() error {
	r.indent()
	r.comment()
	if r.sees("\r\n") {
		r.pos++
	}
	if r.more() && r.src[r.pos] != '\n' {
		return r.fail("something follows the statement")
	}
	r.pos = min(r.pos+1, len(r.src))
	return nil
}

// text passes a string.
func (r *reader) text() error {
	quote := r.src[r.pos : r.pos+1]
	stop, lines := string(quote), false
	if triple := strings.Repeat(stop, 3); r.sees(triple) {
		stop, lines = triple, true
	}
	for r.pos += len(stop); r.more(); r.pos++ {
		switch {
		case quote[0] == '"' && r.src[r.pos] == '\\':
			r.pos++
		case r.sees(stop):
			r.pos += len(stop)
			for n := 0; lines && n < 2 && r.sees(string(quote)); n++ {
				r.pos++ // up to two quotes may stand before the closing three
			}
			return nil
		case !lines && r.src[r.pos] == '\n':
			return r.fail("a string is not closed")
		}
	}
	return r.fail("a string is not closed")
}

// stringValue is what a string on one line says, "" for any other value and
// for an escape Go does not read: neither is one an install writes.
func stringValue(raw []byte) string {
	if n := len(raw); n >= 2 && raw[0] == '\'' && raw[1] != '\'' {
		return string(raw[1 : n-1])
	}
	if len(raw) == 0 || raw[0] != '"' {
		return ""
	}
	s, err := strconv.Unquote(string(raw))
	if err != nil {
		return ""
	}
	return s
}

func inName(c byte) bool {
	return c == '-' || c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// name passes a name, dotted or not, and returns its parts.
func (r *reader) name() ([]string, error) {
	var parts []string
	for {
		r.indent()
		start := r.pos
		if r.sees(`"`) || r.sees("'") {
			if err := r.text(); err != nil {
				return nil, err
			}
			parts = append(parts, stringValue(r.src[start:r.pos]))
		} else {
			if r.pass(inName); r.pos == start {
				return nil, r.fail("a name is missing")
			}
			parts = append(parts, string(r.src[start:r.pos]))
		}
		r.indent()
		if !r.sees(".") {
			return parts, nil
		}
		r.pos++
	}
}

// assigned passes a name and the sign after it.
func (r *reader) assigned() ([]string, error) {
	parts, err := r.name()
	if err != nil {
		return nil, err
	}
	if !r.sees("=") {
		return nil, r.fail("= is missing")
	}
	r.pos++
	r.indent()
	return parts, nil
}

// any passes one value.
func (r *reader) any() error {
	switch {
	case r.sees(`"`), r.sees("'"):
		return r.text()
	case r.sees("["):
		return r.items("]", false)
	case r.sees("{"):
		return r.items("}", true)
	}
	start := r.pos
	r.pass(func(c byte) bool { return strings.IndexByte(",]}#\r\n", c) < 0 })
	if blank(r.src[start:r.pos]) {
		return r.fail("a value is missing")
	}
	return nil
}

// items passes an array, or an inline table, whose items are named.
func (r *reader) items(closing string, named bool) error {
	for r.pos++; ; {
		r.gaps()
		if r.sees(closing) {
			r.pos++
			return nil
		}
		if named {
			if _, err := r.assigned(); err != nil {
				return err
			}
		}
		if err := r.any(); err != nil {
			return err
		}
		r.gaps()
		if r.sees(",") {
			r.pos++
		} else if !r.sees(closing) {
			return r.fail(closing + " is missing")
		}
	}
}

// header passes a table's header.
func (r *reader) header() (path []string, list bool, err error) {
	closing := "]"
	if list = r.sees("[["); list {
		closing = "]]"
	}
	r.pos += len(closing)
	if path, err = r.name(); err != nil {
		return nil, list, err
	}
	if !r.sees(closing) {
		return nil, list, r.fail(closing + " is missing")
	}
	r.pos += len(closing)
	return path, list, nil
}

// statements reads the whole of data.
func statements(data []byte) ([]stmt, error) {
	r := &reader{src: data}
	var out []stmt
	var table []string
	for r.gaps(); r.more(); r.gaps() {
		s := stmt{start: bytes.LastIndexByte(data[:r.pos], '\n') + 1, head: r.sees("[")}
		var err error
		if s.head {
			s.path, s.list, err = r.header()
			table = s.path
		} else if s.path, err = r.assigned(); err == nil {
			s.path, s.value = slices.Concat(table, s.path), r.pos
			err = r.any()
			s.valueEnd = r.pos
		}
		if err == nil {
			err = r.finish()
		}
		if err != nil {
			return nil, err
		}
		s.end = r.pos
		out = append(out, s)
	}
	return out, nil
}

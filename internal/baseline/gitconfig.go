package baseline

import "strings"

// configValue is the last value of the variable name (section.subsection.key,
// the form `git config --get` takes, with section and key in lower case) in a
// git config text, read as git's own parser reads it (config.c): section and
// variable names fold case, a quoted subsection keeps it, and the dotted
// header form ([remote.origin]) is lowered whole, so it names the same
// variable; an unquoted ; or # starts a comment to the end of the line; a
// value's unquoted whitespace at either end goes, its double quotes go, and
// \", \\, \n, \t and \b are read; a \ at the end of a line joins the next.
// A variable with no = has the value "", as git --get prints it. false when
// the variable is absent, and when git would refuse the text (a bad header,
// a variable name that does not start with a letter, an unknown escape, a
// quote left open), since then git reads no value at all.
func configValue(text, name string) (string, bool) {
	val, _, found := configValueCut(text, name)
	return val, found
}

// configValueCut is configValue with whether an unquoted ; or # comment cut
// from that value's own line or lines held an @ (cutAt).
func configValueCut(text, name string) (val string, cutAt, found bool) {
	r := &configReader{s: strings.TrimPrefix(text, "\xef\xbb\xbf")}
	section := ""
	for {
		c := r.next()
		switch {
		case c == '\n' && r.eof:
			return val, cutAt, found
		case isConfigSpace(c):
		case c == '#' || c == ';':
			for r.next() != '\n' {
			}
		case c == '[':
			s, ok := r.header()
			if !ok {
				return "", false, false
			}
			section = s
		case isASCIILetter(c):
			key, v, ok := r.variable(c)
			if !ok {
				return "", false, false
			}
			if section+"."+key == name {
				val, cutAt, found = v, r.cutAt, true
			}
		default:
			return "", false, false
		}
	}
}

// configReader walks a config text a byte at a time, as git's get_next_char
// does: a CRLF reads as one \n, and the end of the text as a \n with eof set.
// cutAt is whether the comment cut from the last variable's value held an @.
type configReader struct {
	s     string
	i     int
	eof   bool
	cutAt bool
}

func (r *configReader) next() byte {
	if r.i >= len(r.s) {
		r.eof = true
		return '\n'
	}
	c := r.s[r.i]
	r.i++
	if c == '\r' && r.i < len(r.s) && r.s[r.i] == '\n' {
		r.i++
		c = '\n'
	}
	return c
}

// header is the section a [ header names, read up to its ]: the name in
// lower case, and for [name "sub"] a dot and sub as written, its \ escaping
// the byte after it. false for an empty name, a byte a name may not hold, a
// space before the ], or a line that ends first.
func (r *configReader) header() (string, bool) {
	var b strings.Builder
	for {
		c := r.next()
		switch {
		case r.eof:
			return "", false
		case c == ']':
			return b.String(), b.Len() > 0
		case isConfigSpace(c) && b.Len() > 0:
			return r.subsection(b.String(), c)
		case !isKeyChar(c) && c != '.':
			return "", false
		}
		b.WriteByte(asciiLower(c))
	}
}

func (r *configReader) subsection(section string, c byte) (string, bool) {
	for isConfigSpace(c) {
		if c == '\n' {
			return "", false
		}
		c = r.next()
	}
	if c != '"' {
		return "", false
	}
	b := []byte(section + ".")
	for {
		c := r.next()
		switch c {
		case '\n':
			return "", false
		case '"':
			return string(b), r.next() == ']'
		case '\\':
			if c = r.next(); c == '\n' {
				return "", false
			}
		}
		b = append(b, c)
	}
}

// variable is the name, in lower case, and the value of the variable whose
// name starts with first: "" for a name with no =, false for a name followed
// by anything but = or the end of the line, or a value git refuses.
func (r *configReader) variable(first byte) (key, val string, ok bool) {
	b := []byte{asciiLower(first)}
	r.cutAt = false
	c := r.next()
	for !r.eof && isKeyChar(c) {
		b = append(b, asciiLower(c))
		c = r.next()
	}
	for c == ' ' || c == '\t' {
		c = r.next()
	}
	switch c {
	case '\n':
		return string(b), "", true
	case '=':
		val, ok = r.value()
		return string(b), val, ok
	}
	return "", "", false
}

// value is the rest of the line after a variable's =, as git's parse_value
// reads it. trim, when not 0, is where the unquoted whitespace that ends the
// value so far starts.
func (r *configReader) value() (string, bool) {
	var b []byte
	quote, comment, trim := false, false, 0
	for {
		c := r.next()
		switch {
		case c == '\n':
			if quote {
				return "", false
			}
			if trim > 0 {
				b = b[:trim]
			}
			return string(b), true
		case comment:
			r.cutAt = r.cutAt || c == '@'
			continue
		case isConfigSpace(c) && !quote:
			if trim == 0 {
				trim = len(b)
			}
			if len(b) > 0 {
				b = append(b, c)
			}
			continue
		case !quote && (c == ';' || c == '#'):
			comment = true
			continue
		}
		trim = 0
		switch c {
		case '\\':
			switch c = r.next(); c {
			case '\n':
				continue
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'n':
				c = '\n'
			case '\\', '"':
			default:
				return "", false
			}
		case '"':
			quote = !quote
			continue
		}
		b = append(b, c)
	}
}

// isConfigSpace is C's isspace, which git's parser uses.
func isConfigSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// isKeyChar is a byte a section or variable name may hold.
func isKeyChar(c byte) bool {
	return isASCIILetter(c) || '0' <= c && c <= '9' || c == '-'
}

func asciiLower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

package treesit

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
)

// piece is a part of an address: text as the file spells it, or a field,
// its text then the last name of the value it holds, "" for a value that is
// no name.
type piece struct {
	field bool
	text  string
}

// pieces is the string at token i as its text and its fields.
func (r *reader) pieces(i int) []piece {
	s := r.t[i].text
	if !r.t[i].fields {
		return []piece{{text: s}}
	}
	l := &lexer{sp: r.sp, src: s}
	open := r.sp.field
	if open == "" {
		open = "{" // Python's, whose prefix and not its quote says it has fields
	}
	var out []piece
	from, j := 0, 0
	cut := func(end int, name string) {
		if j > from {
			out = append(out, piece{text: s[from:j]})
		}
		out = append(out, piece{field: true, text: name})
		from, j = end, end
	}
	for j < len(s) {
		switch {
		case s[j] == '\\':
			j += 2
		case open == "{" && (strings.HasPrefix(s[j:], "{{") || strings.HasPrefix(s[j:], "}}")):
			// A brace the text holds, written twice.
			out = append(out, piece{text: s[from : j+1]})
			j += 2
			from = j
		case strings.HasPrefix(s[j:], open):
			end := l.field(j+len(open), open)
			cut(end, lastName(strings.TrimSuffix(s[j+len(open):end], "}")))
		case r.sp.markup && s[j] == '$' && j+1 < len(s) && letter(s[j+1]):
			end := bareField(s, j+1)
			cut(end, lastName(s[j:end]))
		default:
			j++
		}
	}
	if j = min(j, len(s)); j > from {
		out = append(out, piece{text: s[from:j]})
	}
	return out
}

// bareField is the byte after a variable that stands in a string without
// braces, its name at j, with the one property or index it may have.
func bareField(s string, j int) int {
	name := func() {
		for j < len(s) && (letter(s[j]) || digit(s[j])) {
			j++
		}
	}
	name()
	switch {
	case strings.HasPrefix(s[j:], "->") && j+2 < len(s) && letter(s[j+2]):
		j += 2
		name()
	case strings.HasPrefix(s[j:], "["):
		if k := strings.IndexByte(s[j:], ']'); k > 0 {
			j += k + 1
		}
	}
	return j
}

// lastName is the last name of s where s is names alone, joined by the
// marks that reach into a value: AUTH_URL of process.env.AUTH_URL. It is ""
// for any other expression, whose text goes nowhere.
func lastName(s string) string {
	s = strings.TrimSpace(s)
	for {
		s = strings.TrimLeft(s, "$@")
		n := 0
		for n < len(s) && (letter(s[n]) || n > 0 && digit(s[n])) {
			n++
		}
		if n == 0 || n == len(s) {
			return s[:n]
		}
		mark := ""
		for _, m := range [4]string{"?.", "->", "::", "."} {
			if mark == "" && strings.HasPrefix(s[n:], m) {
				mark = m
			}
		}
		if mark == "" {
			return ""
		}
		s = s[n+len(mark):]
	}
}

// address is the path the argument arg spells and the base it is under, the
// host of a whole address or the name that stands before the path; ok is
// false for an argument that spells no text, and for a whole address whose
// host cannot be told from a password before it. A field of the path is
// shown in braces, by its name where a string holds it.
func (r *reader) address(arg [2]int) (path, base string, ok bool) {
	plus := "+"
	if r.sp.markup {
		plus = "."
	}
	var ps []piece
	for i := arg[0]; i < arg[1]; {
		end := r.find(i, arg[1], plus)
		if end < 0 {
			end = arg[1]
		}
		switch {
		case end == i+1 && r.isStr(i):
			ps = append(ps, r.pieces(i)...)
		case end > i:
			name := ""
			if len(ps) == 0 { // the base; a value past it is a field of no name
				name = lastName(r.src[r.t[i].at:r.t[end-1].end])
			}
			ps = append(ps, piece{field: true, text: name})
		}
		i = end + 1
	}
	var b strings.Builder
	for k, p := range ps {
		switch {
		case !p.field:
			ok = true
			b.WriteString(p.text)
		case k == 0:
			base = p.text
		default:
			b.WriteString("{" + p.text + "}")
		}
	}
	path = b.String()
	if _, rest, whole := strings.Cut(path, "://"); whole && len(ps) > 0 && !ps[0].field {
		// A slash in a password, written as it is, ends the host too.
		if pylite.Parted(rest) {
			return "", "", false
		}
		// A host ends at the path, the query or the fragment, whichever is
		// first: a query written with no path before it (?api_key=...) is no
		// part of the host, and is kept in no base.
		host := rest
		if k := strings.IndexAny(rest, "/?#"); k >= 0 {
			host = rest[:k]
			// A ? or a # with an @ after it and no slash between is a byte of
			// a password, written as it is (user:pa#ss@host/x): what stands
			// before it is the user's name and a part of the password, no
			// host, and the address is read as none.
			if after, _, _ := strings.Cut(rest[k:], "/"); rest[k] != '/' && strings.Contains(after, "@") {
				return "", "", false
			}
		}
		path = "/" + strings.TrimPrefix(rest[len(host):], "/")
		// What may stand before a host is a user's name and password.
		base = strings.Trim(host[strings.LastIndexByte(host, '@')+1:], "{}")
	}
	return path, base, ok
}

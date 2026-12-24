package treesit

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// maxNestDepth is how deep one construct may hold others of its kind before
// the file is refused. The readers and the lexer call themselves once a level
// and spell out a scope at each: without a cap, a file of nothing but opening
// braces (maxSourceBytes allows a megabyte of them) holds a hundred thousand
// frames and gigabytes of names. Code people write stays far under it.
const maxNestDepth = 128

// nesting is how deep a walk is, and the line it first went past
// maxNestDepth at, 0 for none.
type nesting struct{ depth, deep int }

// refused is the refusal of a file that nests past the cap, nil for one that
// does not: a walk cut at the cap has read the file by halves.
func (n nesting) refused() error {
	if n.deep == 0 {
		return nil
	}
	return ParseError{Line: n.deep, Why: fmt.Sprintf("the code nests past %d levels at this line", maxNestDepth)}
}

// enter goes one level down, false where that is past the cap; line is where
// the walk is. After a true, unnest goes back up.
func (n *nesting) enter(line int) bool {
	if n.depth >= maxNestDepth {
		if n.deep == 0 {
			n.deep = max(line, 1)
		}
		return false
	}
	n.depth++
	return true
}

func (n *nesting) unnest() { n.depth-- }

// reader is a file as its language's reader walks it: the tokens, paired
// brackets checked, and what has been read so far.
type reader struct {
	sp      *spec
	src     string
	t       []token
	f       *File
	at      map[string]int // a declaration, by its kind and qualified name
	counted bool
	nesting

	named   map[int]bool // the tokens that name declarations, nil where no call is read
	within  string       // the module written in this file whose items are being read
	spelled int          // the bytes of the paths of the imports kept (imports)
}

// nest is enter at token i, or at the last one where i is past it.
func (r *reader) nest(i int) bool {
	line := 0
	if n := len(r.t); n > 0 {
		line = r.t[min(i, n-1)].line
	}
	return r.enter(line)
}

// Scan reads the file rel holds, by the language its suffix names. Its
// error is a ParseError where the brackets or blocks of the file do not
// pair or nest past maxNestDepth, and the file then has no declaration: read
// by halves it would show ones its own compiler does not.
func Scan(rel string, content []byte) (File, error) { return scanFile(rel, content, false) }

// scanFile is Scan, and with calls it reads too the calls of the file and
// the names it shares with other modules, where its language has a reader
// of them (spec.calls).
func scanFile(rel string, content []byte, calls bool) (File, error) {
	sp := specFor(rel)
	if sp == nil {
		return File{}, ParseError{Why: "a file of no language read here"}
	}
	src := string(content)
	// Of the one language whose files may hold markup, a suffix ending in
	// "ts" says a file holds none, and "ts" or "tsx" that it is typed.
	t, imports, err := lex(sp, src, !strings.HasSuffix(rel, "ts"))
	f := File{Lang: sp.lang, Imports: imports}
	if err == nil {
		err = pairs(t)
	}
	if err != nil {
		return File{Lang: sp.lang}, err
	}
	r := &reader{sp: sp, src: src, t: t, f: &f, at: map[string]int{},
		counted: sp.counted || strings.HasSuffix(strings.TrimSuffix(rel, "x"), "ts")}
	if calls && sp.calls != nil {
		r.named = map[int]bool{}
	}
	if err := cmp.Or(sp.read(r), r.refused()); err != nil {
		return File{Lang: sp.lang}, err
	}
	r.contracts()
	if r.named != nil {
		sp.calls(r)
	}
	return f, nil
}

// is reports whether token i is the name or the operator text.
func (r *reader) is(i int, text string) bool {
	return i >= 0 && i < len(r.t) && r.t[i].kind <= word && r.t[i].text == text
}

// in reports whether token i is one of the names or operators texts.
func (r *reader) in(i int, texts ...string) bool {
	return i >= 0 && i < len(r.t) && r.t[i].kind <= word && slices.Contains(texts, r.t[i].text)
}

func (r *reader) isWord(i int) bool { return i >= 0 && i < len(r.t) && r.t[i].kind == word }

func (r *reader) isStr(i int) bool { return i >= 0 && i < len(r.t) && r.t[i].kind == str }

// text is token i's text where it is a name or an operator, "" for a value
// and past the ends.
func (r *reader) text(i int) string {
	if i < 0 || i >= len(r.t) || r.t[i].kind > word {
		return ""
	}
	return r.t[i].text
}

// past is the token after token i, or after the bracket that closes the one
// i opens.
func (r *reader) past(i int) int {
	if i < len(r.t) && r.t[i].pair > i {
		return r.t[i].pair + 1
	}
	return i + 1
}

// angle is the token after the bracket that closes the angle bracket at i,
// and i where none opens there or none closes it before the statement or
// the bracket around it ends: the token then compares.
func (r *reader) angle(i int) int {
	if !r.is(i, "<") {
		return i
	}
	depth := 0
	for j := i; j < len(r.t); j = r.past(j) {
		switch r.text(j) {
		case "<":
			depth++
		case ">":
			depth--
			if depth == 0 {
				return j + 1
			}
		case ";", ")", "]", "}":
			return i
		case "&&", "||":
			if !r.sp.directives {
				return i
			}
		}
	}
	return i
}

// after is the token after the longest run from i of names in texts.
func (r *reader) after(i int, texts ...string) int {
	for r.in(i, texts...) {
		i++
	}
	return i
}

// find is the first token from i to end that is one of texts, brackets and
// what they hold passed whole, or -1.
func (r *reader) find(i, end int, texts ...string) int {
	for ; i < end; i = r.past(i) {
		if r.in(i, texts...) {
			return i
		}
	}
	return -1
}

// body is the brace that opens a declaration's body, from i to end, type
// arguments passed; -1 where the statement ends first.
func (r *reader) body(i, end int) int {
	for i < end {
		if r.is(i, "{") {
			return i
		}
		if r.is(i, ";") {
			return -1
		}
		if j := r.angle(i); j > i {
			i = j
			continue
		}
		i = r.past(i)
	}
	return -1
}

// through is the token after the next semicolon from i to end, or end.
func (r *reader) through(i, end int) int {
	if k := r.find(i, end, ";"); k >= 0 {
		return k + 1
	}
	return end
}

// parts is what the bracket at open holds, split at its commas, each part
// the tokens from its first to before its second; typed passes the commas
// of type arguments. An empty part is none.
func (r *reader) parts(open int, typed bool) [][2]int {
	var out [][2]int
	end := r.t[open].pair
	from := open + 1
	for i := from; i <= end; {
		if i == end || r.is(i, ",") {
			if i > from {
				out = append(out, [2]int{from, i})
			}
			i++
			from = i
			continue
		}
		if j := r.angle(i); typed && j > i {
			i = j
			continue
		}
		i = r.past(i)
	}
	return out
}

// param is one parameter: the name as a signature shows it, whether a call
// may leave it out, whether it takes every argument left, whether it is in
// the signature and counts for no argument, and whether it is none at all.
type param struct {
	name                      string
	opt, rest, uncounted, out bool
}

// params is a declaration's parameters: the names, and the arguments a call
// may pass, max -1 for any number. has is false for a declaration that
// takes none by its nature.
type params struct {
	sig      string
	min, max int
	has      bool
}

// params reads the list the bracket at open holds, one parameter by one.
func (r *reader) params(open int, typed bool, one func(lo, hi int) param) params {
	var ps []param
	for _, p := range r.parts(open, typed) {
		ps = append(ps, one(p[0], p[1]))
	}
	return listed(ps)
}

// listed is the parameters ps as one list.
func listed(ps []param) params {
	out := params{has: true}
	var names []string
	for _, p := range ps {
		if p.out {
			continue
		}
		name := p.name
		if p.opt {
			name += "?"
		}
		names = append(names, name)
		switch {
		case p.uncounted:
		case p.rest:
			out.max = -1
		default:
			if out.max >= 0 {
				out.max++
			}
			if !p.opt {
				out.min++
			}
		}
	}
	out.sig = "(" + strings.Join(names, ", ") + ")"
	return out
}

// place of a declaration in its file: the byte it starts at, its
// annotations and modifiers included, and the tokens that name and end it.
type extent struct{ from, name, last int }

// add writes a declaration, or widens the one of its kind and name already
// read: an overload adds the arguments it takes, and the one with a body
// states the lines and the names. body is whether this one has it.
func (r *reader) add(kind, scope, name string, x extent, p params, body bool) {
	x.last = min(x.last, len(r.t)-1)
	d := Decl{Kind: kind, Name: name, Qual: scope + name, Line: r.t[x.name].line, End: r.endLine(x.last),
		From: x.from, To: r.t[x.last].end, Sig: p.sig, body: body}
	if p.has && r.counted {
		d.Counted, d.Min, d.Max = true, p.min, p.max
	}
	if r.named != nil {
		r.named[x.name] = true
		r.f.spans = append(r.f.spans, d)
	}
	key := kind + " " + d.Qual
	k, seen := r.at[key]
	if !seen {
		r.at[key] = len(r.f.Decls)
		r.f.Decls = append(r.f.Decls, d)
		return
	}
	was := &r.f.Decls[k]
	if was.Counted && d.Counted {
		lo, hi := min(was.Min, d.Min), max(was.Max, d.Max)
		if was.Max < 0 || d.Max < 0 {
			hi = -1
		}
		was.Min, was.Max, d.Min, d.Max = lo, hi, lo, hi
	}
	if body && !was.body {
		*was = d
	}
}

// endLine is the line token i ends on.
func (r *reader) endLine(i int) int {
	return r.t[i].line + strings.Count(r.src[r.t[i].at:r.t[i].end], "\n")
}

// plain reports whether s may stand in an id: a name of letters, digits and
// the marks a language's names hold, never a colon or white space.
func plain(s string) bool {
	return s != "" && !strings.ContainsAny(s, ": \t\r\n\x00/\\")
}

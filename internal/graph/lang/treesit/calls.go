package treesit

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-ai/rashomon/internal/graph"
)

// confCall is the confidence of a call read by its name: the name is bound
// by the file's own text and no compiler confirms it, so it is under
// graph.CertainConf.
const confCall = 0.7

// maxHops is how many modules a name is followed through, from the one that
// uses it to the one that declares it: two that export each other's names
// never end.
const maxHops = 16

// Call is one call a file makes of a name: the name, what it is called on
// ("" for a bare name, this or self, a name, or a path), its byte and its
// line, and the arguments passed, -1 where one is spread over many.
type Call struct {
	Name, Recv     string
	At, Line, Argc int
}

// binding is a name a file takes from another module, or gives to others:
// the name here, the name there ("" for the whole module), the module as the
// file spells it ("" for this one), and the module written in this file that
// it is bound in, "" for the file's own.
type binding struct{ local, name, spec, scope string }

// caller reads a file's calls in two passes over its tokens, neither of
// which calls itself: the first finds the names a function binds, the second
// the calls. skip is, by token, the one after the type arguments or the
// closure's parameters that open there, 0 for a token that opens none.
type caller struct {
	*reader
	skip   []int
	levels []level // the brackets open, the file first
	locals []local
	until  map[string]int // where the last local of a name ends
	next   int            // the first of locals not in until
}

// local is a name bound inside a function: from the token at to before the
// token until it is no name of the module.
type local struct {
	name      string
	at, until int
}

// extentOf is the tokens a scope runs over; the module's own has no end.
type extentOf struct{ from, to int }

// level is one bracket open in the first pass. block is the scope a
// declaration here binds its name in. names is whether the words here are
// names being bound, in the scope to, and brace whether by the keys of a
// pattern; a scope with no end yet is held by the level owner. pending is
// the locals that end with the expression being read, and body those that
// end with the block that follows.
type level struct {
	block, to     extentOf
	names, brace  bool
	owner         int
	declares      bool // a statement here is declaring names
	params        int  // the parenthesis of the parameters to come
	lets          []string
	pending, body []int
}

// newCaller is r with the type arguments of its tokens paired, in one pass:
// what reader.angle finds from one token, for all of them.
func newCaller(r *reader) *caller {
	c := &caller{reader: r, skip: make([]int, len(r.t)), until: map[string]int{}}
	open := []int{-1} // the angle brackets open, a mark before those of each bracket
	for i := range r.t {
		switch r.text(i) {
		case "<":
			open = append(open, i)
		case ">":
			if n := len(open) - 1; open[n] >= 0 {
				c.skip[open[n]] = i + 1
				open = open[:n]
			}
		case "(", "[", "{":
			open = append(open, -1)
		case ")", "]", "}":
			open = toMark(open)
			open = open[:len(open)-1]
		case ";", "&&", "||":
			open = toMark(open)
		}
	}
	return c
}

// toMark is open cut back to its last mark.
func toMark(open []int) []int {
	for open[len(open)-1] >= 0 {
		open = open[:len(open)-1]
	}
	return open
}

// top is the innermost level.
func (c *caller) top() *level { return &c.levels[len(c.levels)-1] }

// bind adds a local. One whose end is not known yet is the level owner's to
// end.
func (c *caller) bind(name string, to extentOf, owner int) {
	c.locals = append(c.locals, local{name, to.from, to.to})
	if to.to == 0 {
		c.levels[owner].pending = append(c.levels[owner].pending, len(c.locals)-1)
	}
}

// declare binds name in the block around the level l, unless that is the
// module itself, whose names are its declarations.
func (c *caller) declare(l *level, name string) {
	if l.block.to > 0 {
		c.bind(name, l.block, 0)
	}
}

// settle ends at token i each local of which.
func (c *caller) settle(which *[]int, i int) {
	for _, k := range *which {
		c.locals[k].until = i
	}
	*which = (*which)[:0]
}

// sortLocals ends what the first pass left open and puts the locals in the
// order the second meets them.
func (c *caller) sortLocals() {
	for k := range c.locals {
		if c.locals[k].until == 0 {
			c.locals[k].until = len(c.t)
		}
	}
	slices.SortStableFunc(c.locals, func(a, b local) int { return a.at - b.at })
}

// reach takes in the locals bound by token i. Scopes nest, so of two of one
// name the later end is the one that counts.
func (c *caller) reach(i int) {
	for ; c.next < len(c.locals) && c.locals[c.next].at <= i; c.next++ {
		l := c.locals[c.next]
		c.until[l.name] = max(c.until[l.name], l.until)
	}
}

// arguments is how many arguments the parenthesis at open holds, -1 where
// one is spread. It reads what the parenthesis itself holds and passes what
// a bracket in it does, so a file is read once however its calls nest.
func (c *caller) arguments(open int) int {
	n, from, end := 0, open+1, c.t[open].pair
	for i := from; ; {
		if i >= end || c.is(i, ",") {
			if i > from {
				if c.is(from, "...") {
					return -1
				}
				n++
			}
			if i >= end {
				return n
			}
			i++
			from = i
			continue
		}
		// a < b, c > d is two arguments, for no value follows a type's, but
		// for the method a.<b, c>d calls.
		if k := c.skip[i]; k > i && k <= end && (c.t[k].kind == punct || c.is(k, "as") || c.is(i, "|") || c.is(i-1, ".")) {
			i = k
			continue
		}
		i = c.past(i)
	}
}

// sym is a declaration a call may be of.
type sym struct {
	id         graph.ID
	kind, stem string
	qual       string
}

// module is what the files at one path say of names: those they take from
// other modules, by the scope and the name here, those they give under
// another name or from another module, and the modules they give, or take,
// every name of. types is the types at the top of one that states a package.
// wide and globs are the stars a call is looked for through, which every call
// no other rule finds asks: the first maxStars of them, a file taken whole
// (includedCpp) none of them, and all of them by the scope they are bound in.
type module struct {
	at             place
	binds, exports map[string]binding
	stars, wide    []binding
	globs          map[string][]binding
	types          []string
	hasSubmod      bool
}

// maxStars is how many packages or namespaces a file may take every name of
// and have each looked in for a call. Past it a call finds none: a file of
// nothing but such imports and calls would look in each for each. No file
// people write nears it.
const maxStars = 64

// star adds b, which takes in every name of its module.
func (m *module) star(b binding) {
	m.stars = append(m.stars, b)
	if b.name != includedCpp && len(m.wide) < maxStars {
		m.wide = append(m.wide, b)
	}
	m.globs[b.scope] = append(m.globs[b.scope], b)
}

// symIndex is every declaration of the files read that a call may be of,
// and every module's names. byPkg is the modules of each package a file
// states, and tops the modules that declare a type at the top of one, by the
// package and the type, filled for a package when it is first asked of.
type symIndex struct {
	r       Resolver
	sp      *spec
	syms    map[string]sym // by the module's path and the qualified name
	modules map[string]*module
	byPkg   map[string][]*module
	tops    map[string]map[string][]*module
}

// index is the symIndex of files.
func (r Resolver) index(sp *spec, files []scanned) *symIndex {
	x := &symIndex{r: r, sp: sp, syms: map[string]sym{}, modules: map[string]*module{},
		byPkg: map[string][]*module{}, tops: map[string]map[string][]*module{}}
	for _, s := range files {
		m := x.modules[s.at.stem]
		if m == nil {
			m = &module{at: s.at, binds: map[string]binding{}, exports: map[string]binding{}, globs: map[string][]binding{}}
			x.modules[s.at.stem] = m
			if s.at.pkg != "" {
				x.byPkg[s.at.pkg] = append(x.byPkg[s.at.pkg], m)
			}
		}
		for _, d := range s.all {
			key := s.at.stem + "\x00" + d.Qual
			if _, ok := x.syms[key]; !ok && slices.Contains([]string{"func", "class", "method"}, d.Kind) {
				x.syms[key] = sym{r.symbol(sp, s.at, d), d.Kind, s.at.stem, d.Qual}
			}
			if s.at.pkg != "" && d.Qual == d.Name && (d.Kind == "class" || d.Kind == "type") {
				m.types = append(m.types, d.Name)
			}
		}
		for _, b := range s.f.binds {
			if b.local == "*" {
				m.star(b)
			} else {
				m.binds[within(b.scope, b.local)] = b
			}
		}
		for _, b := range s.f.exports {
			if b.local == "*" {
				m.star(b)
			} else {
				m.exports[b.local] = b
			}
		}
	}
	if len(x.modules) > 1 {
		for _, m := range x.modules {
			dir := m.at.stem
			switch path.Base(dir) {
			case "mod", "lib", "main":
				dir = path.Dir(dir)
			}
			prefix := dir + "/"
			for stem := range x.modules {
				if stem != m.at.stem && (dir == "." || strings.HasPrefix(stem, prefix)) {
					m.hasSubmod = true
					break
				}
			}
		}
	}
	return x
}

// sym is the declaration qual of the module at stem, where it is of one of
// kinds.
func (x *symIndex) sym(stem, qual string, kinds ...string) (sym, bool) {
	s, ok := x.syms[stem+"\x00"+qual]
	return s, ok && slices.Contains(kinds, s.kind)
}

// within is name inside the scope, "" for a file's own.
func within(scope, name string) string {
	if scope == "" {
		return name
	}
	return scope + "." + name
}

// outer is the scope a qualified name lies in, "" for a file's own.
func outer(qual string) string { return qual[:max(strings.LastIndexByte(qual, '.'), 0)] }

// around is the declarations that hold a place of a file, for places given
// in order: each is opened once and closed once, so a file is swept in the
// time its declarations take to sort.
type around struct {
	decls []Decl
	next  int
	open  []Decl
}

func newAround(decls []Decl) *around {
	a := &around{decls: slices.Clone(decls)}
	slices.SortStableFunc(a.decls, func(a, b Decl) int {
		if a.From != b.From {
			return a.From - b.From
		}
		return b.To - a.To
	})
	return a
}

// to moves to the byte at.
func (a *around) to(at int) {
	for ; a.next < len(a.decls) && a.decls[a.next].From <= at; a.next++ {
		a.close(a.decls[a.next].From)
		a.open = append(a.open, a.decls[a.next])
	}
	a.close(at)
}

// close drops each declaration that ends by the byte at.
func (a *around) close(at int) {
	for n := len(a.open); n > 0 && a.open[n-1].To <= at; n-- {
		a.open = a.open[:n-1]
	}
}

// inner is the innermost declaration here that is of one of kinds.
func (a *around) inner(kinds ...string) (Decl, bool) {
	for k := len(a.open) - 1; k >= 0; k-- {
		if slices.Contains(kinds, a.open[k].Kind) {
			return a.open[k], true
		}
	}
	return Decl{}, false
}

// calls writes the calls of a file whose callee its names lead to, each from
// the function or the method around it, or from the file, once for a caller
// and a callee, at the line of the first. A function that calls itself says
// nothing of who uses it.
func (w *writer) calls(s scanned, x *symIndex) {
	at := newAround(s.f.spans)
	seen := map[[2]graph.ID]bool{}
	for _, c := range s.f.calls {
		at.to(c.At)
		src := graph.FileID(s.rel)
		if d, ok := at.inner("func", "method"); ok {
			src = w.r.symbol(w.sp, s.at, d)
		}
		to, ok := w.sp.callee(x, x.modules[s.at.stem], at, &c)
		if !ok || to.id == src || seen[[2]graph.ID{src, to.id}] {
			continue
		}
		seen[[2]graph.ID{src, to.id}] = true
		attrs := map[string]string{"line": strconv.Itoa(c.Line)}
		if c.Argc >= 0 {
			attrs["argc"] = strconv.Itoa(c.Argc)
		}
		w.edge(src, graph.Calls, to.id, confCall, attrs)
	}
}

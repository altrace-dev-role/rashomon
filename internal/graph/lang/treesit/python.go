package treesit

import "strings"

// block is one open def or class of a Python file: the column its keyword
// stands at, the names in it, and the declaration its end is written to.
type block struct {
	col     int
	class   bool
	scope   string // of what is declared in it
	decl    int    // -1 for a def inside a def, which is none
	started int
}

// readPython reads a Python file a logical line at a time: a def or a class
// ends before the first line that stands no deeper than it.
func readPython(r *reader) error {
	var open []block
	last := -1 // the token that ends the line before
	closeTo := func(col int) {
		for len(open) > 0 && open[len(open)-1].col >= col {
			if b := open[len(open)-1]; b.decl >= 0 {
				d := &r.f.Decls[b.decl]
				if d.From == b.started {
					d.End, d.To = r.endLine(last), r.t[last].end
				}
			}
			open = open[:len(open)-1]
		}
	}
	from := -1 // the first decorator of what comes next
	for i := 0; i < len(r.t); {
		end := i + 1
		if r.t[i].pair > i {
			end = r.t[i].pair + 1
		}
		for end < len(r.t) && !r.t[end].first {
			end = r.past(end)
		}
		closeTo(r.t[i].col)
		at := i
		if r.is(i, "async") {
			at++
		}
		switch {
		case r.is(i, "@"):
			if from < 0 {
				from = i
			}
		case r.in(at, "def", "class") && r.isWord(at+1):
			if from < 0 {
				from = i
			}
			open = append(open, r.definePython(from, at, end, open, r.t[i].col))
			from = -1
		default:
			from = -1
			r.linePython(i, end, open)
		}
		last = end - 1
		i = end
	}
	if last >= 0 {
		closeTo(0)
	}
	return nil
}

// definePython reads the def or class whose keyword is at token at, on the
// logical line that ends before end.
func (r *reader) definePython(from, at, end int, open []block, col int) block {
	scope, inClass, inDef := "", false, false
	for _, b := range open {
		scope, inClass, inDef = b.scope, b.class, inDef || !b.class
	}
	b := block{col: col, class: r.is(at, "class"), decl: -1, started: r.t[from].at}
	if inDef {
		b.class = false // nothing in a def is declared
		return b
	}
	name := r.text(at + 1)
	b.scope = scope + name + "."
	kind, p := "class", params{}
	if !b.class {
		kind = "func"
		if inClass {
			kind = "method"
		}
		if r.is(at+2, "(") {
			p = r.paramsPython(at+2, inClass && r.find(from, at, "staticmethod") < 0)
		}
	}
	r.add(kind, scope, name, extent{r.t[from].at, at + 1, end - 1}, p, true)
	b.decl = r.at[kind+" "+scope+name]
	return b
}

// paramsPython reads a def's parameters: the first of a method is the
// object it is called on, and no argument. A parameter after a bare star is
// passed by its name and is an argument all the same.
func (r *reader) paramsPython(open int, method bool) params {
	first := method
	return r.params(open, false, func(lo, hi int) param {
		if first {
			first = false
			return param{out: true}
		}
		switch r.text(lo) {
		case "/":
			return param{out: true}
		case "*", "**":
			if lo+1 >= hi {
				return param{out: true}
			}
			return param{name: r.text(lo) + r.text(lo+1), rest: true}
		}
		return param{name: r.text(lo), opt: r.find(lo, hi, "=") >= 0}
	})
}

// linePython reads a logical line that defines nothing: an import at any
// depth, or a constant of a module or of a class.
func (r *reader) linePython(i, end int, open []block) {
	switch {
	case r.is(i, "import"):
		for _, p := range r.commas(i+1, end) {
			if s := r.dotted(p[0], p[1]); s != "" {
				r.f.Imports = append(r.f.Imports, Import{Spec: s, Line: r.t[i].line})
			}
		}
		return
	case r.is(i, "from"):
		k := r.find(i+1, end, "import")
		if k < 0 {
			return
		}
		im := Import{Spec: r.dotted(i+1, k), Line: r.t[i].line}
		names := r.commas(k+1, end)
		if r.is(k+1, "(") {
			names = r.parts(k+1, false)
		}
		for _, p := range names {
			if n := r.text(p[0]); n != "" {
				im.Names = append(im.Names, n)
			}
		}
		if im.Spec != "" {
			r.f.Imports = append(r.f.Imports, im)
		}
		return
	}
	scope := ""
	for _, b := range open {
		if !b.class {
			return
		}
		scope = b.scope
	}
	name := r.text(i)
	if r.isWord(i) && name == strings.ToUpper(name) && name != strings.ToLower(name) &&
		(r.is(i+1, "=") || r.is(i+1, ":") && r.find(i+2, end, "=") >= 0) {
		r.add("const", scope, name, extent{r.t[i].at, i, end - 1}, params{}, true)
	}
}

// commas is the tokens from i to end, split at the commas outside every
// bracket.
func (r *reader) commas(i, end int) [][2]int {
	var out [][2]int
	for from := i; from < end; {
		k := r.find(from, end, ",")
		if k < 0 {
			k = end
		}
		if k > from {
			out = append(out, [2]int{from, k})
		}
		from = k + 1
	}
	return out
}

// dotted is the module's name that starts at i: its names and dots, up to
// end or the first name that no dot joins.
func (r *reader) dotted(i, end int) string {
	var b strings.Builder
	for k := i; k < end; k++ {
		if !r.in(k, ".", "...") && (!r.isWord(k) || k > i && r.isWord(k-1)) {
			break
		}
		b.WriteString(r.text(k))
	}
	return b.String()
}

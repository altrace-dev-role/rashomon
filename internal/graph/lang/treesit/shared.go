package treesit

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// What a reader that knows more of a file than its text (package scip)
// takes from this one: the ids, so that both name a symbol alike and an
// overlay of one replaces what the other wrote, and where a file calls.

// Symbol is the id of the declaration d of the file rel, false for a file
// of another language or in no unit.
func (r Resolver) Symbol(rel string, d Decl) (graph.ID, bool) {
	sp, at, ok := r.placed(rel)
	if !ok {
		return "", false
	}
	return r.symbol(sp, at, d), true
}

// Module is the id an import of the file rel ends at, false as Symbol is.
func (r Resolver) Module(rel string) (graph.ID, bool) {
	sp, at, ok := r.placed(rel)
	if !ok {
		return "", false
	}
	return r.module(sp, at.unit, at.stem), true
}

// placed is where the file rel stands, false as Symbol is.
func (r Resolver) placed(rel string) (*spec, place, bool) {
	sp := specOf(r.Of)
	if sp == nil || sp.suffix(rel) == "" {
		return nil, place{}, false
	}
	u, ok := unitOf(r.Units, rel)
	return sp, place{stem: strings.TrimSuffix(rel, sp.suffix(rel)), unit: u, units: r.Units}, ok
}

// Around is the smallest of decls that holds a byte of their file, the first
// of two as small, for bytes asked in any order: one sweep of the bytes where
// a declaration starts or ends finds the one around each, and a byte asked is
// looked for among those.
func Around(decls []Decl) func(at int) (Decl, bool) {
	spans, edges := make([]span, len(decls)), make([]int, 0, 2*len(decls))
	for k, d := range decls {
		spans[k] = span{d.From, d.To, d.To - d.From, k}
		edges = append(edges, d.From, d.To)
	}
	slices.Sort(edges)
	edges = slices.Compact(edges)
	s, inside := newSweep(spans), make([]int, len(edges))
	for k, e := range edges {
		inside[k] = s.at(e)
	}
	return func(at int) (Decl, bool) {
		k, found := slices.BinarySearch(edges, at)
		if !found {
			k--
		}
		if k < 0 || inside[k] < 0 {
			return Decl{}, false
		}
		return decls[inside[k]], true
	}
}

// Calls is each name the file calls, by the byte it starts at, with the
// number of arguments passed: -1 where one of them is spread over many. A
// name with parentheses after it that calls nothing, a declaration's or a
// keyword, is among them. It is nil for a file Scan refuses.
func Calls(rel string, content []byte) map[int]int {
	sp := specFor(rel)
	if sp == nil {
		return nil
	}
	src := string(content)
	t, _, err := lex(sp, src, !strings.HasSuffix(rel, "ts"))
	if err != nil || pairs(t) != nil {
		return nil
	}
	r := &reader{sp: sp, src: src, t: t}
	out := map[int]int{}
	for i := range t {
		if t[i].kind != word {
			continue
		}
		k := i + 1
		if r.is(k, "?.") || r.is(k, "::") && r.is(k+1, "<") { // Rust's type arguments, helper::<u8>(x)
			k++
		}
		if k = r.angle(k); r.is(k, "(") {
			out[t[i].at] = r.passed(k)
		} else if r.is(i-1, "new") {
			out[t[i].at] = 0 // made with no parentheses
		}
	}
	return out
}

// passed is how many arguments the parenthesis at open holds, -1 where one
// is spread.
func (r *reader) passed(open int) int {
	args := r.parts(open, true)
	for _, a := range args {
		if r.is(a[0], "...") {
			return -1
		}
	}
	return len(args)
}

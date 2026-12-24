package pylite

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// TestRT63_C1_AnImportContinuedInADefBodyIsJoinedOnce: in a def's body an
// import that a backslash carries over lines is one statement, read where it
// starts, and the lines after its first are read for their calls and no more.
// Before, each of those lines was read as a statement of its own, and one that
// starts with import was joined again to every line after it: a body of n
// such lines kept the square of n binds over the square of n bytes, 2.7 GB
// for a file of 57 KB. Here n lines keep the 2n+1 names they spell, once
// each. The rows pin what a continued import still gives: the names it
// binds, at its first line, and a call on a line it goes on to. Break: drop
// the end readBinds returns in statement, and the first row keeps some
// ninety thousand binds.
func TestRT63_C1_AnImportContinuedInADefBodyIsJoinedOnce(t *testing.T) {
	const n = 300
	f, err := scan(blank("def f():\n" + strings.Repeat("    import a, \\\n", n) + "    b\n    g()\n"))
	if err != nil || len(f.defs) != 1 {
		t.Fatalf("scan: %d defs, %v; want the one def", len(f.defs), err)
	}
	if got, want := len(f.binds), 2*n+1; got != want {
		t.Errorf("%d lines of one continued import keep %d binds; want the %d names they spell, each once", n, got, want)
	}
	if f.defs[0].end != n+3 || len(f.calls) != 1 || f.calls[0].name != "g" || f.calls[0].line != n+3 {
		t.Errorf("the def ends at line %d with calls %+v; want line %d and the one call of g on it", f.defs[0].end, f.calls, n+3)
	}

	for _, c := range []struct {
		name, src string
		calls     []string
		bound     string
	}{
		{"a call on the line a backslash joins", "def f():\n    import a \\\n    ; g()\n    h()\n", []string{"g", "h"}, "a"},
		{"a from-import split before its keyword", "def f():\n    from m \\\n        import x\n    x()\n", []string{"x"}, "x"},
		{"an import on one line", "def f():\n    import a; g()\n    h()\n", []string{"g", "h"}, "a"},
	} {
		f, err := scan(blank(c.src))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		var calls []string
		for _, call := range f.calls {
			calls = append(calls, call.name)
		}
		if !slices.Equal(calls, c.calls) {
			t.Errorf("%s: calls %q; want %q", c.name, calls, c.calls)
		}
		if !slices.ContainsFunc(f.binds, func(b bind) bool { return b.name == c.bound && b.line == 2 && b.scope == "f" }) {
			t.Errorf("%s: %s is not bound at line 2 of f: %+v", c.name, c.bound, f.binds)
		}
	}
}

// TestRT63_H3_ALoneQuoteHidesNoBracket: a quote that opens a string its line
// does not close ends there, as blank reads it, and every bracket after it
// is the code's. Before, balanced read the string on to the next quote of its
// kind, the end of the file where there was none, and counted no bracket on
// the way: brackets nested past maxBrackets, and ones that do not pair, were
// passed to the scan, which reads them all. Each is refused now at its own
// line, the overlay's read with it. Pinned: a bracket inside a string that
// closes, on its line or after an escaped line end, or inside three quotes,
// is none of the code's and refuses nothing. Break: follow the quote in
// balanced again, and the first four rows are read.
func TestRT63_H3_ALoneQuoteHidesNoBracket(t *testing.T) {
	deep := strings.Repeat("(", maxBrackets+1) + strings.Repeat(")", maxBrackets+1)
	const (
		tooDeep = "brackets nest deeper than Python reads"
		open    = "a bracket opened at this line is not closed"
		shut    = "a bracket closed at this line was not opened"
	)
	r := Resolver{Units: []Unit{{Path: "u"}}, Modules: map[string]string{}}
	for _, c := range []struct {
		name, src, why string
	}{
		{"nested past the cap after a lone quote", "x = '\ny = " + deep + "\n", tooDeep},
		{"nested past the cap after a lone double quote", "x = \"\ny = " + deep + "\n", tooDeep},
		{"never closed after a lone quote", "x = '\ny = (1\n", open},
		{"never opened after a lone quote", "x = '\ny = 1)\n", shut},
	} {
		var pe parseError
		if err := balanced(blank(c.src)); !errors.As(err, &pe) || pe.line != 2 || pe.why != c.why {
			t.Errorf("%s: %v; want line 2: %s", c.name, err, c.why)
		}
		if _, err := r.Overlay("u/x.py", []byte(c.src), graph.RevCommit("c1"), 1); !errors.Is(err, ErrParse) {
			t.Errorf("%s: Overlay = %v; want ErrParse", c.name, err)
		}
	}
	for name, src := range map[string]string{
		"a string that closes on its line":       "x = '((('\ny = [1]\n",
		"a string an escaped line end carries":   "x = '((\\\n(('\ny = [1]\n",
		"a string in three quotes":               "x = \"\"\"\n((( '\n\"\"\"\ny = (1)\n",
		"a lone quote in a comment":              "x = 1  # it's (\ny = (1)\n",
		"a lone quote and brackets that balance": "x = '\ny = (1)\n",
	} {
		if err := balanced(blank(src)); err != nil {
			t.Errorf("%s: %v; want no refusal", name, err)
		}
	}
}

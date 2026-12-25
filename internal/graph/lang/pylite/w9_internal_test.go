package pylite

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// The Wave IX audit's shapes (w9-audit-2, H1 to H4, M8 and M9): each is one
// small file that cost the square of its length, or wrote records for the
// product of two counts. Each test is given a size at which the old reading
// takes minutes and the new one well under a second, and fails past slow.
const slow = 25 * time.Second

// w9Overlay is the records of src, u/x.py as an overlay reads it, and fails t
// when they take longer than slow.
func w9Overlay(t *testing.T, src string) ([]graph.Record, error) {
	t.Helper()
	start := time.Now()
	recs, err := Resolver{Units: []Unit{{Path: "u"}}, Modules: map[string]string{}}.Overlay("u/x.py", []byte(src), graph.RevCommit("c1"), 1)
	if took := time.Since(start); took > slow {
		t.Errorf("a file of %d bytes took %v; want it read in one pass", len(src), took)
	}
	return recs, err
}

// calls counts the call edges of recs.
func calls(recs []graph.Record) int {
	n := 0
	for _, r := range recs {
		if r.Edge != nil && r.Edge.Pred == graph.Calls {
			n++
		}
	}
	return n
}

// TestW9_ACommentEndsAtACarriageReturnForTheBrackets (H1): the brackets after
// a comment a carriage return alone ends are the code's, so they are counted
// and refused past maxBrackets. Break: balanced skips from a # to the next
// newline, and each of the calls is then read to its close.
func TestW9_ACommentEndsAtACarriageReturnForTheBrackets(t *testing.T) {
	const n = 200000
	_, err := w9Overlay(t, "def f():\n x#\r"+strings.Repeat("a(", n)+strings.Repeat(")", n)+"\n")
	var pe parseError
	if !errors.As(err, &pe) || pe.line != 2 || pe.why != "brackets nest deeper than Python reads" {
		t.Errorf("Overlay = %v; want the depth refused at line 2", err)
	}
	if err := balanced(blank("x # a ( comment\ry = (1)\n")); err != nil {
		t.Errorf("balanced = %v; want a bracket of a comment in no count, and one after it in one", err)
	}
}

// TestW9_AStatementsFirstWordIsReadOnce (H2): a line of one long word and then
// colons, or as names, is read once and not once more for each. Break: ask
// compound at each colon, or cut the line's first word at each as.
func TestW9_AStatementsFirstWordIsReadOnce(t *testing.T) {
	word, blanks := strings.Repeat("a", 400000), strings.Repeat(" ", 400000)
	for name, line := range map[string]string{
		"colons":            word + strings.Repeat(":", 400000),
		"colons and blanks": strings.Repeat(";", 200000) + word + strings.Repeat(" :", 200000),
		"as names":          word + strings.Repeat(" as b", 80000),
		"as after blanks":   blanks + "with a" + strings.Repeat(" as b", 80000),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := w9Overlay(t, "def f():\n    "+line+"\n"); err != nil {
				t.Error(err)
			}
		})
	}
	for src, want := range map[string]string{
		"if x: y = 1; z = 2":             " y = 1| z = 2",
		"else: with a as b: c = 1":       " c = 1",
		"  for a in b: if c: d: int = 1": " d: int = 1",
		"iffy: int = 1; while x: y":      "iffy: int = 1| y",
		"while (n := f()): g":            " g",
		"if x := 1: y":                   " y",
	} {
		var got []string
		for _, s := range statements(src) {
			got = append(got, src[s[0]:s[1]])
		}
		if g := strings.Join(got, "|"); g != want {
			t.Errorf("statements(%q) = %q; want %q", src, g, want)
		}
	}
}

// manyClasses is a module of k classes, each with a method m, and what bind
// writes for each of them.
func manyClasses(k int, bind string) (classes, binds string) {
	var c, b strings.Builder
	for i := range k {
		fmt.Fprintf(&c, "class C%d:\n    def m(self):\n        pass\n", i)
		fmt.Fprintf(&b, bind, i)
	}
	return c.String(), b.String()
}

// TestW9_AValueOfManyClassesIsOfNone (H3): a local, a self attribute and a
// parameter of __init__ that may be an instance of maxClasses classes is
// followed to the method of each; one of one class more is followed to none.
// Break: keep every class, and K classes and C calls write K times C edges.
func TestW9_AValueOfManyClassesIsOfNone(t *testing.T) {
	const calling = 5
	for name, src := range map[string]func(k int) string{
		"a local": func(k int) string {
			cs, bs := manyClasses(k, "    x = C%d()\n")
			return cs + "def f():\n" + bs + strings.Repeat("    x.m()\n", calling)
		},
		"an attribute": func(k int) string {
			cs, bs := manyClasses(k, "        self.x = C%d()\n")
			return cs + "class H:\n    def __init__(self):\n" + bs + "    def f(self):\n" + strings.Repeat("        self.x.m()\n", calling)
		},
	} {
		for k, want := range map[int]int{1: calling, maxClasses: maxClasses * calling, maxClasses + 1: 0} {
			recs, err := w9Overlay(t, src(k))
			if err != nil {
				t.Fatal(err)
			}
			if got := calls(recs); got != want {
				t.Errorf("%s of %d classes: %d call edges; want %d", name, k, got, want)
			}
		}
	}
	for k, want := range map[int]int{1: 1, maxClasses: maxClasses, maxClasses + 1: 0} {
		cs, bs := manyClasses(k, "    H(C%d())\n")
		s := scannedOf(t, cs+"class H:\n    def __init__(self, x):\n        self.x = x\ndef g():\n"+bs)
		tb := newTable(Resolver{}, []scanned{s})
		tb.inject([]scanned{s})
		if keys, _ := tb.attrClasses(classKey("u", "m.H"), "x"); len(keys) != want {
			t.Errorf("a parameter %d classes are passed for is of %d; want %d", k, len(keys), want)
		}
	}
}

// scannedOf is src as read reads u/m.py.
func scannedOf(t *testing.T, src string) scanned {
	t.Helper()
	f, err := scan(src)
	if err != nil {
		t.Fatal(err)
	}
	return scanned{rel: "m.py", u: Unit{Path: "u"}, mod: "m", f: f}
}

// TestW9_BindsAndCallsAreNotMultiplied (H3): the binds of one name are read
// once for all the calls on it, whether they give one class, are the names a
// target only reads (loose), or are of an attribute every class of a long
// order inherits.
func TestW9_BindsAndCallsAreNotMultiplied(t *testing.T) {
	const n = 20000
	one := "class C:\n    def m(self):\n        pass\n"
	var chain strings.Builder
	chain.WriteString(one + "class D0:\n    def __init__(self):\n" + strings.Repeat("        self.x = C()\n", n))
	for i := 1; i <= maxOrder; i++ {
		fmt.Fprintf(&chain, "class D%d(D%d):\n    def f(self):\n%s", i, i-1, strings.Repeat("        self.x.m()\n", n/maxOrder))
	}
	for name, c := range map[string]struct {
		src  string
		want int
	}{
		"a local":          {one + "def f():\n" + strings.Repeat("    x = C()\n", n) + strings.Repeat("    x.m()\n", n), n},
		"a name only read": {"def g():\n    pass\ndef f(d, v):\n" + strings.Repeat("    d[g] = v\n", n) + strings.Repeat("    g()\n", n), n},
		"an attribute":     {chain.String(), n / maxOrder * maxOrder},
	} {
		t.Run(name, func(t *testing.T) {
			recs, err := w9Overlay(t, c.src)
			if err != nil {
				t.Fatal(err)
			}
			if got := calls(recs); got != c.want {
				t.Errorf("%d call edges; want %d", got, c.want)
			}
		})
	}
}

// TestW9_BasesWrittenTwiceOrPastTheCapGiveNoOrder (H4): a class that writes
// one base twice, which Python refuses, or more than maxOrder of them has no
// order past itself. Break: merge every base, whose heads are then each looked
// for in the tail of each. Bases Python takes keep the order it gives them.
func TestW9_BasesWrittenTwiceOrPastTheCapGiveNoOrder(t *testing.T) {
	recs, err := w9Overlay(t, "class X:\n    def m(self):\n        pass\nclass Y(X):\n    pass\nclass A(X"+strings.Repeat(",Y", 200000)+
		"):\n    def f(self):\n        self.m()\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := calls(recs); got != 0 {
		t.Errorf("%d call edges from a class of no order; want none", got)
	}
	names := make([]string, maxOrder+1)
	var classes strings.Builder
	for i := range names {
		names[i] = fmt.Sprintf("B%d", i)
		classes.WriteString("class " + names[i] + ":\n    pass\n")
	}
	tb := newTable(Resolver{}, []scanned{scannedOf(t, classes.String()+
		"class Whole("+strings.Join(names[:maxOrder], ", ")+"):\n    pass\nclass Past("+strings.Join(names, ", ")+"):\n    pass\n"+
		"class Two(B0, B0):\n    pass\nclass L(B1, B0):\n    pass\nclass R(B2, B0):\n    pass\nclass Join(L, R):\n    pass\nclass Cross(B0, L):\n    pass\n")})
	for name, want := range map[string]string{
		"Whole": "Whole " + strings.Join(names[:maxOrder], " "), "Past": "Past bad", "Two": "Two bad",
		"Join": "Join L B1 R B2 B0", "Cross": "Cross bad",
	} {
		o := tb.order(classKey("u", "m."+name))
		var got []string
		for _, k := range o.keys {
			got = append(got, k[strings.LastIndexByte(k, '.')+1:])
		}
		if o.bad {
			got = append(got, "bad")
		}
		if g := strings.Join(got, " "); g != want || o.open != o.bad {
			t.Errorf("the order of %s is %q (open %v); want %q", name, g, o.open, want)
		}
	}
}

// TestW9_WhatStringsNameIsReadInOnePass (M8, M9): a statement of many tables
// counts each name's line on from the last, and a router's long prefix is not
// copied for each of its routes.
func TestW9_WhatStringsNameIsReadInOnePass(t *testing.T) {
	const n = 60000
	start := time.Now()
	refs := sqlTables("q = f(\"\"\"SELECT\n" + strings.Repeat("FROM a\n", n) + "\"\"\")")
	if len(refs) != n || refs[0].line != 2 || refs[n-1].line != n+1 {
		t.Errorf("%d tables, the last on line %d; want %d, and line %d", len(refs), refs[len(refs)-1].line, n, n+1)
	}
	routes := strings.Repeat("@r.get(\"/x\")\n", n)
	if got := contracts("r = R(prefix=\"/" + strings.Repeat("p", 500000) + "\")\n" + routes); len(got) != 0 {
		t.Errorf("%d routes under a prefix longer than a path kept; want none", len(got))
	}
	for size, want := range map[int]int{maxContractName - 2: 1, maxContractName - 1: 0} {
		src := "r = R(prefix=\"/" + strings.Repeat("p", size-1) + "\")\n@r.get(\"/x\")\n"
		if got := contracts(src); len(got) != want {
			t.Errorf("%d routes under a prefix of %d bytes; want %d", len(got), size, want)
		}
	}
	if took := time.Since(start); took > slow {
		t.Errorf("the strings took %v; want each read once", took)
	}
}

// TestW9_APasswordWithASlashIsKeptInNoPart: the user and password of an
// address may hold a slash the program did not escape. No part of them is
// kept, as host or as path, and an address with a port, a bracketed host or
// an @ of its own keeps what it did. The addresses are joined from parts, so
// no line here is one a secret scanner takes for a credential. Break: cut the
// host at the first slash whatever stands before it.
func TestW9_APasswordWithASlashIsKeptInNoPart(t *testing.T) {
	const at = "@" + "host.example/x"
	for lit, want := range map[string]string{
		"https://user:" + "p/w" + at:     "",
		"https://user:" + "12/34" + at:   "",
		"https://user:" + "p?w" + at:     "",
		"https://user:" + "p@s/w" + at:   "",
		"https://tok/en" + at:            "",
		"https://user:" + "pw" + at:      "GET:/x from host.example",
		"http://localhost:8080/v1":       "GET:/v1 from localhost:8080",
		"http://localhost/v1?to=a@b.c":   "GET:/v1 from localhost",
		"http://[::1]/v1":                "GET:/v1 from [::1]",
		"http://[::1]:80/v1":             "GET:/v1 from [::1]:80",
		"https://host.example/users/@me": "GET:/users/@me from host.example",
	} {
		got := ""
		for _, c := range contracts("requests.get('" + lit + "')") {
			got = strings.TrimPrefix(c.name, "http:")
			if c.base != "" {
				got += " from " + c.base
			}
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", lit, got, want)
		}
	}
	if got := contracts("requests.get(f'http://{host}:{port}/v1')"); len(got) != 1 || got[0].base != "" {
		t.Errorf("an address of two fields is %v; want its path and no base", got)
	}
}

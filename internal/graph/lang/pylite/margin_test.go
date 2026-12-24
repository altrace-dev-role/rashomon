package pylite

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// marginSrc has, in a class, a docstring, a string in three quotes, a list,
// a string in one quote carried on by a backslash and a sum carried on by
// one, each going on to a line at the margin, and the same string in a def
// nested in a method.
const marginSrc = `class A:
    """Doc
at the margin
"""
    def one(self):
        text = """
first
"""
        helper(text)

    def two(self):
        rows = [
1,
]
        s = 'a\
b'
        n = 1 + \
2
        other(rows, s, n)

    def three(self):
        def inner():
            q = """
x
"""
            deep()
        return inner
`

// TestMargin_AStatementThatGoesOnAtTheMarginEndsNoScope: the line a string
// or a bracket closes on, or a backslash carries a statement to, is a line
// of the statement that opened it, so one at column 0 ends neither the def
// whose body holds it, nor the class around that def, nor a def nested in
// it. Before, the first such line closed every scope: the methods after it
// were module defs and the calls after it in the body were lost.
func TestMargin_AStatementThatGoesOnAtTheMarginEndsNoScope(t *testing.T) {
	f, err := scan(blank(marginSrc))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	ends := map[string]int{}
	for _, d := range f.defs {
		keys = append(keys, d.key())
		ends[d.key()] = d.end
	}
	if got, want := strings.Join(keys, " "), "A.one A.two A.three"; got != want {
		t.Fatalf("defs %q; want %q", got, want)
	}
	for key, want := range map[string]int{"A.one": 9, "A.two": 19, "A.three": 27} {
		if ends[key] != want {
			t.Errorf("%s ends on line %d; want %d", key, ends[key], want)
		}
	}
	type made struct {
		caller, name string
		lexScope     int
	}
	got := map[made]bool{}
	for _, c := range f.calls {
		got[made{c.caller, c.name, c.lexScope}] = true
	}
	for _, want := range []made{{"A.one", "helper", 0}, {"A.two", "other", 0}, {"A.three", "deep", 1}} {
		if !got[want] {
			t.Errorf("no call %+v in %v", want, got)
		}
	}
	if len(f.classes) != 1 || f.classes[0].path != "A" {
		t.Errorf("classes %+v; want A alone", f.classes)
	}
}

// TestMargin_ADefOnOneLineGoesOnToItsStatementsEnd: a def whose body starts
// on its own line and goes on to the margin keeps the class around it open.
func TestMargin_ADefOnOneLineGoesOnToItsStatementsEnd(t *testing.T) {
	f, err := scan(blank("class A:\n    def one(self): return \"\"\"\ntext\n\"\"\"\n    def two(self):\n        pass\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.defs) != 2 || f.defs[1].key() != "A.two" {
		t.Errorf("defs %+v; want A.one and A.two", f.defs)
	}
}

// TestMargin_StmtEnd: a logical line ends where its brackets and its strings
// have closed. A string in one quote that does not close ends at its own
// line, as blank reads it, and takes no line after it.
func TestMargin_StmtEnd(t *testing.T) {
	for _, c := range []struct {
		name string
		src  string
		want int
	}{
		{"one line", "x = 'a' + \"b\"\ny = 1\n", 0},
		{"three quotes", "x = '''\n\n''' + f(\n1)\ny = 1\n", 3},
		{"three quotes of the other kind do not close", "x = '''\n\"\"\"\n'''\ny = 1\n", 2},
		{"an empty string in three quotes", "x = \"\"\"\"\"\"\ny = 1\n", 0},
		{"one quote carried on", "x = 'a\\\nb\\\nc' + (\n1)\ny = 1\n", 3},
		{"one quote that does not close", "x = 'a\ny = 1\n", 0},
		{"a comment's quote opens nothing", "x = 1  # it's\ny = 1\n", 0},
		{"never closed", "x = '''\ny = 1\n", 2},
	} {
		if got := stmtEnd(strings.Split(blank(c.src), "\n"), 0); got != c.want {
			t.Errorf("%s: the statement ends at line index %d; want %d", c.name, got, c.want)
		}
	}
}

// nestedSrc is an outer def, depth defs nested one in the next, and body as
// the lines of the innermost.
func nestedSrc(depth int, body []string) string {
	var b strings.Builder
	b.WriteString("def outer():\n")
	for d := 1; d <= depth; d++ {
		b.WriteString(strings.Repeat("    ", d) + "def f" + strconv.Itoa(d) + "():\n")
	}
	for _, line := range body {
		b.WriteString(strings.Repeat("    ", depth+1) + line + "\n")
	}
	return b.String()
}

// TestDeclared_ANameStatedAgainBindsOnce: a nonlocal statement binds its
// name in its own scope and in each scope around it, and a global one in its
// own, once however often the scope states it. Before, each statement added
// a bind for every scope around it, so a deep def that stated one name on
// every line kept its depth in binds for each line.
func TestDeclared_ANameStatedAgainBindsOnce(t *testing.T) {
	const depth, times = 40, 500
	var body []string
	for range times {
		body = append(body, "nonlocal x", "global y")
	}
	f, err := scan(blank(nestedSrc(depth, body)))
	if err != nil {
		t.Fatal(err)
	}
	scopes := map[string]map[int]int{}
	for _, b := range f.binds {
		if scopes[b.name] == nil {
			scopes[b.name] = map[int]int{}
		}
		scopes[b.name][b.lexScope]++
	}
	if len(scopes["x"]) != depth+1 {
		t.Errorf("x is bound in %d scopes; want the def that states it and the %d around it", len(scopes["x"]), depth)
	}
	for at, n := range scopes["x"] {
		if n != 1 {
			t.Errorf("x is bound %d times in scope %d; want once", n, at)
		}
	}
	if len(scopes["y"]) != 1 || scopes["y"][depth] != 1 {
		t.Errorf("y is bound as %v; want once, in the def that states it", scopes["y"])
	}
	if f.declared != nil {
		t.Error("the names stated are kept past the file's reading")
	}
}

// TestDeclared_AFilePastTheCapIsRefused: the binds the global and nonlocal
// statements of one file make are capped, and a file past the cap is refused
// at the line that passes it, no bind dropped from a file that is read.
func TestDeclared_AFilePastTheCapIsRefused(t *testing.T) {
	const depth, perLine = 100, 100
	lines := func(n int) []string {
		var body []string
		for l := range n {
			names := make([]string, perLine)
			for k := range names {
				names[k] = "n" + strconv.Itoa(l*perLine+k)
			}
			body = append(body, "nonlocal "+strings.Join(names, ", "))
		}
		return body
	}
	under := maxDeclared / ((depth + 1) * perLine)
	f, err := scan(blank(nestedSrc(depth, lines(under))))
	if err != nil {
		t.Fatalf("%d lines under the cap: %v", under, err)
	}
	if want := under*perLine*(depth+1) + depth; len(f.binds) != want {
		t.Errorf("%d binds under the cap; want %d, every one kept", len(f.binds), want)
	}
	_, err = scan(blank(nestedSrc(depth, lines(under+1))))
	var pe parseError
	if !errors.As(err, &pe) || pe.line != 1+depth+under+1 || !strings.Contains(pe.why, "global and nonlocal") {
		t.Fatalf("a file past the cap: %v; want a refusal at line %d", err, 1+depth+under+1)
	}
}

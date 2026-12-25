package pylite

import (
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// w11Calls is each call edge of src, u/app/main.py read as an overlay beside
// app.handlers and app.other, sorted: the ends without their unit, as
// "app.main.f app.handlers.charge".
func w11Calls(t *testing.T, src string) string {
	t.Helper()
	r := Resolver{Units: []Unit{{Path: "u", ModRoot: "u"}}, Modules: map[string]string{"app": "u", "préapp": "u"},
		IsModule: func(_, mod string) bool { return mod == "app.handlers" || mod == "app.other" }}
	recs, err := r.Overlay("u/app/main.py", []byte(src), graph.RevCommit("c1"), 1)
	if err != nil {
		t.Fatalf("Overlay: %v in\n%s", err, src)
	}
	short := func(id graph.ID) string { return string(id[strings.LastIndexByte(string(id), ':')+1:]) }
	got := map[string]bool{}
	for _, r := range recs {
		if r.Edge != nil && r.Edge.Pred == graph.Calls {
			got[short(r.Edge.Src)+" "+short(r.Edge.Dst)] = true
		}
	}
	return strings.Join(slices.Sorted(maps.Keys(got)), ", ")
}

// w11Case is one source and the call edges it has.
type w11Case struct{ name, src, want string }

func w11Run(t *testing.T, cases []w11Case) {
	t.Helper()
	for _, c := range cases {
		if got := w11Calls(t, c.src); got != c.want {
			t.Errorf("%s: calls %q, want %q, in\n%s", c.name, got, c.want, c.src)
		}
	}
}

// allocated is the bytes f takes, those it lets go of included.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// TestW11H3_ALongNameIsNotWrittenForEachUse: a class of a name 100,000 bytes
// long with 5,000 defs in it refuses the file, and so do classes
// that are as long only together, and a def of such a name, in a body too. An
// annotation, an import and a base as long are none, however many calls go
// through them. Each file takes memory in the order of its length and not of
// the product, which is half a gigabyte for each copy: enough to tell, and a
// file as long as is read made 13 of it at once, which ended the test's own
// process. Break: raise maxNameBytes past a file's length.
func TestW11H3_ALongNameIsNotWrittenForEachUse(t *testing.T) {
	const size, uses = 100000, 5000
	long := strings.Repeat("A", size)
	var defs, nested strings.Builder
	for i := range uses {
		fmt.Fprintf(&defs, "    def a%d(s):0\n", i)
	}
	for i := range 40 {
		fmt.Fprintf(&nested, "%sclass %s:\n", strings.Repeat(" ", i), long[:500])
	}
	each := func(call string) string { return strings.Repeat("    "+call+"\n", uses) }
	r := Resolver{Units: []Unit{{Path: "u", ModRoot: "u"}}, Modules: map[string]string{"app": "u"}}
	const bound = raceFactor * 128 << 20
	for _, c := range []struct {
		name, src string
		line      int // of the refusal, 0 for a file read
	}{
		{"a class", "class " + long + ":\n" + defs.String(), 1},
		{"classes in a class", nested.String(), 2},
		{"a def", "x = 1\ndef " + long + "(a):\n    return a\n", 2},
		{"a def in a def", "def f():\n    def " + long + "(a):\n        return a\n", 2},
		{"an annotation", "def f(p: " + long + "):\n" + each("p.m()"), 0},
		{"a return's annotation", "def g() -> " + long + ":\n    pass\ndef f():\n    p = g()\n" + each("p.m()"), 0},
		{"an attribute's", "class C:\n  a: " + long + "\n  def f(self):\n" + each("self.a.m()"), 0},
		{"an import's module", "from app." + long[size/2:] + " import g\nimport app." + long[size/2:] + " as h\ndef f():\n" + strings.Repeat("    g()\n    h.g()\n", uses), 0},
		{"a relative import's names", "from ." + long + " import g" + moreNames(uses) + "\n", 0},
		{"an import's name", "from app import " + long + " as g\ndef f():\n" + each("g()"), 0},
	} {
		if len(c.src) > maxSourceBytes {
			t.Fatalf("premise: %s: %d bytes are over what is read", c.name, len(c.src))
		}
		var err error
		took := allocated(func() { _, err = r.Overlay("u/app/main.py", []byte(c.src), graph.RevCommit("c1"), 1) })
		t.Logf("%s: %d MiB", c.name, took>>20)
		if took > bound {
			t.Errorf("%s: %d bytes took %d MiB", c.name, len(c.src), took>>20)
		}
		var pe parseError
		if (c.line != 0) != errors.As(err, &pe) || pe.line != c.line {
			t.Errorf("%s: %v, want it refused at line %d (0 for read)", c.name, err, c.line)
		}
	}
	// An annotation is refused where it is read, and not only where it is
	// looked up (find).
	for n, want := range map[int]string{maxNameBytes: long[:maxNameBytes], maxNameBytes + 1: "?"} {
		if got := annotation("p: " + long[:n]); got != want {
			t.Errorf("an annotation of %d bytes is read as %.20q, want %.20q", n, got, want)
		}
	}
	// The longest name read, and as many defs beside it.
	src := "class " + long[:maxNameBytes] + ":\n" + defs.String()
	var recs []graph.Record
	took := allocated(func() { recs, _ = r.Overlay("u/app/main.py", []byte(src), graph.RevCommit("c1"), 1) })
	t.Logf("a class of %d bytes: %d MiB", maxNameBytes, took>>20)
	if len(recs) < uses || took > bound {
		t.Errorf("a class of %d bytes: %d records in %d MiB", maxNameBytes, len(recs), took>>20)
	}
}

// moreNames is n names, each with a comma before it.
func moreNames(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, ", g%d", i)
	}
	return b.String()
}

// TestW11M12_ALocalHidesTheModuleItsNameIs: an attribute of a parameter, of a
// local or of a loop's target is none of the module imported by the name, as a
// bare name's is none of the module's def. A name only read where a binding
// stands hides nothing, and neither does another def's local. Break: ask only
// of a name with no dot.
func TestW11M12_ALocalHidesTheModuleItsNameIs(t *testing.T) {
	const imp = "from app import handlers\nimport app.other\n"
	const both = "app.main.f app.handlers.charge"
	w11Run(t, []w11Case{
		{"nothing binds it", imp + "def f():\n    handlers.charge()\n", both},
		{"a parameter", imp + "def f(handlers):\n    handlers.charge()\n", ""},
		{"a local", imp + "def f(x):\n    handlers = x\n    handlers.charge()\n", ""},
		{"a loop's target", imp + "def f(xs):\n    for handlers in xs:\n        handlers.charge()\n", ""},
		{"a scope around", imp + "def f(handlers):\n    def g():\n        handlers.charge()\n", ""},
		{"the first part of two", imp + "def f(app):\n    app.other.g()\n", ""},
		{"only read", imp + "def f(d, v):\n    d[handlers.x] = v\n    handlers.charge()\n", both},
		{"another def's", imp + "def g(handlers):\n    pass\ndef f():\n    handlers.charge()\n", both},
		{"self's method", "class C:\n    def f(self):\n        self.g()\n    def g(self):\n        pass\n", "app.main.C.f app.main.C.g"},
	})
}

// TestW11M13_AnImportEndsAtASemicolon: what follows it on the line is another
// statement, an import of its own where it is one, and a part that is no name
// imports nothing. Break: read the line as one statement; keep a part whatever
// it holds.
func TestW11M13_AnImportEndsAtASemicolon(t *testing.T) {
	const call = "\ndef f():\n    charge()\n"
	const want = "app.main.f app.handlers.charge"
	w11Run(t, []w11Case{
		{"another statement after", "from app.handlers import charge; x = 1" + call, want},
		{"an import after", "import os; from app.handlers import charge" + call, want},
		{"a semicolon at the end", "from app.handlers import other, charge;" + call, want},
		{"one name as another", "from app.handlers import refund as charge" + call, "app.main.f app.handlers.refund"},
	})
	for names, want := range map[string]string{
		"a, b as c": "a b=c", "(a, b)": "a b", "a b, c": "c", "a as b c, d": "d", "a.b, c": "c", "1a, c": "c",
		"é, e\u0301": "e\u0301 é", "a if b else c": "", "a = 1, b": "b",
	} {
		imports := map[string]importRef{}
		readFrom(imports, "m", names)
		var got []string
		for alias, im := range imports {
			if s := im.attr; s == alias {
				got = append(got, s)
			} else {
				got = append(got, s+"="+alias)
			}
		}
		slices.Sort(got)
		if g := strings.Join(got, " "); g != want {
			t.Errorf("import %s: %q, want %q", names, g, want)
		}
	}
}

// TestW11M14_ANameTextIsPutAfterIsTheStartOfOne: a table's name that ends a
// string is kept where the string stands alone, and not where a + or another
// string follows it, past a comment or a line too. One with a space after it is
// whole. Break: keep it whatever follows; read the next line's string as joined
// where no bracket is open.
func TestW11M14_ANameTextIsPutAfterIsTheStartOfOne(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"alone", `q = "SELECT * FROM t"`, "t"},
		{"a plus", `q = "SELECT * FROM t" + year`, ""},
		{"a plus after no space", `q = "SELECT * FROM t"+year`, ""},
		{"another string", `q = ("SELECT * FROM t" "_2024")`, ""},
		{"another with a prefix", `q = ("SELECT * FROM t" rf"_{y}")`, ""},
		{"a string on the next line", "q = (\"SELECT * FROM t\"  # the year's\n     '_2024')", ""},
		{"a plus on the next line", "f(\"SELECT * FROM t\"\n  + y)", ""},
		{"a line joined", "q = \"SELECT * FROM t\" \\\n  + y", ""},
		{"a line joined, CRLF", "q = \"SELECT * FROM t\" \\\r\n  + y", ""},
		{"a space before the plus's text", `q = "SELECT * FROM t " + w`, "t"},
		{"a word after it", `q = "SELECT * FROM t WHERE a=" + w`, "t"},
		{"the first name of two", `q = "SELECT * FROM t JOIN u" + w`, "t"},
		{"an operator's string", `q = "SELECT * FROM t" if x else "y"`, "t"},
		{"a format", `q = "SELECT * FROM t" % ()`, "t"},
		{"a statement on the next line", "q = \"SELECT * FROM t\"\n\"text\"", "t"},
		{"an argument after", `f("SELECT * FROM t", "x")`, "t"},
		{"the end", `f("SELECT * FROM t"`, "t"},
	} {
		var got []string
		for _, r := range sqlTables(c.src) {
			got = append(got, r.name)
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s: %q, want %q, in %s", c.name, g, c.want, c.src)
		}
	}
}

// TestW11M15_ANameIsWholeInAnyScript: a call's name starts at no letter of
// another name, whatever its script and however its accent is written, and a
// name of another script is called, bound and annotated as one of ASCII is.
// Break: take the bytes past ASCII for a boundary.
func TestW11M15_ANameIsWholeInAnyScript(t *testing.T) {
	const defs = "def parer():\n    pass\ndef préparer():\n    pass\n"
	w11Run(t, []w11Case{
		{"the end of another name", "def parer():\n    pass\ndef f():\n    préparer()\n    pre\u0301parer()\n", ""},
		{"the end of an attribute of a call", "def parer():\n    pass\ndef f(x):\n    x().préparer()\n    x[0].préparer()\n", ""},
		{"a name of its own", defs + "def f():\n    préparer()\n", "app.main.f app.main.préparer"},
		{"both", defs + "def f():\n    parer(préparer())\n", "app.main.f app.main.parer, app.main.f app.main.préparer"},
		{"an attribute", "from app import handlers\ndef f():\n    handlers.préparer()\n", "app.main.f app.handlers.préparer"},
		{"a local hides it", defs + "def f(x):\n    préparer = x\n    préparer()\n    parer()\n", "app.main.f app.main.parer"},
		{"a local of a class", "class Café:\n    def ouvrir(self):\n        pass\ndef f():\n    é = Café()\n    é.ouvrir()\n", "app.main.f app.main.Café.ouvrir"},
		{"an annotation", "class Café:\n    def ouvrir(self):\n        pass\ndef f(é: Café):\n    é.ouvrir()\n", "app.main.f app.main.Café.ouvrir"},
	})
}

// TestW11L6_AModuleImportedByItsPathIsCalledByIt: import a.b binds the path it
// is written by, so the def called is the last part of the name. Break: take the
// module to be the first part.
func TestW11L6_AModuleImportedByItsPathIsCalledByIt(t *testing.T) {
	w11Run(t, []w11Case{
		{"by its path", "import app.handlers\ndef f():\n    app.handlers.charge()\n", "app.main.f app.handlers.charge"},
		{"by another name", "import app.handlers as h\ndef f():\n    h.charge()\n", "app.main.f app.handlers.charge"},
		{"a value of the module's", "import app.handlers\ndef f():\n    app.handlers.queue.put()\n", ""},
		{"a module not imported", "import app.handlers\ndef f():\n    app.other.charge()\n", ""},
	})
}

// TestW11L7_ACommentBeforeAStringHidesNoTable: a string is an argument past the
// comments before it, and none where what stands before them is no bracket,
// comma or equals sign. Break: stop at the comment.
func TestW11L7_ACommentBeforeAStringHidesNoTable(t *testing.T) {
	for src, want := range map[string]int{
		"execute(  # load\n \"SELECT * FROM users\")":                       1,
		"execute(  # load (\n # all,\n\n  # of =\n f'SELECT * FROM users')": 1,
		"execute(#\r\n \"SELECT * FROM users\")":                            1,
		"x\n# execute(\n\"SELECT * FROM users\"":                            0,
		"# q =\n\"SELECT * FROM users\"":                                    0,
		"f('a'  # (\n \"SELECT * FROM users\")":                             0,
	} {
		if got := len(sqlTables(src)); got != want {
			t.Errorf("%d tables, want %d, in %q", got, want, src)
		}
	}
}

// TestW11L8_TheDefAroundALineIsFoundByItsPlace: enclosing answers for each line
// what a search of every def does, and finds each of as many tables as a file
// holds among as many defs without one. Break: search them all.
func TestW11L8_TheDefAroundALineIsFoundByItsPlace(t *testing.T) {
	f, err := scan("import a\ndef f():\n    x\n\n    y\nclass C:\n    def g(self): pass\n    z = 1\n    def h(self):\n        def i():\n            j\n        k\nq = 2\n")
	if err != nil {
		t.Fatal(err)
	}
	for line := 0; line <= 14; line++ {
		want := ""
		for _, d := range f.defs {
			if d.line <= line && line <= d.end {
				want = d.key()
			}
		}
		if got := enclosing(f.defs, line); got != want {
			t.Errorf("line %d: %q, want %q", line, got, want)
		}
	}
	const n = 50000
	defs := make([]def, n)
	for i := range defs {
		defs[i] = def{name: "f", line: 2*i + 1, end: 2*i + 2}
	}
	// n finds are held to the time of a few thousand searches of them all: to
	// search for each is n of those.
	start := time.Now()
	for range 100 {
		for i := range defs {
			if defs[i].line == -1 {
				t.Fatal("no def is there")
			}
		}
	}
	all := time.Since(start) / 100
	start = time.Now()
	for i := range defs {
		if enclosing(defs, defs[i].end) == "" {
			t.Fatal("a def's line is in none")
		}
	}
	if each := time.Since(start); each > 5000*max(all, time.Microsecond) {
		t.Errorf("%d defs found in %v, and a search of them all takes %v", n, each, all)
	}
}

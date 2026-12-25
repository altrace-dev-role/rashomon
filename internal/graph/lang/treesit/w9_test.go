package treesit

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// The Wave IX audit's shapes (w9-audit-2, H6 and M1 to M7): each is a file the
// reader read once for every one of its parts, or kept a part of once for every
// level it lay in.

// TestW9_AMethodsListIsReadAtItsOwnLevel (H6): the methods a route lists are
// the strings of the list itself. Break: read every string between its
// brackets, and each level of lists inside lists serves all those under it.
func TestW9_AMethodsListIsReadAtItsOwnLevel(t *testing.T) {
	const n = 20000
	src := strings.Repeat(`app.route("/a",methods=["GET",`, n) + strings.Repeat("])", n) + "\n"
	inTime(t, "lists of methods inside one another", func() {
		f, err := Scan("a.py", []byte(src))
		if err != nil || len(f.Contracts) != n {
			t.Errorf("%d contracts, %v; want one for each of %d lists", len(f.Contracts), err, n)
		}
	})
	const one = "app.route('/a', methods=['GET', 'post'])\napp.route('/b', methods=[f('PUT')])\n"
	if got, want := contracts(t, "a.py", one), "exposes http GET /a; exposes http POST /a; exposes http GET /b"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestW9_WhatIsLookedForFromManyPlacesIsReadOnce (M1 to M7): a file that makes
// one search start from each of its parts is read as fast as another of its
// length. Each row took from tens of seconds to hours before.
func TestW9_WhatIsLookedForFromManyPlacesIsReadOnce(t *testing.T) {
	fill := func(unit string) string { return strings.Repeat(unit, maxSourceBytes/len(unit)-16) }
	for _, c := range []struct{ name, rel, src string }{
		{"M1: slashes a backslash takes", "a.rb", "/" + fill(`\/`) + "\n"},
		{"M1: slashes on one line after a name", "a.rb", "x" + fill(` /\/`) + "\n"},
		{"M1: slashes in the fields of strings", "a.rb", fill(`"#{/\/}" `) + "\n"},
		{"M2: names set to arrows in one statement", "a.ts", "const " + fill("a=x=>1,") + "b=1;\n"},
		{"M3: methods with no semicolon", "A.java", "class A {" + fill("void f(){}\n") + "}\n"},
		{"M3: functions with no semicolon in Rust", "a.rs", fill("fn f(){}\n")},
		{"M3: traits with no semicolon in Rust", "a.rs", fill("trait T{}\n")},
		{"M3: functions with no semicolon in C++", "a.cpp", fill("int f(){}\n")},
		{"M4: requests inside one another", "a.ts", fill("fetch(a,") + strings.Repeat(")", len(fill("fetch(a,"))/8) + ";\n"},
		{"M4: annotations inside one another", "A.java", nestedJava("@KafkaListener(")},
		{"M4: routes inside one another", "A.java", nestedJava("@RequestMapping(")},
		{"M5: here-documents in fields", "a.rb", fill(`"#{<<A}" `) + "\n"},
		{"M6: a route on each method", "A.java", "class A {" + fill("@Get(\"/a\") void f(){}\n") + "}\n"},
		{"M6: a path on each class", "A.java", fill("@Controller(\"/a\") class A{@Get void f(){}}\n")},
		{"M6: blocks inside one another", "a.rb", fill("begin a end begin a\n") + strings.Repeat("end ", len(fill("begin a end begin a\n"))/20)},
		{"M7: fields of one string", "a.ts", "x = `" + fill("${a}\n") + "`;\n"},
		{"M7: strings that look raw", "a.cpp", "int x = f(" + fill(`R"a" `) + ");\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inTime(t, c.name, func() {
				if f, err := scanFile(c.rel, []byte(c.src), true); err != nil && !strings.Contains(err.Error(), "nests past") {
					t.Errorf("%v, %d declarations; want it read", err, len(f.Decls))
				}
			})
		})
	}
}

// nestedJava is a method of a class with annotations that open with open, each
// in the arguments of the one before.
func nestedJava(open string) string {
	n := (maxSourceBytes - 64) / (len(open) + 1)
	return "class A {" + strings.Repeat(open, n) + strings.Repeat(")", n) + " void f(){} }\n"
}

// TestW9_ACallIsLookedForInFewStars (M6): a call no other rule finds is looked
// for in the packages, or the namespaces, the file takes every name of, the
// first maxStars of them. Break: look in all, and a file of them and of calls
// costs the product of the two.
func TestW9_ACallIsLookedForInFewStars(t *testing.T) {
	const n = 40000
	for _, c := range []struct{ name, of, rel, src string }{
		{"java", "java", "A.java", "package p;\n" + strings.Repeat("import q.*;\n", n) + "class A { void f() {" + strings.Repeat("B.g();", n) + "} }\n"},
		{"java, static", "java", "A.java", "package p;\n" + strings.Repeat("import static q.B.*;\n", n) + "class A { void f() {" + strings.Repeat("g();", n) + "} }\n"},
		{"c++", "cpp", "a.cpp", strings.Repeat("using namespace q;\n", n) + "void f() {" + strings.Repeat("g();", n) + "}\n"},
		{"rust", "rust", "a.rs", strings.Repeat("use q::*;\n", n) + "fn f() {" + strings.Repeat("g();", n) + "}\n"},
		{"typescript", "ts", "a.ts", strings.Repeat("export * from './b';\n", n) + "import { g } from './a';\nfunction f() {" + strings.Repeat("g();", n) + "}\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, files := tree(t, map[string]string{c.rel: c.src})
			inTime(t, c.name, func() {
				if _, err := (Resolver{Of: c.of, Units: []string{"."}}).Extract(root, files, graph.RevCommit("c1")); err != nil {
					t.Error(err)
				}
			})
		})
	}
	root, files := tree(t, map[string]string{
		"p/A.java": "package p;\nimport q.*;\nimport static r.C.*;\nclass A { void f() { B.g(); h(); } }\n",
		"q/B.java": "package q;\npublic class B { public static void g() {} }\n",
		"r/C.java": "package r;\npublic class C { public static void h() {} }\n",
	})
	recs, err := Resolver{Of: "java", Units: []string{"."}}.Extract(root, files, graph.RevCommit("c1"))
	if got := calledIn("java", recs); err != nil || len(got) != 2 {
		t.Errorf("a call through each star: %q, %v; want both", got, err)
	}
}

// TestW9_ASlashIsReadAsTheFirstReadingReadsIt (M1): what one reading for the
// slash that closes a Ruby regular expression passes is kept for the next, and
// each still answers as a lexer that kept nothing does, for every text of six
// of the marks that say where one ends, read from each slash in turn. Break:
// keep one search for both a reading of a line and one over lines.
func TestW9_ASlashIsReadAsTheFirstReadingReadsIt(t *testing.T) {
	marks := []string{"/", `\`, "a", "\n", "#{", "}"}
	const size = 6
	sp := specFor("a.rb")
	total := 1
	for range size {
		total *= len(marks)
	}
	for code := range total {
		var b strings.Builder
		for k, c := 0, code; k < size; k, c = k+1, c/len(marks) {
			b.WriteString(marks[c%len(marks)])
		}
		src := b.String()
		if strings.Count(src, "/") < 2 {
			continue
		}
		for _, first := range []bool{false, true} {
			l, over := &lexer{sp: sp, src: src, line: 1}, first
			for q := range len(src) {
				if src[q] != '/' || q < l.i {
					continue
				}
				alone := &lexer{sp: sp, src: src, line: 1, i: q, plain: l.plain}
				l.i = q
				got, want := l.regexRuby(over), alone.regexRuby(over)
				if got != want || l.i != alone.i || l.plain != alone.plain {
					t.Fatalf("%q from byte %d, over lines %v: read %v to byte %d, plain %v; a lexer that kept nothing reads %v to %d, plain %v",
						src, q, over, got, l.i, l.plain, want, alone.i, alone.plain)
				}
				over = !over
			}
		}
	}
}

// TestW9_AFieldKnowsItsPlace (M7): the line a field starts on, and where that
// line starts, are counted on from the field before it and are what a count
// from the file's start gives.
func TestW9_AFieldKnowsItsPlace(t *testing.T) {
	src := "a\n`x${b}\n\n ${`${c}\n${d}`} ${e\n}${f}` g\n`${h}`\n"
	l := &lexer{sp: specFor("a.ts"), src: src, line: 1, first: true}
	for l.i < len(src) {
		l.step()
		if c := l.counted; c.at > 0 && (c.line != 1+strings.Count(src[:c.at], "\n") || c.bol != strings.LastIndexByte(src[:c.at], '\n')+1) {
			t.Errorf("byte %d is on line %d, which starts at %d", c.at, c.line, c.bol)
		}
	}
	if l.counted.at != strings.Index(src, "h}") {
		t.Errorf("the last field counted is at %d; want %d", l.counted.at, strings.Index(src, "h}"))
	}
}

// TestW9_ASweepAnswersAsALookAtEachDoes (M6): the declaration a byte is in,
// for bytes asked in order and then from the start again, is the smallest that
// holds it and of two as small the first, as a look at every one finds,
// whether they nest or only overlap.
func TestW9_ASweepAnswersAsALookAtEachDoes(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	kinds := []string{"func", "method", "class", "const"}
	for range 300 {
		decls := make([]Decl, rnd.IntN(30))
		for k := range decls {
			from := rnd.IntN(40)
			decls[k] = Decl{Kind: kinds[rnd.IntN(len(kinds))], From: from, To: from + rnd.IntN(20)}
		}
		s := innermost(decls, "func", "method")
		for range 2 {
			for at := range 64 {
				best := -1
				for k, d := range decls {
					if d.From <= at && at < d.To && slices.Contains([]string{"func", "method"}, d.Kind) &&
						(best < 0 || d.To-d.From < decls[best].To-decls[best].From) {
						best = k
					}
				}
				if got := s.at(at); got != best {
					t.Fatalf("byte %d of %+v is in %d; want %d", at, decls, got, best)
				}
			}
		}
	}
}

// TestW9_WhatArgumentsHoldIsFoundWhereItWas (M4, M5): the method of a request,
// the path of an annotation, the method a RequestMapping states and the text of
// a here-document are what a search of the arguments, or of the lines, finds.
func TestW9_WhatArgumentsHoldIsFoundWhereItWas(t *testing.T) {
	java := func(mark string) string { return "@RequestMapping(\"/c\") class A { " + mark + " void f(){} }\n" }
	for _, c := range []struct{ rel, src, want string }{
		{"a.ts", `fetch("/a", {headers: {x: "y"}, method: "post"}); fetch("/b", auth({"method": "PUT"})); fetch("/c", x); fetch("/d"); fetch("/e", {method: m})`,
			"consumes http POST /a; consumes http PUT /b; consumes http GET /c; consumes http GET /d; consumes http GET /e"},
		{"A.java", java(`@GetMapping("/x")`), "exposes http GET /c/x"},
		{"A.java", java(`@GetMapping(produces = "p", value = {"/x", "/y"})`), "exposes http GET /c/x"},
		{"A.java", java(`@GetMapping`), "exposes http GET /c"},
		{"A.java", java(`@RequestMapping(path = "/x", method = RequestMethod.POST)`), "exposes http POST /c/x"},
		{"A.java", java(`@KafkaListener(id = "i", topics = "a.b")`), "subscribes event a.b"},
		{"a.rb", "db.query(<<~SQL, 1)\n  SELECT id FROM users\nSQL\nx = 'SQL'\n", "reads table users"},
		{"a.ts", `fetch("/` + strings.Repeat("a", maxContractBytes) + `")`, ""},
		{"A.java", "@RequestMapping(\"/" + strings.Repeat("a", maxContractBytes) + "\") class A { @GetMapping(\"/x\") void f(){} }\n", ""},
	} {
		if got := contracts(t, c.rel, c.src); got != c.want {
			t.Errorf("%s: got %q, want %q", c.src[:min(len(c.src), 80)], got, c.want)
		}
	}
}

// TestW9_ASlashInAPasswordMakesNoBase: a slash a password holds, written as it
// is, ends the host where the password starts, and such an address makes no
// contract: what stands before the slash is the user's name and a part of the
// password. The parts are joined here, so that no line reads as a password to
// a scanner of secrets. Break: ask nothing of what is past the host.
func TestW9_ASlashInAPasswordMakesNoBase(t *testing.T) {
	const name, at = "user" + ":", "@" + "host.example/x"
	for lit, want := range map[string]string{
		name + "p/w" + at:                  "",
		name + "12/34" + at:                "",
		name + "p@s/w" + at:                "",
		"tok/en" + at:                      "",
		name + "pw" + at:                   "consumes http GET /x from host.example",
		"localhost:8080/v1":                "consumes http GET /v1 from localhost:8080",
		"[::1]:80/v1":                      "consumes http GET /v1 from [::1]:80",
		"registry.example/@scope/name?a=@": "consumes http GET /@scope/name from registry.example",
	} {
		if got := contracts(t, "a.ts", fmt.Sprintf("fetch(`https://%s`)", lit)); got != want {
			t.Errorf("%s: got %q, want %q", lit, got, want)
		}
	}
}

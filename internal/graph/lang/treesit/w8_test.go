package treesit

import (
	"strings"
	"testing"
	"time"
)

// The Wave VIII audit's shapes (W8-Audit-3, part 3): each test is one file a
// reader hung on, or read a declaration, a name or a secret wrongly from.

// inTime runs read and fails the test where it has not ended in ten seconds:
// what these tests pin ended in years, or in minutes, before.
func inTime(t *testing.T, what string, read func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		read()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: not read in ten seconds", what)
	}
}

// TestScan_ARubyFieldThatNeverClosesIsReadOnce: a regular expression whose
// field runs to the file's end is text, and so is every field after it (X1).
// Before, each line of a file of "/#{" read the rest of the file as code
// again, twice the work for each line more: a hundred lines never ended.
func TestScan_ARubyFieldThatNeverClosesIsReadOnce(t *testing.T) {
	for _, lines := range []int{61, 100} {
		src := strings.Repeat("/#{\n", lines) + "def z\nend\n"
		inTime(t, "a Ruby file of lines that open a field", func() {
			if got := quals("a.rb", src); got != "z" {
				t.Errorf("%d lines: got %q, want %q", lines, got, "z")
			}
		})
	}
	// A field that closes is still code: a slash in it ends no regular
	// expression, and the string after it has fields of its own.
	closed := "def a(s)\n  s =~ /a#{b(\"/\")}c/\n  \"#{d}\"\nend\ndef z\nend\n"
	if got := quals("a.rb", closed); got != "a z" {
		t.Errorf("a field that closes: got %q, want %q", got, "a z")
	}
	toks, _, err := lex(specFor("a.rb"), closed, false)
	if err != nil {
		t.Fatal(err)
	}
	fields := 0
	for _, tok := range toks {
		if tok.kind == str && tok.fields {
			fields++
		}
	}
	if fields != 1 {
		t.Errorf("%d strings after a field that closes have fields, want 1", fields)
	}
}

// TestScan_ARustMacroNamedByAPath: a macro used by its path ends where its
// brackets do, as one used by its name does (X2). Before, the mark was looked
// for after the path's first name alone, the use ran to the next semicolon,
// and the function after it was never declared.
func TestScan_ARustMacroNamedByAPath(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"braces", "diesel::table! {\n    users (id) {\n        id -> Integer,\n    }\n}\npub fn helper() {}\n", "helper"},
		{"parentheses", "tokio::pin!(fut);\nfn z() {}\n", "z"},
		{"three names", "a::b::c! { x }\nfn z() {}\nstruct S;\n", "z S"},
		{"from the root", "::std::thread_local! { static A: u8 = 0; }\nfn z() {}\n", "z"},
		{"by its name", "lazy_static! { static ref A: u8 = 0; }\nfn z() {}\n", "z"},
	} {
		if got := quals("a.rs", c.src); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestScan_ACppSpecializationAndAnOperator: a function named with its
// template's arguments is a function (X5), an operator's name holds no
// qualifier of the type it converts to, and the class an operator is
// qualified by is its scope (X6). Before, parse<int>( ran to the next
// semicolon and took the function after it, operator std::string had a colon
// in its id, and two classes' operator== were one symbol.
func TestScan_ACppSpecializationAndAnOperator(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"a specialization", "template <> int parse<int>(const char* s) { return 0; }\nvoid g() {}\n", "parse g"},
		{"a specialization of two arguments", "template <> void put<int, long>(int a, long b) {}\nvoid g() {}\n", "put g"},
		{"a pointer to a function is none", "static std::map<int, int> (*table)(int);\nvoid g() {}\n", "g"},
		{"a conversion to a qualified type", "struct A { operator std::string() const; operator bool() const; };\n",
			"A A.operatorstring A.operatorbool"},
		{"two classes' operators", "bool A::operator==(const A& o) const { return true; }\nbool B::operator==(const B& o) const { return false; }\n",
			"A.operator== B.operator=="},
		{"an operator declared and defined", "struct A { bool operator<(const A& o) const; };\nbool A::operator<(const A& o) const { return true; }\n",
			"A A.operator<"},
		{"a template's operator", "template <class T> T& ns::Box<T>::operator=(const T& v) { return *this; }\nvoid g() {}\n",
			"ns.Box.operator= g"},
	} {
		got := quals("a.cpp", c.src)
		if got != c.want || strings.Contains(got, ":") {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestContracts_AQueryIsNoPartOfTheHost: an address's host ends at its path,
// its query or its fragment, whichever is first (X8). Before, it ended at the
// first slash alone, and a key written in a query with no path before it was
// kept as the base. The placeholder is spelled in two parts, and joined to
// what stands before it here, so that no line of this file reads as a key or
// as a password in an address to a scanner of secrets.
func TestContracts_AQueryIsNoPartOfTheHost(t *testing.T) {
	const placeholder = "SEC" + "RET"
	for _, c := range []struct{ rel, src, want string }{
		{"a.ts", `fetch("https://api.example.com?api_key=` + placeholder + `")`, "consumes http GET / from api.example.com"},
		{"a.ts", `fetch("https://api.example.com#` + placeholder + `")`, "consumes http GET / from api.example.com"},
		{"a.ts", `fetch("https://bob:` + placeholder + `@api.example.com?next=/v1/x")`, "consumes http GET / from api.example.com"},
		{"a.py", "requests.get('https://api.example.com?token=" + placeholder + "')\n", "consumes http GET / from api.example.com"},
	} {
		got := contracts(t, c.rel, c.src)
		if got != c.want || strings.Contains(got, placeholder) {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}
}

// TestContracts_AMarkInAPasswordMakesNoBase (Wave VIII-C L1): a ? or a # a
// password holds, written as it is, stands before the @ that ends it, and the
// host is past that @. Before, the host ended at the mark, so the user's name
// and the password up to it were kept as the base of a contract. Such an
// address makes no contract. A mark with no @ after it, or with one past a
// slash, ends a host as before, and so does a password with neither mark. The
// name and the password are spelled in parts, as above.
func TestContracts_AMarkInAPasswordMakesNoBase(t *testing.T) {
	const name, word = "user" + ":", "pa"
	for _, c := range []struct{ rel, src string }{
		{"a.ts", `fetch("https://` + name + word + `#ss` + `@host.example.com/x")`},
		{"a.ts", `fetch("https://` + name + word + `?ss` + `@host.example.com/x")`},
		{"a.ts", `fetch("https://` + name + word + `#ss` + `@host.example.com")`},
		{"a.ts", `fetch("https://user` + `#pa` + `@host.example.com/x")`},
		{"a.py", "requests.get('https://" + name + word + "#ss" + "@host.example.com/x')\n"},
	} {
		if got := contracts(t, c.rel, c.src); got != "" {
			t.Errorf("%s: got %q, want no contract: what stands before the mark is no host", c.src, got)
		}
	}
	for _, c := range []struct{ rel, src, want string }{
		{"a.ts", `fetch("https://` + name + word + `ss` + `@host.example.com/x")`, "consumes http GET /x from host.example.com"},
		{"a.ts", `fetch("https://host.example.com?next=/a@b")`, "consumes http GET / from host.example.com"},
		{"a.ts", `fetch("https://host.example.com/x?to=a@b")`, "consumes http GET /x from host.example.com"},
	} {
		if got := contracts(t, c.rel, c.src); got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}
}

// TestScan_ARubySlashThatClosesNothingLeavesFieldsRead (Wave VIII-C L3): a
// slash that opens no regular expression, read to the file's end for the one
// that would close it, passes fields that close. Before, reaching the file's
// end past any field was taken for a field that never closes, so every string
// after the slash lost its fields: on a last line with no newline after it,
// where the line's end is the file's, and from a slash that starts a line, to
// the end of the file. A field that does not close is told by the reader of
// the field itself (TestScan_ARubyFieldThatNeverClosesIsReadOnce).
func TestScan_ARubySlashThatClosesNothingLeavesFieldsRead(t *testing.T) {
	fields := func(src string) int {
		t.Helper()
		toks, _, err := lex(specFor("a.rb"), src, false)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, tok := range toks {
			if tok.kind == str && tok.fields {
				n++
			}
		}
		return n
	}
	const last = "x = a /b + \"#{c}\""
	if got, with := fields(last), fields(last+"\n"); got != 1 || with != 1 {
		t.Errorf("a last line with no newline after it: %d strings have fields, and %d with one; want 1 and 1", got, with)
	}
	if got := fields("/a#{b}\ns = \"#{c}\"\nt = \"#{d}\"\n"); got != 2 {
		t.Errorf("after a slash that starts a line and closes nowhere: %d strings have fields, want 2", got)
	}
	if got := fields("/a#{b\ns = \"#{c}\"\n"); got != 0 {
		t.Errorf("after a field that never closes: %d strings have fields, want none", got)
	}
}

// TestScan_AByteOrderMarkIsNoPartOfTheFirstToken: the mark an editor writes
// before a file's first byte is passed (X9). Before, its bytes led the first
// token, so an include, an import or a package on the first line was none.
func TestScan_AByteOrderMarkIsNoPartOfTheFirstToken(t *testing.T) {
	for _, c := range []struct{ rel, src, decls, imports string }{
		{"a.c", "#include \"b.h\"\nint z(void);\n", "z", "b.h"},
		{"a.ts", "import { a } from './a';\nexport function z() {}\n", "z", "./a"},
		{"A.java", "package p;\nimport q.R;\nclass A {}\n", "A", "q.R"},
		{"a.rs", "use b::c;\nfn z() {}\n", "z", "b::c"},
		{"a.rb", "#!/usr/bin/env ruby\ndef z\nend\n", "z", ""},
	} {
		plain, err := Scan(c.rel, []byte(c.src))
		if err != nil {
			t.Fatalf("%s: %v", c.rel, err)
		}
		marked, err := Scan(c.rel, []byte(bom+c.src))
		if err != nil {
			t.Fatalf("%s after a byte order mark: %v", c.rel, err)
		}
		if got := quals(c.rel, bom+c.src); got != c.decls || imported(marked) != c.imports || imported(plain) != c.imports {
			t.Errorf("%s after a byte order mark: declarations %q imports %q, want %q and %q", c.rel, got, imported(marked), c.decls, c.imports)
		}
		if len(marked.Decls) == 1 && len(plain.Decls) == 1 && marked.Decls[0].From != plain.Decls[0].From+len(bom) {
			t.Errorf("%s: the declaration starts at byte %d after the mark and %d without it", c.rel, marked.Decls[0].From, plain.Decls[0].From)
		}
	}
}

// angleByWalk is angle as it was before its answers were kept: one walk for
// each bracket, to where it closes or to the end of what it is in.
func angleByWalk(r *reader, i int) int {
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

// readerOf is a reader over the tokens of src, a file at rel.
func readerOf(t *testing.T, rel, src string) *reader {
	t.Helper()
	sp := specFor(rel)
	toks, _, err := lex(sp, src, false)
	if err == nil {
		err = pairs(toks)
	}
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return &reader{sp: sp, src: src, t: toks}
}

// TestAngle_OneWalkAnswersEveryBracketItPasses: an angle bracket that never
// closes is walked from once, and the walk answers for every one it passed
// (X10). Before, a parameter list of names each followed by one was walked to
// its end from each of them, the square of a file's length. The answers kept
// are the ones a walk from each bracket gives, asked in either order.
func TestAngle_OneWalkAnswersEveryBracketItPasses(t *testing.T) {
	const names = 100000
	open := "function f(" + strings.Repeat("a<", names) + "a){}\nfunction z() {}\n"
	r := readerOf(t, "a.ts", open)
	first := 0
	for !r.is(first, "<") {
		first++
	}
	if got := r.angle(first); got != first || len(r.angles) != names {
		t.Fatalf("the first bracket closes at %d and %d brackets are answered, want %d and %d", got, len(r.angles), first, names)
	}
	inTime(t, "a parameter list of angle brackets that never close", func() {
		if got := quals("a.ts", open); got != "f z" {
			t.Errorf("got %q, want %q", got, "f z")
		}
	})

	for _, c := range []struct{ rel, src string }{
		{"a.ts", "const a = x < y > (z); let m: Map<string, Array<Set<number>>> = f<A<B>, C>(b < c, d > e);\nfunction g<T extends U<V>>(a: T<W>) { return a < b && c > d || e<f>(g) }\n"},
		{"a.cpp", "template <class T, class U = std::vector<T>> std::map<T, U<int>> f(a<b, c<d> e, g < h && i > j);\nint x = a < b; int y = c > d;\n"},
		{"a.rs", "fn f<T: A<B>>(a: Vec<Vec<T>>) -> Option<T> where T: C<D<E>> { a < b; c > d }\n"},
		{"A.java", "class A<T extends B<T>> { Map<String, List<T>> m; <U> U f(List<? super U> a) { return a < b ? c : d > e; } }\n"},
	} {
		forward, backward := readerOf(t, c.rel, c.src), readerOf(t, c.rel, c.src)
		for i := range forward.t {
			if got, want := forward.angle(i), angleByWalk(forward, i); got != want {
				t.Errorf("%s: the bracket at token %d closes at %d, a walk from it at %d", c.rel, i, got, want)
			}
			k := len(backward.t) - 1 - i
			if got, want := backward.angle(k), angleByWalk(backward, k); got != want {
				t.Errorf("%s: asked last first, the bracket at token %d closes at %d, a walk from it at %d", c.rel, k, got, want)
			}
		}
	}
}

// TestResolve_ALongNameIsWalkedByNoCall: a module's path past maxSpecBytes
// names no module, and a type's name past it, or of more than maxSegments
// parts, no type (X11). Before, each call walked such a name part by part,
// each part as long as the name. A path of many parts under the cap is still
// looked for by its first ones.
func TestResolve_ALongNameIsWalkedByNoCall(t *testing.T) {
	x := &symIndex{sp: specFor("a.ts"), r: Resolver{Names: map[string]string{"pkg": "u"}, Modules: func(stem string) bool {
		return strings.HasPrefix(stem, "u/")
	}}}
	if stem, ok := x.moduleTS(place{stem: "a", unit: "."}, "pkg/lib"); !ok || stem != "u/lib" {
		t.Fatalf("a package's module is at %q (%v), want u/lib", stem, ok)
	}
	deep := "pkg/" + strings.Repeat("a/", 2*maxSegments) + "x"
	if stem, ok := x.moduleTS(place{stem: "a", unit: "."}, deep); !ok || !strings.HasPrefix(stem, "u/a/") {
		t.Errorf("a path of %d parts under the cap is at %q (%v), want it under u", strings.Count(deep, "/")+1, stem, ok)
	}
	long := "pkg/" + strings.Repeat("a/", maxSpecBytes) + "x"
	if stem, ok := x.moduleTS(place{stem: "a", unit: "."}, long); ok {
		t.Errorf("a path of %d bytes is at %q, want nowhere", len(long), stem)
	}

	m := &module{at: place{stem: "p/C", unit: ".", pkg: "p"}, types: []string{"C"}}
	j := &symIndex{byPkg: map[string][]*module{"p": {m}}, tops: map[string]map[string][]*module{}}
	if at, ok := j.typeNamed(m, "p.C.D"); !ok || at.stem != "p/C" || at.qual != "C.D" {
		t.Fatalf("p.C.D is %+v (%v), want C.D in p/C", at, ok)
	}
	if at, ok := j.typeNamed(m, "p.C"+strings.Repeat(".D", maxSegments)); ok {
		t.Errorf("a name of %d parts is the type %+v, want none", maxSegments+2, at)
	}
	if at, ok := j.typeNamed(m, "p.C."+strings.Repeat("D", maxSpecBytes)); ok {
		t.Errorf("a name past %d bytes is the type %+v, want none", maxSpecBytes, at)
	}
}

package treesit

import (
	"slices"
	"strings"
	"testing"
)

// libCpp is the header the C++ tests call into.
const libCpp = `#ifndef LIB_H
#define LIB_H
namespace net {
int open(int a, int b = 0);
class Conn {
 public:
  Conn(int n);
  static Conn make(int n);
};
struct Row { Row(); };
class Bare {};
}
int help(int a);
#endif
`

// TestCalls_Cpp: a call ends at the declaration the file's own names and
// those of the headers it includes lead to: a function, a method of the
// class around it, whose body may stand outside the class, a name of a
// namespace or a class, by its path, by a using or from inside it, and a
// class made. What a value gives is followed nowhere.
func TestCalls_Cpp(t *testing.T) {
	for _, c := range []struct {
		name, src string // from line 2 of a.cpp
		want      []string
	}{
		{"free functions", "int two(int x) { return help(x); }\nstatic void one(void) { two(1); help(two(2)); }\n",
			[]string{"func:a.one > func:a.two 1 @3", "func:a.one > func:lib.help 1 @3", "func:a.two > func:lib.help 1 @2"}},
		{"the class around it", "class A {\n public:\n  void go() { this->two(1, 2); three(); }\n  void two(int a, int b);\n  void three() {}\n};\n" +
			"void A::two(int a, int b) { three(); help(a); }\n",
			[]string{"method:a.A.go > method:a.A.three 0 @4", "method:a.A.go > method:a.A.two 2 @4",
				"method:a.A.two > func:lib.help 1 @8", "method:a.A.two > method:a.A.three 0 @8"}},
		{"this outside the class", "class A { void one(); void two(int a); };\nvoid A::one() { this->two(1); }\n",
			[]string{"method:a.A.one > method:a.A.two 1 @3"}},
		{"a path", "void f() {\n  net::open(1);\n  net::Conn::make(2);\n  ::help(3);\n  ::net::open(1, 2);\n  net::Conn(4);\n  new net::Row();\n  new net::Bare(1);\n  std::open(1);\n}\n",
			[]string{"func:a.f > class:lib.net.Bare - @9", "func:a.f > func:lib.help 1 @5", "func:a.f > func:lib.net.open 1 @3",
				"func:a.f > method:lib.net.Conn.Conn - @7", "func:a.f > method:lib.net.Conn.make 1 @4", "func:a.f > method:lib.net.Row.Row - @8"}},
		{"a path from the root alone", "namespace in { int help(int a); void f() { ::help(1); } }\n",
			[]string{"func:a.in.f > func:lib.help 1 @2"}},
		{"every name of a namespace", "using namespace net;\nvoid f() { open(1); Conn::make(1); }\n",
			[]string{"func:a.f > func:lib.net.open 1 @3", "func:a.f > method:lib.net.Conn.make 1 @3"}},
		{"names of a namespace", "using net::open;\nusing net::Conn;\nvoid f() { open(1, 2); Conn::make(3); Row(); }\n",
			[]string{"func:a.f > func:lib.net.open 2 @4", "func:a.f > method:lib.net.Conn.make 1 @4"}},
		{"a using of a class is not the file's", "class A { using net::open; };\nvoid f() { open(1); }\n", nil},
		{"the namespace around it", "namespace net {\nvoid f() { open(1); g(); }\nvoid g() {}\n}\nnamespace other {\nvoid h() { open(1); }\n}\n",
			[]string{"func:a.net.f > func:a.net.g 0 @3", "func:a.net.f > func:lib.net.open 1 @3"}},
		{"template arguments", "template <typename T> struct Box { static int of(int a); };\ntemplate <typename T> int pick(T a) { return 0; }\nint f() { return Box<Box<int>>::of(1) + pick<int>(2); }\n",
			[]string{"func:a.f > func:a.pick 1 @4", "func:a.f > method:a.Box.of 1 @4"}},
		{"arguments", "template <typename... T> void f(T... xs) { help(xs...); }\nint g(int a, int b) { return net::open(a < 1, b > 2); }\n" +
			"int k() { return help([](int x, int y) { return x; }(1, 2)); }\n",
			[]string{"func:a.f > func:lib.help - @2", "func:a.g > func:lib.net.open 2 @3", "func:a.k > func:lib.help 1 @4"}},
		{"a field set and a choice", "class B {\n  B(int n);\n  int go(int n) { return n ? two(n) : two(n); }\n  int two(int n);\n  int help;\n  int b_;\n};\n" +
			"B::B(int n) : help(n), b_(two(n)) { }\n",
			[]string{"method:a.B.B > method:a.B.two 1 @9", "method:a.B.go > method:a.B.two 1 @4"}},
		{"a call whose value is used", "A *get(int a);\nvoid f() { get(1)->run(); get(1).run(); }\n",
			[]string{"func:a.f > func:a.get 1 @3"}},
		{"what is followed nowhere", "void f(net::Conn *c, net::Conn d) {\n  c->make(1); d.help(1); one().help(1); c->net::Conn::make(1);\n  gone(1); Conn::make(1); open(1);\n}\n", nil},
	} {
		eq(t, c.name, calledIn("cpp", extract(t, "cpp", []string{"."}, map[string]string{
			"a.cpp": "#include \"lib.h\"\n" + c.src, "lib.h": libCpp})), c.want)
	}
}

// TestCalls_CppIncludes: a name is followed through the headers included, in
// quotes or in angle brackets, and those they include, two that include each
// other too; a header and its source are one module; and a file that
// includes nothing calls no other's. Break: keep no name of an include.
func TestCalls_CppIncludes(t *testing.T) {
	files := map[string]string{
		"a.c":           "#include \"mid.h\"\nint f() { return deep(1); }\n",
		"mid.h":         "#include \"loop.h\"\n#include \"sub/deep.h\"\n",
		"loop.h":        "#include \"mid.h\"\n",
		"sub/deep.h":    "int deep(int a);\n",
		"sub/deep.c":    "int deep(int a) { return a; }\n",
		"none.c":        "int f() { return deep(1) + api(); }\n",
		"sys.c":         "#include <stdio.h>\n#include <api.h>\nint f() { return api(); }\n",
		"include/api.h": "int api(void);\n",
	}
	eq(t, "calls", calledIn("cpp", extract(t, "cpp", []string{"."}, files)), []string{
		"func:a.f > func:sub/deep.deep 1 @2", "func:sys.f > func:include/api.api 0 @3"})
}

// TestCalls_CppAUsingDirectiveIncludesNothing: a using directive names a
// namespace, so a header of the same name that no file includes is not read
// for it, in the file or in a header it does include; one included is. Break:
// follow every star of a file as an include.
func TestCalls_CppAUsingDirectiveIncludesNothing(t *testing.T) {
	const util = "namespace util { int helper(int a); }\nint top(int a);\n"
	const body = "using namespace util;\nint f() { return top(1) + helper(1); }\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"in the file", map[string]string{"a.cpp": body, "util.h": util}, nil},
		{"in a header", map[string]string{"a.cpp": "#include \"mid.h\"\n" + body, "mid.h": "using namespace util;\n", "util.h": util}, nil},
		{"included too", map[string]string{"a.cpp": "#include \"util.h\"\n" + body, "util.h": util},
			[]string{"func:a.f > func:util.top 1 @3", "func:a.f > func:util.util.helper 1 @3"}},
	} {
		eq(t, c.name, calledIn("cpp", extract(t, "cpp", []string{"."}, c.files)), c.want)
	}
}

// cppUncalled declares, casts and measures, and calls run alone.
const cppUncalled = `#include "b.h"
int run(int a);
struct S {
  S(int n) : n_(n) {}
  virtual int size() const = 0;
  int get() const noexcept { return 1; }
  operator bool() const { return true; }
  int n_;
};
__attribute__((run(1))) void g();
void f(long n) {
  if (n) {} while (0) {} switch (1) {} for (;;) {}
  sizeof(n); alignof(n); decltype(n) k; int(n);
  static_cast<long>(n); reinterpret_cast<long>(n);
  struct L { L() : x(1), y(2) {} int tool() { return x; } void run(int); };
  S size(1);
  S *tool(int);
  [[run(1)]] int q = 0;
}
auto h() -> int { return run(1); }
TEST(run, tool) { run(2); }
`

// TestCalls_CppDeclaresNothingItCalls: a prototype, a definition, a method of
// a class written inside a body, an object made from values, a field set, an
// operator that is a word, a cast, an attribute and a macro with a body are
// no calls, though a header declares a function of each name. Break: drop
// what tells one of them.
func TestCalls_CppDeclaresNothingItCalls(t *testing.T) {
	eq(t, "calls", calledIn("cpp", extract(t, "cpp", []string{"."}, map[string]string{"a.cpp": cppUncalled,
		"b.h": "int tool(int a);\nint size(int a);\nint x(int a);\nint y(int a);\nint L(int a);\nint TEST(int a, int b);\n"})),
		[]string{"a.cpp > func:a.run 1 @21", "func:a.h > func:a.run 1 @20"})
}

// cppLocals hides help in each f and not in any g.
const cppLocals = `#include "lib.h"
int f1(int (*help)(int)) { return help(1); }
int f2(F help) { return help(1); }
int f3() { auto help = g; return help(1); }
int f4() { for (auto &help : xs) { help(1); } return 0; }
int f5() { try { } catch (E &help) { help(1); } return 0; }
auto f6 = [](F help) { return help(1); };
int f7() { F *a = 0, *help = 0; return help(1); }
int f8() { F help(2); return help(1); }
int f9() { auto [a, help] = g; return help(1); }
int g1() { { F help; } return help(1); }
int g2(int n) { return n * help(1); }
int g3(); int g4(F help); int g5() { return help(1); }
int g6() { return run([](F help) { return 1; }, help(1)); }
`

// TestCalls_ACppLocalIsNotTheHeaders: a parameter, a variable, a pointer to
// a function, or a loop's or a catch's name hides the function of its name
// inside its scope and nowhere past it. Break: take no local in, or let one
// last to the file's end.
func TestCalls_ACppLocalIsNotTheHeaders(t *testing.T) {
	eq(t, "calls", calledIn("cpp", extract(t, "cpp", []string{"."}, map[string]string{"a.cpp": cppLocals, "lib.h": libCpp})),
		[]string{"func:a.g1 > func:lib.help 1 @11", "func:a.g2 > func:lib.help 1 @12", "func:a.g5 > func:lib.help 1 @13",
			"func:a.g6 > func:lib.help 1 @14"})
}

// TestCalls_CppIsReadOnce: calls nested to a depth no walk by calls of itself
// would stand are each read, with the same arguments; and no prefix of a file
// panics the reader of calls.
func TestCalls_CppIsReadOnce(t *testing.T) {
	const deep = 20000
	src := "int f(int a, int b) { return " + strings.Repeat("f(1, ", deep) + "1" + strings.Repeat(")", deep) + "; }\n"
	f, err := scanFile("a.cpp", []byte(src), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != deep || slices.ContainsFunc(f.calls, func(c Call) bool { return c.Name != "f" || c.Argc != 2 }) {
		t.Errorf("%d calls, want %d of f with two arguments", len(f.calls), deep)
	}
	for _, src := range []string{cppSource, cppUncalled, cppLocals} {
		for i := range src {
			if f, err := scanFile("a.cpp", []byte(src[:i]), true); err == nil && f.Lang != "cpp" {
				t.Fatalf("a prefix of %d bytes read as %q", i, f.Lang)
			}
		}
	}
}

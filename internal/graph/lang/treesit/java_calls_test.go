package treesit

import (
	"slices"
	"strings"
	"testing"
)

// poolJava is what the Java tests call in another package.
const poolJava = `package com.x.db;
public class Pool {
  public Pool(int n) {}
  public static Pool open(String s, int n) { return null; }
  public static void shut() {}
  public static class Builder { public static void with(int n) {} }
}
`

// TestCalls_Java: a call ends at the method the file's own names lead to:
// one of a class around it, one of a type imported, by its name, with every
// name of its package or as a static member, or of a type of the package,
// which no import names; and a class made, at its constructor or, where none
// is written, at the class.
func TestCalls_Java(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"the class around it", "class A {\n  void one() { two(1, 2); this.three(); }\n  void two(int a, int b) {}\n  void three() {}\n  class In { void four() { three(); } }\n}\n",
			[]string{"method:com/x/A.A.In.four > method:com/x/A.A.three 0 @7", "method:com/x/A.A.one > method:com/x/A.A.three 0 @4", "method:com/x/A.A.one > method:com/x/A.A.two 2 @4"}},
		{"an import", "import com.x.db.Pool;\nclass A {\n  Pool p = new Pool(1);\n  void f() { Pool.open(\"a\", 1); new Pool.Builder(); Pool.Builder.with(3); }\n}\n",
			[]string{"com/x/A.java > method:com/x/db/Pool.Pool.Pool 1 @5",
				"method:com/x/A.A.f > class:com/x/db/Pool.Pool.Builder 0 @6", "method:com/x/A.A.f > method:com/x/db/Pool.Pool.Builder.with 1 @6",
				"method:com/x/A.A.f > method:com/x/db/Pool.Pool.open 2 @6"}},
		{"every name of a package", "import java.util.*;\nimport com.x.db.*;\nclass A {\n  void f() { Pool.shut(); }\n}\n",
			[]string{"method:com/x/A.A.f > method:com/x/db/Pool.Pool.shut 0 @6"}},
		{"a static import", "import static com.x.db.Pool.open;\nclass A {\n  void f() { open(\"a\", 1); shut(); }\n}\n",
			[]string{"method:com/x/A.A.f > method:com/x/db/Pool.Pool.open 2 @5"}},
		{"every static name", "import static com.x.db.Pool.*;\nclass A {\n  void f() { shut(); Builder.with(1); }\n}\n",
			[]string{"method:com/x/A.A.f > method:com/x/db/Pool.Pool.Builder.with 1 @5", "method:com/x/A.A.f > method:com/x/db/Pool.Pool.shut 0 @5"}},
		{"the package", "class A {\n  void f() { Util.help(1); new Util(); Second.go(); Face.of(); }\n}\n",
			[]string{"method:com/x/A.A.f > class:com/x/Util.Util 0 @4", "method:com/x/A.A.f > method:com/x/Face.Face.of 0 @4",
				"method:com/x/A.A.f > method:com/x/Util.Second.go 0 @4", "method:com/x/A.A.f > method:com/x/Util.Util.help 1 @4"}},
		{"a name written whole", "class A {\n  void f() { com.x.db.Pool.shut(); }\n}\n",
			[]string{"method:com/x/A.A.f > method:com/x/db/Pool.Pool.shut 0 @4"}},
		{"type arguments", "class A {\n  <T> T g(T a) { return a; }\n  void f() { this.<String>g(null); g(Util.<Integer, Long>help(1)); new Box<Map<A, A>>(1, 2) {}; }\n}\nclass Box<T> { Box(int a, int b) {} }\n",
			[]string{"method:com/x/A.A.f > method:com/x/A.A.g 1 @5", "method:com/x/A.A.f > method:com/x/A.Box.Box 2 @5", "method:com/x/A.A.f > method:com/x/Util.Util.help 1 @5"}},
		{"a library's type of the package's name", "import org.other.Util;\nclass A {\n  void f() { Util.help(1); new Util(); }\n}\n", nil},
		{"what is followed nowhere", "class A {\n  Util u;\n  void f() { u.help(1); super.help(1); g().help(1); this.u.help(1); help(1); }\n}\n", nil},
	} {
		eq(t, c.name, calledIn("java", extract(t, "java", []string{"."}, map[string]string{
			"com/x/A.java":       "package com.x;\n\n" + c.src,
			"com/x/Util.java":    "package com.x;\nclass Util { static int help(int a) { return a; } }\nclass Second { static void go() {} }\n",
			"com/x/Face.java":    "package com.x;\ninterface Face { static void of() {} }\n",
			"com/x/db/Pool.java": poolJava,
		})), c.want)
	}
}

// TestCalls_JavaAPackageOfTwoUnits: of two types of one whole name, the one
// of the caller's own unit is called, and one only another unit has is found
// there.
func TestCalls_JavaAPackageOfTwoUnits(t *testing.T) {
	const util = "package p;\nclass Util { static void help() {} }\n"
	recs := extract(t, "java", []string{"a", "b"}, map[string]string{
		"a/p/Util.java": util, "b/p/Util.java": util, "a/p/Only.java": "package p;\nclass Only { static void go() {} }\n",
		"b/p/B.java": "package p;\nclass B {\n  void f() { Util.help(); Only.go(); }\n}\n"})
	eq(t, "calls", calledIn("java", recs), []string{
		"sym:java:b:method:p/B.B.f > sym:java:a:method:p/Only.Only.go 0 @3",
		"sym:java:b:method:p/B.B.f > sym:java:b:method:p/Util.Util.help 0 @3"})
}

// TestCalls_JavaDeclaresNothingItCalls: a method declared, in the file's own
// types or in a class written inside a body, an annotation and a keyword are
// no calls; and a name such a class declares is not the method's of the
// class around it, inside that class and nowhere past it.
func TestCalls_JavaDeclaresNothingItCalls(t *testing.T) {
	src := `package com.x;
@Mark(1)
class A {
  @Mark(2) void run() {}
  int go() throws E { return 1; }
  int Mark(int a) { return a; }
  void f() {
    if (true) {} while (false) {} synchronized (this) {}
    Object o = new Object() {
      public void run() {}
      int go() throws E { run(); return this.go(); }
    };
    interface L { int go(); int[] run(); }
    class Local { Local() {} }
    new Local();
  }
  void g() { run(); }
}
class Local {}
`
	eq(t, "calls", calledIn("java", extract(t, "java", []string{"."}, map[string]string{"com/x/A.java": src})),
		[]string{"method:com/x/A.A.g > method:com/x/A.A.run 0 @17"})
}

// TestCalls_AJavaLocalIsNoType: a variable hides the type of its name inside
// its scope and nowhere past it, and hides no method, whose names are apart.
// Break: take no local in, let one last to the class's end, or let one hide
// a bare call.
func TestCalls_AJavaLocalIsNoType(t *testing.T) {
	src := `package p;
class A {
  void f1(Util Util) throws E { Util.help(); }
  void f2() { Util.help(); }
  void f3() { try { } catch (E | F Util) { Util.help(); } }
  void f4(List<Util> xs) { for (final var Util : xs) { Util.help(); } }
  void f5() { run(Util -> Util.help(), 1); }
  void f6() { run((a, Util) -> { Util.help(); }); }
  void f7() { Map<A, Util> Util = null; Util.help(); }
  void f8() { int a = 1, Util = 2; Util.help(); }
  void f9(Object o) { if (o instanceof A Util && Util.help()) { } }
  void g1() { run(Util -> 1, Util.help()); }
  void g2(Map<Util, A> m, @Mark Util u) { Util.help(); }
  void g3() { { Util Util = null; } Util.help(); }
  void g4() { int size = size(); }
  int size() { return 0; }
}
`
	got := calledIn("java", extract(t, "java", []string{"."}, map[string]string{
		"p/A.java": src, "p/Util.java": "package p;\nclass Util { static void help() {} }\n"}))
	eq(t, "calls", got, []string{
		"method:p/A.A.f2 > method:p/Util.Util.help 0 @4",
		"method:p/A.A.g1 > method:p/Util.Util.help 0 @12",
		"method:p/A.A.g2 > method:p/Util.Util.help 0 @13",
		"method:p/A.A.g3 > method:p/Util.Util.help 0 @14",
		"method:p/A.A.g4 > method:p/A.A.size 0 @15",
	})
}

// TestCalls_JavaIsReadOnce: calls nested to a depth no walk by calls of
// itself would stand are each read, with the same arguments; and no prefix
// of a file panics the reader of calls.
func TestCalls_JavaIsReadOnce(t *testing.T) {
	const deep = 20000
	src := "class A { int f(int a, int b) { return " + strings.Repeat("f(1, ", deep) + "1" + strings.Repeat(")", deep) + "; } }\n"
	f, err := scanFile("A.java", []byte(src), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != deep || slices.ContainsFunc(f.calls, func(c Call) bool { return c.Name != "f" || c.Argc != 2 }) {
		t.Errorf("%d calls, want %d of f with two arguments", len(f.calls), deep)
	}
	for i := range javaSource {
		if f, err := scanFile("A.java", []byte(javaSource[:i]), true); err == nil && f.Lang != "java" {
			t.Fatalf("a prefix of %d bytes read as %q", i, f.Lang)
		}
	}
}

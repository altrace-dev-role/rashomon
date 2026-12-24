package treesit

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

// longName is a name one byte past maxQualBytes.
var longName = strings.Repeat("a", maxQualBytes+1)

// TestH1_AQualifiedNamePastTheCapIsRefused: a declaration's qualified name
// spells its scope again, and a name of many parts one more for each, so a
// file may ask for the square of its length in names. Each form reads at the
// cap and is refused past it with its line.
// Break: drop the cap from add or under, or the count from seg, and a row
// reads a file it must not.
func TestH1_AQualifiedNamePastTheCapIsRefused(t *testing.T) {
	parts := func(n int, part string) string { return strings.Repeat(part, n) }
	for _, c := range []struct{ name, rel, at, over string }{
		{"c++ namespace parts", "a.cpp", "namespace " + parts(maxSegments-1, "a::") + "a { void f(); }",
			"namespace " + parts(maxSegments, "a::") + "a { void f(); }"},
		{"c++ namespace name", "a.cpp", "namespace " + longName[:maxQualBytes-2] + " { void f(); }",
			"namespace " + longName + " { void f(); }"},
		{"c++ nested namespaces", "a.cpp", "namespace " + longName[:maxQualBytes/2] + " { namespace b { void f(); } }",
			"namespace " + longName[:maxQualBytes/2] + " { namespace " + longName[:maxQualBytes/2] + " { void f(); } }"},
		{"c++ class name", "a.cpp", "class " + longName[:maxQualBytes-2] + " { void f(); };", "class " + longName + " { void f(); };"},
		{"c++ qualified function", "a.cpp", "void " + parts(maxSegments, "A::") + "f() {}", "void " + parts(maxSegments+1, "A::") + "f() {}"},
		{"c++ operator", "a.cpp", "struct S { S operator" + parts(8, "+") + "(S); };",
			"struct S { S operator" + parts(maxQualBytes, "+") + "(S); };"},
		{"typescript namespace parts", "a.ts", "namespace " + parts(maxSegments-1, "a.") + "a { function f() {} }",
			"namespace " + parts(maxSegments, "a.") + "a { function f() {} }"},
		{"typescript class name", "a.ts", "class " + longName[:maxQualBytes-2] + " { f() {} }", "class " + longName + " { f() {} }"},
		{"ruby module parts", "a.rb", "module " + parts(maxSegments-1, "A::") + "A\n  def f; end\nend\n",
			"module " + parts(maxSegments, "A::") + "A\n  def f; end\nend\n"},
		{"ruby class name", "a.rb", "class A" + longName[:maxQualBytes-3] + "\n  def f; end\nend\n", "class A" + longName + "\n  def f; end\nend\n"},
		{"ruby operator", "a.rb", "class A\n  def <=>(o); end\nend\n", "def " + parts(maxQualBytes+1, "+") + "(o); end\n"},
		{"java class name", "a.java", "class " + longName[:maxQualBytes-2] + " { void f() {} }", "class " + longName + " { void f() {} }"},
		{"php class name", "a.php", "<?php class " + longName[:maxQualBytes-2] + " { function f() {} }",
			"<?php class " + longName + " { function f() {} }"},
		{"rust module name", "a.rs", "mod " + longName[:maxQualBytes-2] + " { fn f() {} }", "mod " + longName + " { fn f() {} }"},
	} {
		if f, err := Scan(c.rel, []byte("\n"+c.at)); err != nil || len(f.Decls) == 0 {
			t.Errorf("%s, at the cap: %d declarations, %v; want it read", c.name, len(f.Decls), err)
		}
		if Calls(c.rel, []byte("\n"+c.at)) == nil {
			t.Errorf("%s, at the cap: Calls does not read it", c.name)
		}
		var refused ParseError
		f, err := Scan(c.rel, []byte("\n"+c.over))
		if !errors.As(err, &refused) || !strings.Contains(refused.Why, "qualified name") || refused.Line != 2 {
			t.Errorf("%s, past the cap: %v; want a refusal of the qualified name at line 2", c.name, err)
		}
		if len(f.Decls) != 0 {
			t.Errorf("%s, past the cap: %d declarations of a file refused", c.name, len(f.Decls))
		}
	}
}

// TestH1_ALongNameCostsItsLengthOnce: the megabyte a file may hold, spent on
// one qualified name or on one long name around many declarations, is read
// in memory of the file's order. Before, each part copied the parts before
// it and each declaration its whole scope: tens of gigabytes for one file.
// Break: join a scope with + where under does, and a row allocates past the
// bound.
func TestH1_ALongNameCostsItsLengthOnce(t *testing.T) {
	const size = maxSourceBytes - 64
	fill := func(head, part, tail string) string {
		return head + strings.Repeat(part, (size-len(head)-len(tail))/len(part)) + tail
	}
	around := func(head, open, member, shut string) string {
		return fill(head+strings.Repeat("a", size/2)+open, member, shut)
	}
	for _, c := range []struct{ name, rel, src string }{
		{"c++ namespace parts", "a.cpp", fill("namespace ", "a::", "a { void f(); }")},
		{"c++ qualified function", "a.cpp", fill("void ", "A::", "f() {}")},
		{"c++ operator", "a.cpp", fill("struct S { S operator", "+", "(S); };")},
		{"c++ long namespace", "a.cpp", around("namespace ", " {", "int f();", "}")},
		{"c++ long class", "a.cpp", around("class ", " {", "struct b{};", "};")},
		{"typescript namespace parts", "a.ts", fill("namespace ", "a.", "a { function f() {} }")},
		{"typescript long class", "a.ts", around("class ", " {", "f(){}", "}")},
		{"typescript long namespace", "a.ts", around("namespace ", " {", "class b{}", "}")},
		{"ruby module parts", "a.rb", fill("module ", "A::", "A\nend\n")},
		{"ruby operator", "a.rb", fill("def ", "+", "(o); end\n")},
		{"ruby long class", "a.rb", around("class A", "\n", "def f; end\n", "end\n")},
		{"java long class", "a.java", around("class ", " {", "class b{}", "}")},
		{"php long class", "a.php", around("<?php class ", " {", "function f(){}", "}")},
		{"rust long module", "a.rs", around("mod ", " {", "mod b{}", "}")},
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := Scan(c.rel, []byte(c.src))
		Calls(c.rel, []byte(c.src))
		runtime.ReadMemStats(&after)
		var refused ParseError
		if !errors.As(err, &refused) || !strings.Contains(refused.Why, "qualified name") {
			t.Errorf("%s: %v; want a refusal of the qualified name", c.name, err)
		}
		if got := after.TotalAlloc - before.TotalAlloc; got > 1<<30 {
			t.Errorf("%s: %d MiB allocated to read %d bytes; want under 1024", c.name, got>>20, len(c.src))
		}
	}
}

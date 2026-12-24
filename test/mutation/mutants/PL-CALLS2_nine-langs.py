# PL-CALLS2: calls read by name in Java, PHP, Ruby, and C and C++. Each ends
# at the declaration the file's imports, its uses, the files it requires or
# the headers it includes lead to, and the class around it; never at what a
# local, a field or a nearer class hides; and never at a name being declared.
# A Ruby declaration's span runs to the end that closes it, so a call is under
# the def that holds it. Each break below is one of those undone.
J = "internal/graph/lang/treesit/java_calls.go"
m("PL-CALLS2 a library's type does not hide the package's", J,
  "\t\treturn out\n\t}\n\tif t := x.topOf(m, m.at.pkg, head); t != nil {",
  "\t}\n\tif t := x.topOf(m, m.at.pkg, head); t != nil {", "TestCalls_Java$")
m("PL-CALLS2 a java variable hides no type", J,
  "if c.until[hidden] > i {", "if false && c.until[hidden] > i {", "TestCalls_AJavaLocalIsNoType")
m("PL-CALLS2 a type of another unit is taken before the caller's own", J,
  "if o.at.unit == m.at.unit {", "if false && o.at.unit == m.at.unit {", "TestCalls_JavaAPackageOfTwoUnits")

P = "internal/graph/lang/treesit/php_calls.go"
m("PL-CALLS2 a class with no name has the outer class's this", P,
  "if own && c.until[innerPHP] > i {", "if false && own && c.until[innerPHP] > i {", "TestCalls_PHPDeclaresNothingItCalls")
m("PL-CALLS2 a use of a function brings in none", P,
  "case bound && b.name != \"\" && !parted && function:", "case false && bound && b.name != \"\" && !parted && function:",
  "TestCalls_PHP$")
m("PL-CALLS2 of two classes of one name the first is taken", P,
  "if all := x.tops[ns][name]; len(all) > 1 {", "if all := x.tops[ns][name]; false && len(all) > 1 {",
  "TestCalls_PHPOfTwoClassesOfOneName")

m("PL-CALLS2 a ruby span ends where its name does", "internal/graph/lang/treesit/ruby.go",
  "if o.span >= 0 && o.span < len(w.f.spans) {", "if false && o.span >= 0 && o.span < len(w.f.spans) {",
  "TestScan_RubySpansEndWithTheirBlocks")
m("PL-CALLS2 a file required gives no name", "internal/graph/lang/treesit/ruby.go",
  "if w.named != nil { // what", "if false && w.named != nil { // what", "TestCalls_RubyRequires")
m("PL-CALLS2 a nearer ruby class hides none further out", "internal/graph/lang/treesit/ruby_calls.go",
  "ok || scope == \"\" {", "false && ok || scope == \"\" {", "TestCalls_Ruby$")

C = "internal/graph/lang/treesit/cpp_calls.go"
m("PL-CALLS2 a header included gives no name", C,
  "for _, im := range r.f.Imports {", "for _, im := range r.f.Imports[:0] {", "TestCalls_CppIncludes")
m("PL-CALLS2 a call in a product is a declaration", C,
  "(k == i-1 || slices.Contains(", "(true || k == i-1 || slices.Contains(", "TestCalls_ACppLocalIsNotTheHeaders")
m("PL-CALLS2 a c++ parameter hides its name to the file's end", C,
  "out.block.to = c.t[open].pair", "out.block.to = max(len(c.t), c.t[open].pair)", "TestCalls_ACppLocalIsNotTheHeaders")
m("PL-CALLS2 a field set is a call", C,
  "c.named[k-1] = true", "c.named[k-1] = false", "TestCalls_Cpp$")
m("PL-CALLS2 a method outside its class has no this", C,
  "d.Kind != \"class\" && d.Kind != \"type\" {", "false && d.Kind != \"class\" && d.Kind != \"type\" {", "TestCalls_Cpp$")
m("PL-CALLS2 a pack is one argument", C,
  "if c.is(i, \"...\") {", "if false && c.is(i, \"...\") {", "TestCalls_Cpp$")
m("PL-CALLS2 a class's using is the whole file's", "internal/graph/lang/treesit/cpp.go",
  "} else if class == \"\" {", "} else if true || class == \"\" {", "TestCalls_Cpp$")

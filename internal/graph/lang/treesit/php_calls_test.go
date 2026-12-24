package treesit

import (
	"slices"
	"strings"
	"testing"
)

// libPHP is what the PHP tests call: a namespace under another, one of the
// caller's own, and a file of no namespace that one more requires.
var libPHP = map[string]string{
	"src/Db/Pool.php": `<?php
namespace App\Db;
class Pool {
  public function __construct($n) {}
  public static function open($s, $n) {}
}
class Row {}
interface Face { public static function of(); }
`,
	"src/Db/fns.php": "<?php\nnamespace App\\Db;\nfunction connect($a) {}\nfunction close() {}\n",
	"src/Util.php":   "<?php\nnamespace App;\nclass Util { static function help($a) {} }\nfunction tool() {}\n",
	"lib/help.php":   "<?php\nfunction help($a) {}\nfunction close() {}\nclass Old { static function make() {} }\n",
	"boot.php":       "<?php\nrequire 'lib/help.php';\nrequire 'src/A.php';\n",
}

// TestCalls_PHP: a call ends at the declaration the file's own names lead
// to: a method of the class around it, a static method of a class or a class
// made, at its constructor or, where none is written, at the class, and a
// function; by a use, under its own name or another, by the namespace, by
// the whole name, or by the files required. What a value gives, and what an
// attribute holds, is followed nowhere.
func TestCalls_PHP(t *testing.T) {
	for _, c := range []struct {
		name, src string // from line 3 of src/A.php, in the namespace App
		want      []string
	}{
		{"the class around it", "class A {\n  function one($x) { $this->two(1, 2); $this?->three(); }\n  function two($a, $b) { self::four(...$a); static::three(); }\n" +
			"  function three() { return new self(); }\n  static function four() { return new static; }\n}\n",
			[]string{"method:src/A.A.four > class:src/A.A 0 @7", "method:src/A.A.one > method:src/A.A.three 0 @4", "method:src/A.A.one > method:src/A.A.two 2 @4",
				"method:src/A.A.three > class:src/A.A 0 @6", "method:src/A.A.two > method:src/A.A.four - @5", "method:src/A.A.two > method:src/A.A.three 0 @5"}},
		{"a use, an alias and a group", "use App\\Db\\Pool;\nuse App\\Db\\Row as R;\nuse App\\Db\\{Pool as P, Face};\nfunction f() {\n  Pool::open('a', 1);\n  new R;\n  $p = new P(1);\n  Face::of();\n}\n",
			[]string{"func:src/A.f > class:src/Db/Pool.Row 0 @8", "func:src/A.f > method:src/Db/Pool.Face.of 0 @10",
				"func:src/A.f > method:src/Db/Pool.Pool.__construct 1 @9", "func:src/A.f > method:src/Db/Pool.Pool.open 2 @7"}},
		{"a use of a function", "use function App\\Db\\connect;\nuse function App\\Db\\{connect as c, close};\nuse App\\Db\\{Row, function connect as d};\nconnect(1);\n" +
			"function f() { c(1, 2); }\nfunction g() { d(); close(); }\n",
			[]string{"func:src/A.f > func:src/Db/fns.connect 2 @7", "func:src/A.g > func:src/Db/fns.close 0 @8", "func:src/A.g > func:src/Db/fns.connect 0 @8",
				"src/A.php > func:src/Db/fns.connect 1 @6"}},
		{"a use of a constant", "use const App\\Db\\connect;\nconnect(1);\n", nil},
		{"a name written whole or in part", "use App\\Db;\nfunction f() { \\App\\Db\\Pool::open(1, 2); }\nfunction g() { Db\\Pool::open(1, 2); return Db\\connect(1); }\nfunction h() { return \\App\\Db\\connect(1); }\n",
			[]string{"func:src/A.f > method:src/Db/Pool.Pool.open 2 @4", "func:src/A.g > func:src/Db/fns.connect 1 @5",
				"func:src/A.g > method:src/Db/Pool.Pool.open 2 @5", "func:src/A.h > func:src/Db/fns.connect 1 @6"}},
		{"the namespace", "function f() { Util::help(1); new Util(); tool(); strlen('a'); }\n",
			[]string{"func:src/A.f > class:src/Util.Util 0 @3", "func:src/A.f > func:src/Util.tool 0 @3", "func:src/A.f > method:src/Util.Util.help 1 @3"}},
		{"a file required", "require_once __DIR__ . '/../lib/help.php';\nfunction f() { help(1); \\close(); \\Old::make(); new \\Old; }\n",
			[]string{"func:src/A.f > class:lib/help.Old 0 @4", "func:src/A.f > func:lib/help.close 0 @4", "func:src/A.f > func:lib/help.help 1 @4",
				"func:src/A.f > method:lib/help.Old.make 0 @4"}},
		{"a file a required one requires", "require '../boot.php';\nfunction f() { help(2); }\n",
			[]string{"func:src/A.f > func:lib/help.help 1 @4"}},
		{"a file nothing requires", "help(1);\n\\Old::make();\nOld::make();\nNowhere::go();\n", nil},
		{"a library's class of the namespace's name", "use Vendor\\Util;\nUtil::help(1);\nnew Util();\n", nil},
		{"an attribute", "#[Util(1), Route(tool())]\nfunction f() { #[Pure(new Util)] fn() => 1; tool(); }\n",
			[]string{"func:src/A.f > func:src/Util.tool 0 @4"}},
		{"comparisons part arguments", "function f($a, $b) { Util::help($a < 1, $b > -1); }\n",
			[]string{"func:src/A.f > method:src/Util.Util.help 2 @3"}},
		{"what is followed nowhere", "class A {\n  public $u;\n  function help() {}\n  function tool() {}\n  function f($tool, $u) {\n" +
			"    $tool(); $this->u->help(); $this->f()->help(); $u->help(); parent::help(); $u::help();\n" +
			"    $this->$tool(); new $tool; new $this->help(1); Util::$tool(); Util::X::help();\n  }\n}\n", nil},
	} {
		files := map[string]string{"src/A.php": "<?php\nnamespace App;\n" + c.src}
		for rel, text := range libPHP {
			files[rel] = text
		}
		eq(t, c.name, calledIn("php", extract(t, "php", []string{"."}, files)), c.want)
	}
}

// TestCalls_PHPDeclaresNothingItCalls: a function or a method declared, a
// closure and a keyword are no calls. A class with no name has a this of its
// own, inside its braces and not among what it is made with; and a function
// written inside a body is no other file's.
func TestCalls_PHPDeclaresNothingItCalls(t *testing.T) {
	src := `<?php require 'b.php';
function run() {}
function go() {}
class A {
  function run() {}
  function &list($a) {}
  function f() {
    if (1) {} elseif (2) {} while (0) {} foreach ([] as $x) {} switch (1) {} isset($x); exit(1);
    $g = function ($a) use ($x) { return $a; }; $h = fn($a) => $a; $m = match(1) { default => 1 };
    $this->list(1);
    $o = new class($this->run()) extends A {
      function go() { $this->run(); self::run(); return new self(); }
    };
    go();
  }
  function g() { function tool() {} tool(); $this->run(); }
}
`
	eq(t, "calls", calledIn("php", extract(t, "php", []string{"."}, map[string]string{"a.php": src, "b.php": "<?php\nfunction tool() {}\n"})), []string{
		"method:a.A.f > func:a.go 0 @14",
		"method:a.A.f > method:a.A.list 1 @10",
		"method:a.A.f > method:a.A.run 0 @11",
		"method:a.A.g > method:a.A.run 0 @16",
	})
}

// TestCalls_PHPOfTwoClassesOfOneName: of two files that state one class, the
// one its name lies at by the layout is called, though the other is read
// first. Break: take the first of the namespace.
func TestCalls_PHPOfTwoClassesOfOneName(t *testing.T) {
	const pool = "<?php\nnamespace App\\Db;\nclass Pool { static function open() {} }\n"
	eq(t, "calls", calledIn("php", extract(t, "php", []string{"."}, map[string]string{
		"a/Pool.php": pool, "src/Db/Pool.php": pool, "tests/T.php": "<?php\nnamespace Tests;\nuse App\\Db\\Pool;\nPool::open();\n"})),
		[]string{"tests/T.php > method:src/Db/Pool.Pool.open 0 @4"})
}

// TestCalls_PHPIsReadOnce: calls nested to a depth no walk by calls of
// itself would stand are each read, with the same arguments, and so are
// classes with no name; and no prefix of a file panics the reader of calls.
func TestCalls_PHPIsReadOnce(t *testing.T) {
	const deep = 20000
	src := "<?php\nfunction f($a, $b) {}\nfunction g() { return " + strings.Repeat("f(1, ", deep) + "1" + strings.Repeat(")", deep) + "; }\n"
	f, err := scanFile("a.php", []byte(src), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != deep || slices.ContainsFunc(f.calls, func(c Call) bool { return c.Name != "f" || c.Argc != 2 }) {
		t.Errorf("%d calls, want %d of f with two arguments", len(f.calls), deep)
	}
	src = "<?php\n$a = " + strings.Repeat("new class(", deep) + strings.Repeat(") {}", deep) + ";\n"
	if f, err = scanFile("a.php", []byte(src), true); err != nil || len(f.calls) != 0 {
		t.Errorf("classes with no name: %d calls, %v; want none", len(f.calls), err)
	}
	for i := range phpSource {
		if f, err := scanFile("a.php", []byte(phpSource[:i]), true); err == nil && f.Lang != "php" {
			t.Fatalf("a prefix of %d bytes read as %q", i, f.Lang)
		}
	}
}

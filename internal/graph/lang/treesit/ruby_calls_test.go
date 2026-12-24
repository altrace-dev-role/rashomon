package treesit

import (
	"slices"
	"strings"
	"testing"
)

// libRuby is what the Ruby tests call.
const libRuby = `class Pool
  def initialize(n)
    @n = n
  end
end
class Row; end
module Net
  class Conn
    def initialize(a, b) end
  end
  def self.open(a) end
end
def help(a)
  a
end
`

// TestCalls_Ruby: a call ends at the declaration the file's own names lead
// to: a method of the class around it, a class made, at its initialize or,
// where none is written, at the class, a method of a module, and a function
// of a file required. It starts at the def whose body holds it. What a value
// gives, and a name that may be a variable, is followed nowhere.
func TestCalls_Ruby(t *testing.T) {
	for _, c := range []struct {
		name, src string // from line 2 of lib/a.rb
		want      []string
	}{
		{"the class around it", "class A\n  def one(x)\n    self.two(1, 2)\n    three()\n  end\n  def two(a, b)\n    help(1)\n  end\n  def three; self.two(*a); end\nend\none(1)\n",
			[]string{"method:lib/a.A.one > method:lib/a.A.three 0 @5", "method:lib/a.A.one > method:lib/a.A.two 2 @4",
				"method:lib/a.A.three > method:lib/a.A.two - @10", "method:lib/a.A.two > func:lib/b.help 1 @8"}},
		{"a class made and a module's method", "def f\n  Pool.new(1)\n  Pool.new 1\n  Row.new\n  Net::Conn.new(1, 2)\n  Net::open(1)\n  Net.open(1)\nend\n",
			[]string{"func:lib/a.f > class:lib/b.Row 0 @5", "func:lib/a.f > method:lib/b.Net.Conn.initialize 2 @6",
				"func:lib/a.f > method:lib/b.Net.open 1 @7", "func:lib/a.f > method:lib/b.Pool.initialize 1 @3"}},
		{"a class made with no parentheses", "x = Pool.new 1\n", []string{"lib/a.rb > method:lib/b.Pool.initialize - @2"}},
		{"self made", "class A\n  def self.make\n    self.new(1)\n  end\nend\n", []string{"method:lib/a.A.make > class:lib/a.A 1 @4"}},
		{"the names around a constant", "module Net\n  class Peer\n    def go(x)\n      Conn.new(x, 1)\n      ::Row.new\n      ::Conn.new(1)\n    end\n  end\nend\n",
			[]string{"method:lib/a.Net.Peer.go > class:lib/b.Row 0 @6", "method:lib/a.Net.Peer.go > method:lib/b.Net.Conn.initialize 2 @5"}},
		{"a nearer class hides one further out", "module M\n  class Net; end\n  def self.f\n    Net.open(1)\n  end\nend\n", nil},
		{"a local", "def f(help)\n  help(1)\nend\ndef g\n  help = 2\n  help(1)\nend\ndef h\n  each { |help| help(1) }\n  each do |a, help| help(1) end\n" +
			"  begin; go(); rescue E => help; help(1); end\nend\ndef k\n  help = help(1)\nend\ndef m\n  help =~ 1\n  help(1)\nend\n",
			[]string{"func:lib/a.k > func:lib/b.help 1 @15", "func:lib/a.m > func:lib/b.help 1 @19"}},
		{"a block's parameter ends with it", "def f(x)\n  x.each do |help|\n    help(1)\n  end\n  help(2)\nend\n",
			[]string{"func:lib/a.f > func:lib/b.help 1 @6"}},
		{"arguments", "def a1; help(a: 1, \"b\": 2, :c => 3); end\ndef a2; help(1, x, &blk); end\ndef a3; help(*x); end\n" +
			"def a4; help(each do |a, b| a end, 2); end\ndef a5; help([1, 2], { a: 1 }); end\ndef a6; help(1, **o); end\n",
			[]string{"func:lib/a.a1 > func:lib/b.help 1 @2", "func:lib/a.a2 > func:lib/b.help 2 @3", "func:lib/a.a3 > func:lib/b.help - @4",
				"func:lib/a.a4 > func:lib/b.help 2 @5", "func:lib/a.a5 > func:lib/b.help 2 @6", "func:lib/a.a6 > func:lib/b.help - @7"}},
		{"what is followed nowhere", "def f(x)\n  send(:help, x)\n  @help.call(1)\n  y = { help:(1), \"help\": 2 }\n  x.help(1)\n  x&.help(1)\n  help\n  help 1\n" +
			"  g().help(1)\n  x.Pool.new(1)\n  self.class.new(1)\n  Pool.missing(1)\n  if (x) then yield(1) end\n  def help(a) end\n  def self.open(a) end\nend\n", nil},
	} {
		files := map[string]string{"lib/a.rb": "require_relative 'b'\n" + c.src, "lib/b.rb": libRuby}
		eq(t, c.name, calledIn("ruby", extract(t, "ruby", []string{"."}, files)), c.want)
	}
}

// TestCalls_RubyRequires: a name is followed through the files required, by a
// path from the file or from lib, and those they require, two that require
// each other too; and into none that is not. Break: keep no name of requires.
func TestCalls_RubyRequires(t *testing.T) {
	files := map[string]string{
		"lib/b.rb": libRuby,
		"a.rb":     "require_relative 'mid'\nhelp(1)\n",
		"mid.rb":   "require_relative './a'\nrequire_relative './lib/b'\n",
		"boot.rb":  "require 'b'\nPool.new(1)\n",
		"none.rb":  "require 'json'\nhelp(1)\nPool.new(1)\nNet::Conn.new(1, 2)\n",
	}
	eq(t, "calls", calledIn("ruby", extract(t, "ruby", []string{"."}, files)), []string{
		"a.rb > func:lib/b.help 1 @2", "boot.rb > method:lib/b.Pool.initialize 1 @2"})
}

// TestScan_RubySpansEndWithTheirBlocks: the span a call is placed by runs to
// the end that closes the declaration, as the declaration does. Break: widen
// the declaration alone.
func TestScan_RubySpansEndWithTheirBlocks(t *testing.T) {
	f, err := scanFile("lib/a.rb", []byte(rbSource), true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.spans, f.Decls) {
		t.Errorf("spans:\n%+v\nwant the declarations:\n%+v", f.spans, f.Decls)
	}
}

// TestCalls_RubyIsReadOnce: calls and blocks nested to a depth no walk by
// calls of itself would stand are each read, with the same arguments; and no
// prefix of a file panics the reader of calls. Each parenthesis closes on a
// line of its own: the lexer looks back from one that closes on its line.
func TestCalls_RubyIsReadOnce(t *testing.T) {
	const deep = 20000
	for _, c := range []struct {
		name, src string
		argc      int
	}{
		{"calls", "def g\n  " + strings.Repeat("f(1, ", deep) + "1" + strings.Repeat("\n)", deep) + "\nend\n", 2},
		{"blocks", "def g\n  " + strings.Repeat("f(1) { |a| ", deep) + strings.Repeat("}", deep) + "\nend\n", 1},
	} {
		f, err := scanFile("a.rb", []byte(c.src), true)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(f.calls) != deep || slices.ContainsFunc(f.calls, func(k Call) bool { return k.Name != "f" || k.Argc != c.argc }) {
			t.Errorf("%s: %d calls, want %d of f with %d arguments", c.name, len(f.calls), deep, c.argc)
		}
	}
	src := rbSource + libRuby
	for i := range src {
		if f, err := scanFile("a.rb", []byte(src[:i]), true); err == nil && f.Lang != "ruby" {
			t.Fatalf("a prefix of %d bytes read as %q", i, f.Lang)
		}
	}
}

package treesit

import (
	"strings"
	"testing"
)

// quals is a file's declarations by name, or its refusal.
func quals(rel, src string) string {
	f, err := Scan(rel, []byte(src))
	if err != nil {
		return err.Error()
	}
	var out []string
	for _, d := range f.Decls {
		out = append(out, d.Qual)
	}
	return strings.Join(out, " ")
}

// TestScan_WhereATokenEnds: what a slash, a percent sign, a dollar or a
// quote opens depends on the token before it. Each row is a form found in
// published code whose bracket, quote or keyword is none, and the
// declaration after it is read as the language's own parser reads it.
func TestScan_WhereATokenEnds(t *testing.T) {
	for _, c := range []struct{ name, rel, src, want string }{
		{"a raw name", "a.rs", "fn r#type(r#in: u8) {}\nstruct r#S;\nfn z() {}\n", "r#type r#S z"},
		{"an operator's def", "a.rb", "class T\n def /(x); f(x) end\n def %(x) x end\n def `(x) x end\n def <<(x) x end\n def z; end\nend\n", "T T.% T.` T.<< T.z"},
		{"an operator's alias", "a.rb", "class T\n alias / +\n alias add %\n undef `\n def z; end\nend\n", "T T.z"},
		{"an operator called by its name", "a.rb", "def a; x./(2) + y.%(3) end\ndef z; end\n", "a z"},
		{"an operator's symbol", "a.rb", "alias_method :%, :at\nmemberwise(:/, x)\nf(:`, :[]=, :<<)\ndef z; end\n", "z"},
		{"no symbol after a key", "a.rb", "x = {\"a\":/'/, \"b\":%w[']}\ndef z; end\n", "z"},
		{"a global named by a mark", "a.rb", "a = $' + $` + $\"\nb = [$/, $&, $1, $$]\ndef z; end\n", "z"},
		{"a regular expression over lines", "a.rb", "R = /a ( # it's\n  [\"'] )/x\ndef z; end\n", "R z"},
		{"a slash in a field of one", "a.rb", "f(/#{a.split(\"/\")[0]}/)\ndef z; end\n", "z"},
		{"a character that is a quote", "a.rb", "x = [?\", ?\\\", ?']\ndef z; end\n", "z"},
		{"a regular expression in a string's field", "a.rb", "x = \"\\\"#{p.gsub(/[`$\"}]/, '')}\\\"\"\ndef z; end\n", "z"},
		{"a here-document's numbered word", "a.rb", "x = <<EOS1\nEOS\nif '\nEOS1\ndef z; end\n", "z"},
		{"a setter without parentheses", "a.rb", "class T\n def a= b\n  @a = b\n end\n def self.c= d\n  @c = d\n end\n def []= k, v\n end\nend\n", "T T.a= T.c= T.[]="},
		{"a method of a named object", "a.rb", "module A\n def A::b(x) x end\n def A.c; end\nend\n", "A A.b A.c"},
		{"a regular expression in a template", "a.ts", "const a = `${s.replace(/[`}\"]/g, '')}`;\nfunction z() {}\n", "a z"},
		{"a comment in a template", "a.ts", "const a = `${b // it's }\n}`;\nfunction z() {}\n", "a z"},
		{"a here-document's numbered word", "a.php", "<?php\n$x = <<<EOT1\nEOT\nit's\nEOT1;\nfunction z() {}\n", "z"},
		{"an attribute of the file", "a.rs", "#![cfg(all(\n  a,\n  b))]\nfn z() {}\n", "z"},
		{"a script's first line", "a.rs", "#!/usr/bin/env run(\nfn z() {}\n", "z"},
		{"a string over lines that end in two bytes", "a.js", "f('a\\\r\nb(');\r\nfunction z() {}\r\n", "z"},
		{"a macro alone on its line", "a.cpp", "NS_BEGIN\nNS_TWO\ntemplate <class T>\nstruct A { void f(); };\nNS_END\n\nnamespace b {\nvoid z();\n}\n", "A A.f b.z"},
		{"a type alone on its line", "a.c", "BOOL\nWINAPI\na(int b)\n{\n}\nvoid z(void);\n", "a z"},
		{"a friend with a body", "a.cpp", "class A {\n friend bool operator==(A a, A b) { return true; }\n void z() {}\n friend class B;\n void y();\n};\n", "A A.z A.y"},
		{"a structure named twice", "a.h", "typedef struct a { int x; } b;\ntypedef struct { int x; } c;\ntypedef struct d *e;\ntypedef struct f { int x; } f;\n", "a b c e f"},
		{"each branch of a conditional", "a.cpp", "#ifdef W\nvoid a() {}\n#elif V\nvoid b() {}\n#else\n#if 0\n}\n#else\nvoid c() {}\n#endif\n#endif\nvoid z();\n", "a b c z"},
		{"a branch that ends in a body", "a.c", "#ifdef W\nvoid a(void) {\n#else\nvoid b(void) {\n#endif\n}\nvoid c(void)\n#ifdef W\n{ x(); }\n#else\n{ y(); }\n#endif\nvoid z(void);\n", "a c z"},
		{"a later branch that ends in a body", "a.c", "#ifdef W\nvoid a(void);\n#else\nvoid b(void) {\n#endif\nvoid z(void);\n", "a z"},
		{"a branch left out with a note", "a.h", "#if 0 /* for the editor */\n}\n#endif\n#if 0 // too\n}\n#endif\nvoid z(void);\n", "z"},
		{"a body after its parameters", "a.rb", "def a(x) /([#{x}])/n end\ndef self.b(x) %w[(] end\ndef z; end\n", "a b z"},
		{"a loop's do on a later line", "a.rb", "until a == 0 or\n  b do\n x\nend\nwhile a(1,\n 2) do\nend\nwhile a\n  &.b do\nend\ndef z; end\n", "z"},
		{"a do that is not the loop's", "a.rb", "while a\n  b do\n  end\nend\nuntil a; b do\n  end\nend\ndef z; end\n", "z"},
		{"a body that starts with a colon", "a.rb", "def a?\n  ::X if y\nend\ndef b\n  ::Y\nend\n", "a? b"},
		{"a regular expression as a statement", "a.js", "function a(r) { for (let e in r) /[\"(]/.test(e); if (r) /'/.test(r); return (r) / 2 / 'x'.length }\nfunction z() {}\n", "a z"},
		{"a keyword alone on its line", "a.js", "var\n/* note */\na = 1,\n  b = 2;\nlet\nc;\n", "a b c"},
		{"a name of one mark", "a.js", "var a = 1\n$(function () { b() })\nvar $ = 2\nvar z = $\n", "a $ z"},
		{"a type named from the root", "a.rb", "module A\n module ::Kernel\n  def j; end\n end\n class ::A::B < C\n  def k; end\n end\n def z; end\nend\n", "A Kernel Kernel.j A.B A.B.k A.z"},
		{"a statement that ends in a keyword", "a.ts", "type A = () => void\ntype B = 1\nconst c = {} as const\ntype D = 2\n", "A B c D"},
		{"commas of an imported type", "a.d.ts", "declare const a: import(\"x\").Y<B, C, never>;\ndeclare const z: number;\n", "a z"},
		{"commas of a call's type arguments", "a.ts", "const a = new Map<string, [B, C]>([\n]), b = f<A, c, d>(1), z = x < y;\n", "a b z"},
		{"an element with no name", "a.tsx", "const a = () => <>it's {b && <>{' '}that's (</>} (</>;\nfunction z() {}\n", "a z"},
		{"commas of a call an arrow returns", "a.ts", "const a = () => f<B<C>, D>(1), z = () => 2;\n", "a z"},
	} {
		if got := quals(c.rel, c.src); got != c.want {
			t.Errorf("%s (%s): got %q, want %q", c.name, c.rel, got, c.want)
		}
	}
}

// TestScan_WhatACallGives: a name set to what a function gives where it
// stands is no function, whatever its arguments; one set to the function is.
func TestScan_WhatACallGives(t *testing.T) {
	f, err := Scan("a.js", []byte("var A = function (b) { return b }(c);\nvar B = function (b) {\n}\nconst C = async (x) => { };\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := shown(f), "var A 1-1\nfunc B 2-3 (b)\nfunc C 4-4 (x)\n"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

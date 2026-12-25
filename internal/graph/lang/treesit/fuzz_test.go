package treesit

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// relFor is the name of a file of the language, and of the suffix, n picks.
func relFor(n uint8) string {
	var all []string
	for i := range specs {
		all = append(all, specs[i].suffixes...)
	}
	return "a" + all[int(n)%len(all)]
}

// suffixAt is the n that relFor gives a file named a and then suffix for.
func suffixAt(suffix string) uint8 {
	for n := uint8(0); ; n++ {
		if relFor(n) == "a"+suffix {
			return n
		}
	}
}

// quickest is the least time read takes for src in tries tries: a machine that
// is busy makes one try slow, and a reading of the square makes every one.
func quickest(tries int, read func(string), src string) time.Duration {
	best := time.Duration(1 << 62)
	for range tries {
		start := time.Now()
		read(src)
		best = min(best, time.Since(start))
	}
	return best
}

// scanInvariants fails t where a file read, or one of its tokens, says what no
// file can: a place out of the file, a declaration that ends before it starts,
// or more contracts than there are strings to read them from.
func scanInvariants(t *testing.T, rel, src string) {
	t.Helper()
	toks, _, err := lex(specFor(rel), src, !strings.HasSuffix(rel, "ts"))
	strs, was := 0, 0
	for i, tok := range toks {
		if tok.at < was || tok.end < tok.at || tok.end > len(src) || tok.line < 1 || tok.col < 0 || int(tok.paren) > len(toks) {
			t.Fatalf("%s: token %d is %+v, after byte %d of %d", rel, i, tok, was, len(src))
		}
		was = tok.end
		if tok.kind == str {
			strs++
		}
	}
	f, serr := scanFile(rel, []byte(src), true)
	if err != nil && serr == nil {
		t.Fatalf("%s: read, and its tokens are refused: %v", rel, err)
	}
	if serr != nil && len(f.Decls)+len(f.Contracts)+len(f.Imports)+len(f.calls) > 0 {
		t.Fatalf("%s: refused (%v) and holds %+v", rel, serr, f)
	}
	lines, tables := 1+strings.Count(src, "\n"), 0
	for _, d := range f.Decls {
		if d.From < 0 || d.To < d.From || d.To > len(src) || d.Line < 1 || d.End > lines || !plain(d.Name) && d.Name == "" {
			t.Fatalf("%s: declaration %+v of a file of %d bytes and %d lines", rel, d, len(src), lines)
		}
	}
	for _, c := range f.Contracts {
		if c.Kind == kindTable {
			tables++
		}
		if c.At < 0 || c.At >= len(src) || len(c.Name) > maxContractBytes || len(c.Method) > maxMethodBytes || strings.Contains(c.Base, "@") {
			t.Fatalf("%s: contract %+v of a file of %d bytes", rel, c, len(src))
		}
	}
	// A string is one route's path, or one method of a list; a method called on
	// a route's result, or a verb with no string, is a token of its own.
	if n := len(f.Contracts) - tables; n > strs+len(toks) || tables > len(src) {
		t.Fatalf("%s: %d contracts and %d tables from %d strings", rel, n, tables, strs)
	}
	for _, c := range f.calls {
		if c.At < 0 || c.At >= len(src) || c.Argc < -1 || c.Name == "" {
			t.Fatalf("%s: call %+v of a file of %d bytes", rel, c, len(src))
		}
	}
}

// FuzzScanBounded: whatever the bytes of a file of any language, reading it
// ends without a panic, every place it names is in the file, and four times a
// repeated part costs about four times as much. Half a second is let pass, so
// that a small input's noise is no failure.
func FuzzScanBounded(f *testing.F) {
	for _, s := range []struct{ suffix, head, unit, tail string }{
		{".rb", "/", `\/`, "\n"},
		{".rb", "x", ` /\/`, "\n"},
		{".rb", "", `"#{<<A}" `, "\nA\n"},
		{".rb", "", "class A; def f(a, b: 1) = 1\n", "end\n"},
		{".ts", "const ", "a=x=>1,", "b=1;\n"},
		{".tsx", "const a = <b c={`", "${d}", "`}>e</b>;\n"},
		{".ts", "", "fetch(a,{method:'POST'});app.get('/x',h);", "\n"},
		{".py", "", `app.route("/a",methods=["GET",`, "\n"},
		{".py", "", "@bp.route('/a')\ndef f(a, *b): return f'{a}{b!r}'\n", ""},
		{".java", "class A {", "@Get(\"/a\") void f(){}\n", "}\n"},
		{".java", "import a.*;\nclass A { ", "@KafkaListener(", "\n"},
		{".rs", "use a::{b, c::*};\n", "fn f<'a>(x: &'a T) -> T {}\n", "impl T { }\n"},
		{".cpp", "using namespace q;\n", "int A::f(){ g<h>(1); }\n", "#if X\n#endif\n"},
		{".cpp", "x = f(", `R"a" `, ");\n"},
		{".php", "<?php namespace A; use B\\C;\n", "#[Get('/x')] function f($a = 1) { return \"{$a}\"; }\n", "?>\n"},
	} {
		f.Add(suffixAt(s.suffix), s.head, s.unit, s.tail)
	}
	f.Fuzz(func(t *testing.T, n uint8, head, unit, tail string) {
		if len(head)+len(unit)+len(tail) > 4<<10 {
			return
		}
		rel := relFor(n)
		grown := func(size int) string {
			if unit == "" {
				return head + tail
			}
			return head + strings.Repeat(unit, size/len(unit)+1) + tail
		}
		scanInvariants(t, rel, head+unit+tail)
		read := func(src string) { scanFile(rel, []byte(src), true) } //nolint:errcheck // a refusal is an answer
		small, large := grown(8<<10), grown(32<<10)
		const slack = 500 * time.Millisecond
		if quickest(1, read, large) >= slack {
			if a, b := quickest(3, read, small), quickest(3, read, large); b > 8*a+slack {
				t.Errorf("%s: %d bytes took %v and %d took %v; want the time to grow as the file does", rel, len(small), a, len(large), b)
			}
		}
	})
}

// moved is f with every place in it n bytes on.
func moved(f File, n int) File {
	f.Decls = append([]Decl(nil), f.Decls...)
	for i := range f.Decls {
		f.Decls[i].From, f.Decls[i].To = f.Decls[i].From+n, f.Decls[i].To+n
	}
	f.Contracts = append([]Contract(nil), f.Contracts...)
	for i := range f.Contracts {
		f.Contracts[i].At += n
	}
	return f
}

// FuzzScanAgreesWithCalls: a file is read alike with its calls and without,
// refusals among it, but for the calls themselves; and a byte order mark
// before it moves what it holds by the mark's length and changes nothing else.
func FuzzScanAgreesWithCalls(f *testing.F) {
	for _, s := range [][2]string{
		{".ts", "import { a } from './a';\nexport function f(x = 1) { a(x); return `${f(2)}`; }\nfetch('https://h/x');\n"},
		{".rb", "require 'a'\nclass A\n  def f(a) = g(a)\n  def g(a); f(/#{a}/); end\nend\n"},
		{".java", "package p;\nimport q.*;\n@Controller(\"/a\") class A<T> { @Get(\"/b\") void f(int a) { g(new B<>()); } }\n"},
		{".rs", "use a::b as c;\nmod m { pub fn f(x: u8) { c(|a, b| a); } }\nimpl m::T { fn g(&self) { self.g() } }\n"},
		{".cpp", "#include \"a.h\"\nnamespace n { class A { A(int a) : b(a) {} void f(); }; }\nvoid n::A::f() { g<int>(1); }\n"},
		{".php", "<html><?php namespace A; class B { function f() { $this->f(); new B; } } ?></html>"},
		{".py", "import a\n@app.get('/x')\ndef f(a, b=1):\n    db.execute('SELECT a FROM t')\n"},
		{".h", bom + "int f(void);\n"},
		{".rb", "end\n"},
	} {
		f.Add(suffixAt(s[0]), s[1])
	}
	f.Fuzz(func(t *testing.T, n uint8, src string) {
		rel := relFor(n)
		without, err := Scan(rel, []byte(src))
		with, cerr := scanFile(rel, []byte(src), true)
		with.calls, with.binds, with.exports, with.spans = nil, nil, nil, nil
		if !reflect.DeepEqual(err, cerr) || !reflect.DeepEqual(without, with) {
			t.Fatalf("%s: %q\nwithout calls: %+v, %v\nwith them: %+v, %v", rel, src, without, err, with, cerr)
		}
		if strings.HasPrefix(src, bom) {
			return // a second mark is text
		}
		marked, merr := Scan(rel, []byte(bom+src))
		if want := moved(without, len(bom)); !reflect.DeepEqual(err, merr) || !reflect.DeepEqual(moved(marked, 0), want) {
			t.Fatalf("%s: %q\nafter a byte order mark: %+v, %v\nwant: %+v, %v", rel, src, marked, merr, want, err)
		}
	})
}

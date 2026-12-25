package pylite

import (
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// grown is head, unit repeated until it holds size bytes or so, and tail: the
// shape of every file that has cost more than its length. The parts are cut
// so that what the fuzzer makes long is the repeat.
func grown(head, unit, tail string, size int) string {
	if unit == "" {
		return head + tail
	}
	return head + strings.Repeat(unit, size/len(unit)+1) + tail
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

// scales fails t when four times the repeats cost read much more than four
// times the time. Half a second is let pass, so a small input's noise is no
// failure: what is looked for is seconds for a file of 32 KiB.
func scales(t *testing.T, head, unit, tail string, read func(string)) {
	t.Helper()
	small, large := grown(head, unit, tail, 8<<10), grown(head, unit, tail, 32<<10)
	const slack = 500 * time.Millisecond
	if quickest(1, read, large) < slack {
		return
	}
	a, b := quickest(3, read, small), quickest(3, read, large)
	if b > 8*a+slack {
		t.Errorf("%d bytes took %v and %d took %v; want the time to grow as the file does", len(small), a, len(large), b)
	}
}

// FuzzOverlayBounded: whatever the bytes of a file, it is read without a
// panic, it writes no more records than its length lets, none of a name past
// its bound, and four times a repeated part costs about four times as much.
func FuzzOverlayBounded(f *testing.F) {
	for _, s := range [][3]string{
		{"def f():\n x#\r", "a(", "\n"},
		{"def f():\n    aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ":", "\n"},
		{"def f():\n    with aaaaaaaaaaaaaaaaaaaa", " as b", "\n"},
		{"class C:\n    def m(self):\n        pass\ndef f():\n    x = C()\n", "    x = C()\n    x.m()\n", ""},
		{"class X:\n    pass\nclass Y(X):\n    pass\nclass A(X", ",Y", "):\n    def f(self):\n        self.m()\n"},
		{"class C0:\n    def m(self):\n        pass\n", "class C1(C0):\n    def f(self):\n        super().m()\n", ""},
		{"q = f(\"\"\"SELECT\n", "FROM a.b\n", "\"\"\")\n"},
		{"r = R(prefix='/a')\n", "@r.get('/x')\ndef g(a, *b, c=1): return g(a)\n", ""},
		{"requests.get('https://u:", "p/", "@h/x')\n"},
		{"def f(a=lambda x, y: 0) -> A | None:\n", "    def g():\n        nonlocal a\n", "    a()\n"},
		{"", "from a import (b as c,\n", ")\n"},
		{"x = f'", "{a:{b}}", "'\n"},
	} {
		f.Add(s[0], s[1], s[2])
	}
	r := Resolver{Units: []Unit{{Path: "u"}}, Modules: map[string]string{"m": "u"}}
	f.Fuzz(func(t *testing.T, head, unit, tail string) {
		if len(head)+len(unit)+len(tail) > 4<<10 {
			return
		}
		scales(t, head, unit, tail, func(src string) {
			recs, _ := r.Overlay("u/x.py", []byte(src), graph.RevCommit("c1"), 1)
			if most := 8 + maxClasses*len(src); len(recs) > most {
				t.Fatalf("%d records from %d bytes; want at most %d", len(recs), len(src), most)
			}
			for _, q := range sqlTables(src) {
				if !tableName(q.name) || q.start < 1 || q.line < q.start || q.line > 1+strings.Count(src, "\n") {
					t.Fatalf("table %+v; want a name kept as it is, on a line of the file", q)
				}
			}
			for _, c := range contracts(src) {
				if len(c.name) > 2*maxContractName || strings.Contains(c.base, "@") || c.line < 1 {
					t.Fatalf("contract %+v; want a bounded name and no user or password", c)
				}
			}
		})
	})
}

// deepest is how deep the brackets of src nest and whether they balance, read
// by a stack rather than balanced's one count.
func deepest(src string) (int, bool) {
	var open []byte
	deep := 0
	for _, c := range []byte(src) {
		switch c {
		case '(', '[', '{':
			open = append(open, c)
			deep = max(deep, len(open))
		case ')', ']', '}':
			if len(open) == 0 {
				return deep, false
			}
			open = open[:len(open)-1]
		}
	}
	return deep, len(open) == 0
}

// FuzzBlankAndBrackets: blank moves no byte, keeps every line end, and writes
// nothing but a space over what it takes out; and balanced, which reads what
// blank leaves, passes a file only where its brackets balance and nest no
// deeper than maxBrackets, which is what bounds how often a call is read.
func FuzzBlankAndBrackets(f *testing.F) {
	for _, src := range []string{
		"", "x = 'a(' # b(\ny = [1]\n", "x#\r((", "f'{a[\"(\"]:{b}}' (", "'''a\r\n(''' )", "rb'\\'(' {", "\"\\\r\n(\"", "f'{'{", "# \\\r(\n)",
		strings.Repeat("(", 201) + strings.Repeat(")", 201), "#\r" + strings.Repeat("[", 300) + strings.Repeat("]", 300), "'\xff(", "f'{{(}}'",
	} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		got := blank(src)
		if len(got) != len(src) {
			t.Fatalf("blank(%q) is %d bytes; want %d", src, len(got), len(src))
		}
		for i := range len(src) {
			end := src[i] == '\n' || src[i] == '\r'
			if got[i] != src[i] && (end || got[i] != ' ') {
				t.Fatalf("blank(%q) has %q at %d; want the byte or a space, and a line end kept", src, got[i], i)
			}
		}
		deep, whole := deepest(got)
		if err := balanced(got); (err == nil) != (whole && deep <= maxBrackets) {
			t.Fatalf("balanced(%q) = %v; its brackets nest %d deep, and balance: %v", got, err, deep, whole)
		}
	})
}

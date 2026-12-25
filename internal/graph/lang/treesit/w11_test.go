package treesit

import (
	"strings"
	"testing"
)

// w11Names is the qualified names a file declares, in the order read.
func w11Names(t *testing.T, rel, src string) string {
	t.Helper()
	f, err := Scan(rel, []byte(src))
	if err != nil {
		t.Fatalf("%s: %v in\n%s", rel, err, src)
	}
	var out []string
	for _, d := range f.Decls {
		out = append(out, d.Qual)
	}
	return strings.Join(out, " ")
}

// TestW11M16_AWordAfterADotIsAValue: a word of the language is an attribute's
// name after a dot, so the slash after it divides, and what follows is read.
// The word alone still asks for a value, where a slash opens an expression.
// Break: take the word for the statement's wherever it stands.
func TestW11M16_AWordAfterADotIsAValue(t *testing.T) {
	const after = "\nfunction g() {}\n"
	for _, c := range []struct{ src, want string }{
		{"f(x.default / 2); function a() {} h(1 / 3);" + after, "a g"},
		{"f(x?.in / 2); function a() {} h(1 / 3);" + after, "a g"},
		{"f(x.return! / 2); function a() {} h(1 / 3);" + after, "a g"},
		{"function f(s) { return /[{]/.test(s) }" + after, "f g"},
		{"f(typeof /[{]/);" + after, "g"},
	} {
		for _, rel := range []string{"a.ts", "a.tsx", "a.js"} {
			if got := w11Names(t, rel, c.src); got != c.want {
				t.Errorf("%s: declares %q, want %q, of\n%s", rel, got, c.want, c.src)
			}
		}
	}
}

// TestW11M17_ABodyIsLookedForOnce: declarations with no body and no semicolon,
// a file of them, are each looked for a body from where the last search ended.
// What is found is what a search of its own finds, up to the same end and up to
// another. Break: keep no answer; give the answer of another end.
func TestW11M17_ABodyIsLookedForOnce(t *testing.T) {
	for rel, unit := range map[string]string{"a.ts": "interface A\n", "A.java": "interface A\n", "a.rs": "trait A\n", "a.cpp": "struct A\n"} {
		src := strings.Repeat(unit, maxSourceBytes/len(unit)-16)
		t.Run(rel, func(t *testing.T) {
			inTime(t, rel, func() {
				if _, err := scanFile(rel, []byte(src), true); err != nil {
					t.Error(err)
				}
			})
		})
	}

	const src = "a b < c > d ( e { } ) f { g } h ; i j { k } l m < n { o } p"
	fresh := func() *reader {
		sp := specFor("a.ts")
		toks, _, err := lex(sp, src, false)
		if err != nil || pairs(toks) != nil {
			t.Fatal(err)
		}
		return &reader{sp: sp, src: src, t: toks}
	}
	kept := fresh()
	for end := len(kept.t) + 1; end >= 0; end-- {
		for i := len(kept.t); i >= 0; i-- {
			if got, want := kept.body(i, end), fresh().body(i, end); got != want {
				t.Errorf("from %d to %d: %d, want %d", i, end, got, want)
			}
		}
	}
}

// TestW11L9_ACallWithTypeArgumentsInRust: the arguments of helper::<u8>(x) are
// a call's, and a path is one of its last name alone. Break: take the two colons
// for what ends the name.
func TestW11L9_ACallWithTypeArgumentsInRust(t *testing.T) {
	src := "fn f() { helper::<u8>(x, y); a::many::<Vec<u8>>(x); v.collect::<A>(); b::c; d::<u8>; }\n"
	calls := Calls("a.rs", []byte(src))
	for name, want := range map[string]int{"helper": 2, "many": 1, "collect": 0} {
		if got, ok := calls[strings.Index(src, name)]; !ok || got != want {
			t.Errorf("%s: %d arguments, a call %v, want %d", name, got, ok, want)
		}
	}
	for _, name := range []string{"a::", "b::", "c;", "d::", "u8>;"} {
		if got, ok := calls[strings.Index(src, name)]; ok {
			t.Errorf("%s is a call of %d arguments, want none", name, got)
		}
	}
}

// TestW11L10_ATagWithTypeArguments: the bracket that closes a tag's type
// arguments does not close the tag, so the element closes and the file's others
// are read as elements. Where nothing closes them the file is read in time.
// Break: read the name and its arguments as the tag's attributes.
func TestW11L10_ATagWithTypeArguments(t *testing.T) {
	const rest = "function g() { return <p>it's {h()} here</p>; }\nfunction i() {}\n"
	for _, tag := range []string{
		"<Select<string> v={x} />", "<Select<string>>don't</Select>", "<A.B<Map<K, V>, 'a>b'> v=\"1\" />",
		"<Select<(a: K) => V> v={x}><b /></Select>", "<Select v={a > b} />",
	} {
		src := "function f() { return " + tag + "; }\n" + rest
		if got := w11Names(t, "a.tsx", src); got != "f g i" {
			t.Errorf("%s: declares %q, want f g i", tag, got)
		}
	}
	for _, unit := range []string{"<a<<>", "<a<b ", "<a<'>"} {
		src := "x = <a>" + strings.Repeat(unit, maxSourceBytes/len(unit)-16)
		inTime(t, unit, func() { _, _ = Scan("a.tsx", []byte(src)) })
	}
}

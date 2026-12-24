package treesit

import (
	"errors"
	"strings"
	"testing"
)

// specBytes is the bytes the paths of f's imports spell.
func specBytes(f File) int {
	n := 0
	for _, im := range f.Imports {
		n += len(im.Spec)
	}
	return n
}

// TestRT63_H1_AnImportsPathIsBounded: a path spelled token by token (a Rust
// use, a PHP name, a Java import) is kept to maxSpecBytes, and the paths of
// one file together to maxSourceBytes. Before, each token copied what the
// tokens before it spelled, the square of a long path, and the names in a
// use's braces each spelled the path before the braces again: two thousand
// names behind a path of four thousand bytes were eight megabytes of paths
// from a file of eight thousand bytes. A path past the bound is no import,
// what stands in its braces brings nothing in, and the declarations after it
// are read as before. Break: spell a path with no bound, and every row keeps
// what it must not.
func TestRT63_H1_AnImportsPathIsBounded(t *testing.T) {
	long := strings.Repeat("a", maxSpecBytes-96)
	for _, c := range []struct {
		name, rel, src string
		imports        string // "" for none, "*" for some the bound cuts short
	}{
		{"rust: a path under the bound", "a.rs", "use " + strings.Repeat("a::", 1000) + "b;\nfn z() {}\n", strings.Repeat("a::", 1000) + "b"},
		{"rust: a path past the bound", "a.rs", "use " + strings.Repeat("a::", 2000) + "b;\nuse c::d;\nfn z() {}\n", "c::d"},
		{"rust: braces behind a path past the bound", "a.rs", "use " + long + "::" + long + "::{b, c};\nfn z() {}\n", ""},
		{"rust: many names behind one long path", "a.rs", "use " + long + "::{" + strings.Repeat("b,", 2000) + "};\nfn z() {}\n", "*"},
		{"java: an import past the bound", "A.java", "import " + strings.Repeat("p.", 3000) + "C;\nimport q.D;\nclass z {}\n", "q.D"},
		{"java: a package past the bound", "A.java", "package " + strings.Repeat("p.", 3000) + "q;\nimport q.D;\nclass z {}\n", "q.D"},
		{"php: a name past the bound", "a.php", "<?php\nuse " + strings.Repeat(`A\`, 3000) + "B;\nuse C\\D;\nfunction z() {}\n", `C\D`},
		{"php: a namespace past the bound", "a.php", "<?php\nnamespace " + strings.Repeat(`A\`, 3000) + "B;\nuse C\\D;\nfunction z() {}\n", `C\D`},
		{"php: a group behind a name past the bound", "a.php", "<?php\nuse " + long + `\` + long + `\{B, C};` + "\nfunction z() {}\n", ""},
		{"php: many names behind one long name", "a.php", "<?php\nuse " + long + `\{` + strings.Repeat("B, ", 2000) + "C};\nfunction z() {}\n", "*"},
		{"php: a group", "a.php", "<?php\nuse A\\{B, C as D, function e};\nfunction z() {}\n", `A\B A\C A\e`},
	} {
		f, err := Scan(c.rel, []byte(c.src))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(f.Decls) != 1 || f.Decls[0].Name != "z" || f.Package != "" {
			t.Errorf("%s: package %d bytes, declarations %+v; want no package and z alone", c.name, len(f.Package), f.Decls)
		}
		if got := imported(f); c.imports != "*" && got != c.imports {
			t.Errorf("%s: imports of %d bytes in all, the first 40 %q; want %q", c.name, len(got), got[:min(len(got), 40)], c.imports)
		}
		if n := len(f.Imports); c.imports == "*" && (n == 0 || n >= 2000 || specBytes(f) > maxSourceBytes) {
			t.Errorf("%s: %d imports spell %d bytes; want some, and no more than the %d a file may hold", c.name, n, specBytes(f), maxSourceBytes)
		}
		if got := Calls(c.rel, []byte(c.src)); got == nil {
			t.Errorf("%s: Scan reads it and Calls does not", c.name)
		}
	}
}

// TestRT63_M2_AnImportPastTheBoundEndsNowhere: an import a reader takes
// whole from a string is as long as the file may be, and each place it may
// lie at is spelled as long. One past maxSpecBytes is looked for nowhere,
// and the import after it as before. Break: drop the skip in imported, and
// the long path is asked after.
func TestRT63_M2_AnImportPastTheBoundEndsNowhere(t *testing.T) {
	var asked []string
	r := Resolver{Of: "ts", Units: []string{"."}, Modules: func(stem string) bool { asked = append(asked, stem); return stem == "m" }}
	at := place{stem: "a", unit: ".", units: []string{"."}}
	long := "./" + strings.Repeat("d/", maxSpecBytes) + "m"
	got := r.imported(specFor("a.ts"), at, File{Imports: []Import{{Spec: long}, {Spec: "./m"}}})
	if len(got) != 1 || len(asked) != 1 || asked[0] != "m" {
		t.Errorf("imports end at %v after asking for %d paths; want the module m alone, asked for once", got, len(asked))
	}
}

// walkBefore is before as it was: a walk back from the last token to the
// parenthesis it closes.
func walkBefore(t []token) int {
	depth := 0
	for i := len(t) - 1; i >= 0; i-- {
		if t[i].kind == punct {
			switch t[i].text {
			case ")":
				depth++
			case "(":
				if depth--; depth == 0 {
					return i - 1
				}
			}
		}
		if depth == 0 {
			return -1
		}
	}
	return -1
}

// TestRT63_M1_TheParenthesisATokenClosesIsKept: before is one look at the
// parenthesis put paired the last token with, and after every step of the
// lexer it is what the walk back gave: across markup that does not close and
// sets the lexer back, across a field read by a lexer of its own, across the
// tokens of a conditional's branch taken back, and for a parenthesis that
// closes none. Before, a slash after each of n parentheses closed around one
// another walked back over all they hold, n times. Break: leave the
// parenthesis open as it was when a branch is taken back (endBranch), and
// the C row pairs a token past the end.
func TestRT63_M1_TheParenthesisATokenClosesIsKept(t *testing.T) {
	for _, c := range []struct{ name, rel, src string }{
		{"nested, each followed by a slash", "a.ts", "x = " + strings.Repeat("(", 40) + "a" + strings.Repeat(") / 2", 40) + ";\n"},
		{"closers that close none", "a.ts", "x = a) / 2) / (b)) / 3;\nif (a) /re/.test(b);\ny = ((a) / (b)) / c;\n"},
		{"brackets of other kinds between", "a.ts", "x = ([a, (b)] / 2, {c: (d)}) / (e);\n"},
		{"markup that does not close", "a.tsx", "const a = (b) / 2;\nconst c = (<d>{(e) / 2}(f\nconst g = (h) / (i);\n"},
		{"markup and fields", "a.tsx", "const a = (<b c={(d) / 2}>{`${(e) / (f)}`}</b>);\nconst g = ((h)) / 2;\n"},
		{"a branch taken back", "a.c", "void f(int a) {\n#if A\n  x(1);\n#else\n  y((2\n#endif\n  g(a));\n  h((a) / 2);\n}\n"},
		{"ruby", "a.rb", "def f(a)\n  (a) / 2\n  puts((a) /2/)\nend\n"},
	} {
		l := &lexer{sp: specFor(c.rel), src: c.src, line: 1, first: true, jsx: true}
		for l.i < len(l.src) && l.deep == 0 {
			l.step()
			if got, want := l.before(), walkBefore(l.t); got != want {
				t.Fatalf("%s: after %d tokens, at byte %d, the token before the parenthesis is %d; the walk back gives %d", c.name, len(l.t), l.i, got, want)
			}
		}
	}
	const n = maxSourceBytes / 8
	if _, _, err := lex(specFor("a.ts"), "x = "+strings.Repeat("(", n)+"a"+strings.Repeat(")/2", n)+";\n", false); err != nil {
		t.Errorf("%d parentheses around one another, a slash after each: %v", n, err)
	}
}

// walkRegex is regex as it was, read from the slash at byte i of src: the
// byte after the regular expression that opens there, false where its line
// ends first.
func walkRegex(src string, i int) (int, bool) {
	class := false
	for j := i + 1; j < len(src) && src[j] != '\n'; j++ {
		switch c := src[j]; {
		case c == '\\':
			j++
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			for j++; j < len(src) && letter(src[j]); j++ {
			}
			return j, true
		}
	}
	return 0, false
}

// TestRT63_M1_ASlashThatClosesNothingIsReadOnce: what one reading of a line
// finds of its slashes is kept for the next (regex), and every reading still
// answers as a reading to the line's end did: for each text of seven bytes
// that a slash, the brackets of a class, a backslash, a letter and a line end
// make, and for each choice of its slashes to read from, in their order.
// Before, a line of n slashes that close nothing was read to its end n times.
// Break: hold that no slash before dry opens one, where that is so only
// before bare, and "/[/////" read from its second slash opens none.
func TestRT63_M1_ASlashThatClosesNothingIsReadOnce(t *testing.T) {
	const alphabet, size = "/[]\\a\n", 7
	sp := specFor("a.js")
	text := make([]byte, size)
	for code := 0; code < 279936; code++ { // len(alphabet) to the power of size
		var slashes []int
		for k, c := 0, code; k < size; k, c = k+1, c/len(alphabet) {
			if text[k] = alphabet[c%len(alphabet)]; text[k] == '/' {
				slashes = append(slashes, k)
			}
		}
		src := string(text)
		for mask := 1; mask < 1<<len(slashes); mask++ {
			l := &lexer{sp: sp, src: src, line: 1}
			for k, q := range slashes {
				if mask&(1<<k) == 0 || q < l.i {
					continue
				}
				l.i = q
				end, want := walkRegex(src, q)
				if got := l.regex(false); got != want || got && l.i != min(end, len(src)) {
					t.Fatalf("%q, slashes %b of %v: from byte %d a regular expression is read %v to byte %d; want %v to byte %d", src, mask, slashes, q, got, l.i, want, end)
				}
			}
		}
	}
	for name, src := range map[string]string{
		"slashes in a class that does not close": "x = " + strings.Repeat("/[", maxSourceBytes/4) + "\n",
		"slashes a backslash takes":              "x = /" + strings.Repeat(`\/`, maxSourceBytes/4) + "[\n",
		"slashes each before a bracket":          "x = " + strings.Repeat("/a]", maxSourceBytes/4) + "[\n",
	} {
		if _, _, err := lex(sp, src, false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestRT63_M1_ConditionalsNestToTheCap: the end of a conditional's branch
// reads again the tokens read since the branch began, so a token inside n
// conditionals is read n times more, and a file of them, each inside the
// last, by its square. One inside maxNestDepth others is refused at its
// line, as code that nests as deep is; maxNestDepth of them are read, and so
// is any number that each end before the next begins. Break: drop the cap in
// directive, and the second row is read.
func TestRT63_M1_ConditionalsNestToTheCap(t *testing.T) {
	nested := func(n int) string {
		return strings.Repeat("#if A\nint a;\n", n) + strings.Repeat("#endif\n", n) + "void z(void);\n"
	}
	if got := quals("a.c", nested(maxNestDepth)); !strings.HasSuffix(got, "z") {
		t.Errorf("%d conditionals, each inside the last: %q; want them read", maxNestDepth, got)
	}
	for _, n := range []int{maxNestDepth + 1, 20_000} {
		var refused ParseError
		if _, err := Scan("a.c", []byte(nested(n))); !errors.As(err, &refused) || !strings.Contains(refused.Why, "nests past") || refused.Line != 2*maxNestDepth+1 {
			t.Errorf("%d conditionals, each inside the last: %v; want a refusal at line %d", n, err, 2*maxNestDepth+1)
		}
	}
	if got := quals("a.c", strings.Repeat("#if A\nint a;\n#else\nint b;\n#endif\n", 3*maxNestDepth)+"void z(void);\n"); !strings.HasSuffix(got, "z") {
		t.Errorf("%d conditionals, one after another: %q; want them read", 3*maxNestDepth, got)
	}
}

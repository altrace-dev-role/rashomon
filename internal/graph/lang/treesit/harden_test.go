package treesit

import (
	"slices"
	"strings"
	"testing"
)

// TestScan_ADirectiveGoesOnPastItsNote: a comment a directive opens and a
// later line closes is the directive's, as the preprocessor reads it, and so
// is what follows the close on its line: no bracket or quote in either is
// the code's. Before, the directive ended with its first line and the rest
// of the comment was read as code, which refused the file. A quote on the
// line holds no comment, and what two slashes open is one to the line's end.
func TestScan_ADirectiveGoesOnPastItsNote(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"a definition's note", "#define A 1 /* it's\n  ( { \" */\nvoid z(void);\n", "z"},
		{"what follows the note's close", "#define A /* why\n */ f(\nvoid z(void);\n", "z"},
		{"a note after a line a backslash carries on", "#define A(x) \\\n  f(x) /* tail\n ) */\nvoid z(void);\n", "z"},
		{"two notes of one directive", "#define A /* one\n ( */ 1 /* two\n { */\nvoid z(void);\n", "z"},
		{"a conditional's note", "#ifdef W /* only\n } there */\nvoid a(void);\n#endif /* W\n ( */\nvoid z(void);\n", "a z"},
		{"a note that closes on its line", "#define A 1 /* one */\nvoid a(void);\n#define B 2\nvoid z(void);\n", "a z"},
		{"a quote that holds the mark", "#define A \"/*\"\nvoid a(void);\n#define B '\"' /* x */\nvoid z(void);\n", "a z"},
		{"the mark after two slashes", "#define A 1 // no /* note\nvoid a(void);\nvoid z(void);\n", "a z"},
		{"a note that never closes", "void a(void);\n#define A /* open\nvoid z(void);\n", "a"},
	} {
		if got := quals("a.c", c.src); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	f, err := Scan("a.c", []byte("#include \"b.h\" /* the\n } first */\n#include <c.h>\nint z(void);\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := imported(f), "b.h <c.h>"; got != want {
		t.Errorf("imports %q, want %q", got, want)
	}
	if len(f.Imports) == 2 && f.Imports[1].Line != 3 {
		t.Errorf("the include after the note is at line %d, want 3", f.Imports[1].Line)
	}
}

// TestScan_AMarkAfterAValueEndsIt: the ! that says a value is not null, and
// ++ and --, written after a value end it as the value does, so a slash
// after one divides. Before, the slash opened a regular expression that ran
// to the line's next slash and took the code between: a bracket in it was
// lost and the file refused. The same mark before a value, or first on its
// line, ends none: a regular expression may follow it.
func TestScan_AMarkAfterAValueEndsIt(t *testing.T) {
	for _, c := range []struct{ name, rel, src, want string }{
		{"not null", "a.ts", "function a(t: number | null, i: number) { return t! / (i / 2) }\nfunction z() {}\n", "a z"},
		{"not null twice", "a.ts", "function a(t: any, i: number) { return t!! / (i / 2) + t.x![0]! / (i / 2) }\nfunction z() {}\n", "a z"},
		{"one more and one less", "a.js", "function a(i) { return i++ / (i / 3) + i-- / (i / 4) }\nfunction z() {}\n", "a z"},
		{"before an element", "a.tsx", "const a = (t: number | null, n: number) => t! < n || n > (2);\nfunction z() {}\n", "a z"},
		{"not, before a value", "a.ts", "function a(s: string) { const x = !/[(]/.test(s); return !/[{]/.test(s) || !!/[(]/.test(s) }\nfunction z() {}\n", "a z"},
		{"not, after a condition", "a.js", "function a(s) { if (s) !/[(]/.test(s) && b(); }\nfunction z() {}\n", "a z"},
		{"not, first on its line", "a.js", "function a(s) {\n  b()\n  !/[(]/.test(s) && c()\n}\nfunction z() {}\n", "a z"},
	} {
		if got := quals(c.rel, c.src); got != c.want {
			t.Errorf("%s (%s): got %q, want %q", c.name, c.rel, got, c.want)
		}
	}
	recs := extract(t, "ts", []string{"."}, map[string]string{"lib.ts": libTS,
		"a.ts": "import { open } from './lib';\nexport function run(total: number | null) {\n  return total! / open('x') / 2;\n}\n"})
	eq(t, "the call a slash divides by", calledIn("ts", recs), []string{"func:a.run > func:lib.open 1 @3"})
}

// TestResolve_AnImportIsReadByItsFirstParts: an import's path is read by its
// first maxSegments parts, so the prefixes tried for it are that many at
// most, whatever its length. Before, each part of a path was one more prefix
// as long as the path, and a path of a file's length cost its square.
func TestResolve_AnImportIsReadByItsFirstParts(t *testing.T) {
	if got := segments(strings.Repeat("a.", maxSegments-1)+"b", "."); len(got) != maxSegments || got[maxSegments-1] != "b" {
		t.Errorf("a path of maxSegments parts is cut to %d", len(got))
	}
	if got := segments(strings.Repeat("a.", 5000)+"b", "."); len(got) != maxSegments || got[maxSegments-1] != "a" {
		t.Errorf("a path past maxSegments parts is cut to %d, the last %q", len(got), got[len(got)-1])
	}

	at, past := strings.Repeat("a/", maxSegments-1)+"b", strings.Repeat("c/", maxSegments)+"d"
	r := Resolver{Names: map[string]string{at: "near", past: "far", strings.Repeat("e/", 5000) + "e": "far", "e/e": "short"}}
	for spec, want := range map[string]string{at: "near", at + "/x/y": "near", past: "", strings.Repeat("e/", 5000) + "e": "short", "e": ""} {
		if u, _ := r.named(spec); u != want {
			t.Errorf("an import of %d parts names the unit %q, want %q", strings.Count(spec, "/")+1, u, want)
		}
	}

	rust := targetsRust(Import{Spec: "crate::" + strings.Repeat("m::", 5000) + "f"}, place{stem: "src/lib", unit: "."})
	if len(rust) != 1 || len(rust[0]) > maxSegments+2 || !slices.Contains(rust[0], "src/m/m") {
		t.Errorf("a Rust path of 5002 parts may lie at %d places", len(slices.Concat(rust...)))
	}
	if got := targetsRust(Import{Spec: "self" + strings.Repeat("::super", 5000) + "::f"}, place{stem: "src/a/b", unit: "."}); len(got) != 1 || len(got[0]) > maxSegments {
		t.Errorf("a Rust path of 5000 supers may lie at %d places", len(slices.Concat(got...)))
	}
	java := targetsJava(Import{Spec: strings.Repeat("p.", 5000) + "C"}, place{stem: "src/main/java/p/A", unit: ".", pkg: "p"})
	if len(java) != 1 || len(java[0]) > 2*maxSegments || !slices.Contains(java[0], "src/main/java/p/p") {
		t.Errorf("a Java import of 5001 parts may lie at %d places", len(slices.Concat(java...)))
	}
	short := targetsJava(Import{Spec: "p.q.C"}, place{stem: "src/main/java/p/A", unit: ".", pkg: "p"})
	if !slices.Contains(short[0], "src/main/java/p/q/C") {
		t.Errorf("a Java import of three parts may lie at %v", short)
	}

	py := place{stem: "a/b/c", unit: "."}
	if got := targetsPython(Import{Spec: "..m"}, py); len(got) != 1 || !slices.Contains(got[0], "a/m") {
		t.Errorf("a Python import two dots up may lie at %v", got)
	}
	if got := targetsPython(Import{Spec: strings.Repeat(".", maxSegments+1) + "m"}, py); got != nil {
		t.Errorf("a Python import %d dots up may lie at %d places, want none", maxSegments+1, len(got))
	}
}

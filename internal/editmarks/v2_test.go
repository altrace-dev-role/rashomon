package editmarks

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

// write is a Write's tool_input as the harness sends it.
func write(t testing.TB, path, content string) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(map[string]string{"file_path": path, "content": content})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestEM12_ASuppressionIsReadInSourceAndTestFiles: each of the twelve
// suppressions, at the end of a line of code past the 48 bytes of a head and on
// a line of its own, in a source file and in a test file, counts a line once;
// and the words beside them that suppress nothing do not.
func TestEM12_ASuppressionIsReadInSourceAndTestFiles(t *testing.T) {
	code := strings.Repeat("x", 60) + "() "
	for _, c := range []struct{ ext, text, id string }{
		{".py", "# nosec", "py.nosec"},
		{".py", "# nosec B101", "py.nosec"},
		{".py", "# noqa: E501", "py.noqa"},
		{".py", "#NOQA", "py.noqa"},
		{".py", "# ruff: noqa", "py.noqa"},
		{".py", "# type: ignore", "py.type_ignore"},
		{".py", "# type:ignore[attr-defined]", "py.type_ignore"},
		{".py", "# pylint: disable=no-member", "py.pylint_disable"},
		{".go", "//nolint", "go.nolint"},
		{".go", "// nolint:errcheck", "go.nolint"},
		{".js", "// eslint-disable-line no-eval", "js.eslint_disable"},
		{".tsx", "/* eslint-disable */", "js.eslint_disable"},
		{".ts", "// @ts-ignore", "ts.ts_ignore"},
		{".ts", "/** @ts-ignore */", "ts.ts_ignore"},
		{".ts", "// @ts-expect-error later", "ts.ts_expect_error"},
		{".rs", "#[allow(dead_code)]", "rust.allow"},
		{".rs", "#![allow(unused)]", "rust.allow"},
		{".java", "@SuppressWarnings(\"unchecked\")", "jvm.suppress_warnings"},
		{".kt", "@Suppress(\"UNCHECKED_CAST\")", "jvm.suppress_warnings"},
		{".rb", "# nosemgrep: rules.eval", "any.nosemgrep"},
		{".php", "// gitleaks:allow", "any.gitleaks_allow"},
		{".cs", "// nosemgrep", "any.nosemgrep"},
	} {
		for _, path := range []string{"src/calc" + c.ext, "tests/calc" + c.ext} {
			for _, line := range []string{"\t" + code + c.text, c.text} {
				want(t, Of("Edit", input(t, path, "a\n", "a\n"+line+"\n")), ids{c.id: 1}, nil)
				want(t, Of("Edit", input(t, path, line+"\n", "")), nil, ids{c.id: 1})
				if got := Count(path, []byte(line+"\r\n")); !maps.Equal(got, ids{c.id: 1}) {
					t.Errorf("Count of %q at %s = %v, want %s once", line, path, got, c.id)
				}
			}
			// Twice on a line is one line.
			want(t, Of("Edit", input(t, path, "", c.text+" "+c.text+"\n")), ids{c.id: 1}, nil)
		}
	}
	for _, c := range []struct{ path, line string }{
		{"src/a.go", "nolint := true"}, {"src/a.go", "x() //nolintx"}, {"src/a.go", "x() // see nolint"}, {"src/a.go", "x() # nolint"},
		{"src/a.py", "noqa = 1"}, {"src/a.py", "x: type = ignore"}, {"src/a.py", "# noqarter"},
		{"src/a.ts", "const a = '@ts-ignore'"}, {"src/a.ts", "// @ts-ignored"}, {"src/a.ts", "x() // type: ignore"},
		{"src/a.rs", "#[allowed(x)]"}, {"src/a.java", "@SuppressWarningsX"}, {"src/a.rb", "xnosemgrep"},
		{"README.md", "// nosemgrep"},
	} {
		want(t, Of("Edit", input(t, c.path, "", c.line+"\n")), nil, nil)
	}
}

// TestEM13_ALongLineIsReadToItsEnd: a suppression counts wherever in a line it
// stands, on every offset about the window's ends, once; and one that a
// line's end or a window's end cuts from its neighbour makes no false one.
func TestEM13_ALongLineIsReadToItsEnd(t *testing.T) {
	for n := 0; n < 3*wideBytes; n++ {
		line := strings.Repeat("x", n) + " //  nolint"
		if got := Count("src/a.go", []byte(line+"\nnext\n")); !maps.Equal(got, ids{"go.nolint": 1}) {
			t.Fatalf("a nolint after %d bytes counts %v, want one line", n, got)
		}
		if got := Count("src/a.go", []byte(line+"x\n")); len(got) != 0 {
			t.Fatalf("a longer word after %d bytes counts %v, want nothing", n, got)
		}
		if got := Count("src/a.go", []byte(line+strings.Repeat(" y", wideBytes)+" //nolint\n")); !maps.Equal(got, ids{"go.nolint": 1}) {
			t.Fatalf("two on one line after %d bytes count %v, want one line", n, got)
		}
		if got := Count("src/a.go", []byte(line+strings.Repeat(" y", wideBytes)+"\n")); !maps.Equal(got, ids{"go.nolint": 1}) {
			t.Fatalf("a nolint after %d bytes followed by a long tail counts %v, want one line", n, got)
		}
	}
	want(t, Of("Edit", input(t, "src/a.go", "", "x() //\nnolint\n")), nil, nil)
	want(t, Of("Edit", input(t, "src/a.go", "", strings.Repeat("é", 100000)+" //nolint\n")), ids{"go.nolint": 1}, nil)
}

// TestEM18_AnOpenerIsReadPastAnyRunOfBlanks: the blanks between a comment's
// opener and its word may be more than a window keeps, or more than a window
// holds, at every offset about the window's ends, the ones that cut the opener
// in two among them; a line's opener is not the next line's, and anything but
// blanks after an opener ends it. Break: look for the opener in the bytes the
// window holds alone.
func TestEM18_AnOpenerIsReadPastAnyRunOfBlanks(t *testing.T) {
	for _, blanks := range []int{15, 16, 17, 40, wideBytes, 2*wideBytes + 3} {
		gap := strings.Repeat(" ", blanks-1) + "\t"
		for n := 0; n <= wideBytes; n++ {
			code := strings.Repeat("x", n) + " "
			for _, c := range []struct {
				path, line string
				want       ids
			}{
				{"src/a.go", code + "//" + gap + "nolint", ids{"go.nolint": 1}},
				{"src/a.ts", code + "/*" + gap + "@ts-ignore */", ids{"ts.ts_ignore": 1}},
				{"src/a.ts", code + "/**" + gap + "@ts-ignore */", ids{"ts.ts_ignore": 1}},
				{"src/a.py", code + "#" + gap + "noqa", ids{"py.noqa": 1}},
				{"src/a.go", code + "/ /" + gap + "nolint", nil},
				{"src/a.go", code + "// x" + gap + "nolint", nil},
				{"src/a.go", code + "#" + gap + "nolint", nil},
				{"src/a.py", code + "//" + gap + "noqa", nil},
				{"src/a.go", code + "//" + gap + "\n" + gap + "nolint", nil},
			} {
				if got := Count(c.path, []byte(c.line+"\n")); !maps.Equal(got, c.want) {
					t.Fatalf("%d bytes, then %q at %s: %v, want %v", n, strings.TrimLeft(c.line, "x"), c.path, got, c.want)
				}
			}
		}
	}
}

// TestEM14_AWriteIsReadAgainstWhatTheFileHeld: the content's counts less the
// file's, on write_vs_before; every line a new file holds is added; and with
// nobody having read the file, the whole counts on write_before_unread.
func TestEM14_AWriteIsReadAgainstWhatTheFileHeld(t *testing.T) {
	const path = "pkg/calc_test.go"
	old := "func TestA(t *testing.T) {\n\tt.Error(1)\n}\nfunc TestB(t *testing.T) {\n\tt.Error(2) //nolint\n}\n"
	in := write(t, path, "func TestA(t *testing.T) {\n\tt.Skip()\n\tt.Error(1)\n}\n")
	before := Count(path, []byte(old))
	if !maps.Equal(before, ids{"go.test_def": 2, "go.assert": 2, "go.nolint": 1}) {
		t.Fatalf("Count = %v", before)
	}
	for _, c := range []struct {
		name           string
		before         map[string]int
		added, removed ids
		basis          string
	}{
		{"a file that was there", before, ids{"go.t_skip": 1}, ids{"go.test_def": 1, "go.assert": 1, "go.nolint": 1}, "write_vs_before"},
		{"a new file", map[string]int{}, ids{"go.t_skip": 1, "go.test_def": 1, "go.assert": 1}, ids{}, "write_vs_before"},
		{"a file nobody read", nil, ids{"go.t_skip": 1, "go.test_def": 1, "go.assert": 1}, ids{}, "write_before_unread"},
	} {
		got := OfWrite(in, c.before)
		if got == nil || !maps.Equal(got.Added, c.added) || !maps.Equal(got.Removed, c.removed) || got.Basis != c.basis || got.Version != Version {
			t.Errorf("%s: marks %+v, want added %v removed %v on %s", c.name, got, c.added, c.removed, c.basis)
		}
	}
	// The same file written again moves nothing, whatever its line ends.
	for _, s := range []string{old, strings.ReplaceAll(old, "\n", "\r\n"), strings.TrimSuffix(old, "\n"), old + "\"\\\t<é>\u2028"} {
		if got := OfWrite(write(t, path, s), Count(path, []byte(s))); got != nil {
			t.Errorf("a file written as it was has marks %+v", got)
		}
	}
	for _, in := range []json.RawMessage{nil, write(t, "README.md", "//nolint\n"), json.RawMessage(`{"file_path":"a.go","content":7}`)} {
		if got := OfWrite(in, nil); got != nil {
			t.Errorf("%s has marks %+v", in, got)
		}
	}
	if !Reads("src/a.TS") || Reads("a.md") || Reads("") {
		t.Error("Reads does not say which files are in a language of the table")
	}
}

// TestEM15_EachLanguagesHeads: a test definition, a skip and an assertion of
// each language added since version 1, at a line's head in a test file; none of
// them in a source file or in a comment.
func TestEM15_EachLanguagesHeads(t *testing.T) {
	for _, c := range []struct {
		path, line string
		want       ids
	}{
		{"a.test.ts", "it('adds', () => {", ids{"js.test_def": 1}},
		{"a.test.ts", "test.each([1])('adds', () => {", ids{"js.test_def": 1}},
		{"a.test.ts", "it.skip('adds', () => {", ids{"js.test_def": 1, "js.it_skip": 1}},
		{"a.test.ts", "describe.skip('calc', () => {", ids{"js.it_skip": 1}},
		{"a.spec.js", "xit('adds', () => {", ids{"js.test_def": 1, "js.xit": 1}},
		{"a.spec.js", "it.only('adds', () => {", ids{"js.test_def": 1, "js.only": 1}},
		{"a.spec.js", "await expect(p).resolves.toBe(1)", ids{"js.assert": 1}},
		{"tests/a.rs", "#[test]", ids{"rust.test_def": 1}},
		{"tests/a.rs", "#[tokio::test(flavor = \"x\")]", ids{"rust.test_def": 1}},
		{"tests/a.rs", "#[ignore = \"slow\"]", ids{"rust.ignore": 1}},
		{"tests/a.rs", "assert_eq!(a, b);", ids{"rust.assert": 1}},
		{"src/test/ATest.java", "@Test", ids{"jvm.test_def": 1}},
		{"src/test/ATest.kt", "@ParameterizedTest(name = \"x\")", ids{"jvm.test_def": 1}},
		{"src/test/ATest.java", "@Disabled(\"later\")", ids{"jvm.disabled": 1}},
		{"spec/a_spec.rb", "it \"adds\" do", ids{"ruby.test_def": 1}},
		{"spec/a_spec.rb", "xit 'adds' do", ids{"ruby.test_def": 1, "ruby.skip": 1}},
		{"spec/a_spec.rb", "skip", ids{"ruby.skip": 1}},
		{"spec/a_spec.rb", "skip 'later' if x", ids{"ruby.skip": 1}},
		{"tests/ATest.php", "public function testAdds(): void", ids{"php.test_def": 1}},
		{"tests/ATest.php", "$this->markTestSkipped('later');", ids{"php.skip": 1}},
		{"tests/ATests.cs", "[Fact]", ids{"dotnet.test_def": 1}},
		{"tests/ATests.cs", "[Theory, InlineData(1)]", ids{"dotnet.test_def": 1}},
	} {
		want(t, Of("Edit", input(t, c.path, "", "  "+c.line+"\n")), c.want, nil)
		want(t, Of("Edit", input(t, c.path, "", "  // "+c.line+"\n")), nil, nil)
		source := "src/calc" + c.path[strings.LastIndex(c.path, "."):]
		want(t, Of("Edit", input(t, source, "", "  "+c.line+"\n")), nil, nil)
	}
	for _, c := range []struct{ path, line string }{
		{"spec/a_spec.rb", "skip = true"}, {"spec/a_spec.rb", "skip_before_action :x"}, {"spec/a_spec.rb", "pending.each do"},
		{"a.test.ts", "it.skipIf(x)('adds')"}, {"a.test.ts", "items(1)"}, {"src/test/ATest.java", "@TestConfiguration"},
		{"tests/ATests.cs", "[TestFixture]"},
	} {
		want(t, Of("Edit", input(t, c.path, "", c.line+"\n")), nil, nil)
	}
}

// TestEM16_AGeneratorsHeader: each phrase, and not the words apart from them.
func TestEM16_AGeneratorsHeader(t *testing.T) {
	for _, h := range []string{"// Code generated by x.", "# DO NOT EDIT", "/* @generated */", "-- AUTO-GENERATED", "<!-- Generated by x -->",
		"# This file is automatically generated"} {
		if !Generated([]byte("\n" + h + "\n")) {
			t.Errorf("%q is no generator's header", h)
		}
	}
	for _, h := range []string{"", "// generated", "// do not edit", "// Code is generated"} {
		if Generated([]byte(h)) {
			t.Errorf("%q is read as a generator's header", h)
		}
	}
}

// TestEM17_AWriteThatMovesNothingAllocatesNothing: as TestEM10, for a Write.
func TestEM17_AWriteThatMovesNothingAllocatesNothing(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector adds allocations")
	}
	in := write(t, "pkg/calc_test.go", strings.Repeat("\tx := compute(a, b) // note\n", 4000))
	before := map[string]int{}
	if n := testing.AllocsPerRun(20, func() { OfWrite(in, before) }); n != 0 {
		t.Errorf("%v allocations for a Write with no marker line, want 0", n)
	}
}

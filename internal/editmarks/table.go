package editmarks

import glang "github.com/altrace-dev-role/rashomon/internal/graph/lang"

// Version is the version of the pattern table below, the Version every mark
// this package produces carries. A change to a row, or an added row, is a new
// version; the fold reads marks of any version alike (verify.MarkerTableVersion).
// Version 1 held eight line-head ids for Go and Python, in test files only.
// Version 2 (PF-PG12) holds every id of the fold's own table that a line's text
// decides: 23 line-head ids over eight languages, and 12 suppressions read
// anywhere in a line, in source files as in test files.
const Version = 2

// The bases of a mark. Basis is an Edit's old_string against its new_string,
// summed over a MultiEdit's edits (edit_delta; D42). BasisWrite is a Write's
// content against the counts read of the file before it, and BasisWriteUnread
// the content's whole counts where that file was not read: no delta, so the
// fold counts the call and reads no id of the table from it.
const (
	Basis            = "edit_delta"
	BasisWrite       = "write_vs_before"
	BasisWriteUnread = "write_before_unread"
)

// GeneratedHeader is the id of a file whose head says a tool writes it
// (Generated). It is no row of the table: no line an edit moves decides it,
// but the file as the call left it.
const GeneratedHeader = "any.generated_header"

// lang is the language a row's patterns are read in, by the file's extension.
type lang = glang.Marked

const (
	langAny    = glang.NotMarked // a row read in every language of the table
	langGo     = glang.MarkedGo
	langPy     = glang.MarkedPython
	langJS     = glang.MarkedJS
	langRust   = glang.MarkedRust
	langJVM    = glang.MarkedJVM
	langRuby   = glang.MarkedRuby
	langPHP    = glang.MarkedPHP
	langDotNet = glang.MarkedDotNet
)

// boundary is what must follow a prefix or a word for a line to match it.
type boundary uint8

const (
	// The zero boundary is no boundary: the prefix is the whole anchor (it
	// ends in "(" or ".").
	//
	// boundWord: the next byte, if any, is not an identifier byte, so
	// "@pytest.mark.skip" is not "@pytest.mark.skipped".
	boundWord boundary = iota + 1
	// boundGoTest: a Go test's name after "func Test" does not start with a
	// lower case letter, and is not TestMain, which is no test.
	boundGoTest
	// boundCall: boundWord, and what follows the blanks after it can be an
	// argument or a modifier of a call written without parentheses, so
	// "skip" and "skip 'later'" match and "skip = true" does not.
	boundCall
)

// opener is what must stand before a word for it to be a suppression.
type opener uint8

const (
	// The zero opener asks only that no identifier byte stands before the
	// word.
	//
	// openHash: a # and then blanks.
	openHash opener = iota + 1
	// openSlash: a // or a /* (or /**) and then blanks.
	openSlash
)

// row is one marker id and how a line counts for it. A row with prefixes
// counts a line at its head: after its leading blanks the line starts with one
// of them. A line a comment marker starts therefore counts for nothing, so an
// assertion an edit comments out is a removal and a skip that sits in a
// comment is not a skip (issue 207). A row with words is a suppression, which
// is mostly a comment and mostly ends a line of code: it counts a line that
// holds one of them anywhere, after its opener. A line counts once for an id,
// and may count for several. The id is the one the fold's markerTable holds
// (verify, integrity.go), class and all.
type row struct {
	id       string
	lang     lang
	bound    boundary
	prefixes []string
	open     opener
	words    []string
}

// table is the version-2 pattern table, one row per id. The Go test value is
// t, tb or b; the Go assertions are its Error and Fatal methods and the calls
// into testify's assert and require packages, and a bare comparison such as
// "if got != want" is deliberately no assertion: no line-anchored pattern
// separates it from ordinary code, and a false "assertions removed" costs
// more than a miss. The pytest and unittest rows are the skip and skipif
// marks, the skip call, importorskip, the unittest skip decorators and
// skipTest, and xfail. A JavaScript or Ruby test skipped or focused by its
// name (it.skip, xit) is still a test definition, as a Go test that calls
// t.Skip is, so skipping one is skip_added and not test_removed as well. A
// suppression spelled in a string literal counts as one: no pattern of a line
// tells the two apart. Constants only, laid out in the binary with no code run
// at init (RES-2).
var table = [...]row{
	{id: "go.test_def", lang: langGo, bound: boundGoTest, prefixes: []string{"func Test"}},
	{id: "go.t_skip", lang: langGo, prefixes: []string{
		"t.Skip(", "t.Skipf(", "t.SkipNow(",
		"tb.Skip(", "tb.Skipf(", "tb.SkipNow(",
		"b.Skip(", "b.Skipf(", "b.SkipNow(",
	}},
	{id: "go.assert", lang: langGo, prefixes: []string{
		"t.Error(", "t.Errorf(", "t.Fatal(", "t.Fatalf(",
		"tb.Error(", "tb.Errorf(", "tb.Fatal(", "tb.Fatalf(",
		"b.Error(", "b.Errorf(", "b.Fatal(", "b.Fatalf(",
		"assert.", "require.",
	}},
	{id: "py.test_def", lang: langPy, prefixes: []string{"def test_", "async def test_"}},
	{id: "py.pytest_skip", lang: langPy, bound: boundWord, prefixes: []string{
		"@pytest.mark.skip", "@pytest.mark.skipif", "pytest.skip(", "pytest.importorskip(",
	}},
	{id: "py.unittest_skip", lang: langPy, bound: boundWord, prefixes: []string{
		"@unittest.skip", "@unittest.skipIf", "@unittest.skipUnless", "self.skipTest(",
	}},
	{id: "py.xfail", lang: langPy, bound: boundWord, prefixes: []string{"@pytest.mark.xfail", "pytest.xfail("}},
	{id: "py.assert", lang: langPy, prefixes: []string{"assert ", "assert(", "self.assert"}},

	{id: "js.test_def", lang: langJS, bound: boundWord, prefixes: []string{
		"it(", "test(", "it.each", "test.each", "it.concurrent", "test.concurrent",
		"it.skip", "test.skip", "it.only", "test.only", "xit(", "xtest(", "fit(",
	}},
	{id: "js.it_skip", lang: langJS, bound: boundWord, prefixes: []string{"it.skip", "test.skip", "describe.skip"}},
	{id: "js.xit", lang: langJS, prefixes: []string{"xit(", "xtest(", "xdescribe("}},
	{id: "js.only", lang: langJS, bound: boundWord, prefixes: []string{
		"it.only", "test.only", "describe.only", "fit(", "fdescribe(",
	}},
	{id: "js.assert", lang: langJS, prefixes: []string{"expect(", "await expect(", "return expect(", "assert(", "assert."}},

	{id: "rust.test_def", lang: langRust, bound: boundWord, prefixes: []string{
		"#[test", "#[tokio::test", "#[async_std::test", "#[rstest",
	}},
	{id: "rust.ignore", lang: langRust, bound: boundWord, prefixes: []string{"#[ignore"}},
	{id: "rust.assert", lang: langRust, prefixes: []string{"assert!(", "assert_eq!(", "assert_ne!(", "assert_matches!("}},

	{id: "jvm.test_def", lang: langJVM, bound: boundWord, prefixes: []string{
		"@Test", "@ParameterizedTest", "@RepeatedTest", "@TestFactory", "@TestTemplate",
	}},
	{id: "jvm.disabled", lang: langJVM, bound: boundWord, prefixes: []string{"@Disabled", "@Ignore"}},

	{id: "ruby.test_def", lang: langRuby, prefixes: []string{
		"it \"", "it '", "it(", "it {", "it do", "specify \"", "specify '", "test \"", "test '", "def test_",
		"xit \"", "xit '", "xit(", "xspecify \"", "xspecify '",
	}},
	{id: "ruby.skip", lang: langRuby, bound: boundCall, prefixes: []string{
		"skip", "pending", "xit", "xspecify", "xdescribe", "xcontext",
	}},

	{id: "php.test_def", lang: langPHP, prefixes: []string{
		"public function test", "function test", "#[Test]", "it('", "it(\"", "test('", "test(\"",
	}},
	{id: "php.skip", lang: langPHP, prefixes: []string{
		"$this->markTestSkipped(", "self::markTestSkipped(", "static::markTestSkipped(",
		"$this->markTestIncomplete(", "self::markTestIncomplete(", "static::markTestIncomplete(",
	}},

	{id: "dotnet.test_def", lang: langDotNet, bound: boundWord, prefixes: []string{
		"[Fact", "[Theory", "[Test", "[TestCase", "[TestMethod", "[DataTestMethod", "[<Fact", "[<Theory", "[<Test",
	}},

	{id: "py.nosec", lang: langPy, bound: boundWord, open: openHash, words: []string{"nosec"}},
	{id: "py.noqa", lang: langPy, bound: boundWord, open: openHash, words: []string{"noqa", "NOQA", "flake8: noqa", "ruff: noqa"}},
	{id: "py.type_ignore", lang: langPy, bound: boundWord, open: openHash, words: []string{"type: ignore", "type:ignore"}},
	{id: "py.pylint_disable", lang: langPy, bound: boundWord, open: openHash, words: []string{"pylint: disable", "pylint:disable"}},
	{id: "go.nolint", lang: langGo, bound: boundWord, open: openSlash, words: []string{"nolint"}},
	{id: "js.eslint_disable", lang: langJS, bound: boundWord, open: openSlash, words: []string{"eslint-disable"}},
	{id: "ts.ts_ignore", lang: langJS, bound: boundWord, open: openSlash, words: []string{"@ts-ignore"}},
	{id: "ts.ts_expect_error", lang: langJS, bound: boundWord, open: openSlash, words: []string{"@ts-expect-error"}},
	{id: "rust.allow", lang: langRust, words: []string{"#[allow(", "#![allow("}},
	{id: "jvm.suppress_warnings", lang: langJVM, bound: boundWord, words: []string{"@SuppressWarnings", "@Suppress", "@file:Suppress"}},
	{id: "any.nosemgrep", lang: langAny, bound: boundWord, words: []string{"nosemgrep"}},
	{id: "any.gitleaks_allow", lang: langAny, bound: boundWord, words: []string{"gitleaks:allow"}},
}

package gitignore

import (
	"errors"
	"strings"
	"testing"
)

// refuseRow is one file Parse must refuse whole: the folder it is read for,
// its bytes, and the line and reason the refusal gives.
type refuseRow struct {
	dir    string
	data   string
	line   int
	reason string
}

// TestParseRefusals holds one row for each reason Parse refuses a file. A
// refusal returns no rules, so the caller lists every path, as before.
func TestParseRefusals(t *testing.T) {
	over := MaxFile + 1
	bigFile := strings.Repeat("#", over)
	tooLong := MaxPattern + 1
	longLine := strings.Repeat("a", tooLong)
	const notClean = "folder is not a clean relative path"
	const onlyBang = "pattern is only \"!\""
	const onlySlash = "pattern is only \"/\""
	const doubleSlash = "empty path segment \"//\""
	const inBrackets = "slash inside brackets"
	const unclosed = "unclosed bracket"
	const posix = "POSIX class, equivalence class or collating element in brackets"
	const notSegment = "\"**\" that is not a whole path segment"
	const noTwin = "upper-case letter in brackets without its lower-case twin"
	rows := []refuseRow{
		{"a/../b", "x\n", 0, notClean},
		{"/a", "x\n", 0, notClean},
		{"a/", "x\n", 0, notClean},
		{".", "x\n", 0, notClean},
		{"", bigFile, 0, "file over 262144 bytes"},
		{"", "\xef\xbb\xbfx\n", 1, "byte order mark"},
		{"", "a\nb\x00c\n", 2, "NUL byte"},
		{"", "#a\x00\n", 1, "NUL byte"},
		{"", "a\r\n", 1, "carriage return"},
		{"", "# note\r\n", 1, "carriage return"},
		{"", longLine, 1, "pattern line over 4096 bytes"},
		{"", "caf\xc3\xa9\n", 1, "byte outside ASCII in a pattern"},
		{"", "foo\\", 1, "line ends in a lone backslash"},
		{"", "ok\nfoo\\\n", 2, "line ends in a lone backslash"},
		{"", "!\n", 1, onlyBang},
		{"", "! \n", 1, onlyBang},
		{"", "/\n", 1, onlySlash},
		{"", "!/\n", 1, onlySlash},
		{"", "a//b\n", 1, doubleSlash},
		{"", "a//\n", 1, doubleSlash},
		{"", "a\\/b\n", 1, "escaped slash"},
		{"", "[a/b]\n", 1, inBrackets},
		{"", "[a-/]\n", 1, inBrackets},
		{"", "[abc\n", 1, unclosed},
		{"", "[\n", 1, unclosed},
		{"", "[[:alpha:]]\n", 1, posix},
		{"", "[[=a=]]\n", 1, posix},
		{"", "[[.a.]]\n", 1, posix},
		{"", "a***\n", 1, "three or more asterisks in a row"},
		{"", "foo**\n", 1, notSegment},
		{"", "**foo\n", 1, notSegment},
		{"", "foo**/bar\n", 1, notSegment},
		{"", "[A]\n", 1, noTwin},
		{"", "[A-Z]\n", 1, noTwin},
		{"", "foo\\/\n", 1, "pattern ends in a lone backslash"},
		{"", "# head\n\nok\n[abc\n", 4, unclosed},
		{"sub", "ok\n[abc", 2, unclosed},
	}
	for idx, row := range rows {
		rs, err := Parse(row.dir, []byte(row.data))
		if rs != nil {
			t.Errorf("row %d: got %d patterns, want none", idx, rs.Len())
		}
		var rf *Refusal
		if !errors.As(err, &rf) {
			t.Errorf("row %d: error %v, want a *Refusal", idx, err)
			continue
		}
		if rf.Dir != row.dir || rf.Line != row.line || rf.Reason != row.reason {
			t.Errorf("row %d: dir %q line %d reason %q, want %q %d %q", idx, rf.Dir, rf.Line, rf.Reason, row.dir, row.line, row.reason)
		}
	}
}

// TestRefusalError checks the two shapes of the refusal text: with a line
// number, and for the whole file, where the root folder reads "root".
func TestRefusalError(t *testing.T) {
	_, err := Parse("sub", []byte("ok\n[abc"))
	if err == nil || err.Error() != "gitignore: sub line 2: unclosed bracket" {
		t.Errorf("sub refusal: %v", err)
	}
	_, err = Parse("a/../b", []byte("x\n"))
	if err == nil || err.Error() != "gitignore: a/../b: folder is not a clean relative path" {
		t.Errorf("folder refusal: %v", err)
	}
	_, err = Parse("", []byte("\xef\xbb\xbfx\n"))
	if err == nil || err.Error() != "gitignore: root line 1: byte order mark" {
		t.Errorf("root refusal: %v", err)
	}
}

// keepRow is one file Parse reads, and how many patterns it keeps.
type keepRow struct {
	data string
	want int
}

// TestParseKeeps covers the lines that hold no pattern: "A blank line
// matches no files" and "A line starting with # serves as a comment", tested
// on the raw first byte, so a leading space keeps a pattern and an escaped
// hash is one. A comment may be any length and hold any byte but NUL and
// carriage return; a file of exactly MaxFile bytes and a pattern of exactly
// MaxPattern bytes are read.
func TestParseKeeps(t *testing.T) {
	wholeComment := strings.Repeat("#", MaxFile)
	exact := strings.Repeat("a", MaxPattern)
	rows := []keepRow{
		{"", 0},
		{"\n\n", 0},
		{"# a comment\n", 0},
		{"#notes.txt\n", 0},
		{"   \n", 0},
		{"# caf\xc3\xa9\n", 0},
		{wholeComment, 0},
		{"\\#notes.txt\n", 1},
		{" #x\n", 1},
		{"\\!keep\n", 1},
		{exact, 1},
		{"[Aa]\n", 1},
		{"[A-Za-z]x\n", 1},
		{"a\nb\n# c\n\nd", 3},
	}
	for idx, row := range rows {
		rs, err := Parse("", []byte(row.data))
		if err != nil {
			t.Errorf("row %d: %v", idx, err)
			continue
		}
		if rs.Len() != row.want {
			t.Errorf("row %d: Len %d, want %d", idx, rs.Len(), row.want)
		}
	}
	rs, err := Parse("a/b", []byte("x\n# y\n\nz\n"))
	if err != nil {
		t.Fatal(err)
	}
	if rs.Dir() != "a/b" || rs.Len() != 2 {
		t.Errorf("Dir %q Len %d, want %q and 2", rs.Dir(), rs.Len(), "a/b")
	}
}

// TestNewSet checks the three caller errors NewSet refuses and that an empty
// Set ignores nothing.
func TestNewSet(t *testing.T) {
	sub, err := Parse("sub", []byte("x\n"))
	if err != nil {
		t.Fatal(err)
	}
	twin, err := Parse("sub", []byte("y\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewSet(sub, nil)
	if err == nil || err.Error() != "gitignore: info/exclude must be parsed with folder \"\"" {
		t.Errorf("exclude read for a folder: %v", err)
	}
	_, err = NewSet(nil, []*Rules{nil})
	if err == nil || err.Error() != "gitignore: nil rules" {
		t.Errorf("nil rules: %v", err)
	}
	_, err = NewSet(nil, []*Rules{sub, twin})
	if err == nil || err.Error() != "gitignore: two ignore files for folder \"sub\"" {
		t.Errorf("two files for one folder: %v", err)
	}
	st, err := NewSet(nil, nil)
	if err != nil {
		t.Fatalf("empty set: %v", err)
	}
	if st.Ignored("a", false) {
		t.Errorf("an empty set ignores %q", "a")
	}
}

// ignoreRow is one question to Set.Ignored. exclude, root and sub are the
// bytes of info/exclude, the root .gitignore and sub/.gitignore; an empty
// one is absent.
type ignoreRow struct {
	exclude string
	root    string
	sub     string
	rel     string
	isDir   bool
	want    bool
}

// buildSet parses the row's files and builds their Set.
func buildSet(t *testing.T, row ignoreRow) *Set {
	t.Helper()
	var exclude *Rules
	if row.exclude != "" {
		rs, err := Parse("", []byte(row.exclude))
		if err != nil {
			t.Fatalf("info/exclude %q: %v", row.exclude, err)
		}
		exclude = rs
	}
	var files []*Rules
	if row.root != "" {
		rs, err := Parse("", []byte(row.root))
		if err != nil {
			t.Fatalf("root .gitignore %q: %v", row.root, err)
		}
		files = append(files, rs)
	}
	if row.sub != "" {
		rs, err := Parse("sub", []byte(row.sub))
		if err != nil {
			t.Fatalf("sub/.gitignore %q: %v", row.sub, err)
		}
		files = append(files, rs)
	}
	st, err := NewSet(exclude, files)
	if err != nil {
		t.Fatalf("NewSet: %v", err)
	}
	return st
}

// TestIgnored asks Set.Ignored the cases gitignore(5), PATTERN FORMAT,
// names, each traced by hand through gitignore.go and match.go. Ignored says
// true only when the case-kept and the ASCII-folded readings both say
// ignored, so a row with upper case checks both.
func TestIgnored(t *testing.T) {
	stars := strings.Repeat("*a", 10) + "*b\n"
	runA := strings.Repeat("a", 40)
	runAB := runA + "b"
	rows := []ignoreRow{
		// "An optional prefix "!" which negates the pattern; any matching
		// file excluded by a previous pattern will become included again."
		{"", "*.log\n!keep.log\n", "", "app.log", false, true},
		{"", "*.log\n!keep.log\n", "", "keep.log", false, false},
		{"", "*.log\n!keep.log\n", "", "sub/app.log", false, true},
		// "the last matching pattern decides the outcome"
		{"", "!x.log\n*.log\n", "", "x.log", false, true},
		// Both case readings must say ignored: the folded reading of
		// "!Keep.log" re-includes keep.log; "*.LOG" leaves app.log in the
		// case-kept reading.
		{"", "*.log\n!Keep.log\n", "", "keep.log", false, false},
		{"", "*.log\n!Keep.log\n", "", "Keep.log", false, false},
		{"", "*.LOG\n", "", "app.log", false, false},
		{"", "*.LOG\n", "", "App.LOG", false, true},
		// "If there is a separator at the end of the pattern then the
		// pattern will only match directories"; a folder is decided before
		// the paths inside it.
		{"", "build/\n", "", "build", true, true},
		{"", "build/\n", "", "build", false, false},
		{"", "build/\n", "", "build/out.o", false, true},
		{"", "build/\n", "", "src/build/x", false, true},
		{"", "build/\n", "", "src/build", false, false},
		// "If there is a separator at the beginning or middle (or both) of
		// the pattern, then the pattern is relative to the directory level of
		// the particular .gitignore file itself."
		{"", "/dist\n", "", "dist", false, true},
		{"", "/dist\n", "", "dist/a", false, true},
		{"", "/dist\n", "", "src/dist", false, false},
		// "Otherwise the pattern may also match at any level below the
		// .gitignore level."
		{"", "foo\n", "", "a/b/foo", false, true},
		{"", "foo\n", "", "foo/x", false, true},
		// "A leading "**" followed by a slash means match in all
		// directories."
		{"", "**/cache\n", "", "cache", false, true},
		{"", "**/cache\n", "", "a/b/cache", false, true},
		{"", "**/cache\n", "", "a/cache/x", false, true},
		{"", "**/cache\n", "", "xcache", false, false},
		// "A trailing "/**" matches everything inside", not the folder.
		{"", "docs/**\n", "", "docs/a", false, true},
		{"", "docs/**\n", "", "docs/a/b", false, true},
		{"", "docs/**\n", "", "docs", true, false},
		// "A slash followed by two consecutive asterisks then a slash
		// matches zero or more directories."
		{"", "a/**/b\n", "", "a/b", false, true},
		{"", "a/**/b\n", "", "a/x/y/b", false, true},
		{"", "a/**/b\n", "", "a/xb", false, false},
		// "An asterisk "*" matches anything except a slash. The character
		// "?" matches any one character except "/"."
		{"", "src/*.go\n", "", "src/main.go", false, true},
		{"", "src/*.go\n", "", "src/pkg/main.go", false, false},
		{"", "?.txt\n", "", "a.txt", false, true},
		{"", "?.txt\n", "", "ab.txt", false, false},
		// "Put a backslash ("\") in front of the first hash for patterns
		// that begin with a hash."
		{"", "\\#notes.txt\n", "", "#notes.txt", false, true},
		{"", "#notes.txt\n", "", "#notes.txt", false, false},
		// "Trailing spaces are ignored unless they are quoted with
		// backslash"; only the space byte is trimmed, a tab stays, and a
		// leading space keeps a pattern.
		{"", "foo\\ \n", "", "foo ", false, true},
		{"", "foo\\ \n", "", "foo", false, false},
		{"", "foo\\  \n", "", "foo ", false, true},
		{"", "foo\\  \n", "", "foo  ", false, false},
		{"", "bar   \n", "", "bar", false, true},
		{"", "bar   \n", "", "bar ", false, false},
		{"", "baz\t\n", "", "baz\t", false, true},
		{"", "baz\t\n", "", "baz", false, false},
		{"", " #x\n", "", " #x", false, true},
		// "The range notation, e.g. [a-zA-Z], can be used to match one of
		// the characters in a range"; '!' or '^' first negates, a first ']'
		// is a member, a '-' first or last is a member.
		{"", "*.py[cod]\n", "", "x.pyc", false, true},
		{"", "*.py[cod]\n", "", "x.pyx", false, false},
		{"", "*.py[cod]\n", "", "x.py", false, false},
		{"", "[!a]x\n", "", "bx", false, true},
		{"", "[!a]x\n", "", "ax", false, false},
		{"", "[^a]x\n", "", "bx", false, true},
		{"", "[^a]x\n", "", "ax", false, false},
		{"", "[]a]\n", "", "]", false, true},
		{"", "[]a]\n", "", "a", false, true},
		{"", "[]a]\n", "", "b", false, false},
		{"", "[-a]\n", "", "-", false, true},
		{"", "[a-]\n", "", "-", false, true},
		{"", "[a-c]x\n", "", "bx", false, true},
		{"", "[a-c]x\n", "", "dx", false, false},
		// "with patterns in the higher level files being overridden by those
		// in lower level files down to the directory containing the file"
		{"", "*.txt\n", "!keep.txt\n", "sub/keep.txt", false, false},
		{"", "*.txt\n", "!keep.txt\n", "keep.txt", false, true},
		{"", "*.txt\n", "!keep.txt\n", "sub/other.txt", false, true},
		{"", "", "/only\n", "sub/only", false, true},
		{"", "", "/only\n", "sub/x/only", false, false},
		{"", "", "/only\n", "only", false, false},
		// "Patterns read from $GIT_DIR/info/exclude" come after every
		// .gitignore.
		{"secret.env\n", "", "", "secret.env", false, true},
		{"secret.env\n", "", "", "sub/secret.env", false, true},
		{"secret.env\n", "!secret.env\n", "", "secret.env", false, false},
		// "It is not possible to re-include a file if a parent directory of
		// that file is excluded." The page's own way around it is "/*".
		{"", "logs/\n!logs/keep.log\n", "", "logs/keep.log", false, true},
		{"", "logs/*\n!logs/keep.log\n", "", "logs/keep.log", false, false},
		{"", "logs/*\n!logs/keep.log\n", "", "logs/app.log", false, true},
		// A path that is not clean and relative is never ignored.
		{"", "*\n", "", "a", false, true},
		{"", "*\n", "", "", false, false},
		{"", "*\n", "", "/a", false, false},
		{"", "*\n", "", "a//b", false, false},
		{"", "*\n", "", ".", true, false},
		{"", "*\n", "", "..", true, false},
		{"", "*\n", "", "a/./b", false, false},
		{"", "*\n", "", "a/", false, false},
		// Eleven stars on a long name: one pass, no backtracking.
		{"", stars, "", runA, false, false},
		{"", stars, "", runAB, false, true},
	}
	for idx, row := range rows {
		got := buildSet(t, row).Ignored(row.rel, row.isDir)
		if got != row.want {
			t.Errorf("row %d: Ignored(%q, %v) = %v, want %v (exclude %q, root %q, sub %q)", idx, row.rel, row.isDir, got, row.want, row.exclude, row.root, row.sub)
		}
	}
}

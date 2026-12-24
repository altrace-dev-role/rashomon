package treesit

import "strings"

// spec is what one language states: its names, the files that are its own,
// the lexical rules the lexer reads it by, and the two functions that read
// its declarations and say where an import's text may lie.
type spec struct {
	lang, name string   // the key of its records, and the name a person reads
	suffixes   []string // of its files, a longer one before one it ends with
	index      string   // the file that is its directory's own module, less its suffix
	manifests  []string // the files that mark a project
	outermost  bool     // a project is the outermost manifest's, not the nearest's

	line           []string // what opens a comment to the line's end
	block, nested  bool     // a comment between /* and */, and one inside another
	quotes         string   // the bytes that open a string
	multi, triple  bool     // a string spans lines; three quotes open one that does
	field, fielded string   // what opens a field, in a string opened by one of fielded
	sigils         string   // the bytes that may lead a name
	marks          bool     // a name may end in a mark: ?, ! or a key's colon
	directives     bool     // a line opening with # is the preprocessor's
	markup         bool     // the code stands between <? and ?>
	counted        bool     // a call's arguments are held to a declaration's count

	noComment func(*lexer) bool      // the comment that seems to open here is none
	open      func(*lexer) bool      // reads what only this language writes
	prefixed  func(*lexer, int) bool // reads the string the name up to a byte opens

	read    func(*reader) error
	targets func(Import, place) [][]string

	// calls reads a file's calls, and callee is the declaration one of them
	// is of; both nil for a language whose calls are not read.
	calls  func(*reader)
	callee func(*symIndex, *module, *around, *Call) (sym, bool)
}

// fieldIn is what opens a field in a string opened by c, "" for nothing.
func (sp *spec) fieldIn(c byte) string {
	if strings.IndexByte(sp.fielded, c) >= 0 {
		return sp.field
	}
	return ""
}

// suffix is the suffix of rel that makes it a file of the language, "" for
// a file of another. A file a tool wrote to be small is none.
func (sp *spec) suffix(rel string) string {
	if strings.HasSuffix(rel, ".min.js") {
		return ""
	}
	for _, s := range sp.suffixes {
		if strings.HasSuffix(rel, s) {
			return s
		}
	}
	return ""
}

// specs is the languages, in the order Langs gives them. An array of
// constant slices and functions, it is laid out by the linker and costs
// nothing at start (RES-2).
var specs = [...]spec{
	{lang: "ts", name: "TypeScript/JavaScript", index: "index", manifests: []string{"package.json"},
		suffixes: []string{".d.ts", ".d.mts", ".d.cts", ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"},
		line:     []string{"//"}, block: true, quotes: "\"'`", field: "${", fielded: "`", sigils: "$#",
		open: openTS, read: readTS, targets: targetsTS, calls: callsTS, callee: calleeTS},
	{lang: "py", name: "Python", index: "__init__", manifests: []string{"pyproject.toml", "setup.py", "setup.cfg"},
		suffixes: []string{".py"}, counted: true,
		line: []string{"#"}, quotes: `"'`, triple: true,
		prefixed: prefixedPython, read: readPython, targets: targetsPython},
	{lang: "rust", name: "Rust", index: "mod", manifests: []string{"Cargo.toml"},
		suffixes: []string{".rs"}, counted: true,
		line: []string{"//"}, block: true, nested: true, quotes: `"`, multi: true,
		open: openRust, prefixed: prefixedRust, read: readRust, targets: targetsRust, calls: callsRust, callee: calleeRust},
	{lang: "java", name: "Java", manifests: []string{"pom.xml", "build.gradle", "build.gradle.kts"},
		suffixes: []string{".java"}, counted: true,
		line: []string{"//"}, block: true, quotes: `"'`, triple: true,
		read: readJava, targets: targetsJava, calls: callsJava, callee: calleeJava},
	{lang: "php", name: "PHP", manifests: []string{"composer.json"},
		suffixes: []string{".php"}, counted: true,
		line: []string{"//", "#"}, block: true, quotes: "\"'`", multi: true, field: "{$", fielded: `"`, sigils: "$", markup: true,
		noComment: attributePHP, open: openPHP, read: readPHP, targets: targetsPHP, calls: callsPHP, callee: calleePHP},
	{lang: "ruby", name: "Ruby", manifests: []string{"Gemfile"},
		suffixes: []string{".rb"}, counted: true,
		line: []string{"#"}, quotes: "\"'`", multi: true, field: "#{", fielded: "\"`", sigils: "@$", marks: true,
		open: openRuby, read: readRuby, targets: targetsRuby, calls: callsRuby, callee: calleeRuby},
	{lang: "cpp", name: "C/C++", manifests: []string{"CMakeLists.txt", "meson.build"}, outermost: true,
		suffixes: []string{".cpp", ".cc", ".cxx", ".c", ".hpp", ".hh", ".hxx", ".h"}, counted: true,
		line: []string{"//"}, block: true, quotes: `"'`, directives: true,
		prefixed: prefixedCpp, read: readCpp, targets: targetsCpp, calls: callsCpp, callee: calleeCpp},
}

// specOf is the language l's spec, nil for one this package does not read.
func specOf(l string) *spec {
	for i := range specs {
		if specs[i].lang == l {
			return &specs[i]
		}
	}
	return nil
}

// specFor is the spec of the language rel is a file of, nil for none.
func specFor(rel string) *spec {
	for i := range specs {
		if specs[i].suffix(rel) != "" {
			return &specs[i]
		}
	}
	return nil
}

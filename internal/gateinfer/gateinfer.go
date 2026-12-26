// Package gateinfer names a project's test command from its own files when
// nothing better is known (card GATE-INFER1): no spec declares a test gate
// and the project index has learned no test runner. It reads the project's
// CI first, the project's own declaration of what must pass, then a
// Makefile's test target and package.json's test script, then the
// manifests, then the names of the files under the root by a language's
// rule (byNames), then, last, Python's other test tools (parity row 1(c)):
// a CI line naming tox, nox or unittest, then tox.ini, then noxfile.py.
// It names the file it read. What it names is
// an inference, never authoritative: a declared spec gate always wins, and
// the command's first run, whether it passes or not, makes it a test runner
// the project index has learned (verify.ProjectIndex.Observe).
//
// Cost: one Lstat per candidate file, one listing of .github/workflows and
// one of the root, each of at most MaxWalk entries (a larger directory is
// not listed), and a read of at most MaxRead bytes of each file whose
// content decides, of at most MaxWorkflows workflows, line by line through
// one MaxLine buffer, never the whole file at once, and never a line the
// bound cut short; a JSON manifest, which jsonscan reads whole, is read only
// up to MaxJSON. Only where none of those names a command, and a caller passes
// a language's rule whose manifest is at the root, does it walk below the
// root: names alone, no file's content, at most MaxWalk entries in all
// (byNames, card PYGATE1). A subproject's command is unknown, never guessed.
package gateinfer

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/altrace-ai/rashomon/internal/graph/lang"
	"github.com/altrace-ai/rashomon/internal/jsonscan"
	"github.com/altrace-ai/rashomon/internal/shape"
)

// The bounds of one file's read: MaxRead in all, MaxLine for one line (a
// longer line makes the file unknown), and MaxJSON for a JSON manifest
// (a larger one is unknown). MaxWorkflows is how many workflow files are
// read, the first in name order: each is read up to MaxRead, so the count
// bounds what a directory of them costs.
const (
	MaxRead      = 256 << 10
	MaxLine      = 64 << 10
	MaxJSON      = 64 << 10
	MaxWorkflows = 32
)

// Inferred is a test command read from the project's own files.
type Inferred struct {
	// Argv is the command, word for word as the file gives it, or the
	// ecosystem's own test command for a manifest.
	Argv []string
	// Dir is the directory, relative to the root, that a CI line's leading
	// `cd DIR` runs the command in; "" for the root.
	Dir string
	// From is the file it came from, relative to the root, slash-separated.
	From string
	// More is how many further test commands the same file names.
	More int
	// Declared is whether the project itself names this command: a CI step,
	// a Makefile test target, a test script, or a test framework's own
	// config. A command read from a manifest's presence alone is a
	// convention. Either reaches the model in a request's note as the gate's
	// runner's row, marked inferred (cmd/rashomon, inferredName): the mark
	// says a convention is a guess, and the row is the binary's own words,
	// so no word of Argv or Dir, which a CI file wrote, goes with it. The
	// next prompt's note for a gate that did not run is still a declared
	// command's alone (cmd/rashomon, owedGate).
	Declared bool
	// FromNames is whether the command was read from the names of the files
	// under the root by a language's rule (byNames, card PYGATE1): a
	// convention, so Declared is false, and From is the first such file.
	FromNames bool
}

// commands is the closed table of test commands, by their leading words:
// the commands a CI line may name, with late's rows after them, and the
// rows every manifest's command starts with
// (TestGI1_EveryCommandIsInTheClosedTable).
var commands = [][]string{
	{"go", "test"},
	{"pytest"}, {"python", "-m", "pytest"}, {"python3", "-m", "pytest"},
	{"npm", "test"}, {"npm", "run", "test"}, {"yarn", "test"}, {"pnpm", "test"}, {"bun", "test"}, {"bun", "run", "test"},
	{"jest"}, {"npx", "jest"}, {"vitest"}, {"npx", "vitest"},
	{"mvn", "test"}, {"./mvnw", "test"}, {"gradle", "test"}, {"./gradlew", "test"},
	{"ctest"}, {"make", "test"},
	{"dotnet", "test"},
	{"vendor/bin/phpunit"}, {"phpunit"}, {"composer", "test"}, {"pest"}, {"vendor/bin/pest"}, {"php", "artisan", "test"},
	{"bundle", "exec", "rspec"}, {"rspec"}, {"rake", "test"},
	{"cargo", "test"},
	{"swift", "test"},
	{"mix", "test"},
	{"flutter", "test"}, {"dart", "test"},
	{"node", "--test"},
}

// late is the closed table's rows for Python's other test tools (parity
// row 1(c)). Each is a row of shape's runner list, so a gate read from one
// binds a run by its runner as pytest's does. A CI line is read for them
// in the same pass as for commands, and Infer names one only where nothing
// before it, byNames included, names a command: a project with a gate
// before these rows keeps it, and a pytest gate keeps the Python platform
// rows (verify's pytestGate). A line holding a $ in any word, a matrix's
// ${{ }}, names none of them: a gate in such words would bind no run.
var late = [][]string{
	{"tox"}, {"nox"}, {"python", "-m", "unittest"}, {"python3", "-m", "unittest"},
}

// manifest is one fallback row: the file whose presence (and, where
// decide is set, whose content) names an ecosystem's test command.
type manifest struct {
	file     string
	argv     []string
	declared bool
	decide   func(root, file string) ([]string, string, bool)
}

// manifests is the fallback, in order. A row with decide may read the file
// and refuse it (a pyproject with no pytest) or name another command or
// file (mvnw beside pom.xml). Built on its first call and never at init
// (RES-2): its decide rows are closures over the readers.
func manifests() []manifest {
	manifestsOnce.Do(func() {
		manifestsOnce.v = []manifest{
			{file: "go.mod", argv: []string{"go", "test", "./..."}},
			{file: "pytest.ini", argv: []string{"pytest"}, declared: true},
			{file: "conftest.py", argv: []string{"pytest"}, declared: true},
			{file: "pyproject.toml", argv: []string{"pytest"}, declared: true, decide: contains("[tool.pytest")},
			{file: "tox.ini", argv: []string{"pytest"}, declared: true, decide: contains("[pytest]")},
			{file: "setup.cfg", argv: []string{"pytest"}, declared: true, decide: contains("[tool:pytest]")},
			{file: "Cargo.toml", argv: []string{"cargo", "test"}},
			{file: "pom.xml", argv: []string{"mvn", "test"}, decide: wrapper("mvnw", []string{"./mvnw", "test"})},
			{file: "build.gradle.kts", argv: []string{"gradle", "test"}, decide: wrapper("gradlew", []string{"./gradlew", "test"})},
			{file: "build.gradle", argv: []string{"gradle", "test"}, decide: wrapper("gradlew", []string{"./gradlew", "test"})},
			{file: "CMakeLists.txt", argv: []string{"ctest"}, declared: true, decide: contains("enable_testing(", "add_test(")},
			{file: "composer.json", argv: []string{"composer", "test"}, declared: true, decide: composer("tests/Pest.php")},
			{file: "Gemfile", argv: []string{"bundle", "exec", "rspec"}, decide: rspec},
			{file: "Package.swift", argv: []string{"swift", "test"}},
			{file: "pubspec.yaml", argv: []string{"dart", "test"}, decide: flutter},
			{file: lang.MixManifest, argv: []string{"mix", "test"}},
			{file: "Rakefile", argv: lang.RakeTest, declared: true, decide: rakeTest},
			{file: lang.PHPUnitConfigs[0], argv: lang.PHPUnit, declared: true, decide: phpunitAlone},
			{file: lang.PHPUnitConfigs[1], argv: lang.PHPUnit, declared: true, decide: phpunitAlone},
		}
	})
	return manifestsOnce.v
}

// manifestsOnce holds what manifests returns.
var manifestsOnce struct {
	sync.Once
	v []manifest
}

// Infer is the test command of the project at root, and whether one was
// found: the CI's, then the Makefile's test target, then package.json's
// test script, then the first manifest that declares one, then a .sln or
// .csproj's, then the command of the first rule of by whose walk finds a
// file by its name (byNames), and last the first row of late a CI line
// runs, then pyTools'. Every command found before by is as it was before
// by existed, and every one found before late as it was before late; with
// no by it walks nothing.
func Infer(root string, by ...lang.TestNames) (Inferred, bool) {
	in, ok, held := fromCI(root)
	if ok {
		return in, true
	}
	if found, _ := scan(root, "Makefile", makeTest()); found {
		return Inferred{Argv: []string{"make", "test"}, From: "Makefile", Declared: true}, true
	}
	if body, ok := readJSON(root, "package.json"); ok && scriptsTest(body) {
		argv, bun := []string{"npm", "test"}, []string{"bun", "test"}
		switch {
		case exists(root, "pnpm-lock.yaml"):
			argv = []string{"pnpm", "test"}
		case exists(root, "yarn.lock"):
			argv = []string{"yarn", "test"}
		case exists(root, "bun.lock"), exists(root, "bun.lockb"):
			argv = bunTest(body, bun)
		}
		return Inferred{Argv: argv, From: "package.json", Declared: true}, true
	}
	for _, m := range manifests() {
		if !exists(root, m.file) {
			continue
		}
		if m.decide == nil {
			return Inferred{Argv: m.argv, From: m.file, Declared: m.declared}, true
		}
		if argv, from, ok := m.decide(root, m.file); ok {
			if argv == nil {
				argv = m.argv
			}
			if from == "" {
				from = m.file
			}
			return Inferred{Argv: argv, From: from, Declared: m.declared}, true
		}
	}
	if f, ok := dotnet(root); ok {
		return Inferred{Argv: []string{"dotnet", "test"}, From: f}, true
	}
	for _, t := range by {
		if in, ok := byNames(root, t); ok {
			return in, true
		}
	}
	if held != nil {
		return *held, true
	}
	return pyTools(root)
}

// fromCI is the first test command a GitHub workflow (in name order) or
// .gitlab-ci.yml runs, with how many more the same file runs. Where no
// file runs one, held is the first file that runs a row of late, its first
// such command and how many more it runs, read in the same pass: no file
// is read twice. Infer names held only last (late). The workflows are listed
// through the bounded readDir, none where the directory holds more than
// MaxWalk entries, and the first MaxWorkflows of them in name order are read:
// a file past them is not read, so what it runs is unknown.
func fromCI(root string) (Inferred, bool, *Inferred) {
	var files []string
	if es, over, ok := readDir(root, ".github/workflows", MaxWalk); ok && !over {
		for _, e := range es {
			if n := e.Name(); len(files) < MaxWorkflows && e.Type().IsRegular() && (strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".yaml")) {
				files = append(files, path.Join(".github/workflows", n))
			}
		}
	}
	files = append(files, ".gitlab-ci.yml")
	var held *Inferred
	for _, f := range files {
		var r runLines
		_, cut, read := scanCut(root, f, r.line)
		r.end(cut)
		switch {
		case !read:
		case len(r.out) > 0:
			return Inferred{Argv: r.out[0].argv, Dir: r.out[0].dir, From: f, More: len(r.out) - 1, Declared: true}, true, nil
		case held == nil && len(r.late) > 0:
			held = &Inferred{Argv: r.late[0].argv, Dir: r.late[0].dir, From: f, More: len(r.late) - 1, Declared: true}
		}
	}
	return Inferred{}, false, held
}

// found is one test command a CI line runs, and the directory a leading
// `cd DIR` moved it to ("" for the checkout's root), under its step's
// working-directory where it has one and the command is the first of its
// file's: that one is named, and the rest are counted (fromCI), so the dir of
// a later one leaves its step's working-directory out. step is the number of
// the list item it was read in, 0 for none (runLines.item).
type found struct {
	argv []string
	dir  string
	step int
}

// command is the test command a CI line runs, read by a closed grammar
// that guesses nothing: POSIX quoting makes words, an unquoted ` #` ends
// the line, unquoted `&&` and `;` split it into simple commands, a `cd DIR`
// among them sets the directory, and the first whose leading words are a
// row of the table is the command. Globs stay literal words. A pipe, `||`,
// a background `&`, a redirection or heredoc, a subshell, a substitution
// ($( ) or backticks) or a variable as a command's first word makes the
// line unknown, never a guess.
func command(line string) (found, bool) {
	segs, ok := segments(line)
	if !ok {
		return found{}, false
	}
	return firstRow(segs, commands)
}

// maxMoves is the most directory changes a line is read through (firstRow).
const maxMoves = 64

// firstRow is the first of segs, a line's simple commands, whose leading
// words are a row of rows, with the directory the `cd DIR` before it set;
// none past a `cd` out of the checkout or not known (moves), or a command
// whose first word holds a $. A command whose words a runner's list reads as
// no test run (`pytest --collect-only`, `go test -list .`: shape.RefusesRun)
// is no row's, and the commands after it are still read.
//
// Each cd joins its directory to the ones before it, so a line of more than
// maxMoves of them, or whose directory outgrows maxDir, is not known: the
// joins of `cd a;cd a;`, on and on, copied the square of the line's length. A
// cd to an absolute directory leaves the checkout wherever it stands in the
// line, and is no directory under the ones before it.
func firstRow(segs, rows [][]string) (found, bool) {
	var dir string
	n := 0
	for _, argv := range segs {
		switch {
		case len(argv) == 0:
		case moves(argv[0]):
			to, known := moveTo(argv)
			if n++; n > maxMoves || path.IsAbs(to) {
				return found{}, false
			}
			if dir = path.Join(dir, to); !known || len(dir) > maxDir || path.IsAbs(dir) || strings.HasPrefix(dir, "..") || strings.Contains(dir, "$") {
				return found{}, false // outside the checkout, or not known
			}
		case strings.Contains(argv[0], "$"):
			return found{}, false
		case slices.ContainsFunc(rows, func(c []string) bool { return hasPrefix(argv, c) }) && !shape.RefusesRun(argv):
			return found{argv: argv, dir: dir}, true
		}
	}
	return found{}, false
}

// segments is line's simple commands as words, split on unquoted `&&` and
// `;`, or false for any construct command refuses.
func segments(line string) ([][]string, bool) {
	var segs [][]string
	var argv []string
	var word strings.Builder
	inWord := false
	end := func() {
		if inWord {
			argv = append(argv, word.String())
			word.Reset()
			inWord = false
		}
	}
	split := func() {
		end()
		segs = append(segs, argv)
		argv = nil
	}
	r := []rune(line)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '\\':
			if i+1 < len(r) {
				i++
				word.WriteRune(r[i])
				inWord = true
			}
		case c == '\'':
			j := i + 1
			for j < len(r) && r[j] != '\'' {
				j++
			}
			if j == len(r) {
				return nil, false
			}
			word.WriteString(string(r[i+1 : j]))
			inWord, i = true, j
		case c == '"':
			j := i + 1
			for ; j < len(r) && r[j] != '"'; j++ {
				switch {
				case r[j] == '`' || r[j] == '$' && j+1 < len(r) && r[j+1] == '(':
					return nil, false
				case r[j] == '\\' && j+1 < len(r) && strings.ContainsRune("$`\"\\", r[j+1]):
					j++
				}
				word.WriteRune(r[j])
			}
			if j == len(r) {
				return nil, false
			}
			inWord, i = true, j
		case c == ' ' || c == '\t':
			end()
		case c == '#' && !inWord:
			split()
			return segs, true
		case c == ';':
			split()
		case c == '&' && i+1 < len(r) && r[i+1] == '&':
			split()
			i++
		case strings.ContainsRune("&|<>()`", c), c == '$' && i+1 < len(r) && r[i+1] == '(':
			return nil, false
		default:
			word.WriteRune(c)
			inWord = true
		}
	}
	split()
	return segs, true
}

// unquote strips one pair of matching quotes around a YAML scalar.
func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// hasPrefix reports whether argv starts with row's words.
func hasPrefix(argv, row []string) bool {
	return len(argv) >= len(row) && slices.Equal(argv[:len(row)], row)
}

// holdsDollar reports whether a word of segs holds a $: a variable, or a
// CI's own ${{ }}, whose value the file does not give.
func holdsDollar(segs [][]string) bool {
	return slices.ContainsFunc(segs, func(argv []string) bool {
		return slices.ContainsFunc(argv, func(word string) bool { return strings.Contains(word, "$") })
	})
}

// makeTest is a line reader that stops at a Makefile line declaring a test
// target, so scan says stopped only for a file that has one. `test := x`,
// POSIX's `test ::= x` and GNU's `test :::= x` set a variable named test;
// `test:: x` is a double-colon rule, and a target.
func makeTest() func(string) bool {
	return func(line string) bool {
		name, rest, ok := strings.Cut(line, ":")
		assigns := strings.HasPrefix(rest, ":=") || strings.HasPrefix(rest, "::=")
		return !(ok && strings.TrimRight(name, " \t") == "test" && !strings.HasPrefix(line, "\t") && !assigns && !strings.HasPrefix(rest, "="))
	}
}

// npmPlaceholder is the test script npm init writes, which tests nothing.
const npmPlaceholder = "echo \"Error: no test specified\" && exit 1"

// scriptsTest reports a package.json whose scripts.test is a string other
// than npm's placeholder. The file is located with jsonscan, never decoded.
func scriptsTest(body []byte) bool {
	s, ok := script(body)
	return ok && strings.TrimSpace(s) != "" && s != npmPlaceholder
}

// testSpan is where a JSON manifest holds scripts.test, false where it does
// not or the document is no JSON.
func testSpan(body []byte) (jsonscan.Span, bool) {
	if !json.Valid(body) {
		return jsonscan.Span{}, false
	}
	top := jsonscan.ValueSpan(body)
	scripts, err := jsonscan.Lookup(body, top, "scripts")
	if err != nil || !scripts.Present() {
		return jsonscan.Span{}, false
	}
	test, err := jsonscan.Lookup(body, scripts, "test")
	return test, err == nil && test.Present()
}

// script is a JSON manifest's scripts.test, read with jsonscan.
func script(body []byte) (string, bool) {
	test, ok := testSpan(body)
	if !ok {
		return "", false
	}
	out, _, err := jsonscan.Head(body, test, MaxRead, make([]byte, 0, 256))
	if err != nil {
		return "", false
	}
	return string(out), true
}

// bunTest is the command that runs body's scripts.test under bun, whose own
// runner's command is own (bun test). Unlike npm test, that command does not
// run the script: it runs bun's own runner over every test file, so it is the
// project's command only where the script starts with it, and any other script,
// jest or vitest say, is run by bun run test.
func bunTest(body []byte, own []string) []string {
	s, _ := script(body)
	if hasPrefix(strings.Fields(s), own) {
		return own
	}
	return []string{own[0], "run", own[1]}
}

// contains is a decide that accepts the manifest when a line of it holds
// any of marks.
func contains(marks ...string) func(string, string) ([]string, string, bool) {
	return func(root, file string) ([]string, string, bool) {
		return nil, "", hasLine(root, file, marks...)
	}
}

// hasLine reports whether a line of root/rel holds any of marks, reading no
// further than the first that does.
func hasLine(root, rel string, marks ...string) bool {
	found, _ := scan(root, rel, func(line string) bool {
		return !slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(line, m) })
	})
	return found
}

// wrapper is a decide that names the project's own wrapper script when it
// sits beside the manifest.
func wrapper(script string, argv []string) func(string, string) ([]string, string, bool) {
	return func(root, _ string) ([]string, string, bool) {
		if exists(root, script) {
			return argv, "", true
		}
		return nil, "", true
	}
}

// composer is a decide that names Pest where the project has its config, the
// file pest, or its program; else `composer test` for a test script, one
// command or a list of them; else `php artisan test` where Laravel's artisan
// stands beside a tests directory; else phpunit when its config is there.
// composer.json alone names nothing. Pest comes before the script, which often
// runs a linter too, and before phpunit's config, which a Pest project has as
// well.
func composer(pest string) func(string, string) ([]string, string, bool) {
	return func(root, file string) ([]string, string, bool) {
		const program = "vendor/bin/pest"
		for _, f := range []string{pest, program} {
			if exists(root, f) {
				return []string{program}, f, true
			}
		}
		if body, ok := readJSON(root, file); ok {
			if composerScript(body) {
				return nil, "", true
			}
		}
		if regular(root, "artisan") && isDir(root, "tests") {
			return lang.ArtisanTest, "artisan", true
		}
		for _, f := range []string{"phpunit.xml", "phpunit.xml.dist"} {
			if exists(root, f) {
				return []string{"vendor/bin/phpunit"}, f, true
			}
		}
		return nil, "", false
	}
}

// rspec names `bundle exec rspec` only beside a spec directory.
func rspec(root, _ string) ([]string, string, bool) {
	fi, err := os.Lstat(filepath.Join(root, "spec"))
	return nil, "", err == nil && fi.IsDir()
}

// flutter names `flutter test` for a package on the Flutter SDK, else the
// Dart default.
func flutter(root, file string) ([]string, string, bool) {
	if hasLine(root, file, "sdk: flutter") {
		return []string{"flutter", "test"}, "", true
	}
	return nil, "", true
}

// pyTools is the test command a root's tox.ini or noxfile.py names, which
// Infer reads last (late, parity row 1(c)): tox for a tox.ini a line of
// which holds [tox] or [testenv, else nox for a regular noxfile.py. Each
// is its tool's own config, so the project names the command (Declared).
// A tox.ini whose envs run lint alone still names tox. Cost: a read of
// tox.ini to its first such line, and one Lstat of noxfile.py.
func pyTools(root string) (Inferred, bool) {
	if hasLine(root, "tox.ini", "[tox]", "[testenv") {
		return Inferred{Argv: []string{"tox"}, From: "tox.ini", Declared: true}, true
	}
	if regular(root, "noxfile.py") {
		return Inferred{Argv: []string{"nox"}, From: "noxfile.py", Declared: true}, true
	}
	return Inferred{}, false
}

// dotnet is the first .sln or .csproj at the root, in name order: none where
// the root holds more than MaxWalk entries, which are not listed (readDir).
func dotnet(root string) (string, bool) {
	es, over, ok := readDir(root, "", MaxWalk)
	if over || !ok {
		return "", false
	}
	for _, e := range es {
		if n := e.Name(); e.Type().IsRegular() && (strings.HasSuffix(n, ".sln") || strings.HasSuffix(n, ".csproj")) {
			return n, true
		}
	}
	return "", false
}

// MaxWalk caps byNames' walk: the directory entries it lists, in all, over
// every directory it enters. A tree it cannot finish under the cap names no
// command: unknown, never a guess. The number is an estimate, not a
// measure; the Stop's time budget owes it a bench.
const MaxWalk = 2048

// byNames is rule t's command for the project at root, read from the names
// of the files below it (card PYGATE1): only where one of t.Manifests is a
// regular file at the root, or, where t.Bare, none of lang.BuildManifests
// is (a bare root, row 4), at the first regular file whose name one of
// t.Files matches, in breadth-first order and, within a directory, in name
// order. It reads names alone, one directory at a time, and follows no
// link. It does not enter a directory skipDir names or whose name one of
// t.Skips matches, nor one below the root that holds a regular file named
// in t.Markers. A directory it cannot read is passed over; past MaxWalk
// entries in all it names none. Cost: one Lstat per manifest (for a Bare
// rule with none at the root, one per lang.BuildManifests too), then one
// open and one listing per directory entered, MaxWalk entries at most.
func byNames(root string, t lang.TestNames) (Inferred, bool) {
	present := func(m string) bool { return regular(root, m) }
	if len(t.Argv) == 0 || !slices.ContainsFunc(t.Manifests, present) && (!t.Bare || slices.ContainsFunc(lang.BuildManifests, present)) {
		return Inferred{}, false
	}
	left := MaxWalk
	for queue := []string{""}; len(queue) > 0; queue = queue[1:] {
		dir := queue[0]
		es, over, ok := readDir(root, dir, left)
		if over {
			return Inferred{}, false
		}
		if !ok {
			continue
		}
		left -= len(es)
		if dir != "" && slices.ContainsFunc(es, func(e os.DirEntry) bool {
			return e.Type().IsRegular() && slices.Contains(t.Markers, e.Name())
		}) {
			continue
		}
		for _, e := range es {
			switch n := e.Name(); {
			case e.Type().IsRegular() && matchAny(t.Files, n):
				return Inferred{Argv: t.Argv, From: path.Join(dir, n), FromNames: true}, true
			case e.IsDir() && !skipDir(n) && !matchAny(t.Skips, n):
				queue = append(queue, path.Join(dir, n))
			}
		}
	}
	return Inferred{}, false
}

// skipDir reports whether byNames passes over a directory named name
// whatever the rule: a dot directory, node_modules or __pycache__, as the
// index walk's skipDir does (W-DEBT.6), copied so that this package imports
// no index.
func skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "__pycache__"
}

// matchAny reports whether name matches one of patterns (path.Match); a
// malformed pattern matches nothing.
func matchAny(patterns []string, name string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool {
		ok, _ := path.Match(p, name)
		return ok
	})
}

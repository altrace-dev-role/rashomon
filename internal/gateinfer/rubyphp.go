package gateinfer

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-ai/rashomon/internal/graph/lang"
	"github.com/altrace-ai/rashomon/internal/jsonscan"
)

// The rules of a Rakefile, of composer.json's test script and of a PHPUnit
// config with no composer.json. Each names a command that is a row of
// shape's runner list, so the gate it makes binds a run by its runner.

// isDir reports a directory at root/rel, by one Lstat: a link to one is not.
func isDir(root, rel string) bool {
	fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && fi.IsDir()
}

// rakeTest names `rake test` for a Rakefile beside a test directory, with a
// Gemfile or without, only where a line of it declares the task. The
// declaration is not a nicety: with a directory named test and no such task,
// rake takes test for a file that is up to date and exits 0 having run
// nothing, and the gate would read that as a pass.
//
// A Rails application is named by this rule too, by its Rakefile's
// load_tasks, and not as `bin/rails test`: no row of shape's runner list
// reads that command, so a gate in those words would bind that one spelling
// and no run of a single test.
func rakeTest(root, file string) ([]string, string, bool) {
	if !isDir(root, "test") {
		return nil, "", false
	}
	found, _ := scan(root, file, func(line string) bool { return !declaresTest(line) })
	return nil, "", found
}

// declaresTest reports whether a Rakefile's line declares the task test:
// `task :test` in any of its spellings at the start of the line, since an
// indented one is most often a namespace's (db:test); a TestTask, Rake's or
// Minitest's, with that name or with none, which is that name; or the
// load_tasks by which Rails brings its own.
func declaresTest(line string) bool {
	if rest, ok := strings.CutPrefix(line, "task"); ok && rest != strings.TrimLeft(rest, " \t(") {
		return namesTest(strings.TrimLeft(rest, " \t("))
	}
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "#") {
		return false
	}
	for _, call := range []string{"TestTask.new", "TestTask.create"} {
		if _, rest, ok := strings.Cut(line, call); ok {
			rest = strings.TrimLeft(rest, " \t()")
			return rest == "" || rest[0] == '{' || rest[0] == '#' || isKeywordDo(rest) || namesTest(rest)
		}
	}
	return strings.HasSuffix(line, ".load_tasks")
}

// namesTest reports whether s starts with the task name test as Ruby writes
// it: a symbol, a string or a hash key, and no longer name.
func namesTest(s string) bool {
	for _, name := range []string{`"test"`, `'test'`, "test:"} {
		if strings.HasPrefix(s, name) {
			return true
		}
	}
	rest, ok := strings.CutPrefix(s, ":test")
	return ok && (rest == "" || !strings.ContainsRune("_?!:", rune(rest[0])) && !alnum(rest[0]))
}

func isKeywordDo(s string) bool {
	if !strings.HasPrefix(s, "do") {
		return false
	}
	return len(s) == 2 || !alnum(s[2]) && s[2] != '_'
}

func alnum(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || '0' <= b && b <= '9'
}

// composerScript reports a composer.json whose scripts.test holds a command:
// one string, or, as Composer also takes it, a list of strings.
func composerScript(body []byte) bool {
	test, ok := testSpan(body)
	if !ok {
		return false
	}
	if test.Kind != jsonscan.Array {
		s, ok := script(body)
		return ok && strings.TrimSpace(s) != ""
	}
	some, all := false, true
	err := jsonscan.Elements(body, test, func(e jsonscan.Span) bool {
		s, err := jsonscan.DecodeString(body, e)
		all = all && err == nil
		some = some || strings.TrimSpace(s) != ""
		return all
	})
	return err == nil && all && some
}

// phpunitAlone names PHPUnit for a project with its config, a tests
// directory and no composer.json, whose own rule speaks where it is there:
// the project's copy of the program where it has one, else the one on PATH.
// A Pest project has the same config and needs Pest, so it names none.
func phpunitAlone(root, _ string) ([]string, string, bool) {
	const program = "vendor/bin/phpunit"
	if exists(root, lang.ComposerManifest) || exists(root, lang.PestConfig) || !isDir(root, "tests") {
		return nil, "", false
	}
	if exists(root, program) {
		return []string{program}, "", true
	}
	return nil, "", true
}

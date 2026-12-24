// This file reads a Maven or Gradle line word by word, as the tool reads it,
// where the test row's words are not at its front (the Java test commands
// card, repairs R1, R2, R5 and R6): `mvn clean test`, `mvn -T 4 verify`,
// `./gradlew clean build`, `./gradlew :app:test`. The refusals and the
// hiding flags stay rowOf's (R4), read over every word after the program.

package shape

import (
	"path"
	"slices"
	"strings"
)

// ReadWhole reports whether the Bash line command is a run of a test row
// read whole (buildToolRuns), found from the words after its program as the
// tool reads them rather than at its front: true for `mvn verify`, `mvn clean
// test` and `./gradlew build`, false for `mvn test`, `mvn -B test -q`,
// `./gradlew test` and a line no test row names. Its program is found as
// Derive's verb class finds it (keptProgram, runnerPrefix), and a line the
// lexer could not read to its end is false. A declared gate's argv or alias,
// one command whose words are each quoted to stand as one, is read so: one
// read whole is keyed by its exact words only (verify's declaredGates), so a
// declared mvn verify is not met by mvn test. Cost: one lexing of the line.
func ReadWhole(command string) bool {
	toks, err := tokenizeProgram(command)
	if err != nil || controlByte(command) {
		return false
	}
	i, ok := keptProgram(toks, false, false)
	if !ok {
		return false
	}
	i, prog, ok := runnerPrefix(toks, i, path.Base(toks[i].text))
	if !ok {
		return false
	}
	_, _, _, whole := runnerMatch(toks, i, prog, len(toks), testCommands)
	return whole
}

// buildToolRuns reports whether the command whose program, named prog, is the
// token at i, and which ends before toks[end], runs the tests as row c, the
// test row of mvn, mvnw, gradle or gradlew, read as the tool reads its words
// (rowOf asks only where the row's words are not at the front). Each word
// after the program is an option, the value of the option before it, or a
// goal (Maven) or task (Gradle), in any order; the line runs the tests where
// a goal or task does (buildTool.goal), and for Gradle where no task that
// runs them is left out (buildTool.exclude). An option that takes a value
// takes the next word, so `mvn -P test compile` runs no test: test is a
// profile there (R2).
//
// It reads only what it can name. A word that is not one literal word of the
// command (a quote, an expansion, a glob, a separator, a word on a later
// line), an option on none of the tool's lists, an option that takes a value
// and has none, `--define=p`, whose property the skip and hide checks would
// not see, and for Maven a word that is no goal each leave the line unread,
// the build run 1.2 reads it as: the under-claim. So do the options that move
// the build to another directory or build file -- Maven's -f and --file,
// Gradle's -p, --project-dir, -b, --build-file, -c and --settings-file --
// which are on no list: the location rule does not read them, and a run read
// there would bind to the gate of the directory the line started in (R7,
// held).
func buildToolRuns(toks []token, i int, prog string, end int, c []string) bool {
	var t buildTool
	switch {
	case len(c) != 2 || c[1] != "test":
		return false
	case prog == "mvn" || prog == "mvnw":
		t = mavenTool
	case prog == "gradle" || prog == "gradlew":
		t = gradleTool
	default:
		return false
	}
	ws := argWords(toks, i+1, end)
	runs := false
	for n := 0; n < len(ws); n++ {
		if !plainArg(toks, ws[n]) {
			return false
		}
		w := toks[ws[n]].text
		name, value, eq := strings.Cut(w, "=")
		switch {
		case !strings.HasPrefix(w, "-"):
			known, tests := t.goal(w)
			if !known {
				return false
			}
			runs = runs || tests
		case slices.Contains(t.switches, w):
		case slices.Contains(t.valued, w):
			n++
			if n >= len(ws) || !plainArg(toks, ws[n]) {
				return false
			}
			if slices.Contains(t.exclude, w) && gradleTask(toks[ws[n]].text, "test", "check") {
				return false
			}
		case eq && strings.HasPrefix(name, "--") && name != "--define" && slices.Contains(t.valued, name):
			if slices.Contains(t.exclude, name) && gradleTask(value, "test", "check") {
				return false
			}
		case gluedValue(w, t.glued):
		default:
			return false
		}
	}
	return runs
}

// tscTypecheck reports whether the command whose words after its program, and
// any leading flag of it, start at toks[from] and end before toks[end] is row
// c, a typecheck row that ends in --noEmit, with other words before that flag:
// `tsc -p . --noEmit`, `npx tsc -p tsconfig.json --noEmit` (rules version 34;
// rowOf asks only where the row's words are not at the front). The words of c
// between its program and the flag stand first, as written.
//
// It reads --noEmit as the compiler does. The word true or false after it is
// its value, and one false anywhere is no check, whatever another --noEmit
// says; as the word after -p or --project it is that option's value; and
// `--noEmit=false` is no option of the compiler's and no match. A -- ends the
// options read. A word before it that is not one literal word may be the flag's
// or the option's, or more words than one, and leaves the line the build it
// read as: the under-claim.
func tscTypecheck(toks []token, from, end int, c []string) bool {
	flag := c[len(c)-1]
	if flag != "--noEmit" {
		return false
	}
	ws := argWords(toks, from, end)
	for _, want := range c[1 : len(c)-1] {
		if len(ws) == 0 || !plainArg(toks, ws[0]) || toks[ws[0]].text != want {
			return false
		}
		ws = ws[1:]
	}
	found := false
	for n := 0; n < len(ws); n++ {
		if !plainArg(toks, ws[n]) {
			if !found {
				return false
			}
			continue
		}
		switch toks[ws[n]].text {
		case "--":
			return found
		case "-p", "--project":
			if n++; !found && n < len(ws) && !plainArg(toks, ws[n]) {
				return false
			}
		case flag:
			if n+1 < len(ws) && toks[ws[n+1]].text == "false" {
				return false
			}
			found = true
		}
	}
	return found
}

// buildTool is how one tool reads the words after its program: the options
// that take no value (switches), the ones that take the next word as theirs
// (valued), and a long one its value after an = (`--threads=4`), the short
// ones a value may be written on (glued: `-DskipTests`, `-T4`), the options
// whose value is a task left out (exclude), and which goals or tasks it knows
// and which of them run the tests (goal).
type buildTool struct {
	switches, valued, glued, exclude []string
	goal                             func(word string) (known, tests bool)
}

var (
	// mavenTool is Maven's reading (Maven's CLIManager, the card's MC page).
	// -v, --version, -version and -h are refusals (notARun, notARunAny) and
	// -fn, --fail-never and -Dmaven.test.failure.ignore hiding flags, which
	// rowOf reads after this; the ones that take no value are switches here
	// only so that the line is read at all.
	mavenTool = buildTool{
		switches: []string{
			"-am", "--also-make", "-amd", "--also-make-dependents", "-B", "--batch-mode",
			"-C", "--strict-checksums", "-c", "--lax-checksums", "-e", "--errors",
			"-fae", "--fail-at-end", "-ff", "--fail-fast", "-fn", "--fail-never",
			"-N", "--non-recursive", "-nsu", "--no-snapshot-updates", "-ntp", "--no-transfer-progress",
			"-o", "--offline", "-q", "--quiet", "-U", "--update-snapshots",
			"-V", "--show-version", "-X", "--debug",
		},
		valued: []string{
			"-b", "--builder", "-D", "--define", "-gs", "--global-settings", "-gt", "--global-toolchains",
			"-l", "--log-file", "-P", "--activate-profiles", "-pl", "--projects", "-rf", "--resume-from",
			"-s", "--settings", "-t", "--toolchains", "-T", "--threads",
		},
		glued: []string{"-D", "-P", "-T"},
		goal:  mavenGoal,
	}

	// gradleTool is Gradle's reading (Gradle's command-line reference, the
	// card's GC page; --tests, --rerun, --fail-fast and --debug-jvm are the
	// test task's own options, the GT page). --dry-run, -m, -v, -t and
	// --continuous are refusals (notARun), read by rowOf after this.
	gradleTool = buildTool{
		switches: []string{
			"--no-daemon", "--daemon", "-q", "--quiet", "-w", "--warn", "-i", "--info", "-d", "--debug",
			"-s", "--stacktrace", "-S", "--full-stacktrace", "--scan", "--no-scan",
			"--build-cache", "--no-build-cache", "--configuration-cache", "--no-configuration-cache",
			"--configure-on-demand", "--no-configure-on-demand", "--parallel", "--no-parallel",
			"--watch-fs", "--no-watch-fs", "--continue", "--offline", "--refresh-dependencies",
			"--rerun-tasks", "--profile", "--rerun", "--fail-fast", "--debug-jvm",
		},
		valued: []string{
			"-x", "--exclude-task", "-D", "--system-prop", "-P", "--project-prop",
			"-g", "--gradle-user-home", "-I", "--init-script", "--include-build",
			"--project-cache-dir", "--console", "--warning-mode", "--max-workers", "--priority",
			"--tests",
		},
		glued:   []string{"-D", "-P"},
		exclude: []string{"-x", "--exclude-task"},
		goal:    gradleGoal,
	}
)

// mavenGoal reads a Maven goal: a phase of the clean, default or site
// lifecycle (the card's ML page), which runs the tests when it is the default
// lifecycle's test phase or one after it (mavenTestPhases, R1), or a plugin's
// goal, written with a colon (`surefire:test`, `dependency:tree`), which runs
// no phase before it and so is never the tests' run (R5): `mvn surefire:test`
// tests the classes last compiled. Any other word is no goal, which Maven
// fails on before any test runs.
func mavenGoal(word string) (known, tests bool) {
	switch {
	case strings.Contains(word, ":"):
		return true, false
	case slices.Contains(mavenTestPhases, word):
		return true, true
	}
	return slices.Contains(mavenOtherPhases, word), false
}

var (
	// mavenTestPhases are the default lifecycle's phases from test on, phases
	// 15 to 23 (R1).
	mavenTestPhases = []string{
		"test", "prepare-package", "package", "pre-integration-test", "integration-test",
		"post-integration-test", "verify", "install", "deploy",
	}
	// mavenOtherPhases are the other phases: the clean lifecycle's, the
	// default lifecycle's before test (test-compile among them, which runs no
	// test), and the site lifecycle's.
	mavenOtherPhases = []string{
		"pre-clean", "clean", "post-clean",
		"validate", "initialize", "generate-sources", "process-sources", "generate-resources",
		"process-resources", "compile", "process-classes", "generate-test-sources",
		"process-test-sources", "generate-test-resources", "process-test-resources",
		"test-compile", "process-test-classes",
		"pre-site", "site", "post-site", "site-deploy",
	}
)

// gradleGoal reads a Gradle task: any word, since a build names its own
// tasks. It runs the tests when it is test, or check or build, which depend on
// test (the card's GJ page), by name or as a project path ending in one
// (`:app:test`, `app:check`). A name Gradle would complete from a prefix
// (`che` for check) is not read as the task it completes to (L5).
func gradleGoal(word string) (known, tests bool) {
	return true, gradleTask(word, "test", "check", "build")
}

// gradleTask reports word as one of names, or as a project path ending in one.
// A task left out (-x) that is test or check, or a path ending in one, leaves
// out the tests reached through it (R6).
func gradleTask(word string, names ...string) bool {
	for _, n := range names {
		if word == n || strings.HasSuffix(word, ":"+n) {
			return true
		}
	}
	return false
}

// gluedValue reports w as one of glued with its value written on it.
func gluedValue(w string, glued []string) bool {
	for _, g := range glued {
		if len(w) > len(g) && strings.HasPrefix(w, g) {
			return true
		}
	}
	return false
}

// plainArg reports the token at k as one literal word (literalWord) of the
// command, not a word on a later line, which the shell runs as a command of
// its own.
func plainArg(toks []token, k int) bool {
	return !toks[k].nlBefore && literalWord(toks, k)
}

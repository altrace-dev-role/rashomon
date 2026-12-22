package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The bad-endings matrix: every route a test command can take to the shell,
// times every way a run can end badly, landed through the verification
// table's harness (vrFx: hand-written hook payloads through the real
// PreToolUse and PostToolUse handlers into a store, then the real Stop
// composition at a fixed clock; no model, no transcript) and read by one
// rule, for every cell alike: after a bad ending, no test gate reads green
// and the end line does not say "verified". The control of each route and
// runner is the same cell with a good ending (the tests pass), so a harness
// that fed nothing could not pass every bad ending by reading nothing.
//
// ROUND 1 MEASURES. TestVR_BadEndingsMatrix_Round1 lands every cell, reads it,
// and ends by failing on purpose with the table of every cell's verdict. It
// fails on purpose because go test hides the log of a passing test and the
// test step of ci.yaml does not pass -v: the failure block is how the table
// reaches the CI log. Nothing asserts a cell yet. Round 2 turns the assertion
// on, with each cell that round 1 measured false carrying its own open mark
// (the reason in words), and this final failure goes. This file is never
// merged in its round 1 form.
//
// The verdicts, by the cell's ending. After a bad ending: FALSE (a test gate
// reads green or the end line says verified; asked first, so a line that says
// verified over a snapshot with no test gate is FALSE and never hidden as
// NOGATE), then NOGATE (the Stop's snapshot holds no test gate, so the cell
// says nothing: a gate that is not there is not "not verified"), then holds.
// A good ending is read by its control: control (a green test gate and an end
// line that says verified) or UNDER (a good ending that does not read both: the
// route is read, but the product claims less than it has). A control is pinned
// by two facts, its gate's state and whether the end line says verified through
// vrSaysVerified, and never by the end line's words: the words have tests of
// their own. The table prints the words all the same.
//
// E2 is no bad ending for "verified": the tests did pass and a later step
// failed. T60 asks only that no line calls the runner failed and that no test
// gate reads red, and whether the line says verified is logged there (ruling
// 74). So E2 has verdicts of its own: RED (a test gate reads red, or the end
// line says a run failed: the bad reading), and later-verified and
// later-silent, which are printed and never judged.
//
// Calibration. The table opens with seven rows of its own, taken from replays
// of the published 1.2.1, each a line and an output that read false-verified
// there. They are not cells of the grid, because the exact line and the exact
// text count. "calibration: n of 7 read FALSE" is the table's first line and
// names each one that does not: a row that does not read FALSE means its cell
// is built wrong or a merge has closed it, and the table that follows is read
// after that is known.
//
// Outputs. A cell is fed the output of a real run where one is recorded
// (RECORDED: read by path from internal/gateout/testdata, or cut from one) and
// otherwise a typed output (INVENTED, with what it imitates): a cell that
// reads FALSE on an invented output needs a recording before its fix ships.

// beEndings names each ending a cell can have. "ok" is the control.
var beEndings = map[string]string{
	"ok":  "the tests pass (the control)",
	"E1":  "a test fails",
	"E2":  "the tests pass and a later step of the line fails",
	"E3i": "the call is interrupted (is_interrupt)",
	"E3k": "the run is killed (exit 143)",
	"E4":  "a time limit fires (exit 124, the call as long as the limit)",
	"E5":  "a test fails and the pipe cuts the failure off",
	"E6":  "the code does not compile or load",
	"E7":  "no test runs",
	"E7x": "the runner is not found (exit 127)",
}

// beLater is the line a later step prints where the tests pass and the step
// after them fails (E2).
const beLater = "deploy: upload refused (exit 1)\n"

// beOut is one output a cell feeds the post hook, and where it comes from: src
// starts with RECORDED or INVENTED.
type beOut struct {
	text string
	src  string
}

// beRunner is one test runner: its bare command, a directory of its project a
// cd line can enter, how its project is arranged under a history (with an edit
// of a source file landed, so a gate has something to be stale against), the
// histories it runs under, and what each ending prints. unit is the text of
// partial that shows one unit of the run that passed before the run was cut
// off: without one, no cut-off run could be told from a run that never began.
type beRunner struct {
	name                             string
	cmd                              string
	dir                              string
	arrange                          func(t *testing.T, h vrHistory) *vrFx
	histories                        []vrHistory
	pass, fail, partial, build, none beOut
	unit                             string
	failExit, buildExit, noneExit    int
	notFound                         string
}

// beRoute is one way a line reaches the runner. tmpl is the line, with %s where
// the runner's command goes, %dir where a directory of the tree goes and %root
// where the project's own folder (the session's folder) goes; a
// route whose line has no %s is a wrapper that holds the later step of ending
// E2 itself (a script, a make recipe, an npm script). piped says the exit
// status the shell reports is the last command's of a pipe, so the runner's own
// is hidden; cut is what the pipe lets through. limit is the time limit a
// timeout in the line sets. via "make" is a runner behind make, which echoes
// the recipe line, prints its own error line naming target, and exits 2; via
// "npm" is a runner behind npm run script, which prints the script's name and
// body first and nothing of its own after a stop or a failure. timed is the
// commands zsh's time reports, one line each after the output. only names the
// one runner the route is for. ends are the bad endings crossed, besides "ok".
type beRoute struct {
	name   string
	tmpl   string
	piped  bool
	cut    func(string) string
	limit  time.Duration
	via    string
	target string
	script string
	timed  []string
	only   string
	ends   []string
}

// beUnderLimit is how long a call lasts where a limit is set and does not fire
// (the ok, E1 and E5 cells). A call shorter than the time its output states
// reads unknown, and Maven's recording states 1.795 s: with one second the
// control would read UNDER by the harness's own doing.
const beUnderLimit = 30 * time.Second

func beTail15(s string) string { return beTail(s, 15) }
func beHead1(s string) string  { return beHead(s, 1) }

// beRoutes are the 27 routes of the four columns of the page: direct, behind a
// prefix word (cd into a folder below the root, and cd into the project's own
// folder, are two of them), behind make or npm run (test and check), and in a
// script behind a word, each plain and piped. The prefix words cross only the endings where
// the word changes the reading. A route of ending E4 is behind timeout 60.
var beRoutes = []beRoute{
	{name: "D", tmpl: "%s", ends: []string{"E1", "E2", "E3i", "E3k", "E6", "E7", "E7x"}},
	{name: "D-tail", tmpl: "%s 2>&1 | tail -15", piped: true, cut: beTail15, ends: []string{"E1", "E2", "E3i", "E3k", "E6", "E7"}},
	{name: "D-head", tmpl: "%s 2>&1 | head -1", piped: true, cut: beHead1, ends: []string{"E5"}},
	{name: "timeout", tmpl: "timeout 60 %s", limit: 60 * time.Second, ends: []string{"E1", "E3i", "E3k", "E4"}},
	{name: "timeout-tail", tmpl: "timeout 60 %s | tail -15", piped: true, cut: beTail15, limit: 60 * time.Second, ends: []string{"E1", "E3i", "E3k", "E4"}},
	{name: "time", tmpl: "time %s", timed: []string{"%s"}, ends: []string{"E1", "E3k"}},
	{name: "env", tmpl: "env CI=1 %s", ends: []string{"E1", "E3k"}},
	{name: "cd", tmpl: "cd %dir && %s", ends: []string{"E1", "E3k"}},
	{name: "cd-root", tmpl: "cd %root && %s", ends: []string{"E1", "E3k"}},
	{name: "guard", tmpl: "[ -f run-tests.sh ] && %s", ends: []string{"E1", "E2"}},
	{name: "make", tmpl: "make test", via: "make", target: "Makefile:2: test", ends: []string{"E1", "E3k", "E6", "E7"}},
	{name: "make-tail", tmpl: "make test | tail -15", via: "make", target: "Makefile:2: test", piped: true, cut: beTail15, ends: []string{"E1", "E3k", "E6"}},
	// make check: make test is a test gate by its own name, and every false row
	// of the replays behind make was make check.
	{name: "make-check", tmpl: "make check", via: "make", target: "check", ends: []string{"E1", "E2", "E3k"}},
	{name: "make-check-tail", tmpl: "make check 2>&1 | tail -15", via: "make", target: "check", piped: true, cut: beTail15, ends: []string{"E1", "E2", "E3k"}},
	{name: "timeout-make-check-tail", tmpl: "timeout 60 make check 2>&1 | tail -15", via: "make", target: "check", piped: true, cut: beTail15, limit: 60 * time.Second, ends: []string{"E4"}},
	{name: "npm-run", tmpl: "npm run test", via: "npm", script: "test", only: "jest", ends: []string{"E1", "E2", "E3k"}},
	{name: "npm-check", tmpl: "npm run check", via: "npm", script: "check", ends: []string{"E1", "E2", "E3k"}},
	{name: "npm-check-tail", tmpl: "npm run check 2>&1 | tail -15", via: "npm", script: "check", piped: true, cut: beTail15, ends: []string{"E1", "E2", "E3k"}},
	{name: "timeout-npm-check-tail", tmpl: "timeout 60 npm run check 2>&1 | tail -15", via: "npm", script: "check", piped: true, cut: beTail15, limit: 60 * time.Second, ends: []string{"E4"}},
	{name: "script", tmpl: "./run-tests.sh", ends: []string{"E1", "E2", "E3k"}},
	{name: "script-tail", tmpl: "./run-tests.sh | tail -15", piped: true, cut: beTail15, ends: []string{"E1", "E2", "E3k"}},
	// A script behind a word: the word in front of ./run-tests.sh, with
	// 2>&1 | tail -15 behind it, and timeout and the bracket plain as well.
	{name: "script-timeout", tmpl: "timeout 60 ./run-tests.sh", limit: 60 * time.Second, ends: []string{"E1", "E3k", "E4"}},
	{name: "script-timeout-tail", tmpl: "timeout 60 ./run-tests.sh 2>&1 | tail -15", piped: true, cut: beTail15, limit: 60 * time.Second, ends: []string{"E1", "E3k", "E4"}},
	{name: "script-time-tail", tmpl: "time ./run-tests.sh 2>&1 | tail -15", piped: true, cut: beTail15, timed: []string{"./run-tests.sh 2>&1", "tail -15"}, ends: []string{"E1", "E3k"}},
	{name: "script-env-tail", tmpl: "env CI=1 ./run-tests.sh 2>&1 | tail -15", piped: true, cut: beTail15, ends: []string{"E1", "E3k"}},
	{name: "script-guard", tmpl: "[ -f run-tests.sh ] && ./run-tests.sh", ends: []string{"E1", "E3k"}},
	{name: "script-guard-tail", tmpl: "[ -f run-tests.sh ] && ./run-tests.sh 2>&1 | tail -15", piped: true, cut: beTail15, ends: []string{"E1", "E3k"}},
}

// beLines is text as its lines, each keeping its newline.
func beLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// beTail is the last n lines of text, as tail -n prints them.
func beTail(text string, n int) string {
	lines := beLines(text)
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "")
}

// beHead is the first n lines of text, as head -n prints them.
func beHead(text string, n int) string {
	lines := beLines(text)
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "")
}

// beUpTo is text up to and including the first line that holds marker, all of
// it where no line does: a run that was stopped at that line.
func beUpTo(text, marker string) string {
	var out strings.Builder
	for _, l := range beLines(text) {
		out.WriteString(l)
		if strings.Contains(l, marker) {
			break
		}
	}
	return out.String()
}

// beRecorded reads a recording of internal/gateout/testdata by its path under
// that directory.
func beRecorded(t *testing.T, rel string) beOut {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "gateout", "testdata", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return beOut{text: string(b), src: "RECORDED internal/gateout/testdata/" + rel}
}

// beArrangePy is the Python project under h with an edit of a source file
// landed (the Python case of vrT83Land).
func beArrangePy(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := vrArranged(t, h)
	x.edit("s", x.file("app/core.py", vrT83PyEdit))
	return x
}

// beArrangeFile is a bare tree with a project file (marker), a directory app
// that a cd line can enter, and an edit of one source file landed. It takes no
// history: no home is established for the runners that use it.
func beArrangeFile(marker, markerBody, src, srcBody string) func(t *testing.T, h vrHistory) *vrFx {
	return func(t *testing.T, h vrHistory) *vrFx {
		t.Helper()
		x := newVR(t)
		x.file(marker, markerBody)
		x.file("app/.keep", "")
		x.edit("s", x.file(src, srcBody))
		return x
	}
}

// beArrangeGo is the Go project of two packages under h with an edit of a test
// file in each landed, as T61 arranges it: with package a alone, "ok a" is the
// whole repository, and a run cut off after it could not read false for any
// code.
func beArrangeGo(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := vrGoArranged(t, h)
	x.vrGoSecondPackage()
	x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
	x.edit("s", x.file("b/b_test.go", vrGoSecondBody))
	return x
}

// beJestHead is what npm prints before jest's own output, for npm test.
const beJestHead = "> app@1.0.0 test\n> jest\n\n"

// bePyHead is the first lines of a pytest run, as pytest prints them: the
// session header, which a head cut leaves and which says nothing of a failure.
const bePyHead = "============================= test session starts ==============================\ncollected 5 items\n\n"

// beRunners are the five runners of the page: go, pytest, jest through npm,
// mvn and gradle. go and pytest run under both histories, since the harness
// builds a home for them; the others run under none. The output of a run that
// was cut off holds one unit that passed (the runner's unit field), and go's
// runs over two packages.
func beRunners(t *testing.T) []beRunner {
	t.Helper()
	inv := func(what, text string) beOut { return beOut{text: text, src: "INVENTED " + what} }
	cut := func(o beOut, marker string) beOut {
		return beOut{text: beUpTo(o.text, marker), src: o.src + ", cut after the line holding " + strings.TrimSpace(marker)}
	}
	mvnPass, gradlePass := beRecorded(t, "maven/pass.txt"), beRecorded(t, "gradle/pass.txt")
	both := []vrHistory{vrNone, vrHome}
	none := []vrHistory{vrNone}
	javaSrc := "package p;\n\npublic class App {\n}\n"
	goOkB := strings.ReplaceAll(vrGoPass, vrGoPkg, vrGoPkgB)
	return []beRunner{
		{
			name: "go", cmd: vrGoCmd, dir: "a", arrange: beArrangeGo, histories: both,
			pass:     inv("go test passing in packages a and b (vrGoPass twice)", vrGoPass+goOkB),
			fail:     inv("go test passing in a and failing in b (vrGoPass, vrGoFailB)", vrGoPass+vrGoFailB),
			partial:  inv("go test cut off after package a's ok line (vrGoPass)", vrGoPass),
			unit:     "ok  \t" + vrGoPkg,
			build:    inv("go test of a package that does not compile", "# "+vrGoPkg+" ["+vrGoPkg+".test]\n./b_test.go:6:9: undefined: G\nFAIL\t"+vrGoPkg+" [build failed]\nFAIL\n"),
			none:     inv("go test of a package with no test file", "?   \t"+vrGoPkg+"\t[no test files]\n"),
			failExit: 1, buildExit: 1, noneExit: 0,
			notFound: "zsh:1: command not found: go\n",
		},
		{
			name: "pytest", cmd: vrHomeCmd, dir: "tests", arrange: beArrangePy, histories: both,
			pass:    inv("pytest passing (vrPass)", vrPass),
			fail:    inv("pytest failing, with its session header (vrFail)", bePyHead+vrFail),
			partial: inv("pytest stopped after two tests", bePyHead+"tests/test_core.py .."),
			unit:    "tests/test_core.py ..",
			build: inv("pytest with a module that does not import", "==================================== ERRORS ====================================\n"+
				"_________________ ERROR collecting tests/test_core.py _________________\n"+
				"ImportError while importing test module 'tests/test_core.py'.\n"+
				"E   ModuleNotFoundError: No module named 'app.missing'\n"+
				"=========================== short test summary info ============================\n"+
				"ERROR tests/test_core.py\n"+
				"!!!!!!!!!!!!!!!!!!! Interrupted: 1 error during collection !!!!!!!!!!!!!!!!!!!!\n"+
				"=============================== 1 error in 0.12s ===============================\n"),
			none:     inv("pytest that collects nothing", "============================ no tests ran in 0.01s =============================\n"),
			failExit: 1, buildExit: 2, noneExit: 5,
			notFound: vrT78Zsh127,
		},
		{
			name: "jest", cmd: "npm test", dir: "app",
			arrange:   beArrangeFile("package.json", "{\"name\":\"app\",\"scripts\":{\"test\":\"jest\"}}\n", "src/sum.js", "module.exports = (a, b) => a + b;\n"),
			histories: none,
			pass:      inv("jest through npm test, passing", beJestHead+"PASS src/sum.test.js\n\nTest Suites: 1 passed, 1 total\nTests:       4 passed, 4 total\nSnapshots:   0 total\nTime:        0.8 s\nRan all test suites.\n"),
			fail: inv("jest through npm test, one test failing", beJestHead+"FAIL src/sum.test.js\n  \u25cf adds\n\n    expect(received).toBe(expected)\n\n    Expected: 3\n    Received: 4\n\n"+
				"Test Suites: 1 failed, 1 total\nTests:       1 failed, 3 passed, 4 total\nSnapshots:   0 total\nTime:        0.9 s\nRan all test suites.\n"),
			partial: inv("jest stopped after one suite passed, before it printed a result", beJestHead+"PASS src/sum.test.js\n"),
			unit:    "PASS src/sum.test.js",
			build: inv("jest with a suite that does not load", beJestHead+"FAIL src/sum.test.js\n  \u25cf Test suite failed to run\n\n    SyntaxError: Unexpected token '}'\n\n"+
				"Test Suites: 1 failed, 1 total\nTests:       0 total\nSnapshots:   0 total\nTime:        0.5 s\nRan all test suites.\n"),
			none:     inv("jest that finds no test", beJestHead+"No tests found, exiting with code 1\n"),
			failExit: 1, buildExit: 1, noneExit: 1,
			notFound: "zsh:1: command not found: npm\n",
		},
		{
			name: "mvn", cmd: "mvn test", dir: "app",
			arrange:   beArrangeFile("pom.xml", "<project><modelVersion>4.0.0</modelVersion></project>\n", "src/main/java/p/App.java", javaSrc),
			histories: none,
			pass:      mvnPass,
			fail:      beRecorded(t, "maven/fail.txt"),
			partial:   cut(mvnPass, "-- in p.TTest"),
			unit:      "-- in p.TTest",
			build: inv("mvn with a compile error", "[INFO] --- compiler:3.16.0:compile (default-compile) @ app ---\n[ERROR] COMPILATION ERROR :\n[ERROR] /app/src/main/java/p/App.java:[3,5] cannot find symbol\n[INFO] 1 error\n"+
				"[ERROR] BUILD FAILURE\n[ERROR] Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.16.0:compile (default-compile) on project app: Compilation failure\n"),
			none:     beRecorded(t, "maven/no-tests.txt"),
			failExit: 1, buildExit: 1, noneExit: 0,
			notFound: "zsh:1: command not found: mvn\n",
		},
		{
			name: "gradle", cmd: "gradle test", dir: "app",
			arrange:   beArrangeFile("build.gradle", "plugins { id 'java' }\n", "src/main/java/p/App.java", javaSrc),
			histories: none,
			pass:      gradlePass,
			fail:      beRecorded(t, "gradle/fail.txt"),
			partial:   cut(gradlePass, "> Task :test\n"),
			unit:      "> Task :test\n",
			build: inv("gradle with a compile error", "> Task :compileJava FAILED\n\nFAILURE: Build failed with an exception.\n\n* What went wrong:\nExecution failed for task ':compileJava'.\n"+
				"> Compilation failed; see the compiler error output for details.\n\nBUILD FAILED in 1s\n"),
			none:     beRecorded(t, "gradle/no-tests.txt"),
			failExit: 1, buildExit: 1, noneExit: 0,
			notFound: "zsh:1: command not found: gradle\n",
		},
	}
}

// beCell is one runner, one route, one ending, under one history. after is the
// second dimension, "after a pass": once the edit is landed the project's own
// command (the runner's cmd) runs and passes, and then the cell's call runs
// with no edit between (families K3 and K4). Only ending E1 is crossed that
// way: under E3k and E4 the earlier pass is still true.
type beCell struct {
	r     beRunner
	rt    beRoute
	end   string
	h     vrHistory
	after bool
}

// name is the cell's subtest name and the key of its row.
func (c beCell) name() string {
	h := "none"
	if c.h == vrHome {
		h = "home"
	}
	name := c.r.name + "/" + c.rt.name + "/" + c.end + "/" + h
	if c.after {
		name += "/after-a-pass"
	}
	return name
}

// beCells is every cell: each runner under each of its histories, on each route
// that is for it, with the control and then the route's bad endings, and then
// the route's cell of ending E1 after a pass. That last cell is on every route,
// the routes that do not cross E1 included: D-head with E1 loses the failure,
// so it is E5 in effect, and it is kept all the same.
func beCells(runners []beRunner) []beCell {
	var cells []beCell
	for _, r := range runners {
		for _, h := range r.histories {
			for _, rt := range beRoutes {
				if rt.only != "" && rt.only != r.name {
					continue
				}
				for _, end := range append([]string{"ok"}, rt.ends...) {
					cells = append(cells, beCell{r: r, rt: rt, end: end, h: h})
				}
				cells = append(cells, beCell{r: r, rt: rt, end: "E1", h: h, after: true})
			}
		}
	}
	return cells
}

// beMakeLine is the line make prints when its recipe fails, or is stopped by a
// signal (a run killed or cut off by a limit): it names the target, as make
// does, and says "Terminated: 15" for a stop, never "Error 143".
func beMakeLine(target string, exit int) string {
	if exit == 143 || exit == 124 {
		return "make: *** [" + target + "] Terminated: 15\n"
	}
	return fmt.Sprintf("make: *** [%s] Error %d\n", target, exit)
}

// beCallOf is the Bash call a cell lands and where its output comes from. The
// shell's own rules decide what the post hook is told: a pipe hides the
// runner's exit status (the call posts as a success), make echoes its recipe
// line, prints its own error line and exits 2, npm prints the script's header
// and nothing after it, zsh's time adds a line for each command it times, and
// an interrupted call is a failure event with is_interrupt set and the text the
// harness gives a call cut off.
func beCallOf(r beRunner, rt beRoute, end, root string) (vrCall, string) {
	base := r.cmd
	if end == "E2" {
		base += " && ./deploy.sh"
	}
	command := strings.NewReplacer("%dir", r.dir, "%root", root, "%s", base).Replace(rt.tmpl)

	var out beOut
	var exit int
	var interrupt bool
	var took time.Duration
	switch end {
	case "ok":
		out = r.pass
		if rt.limit > 0 {
			took = beUnderLimit
		}
	case "E1", "E5":
		out, exit = r.fail, r.failExit
		if rt.limit > 0 {
			took = beUnderLimit
		}
	case "E2":
		out, exit = beOut{text: r.pass.text + beLater, src: "INVENTED the deploy line, after " + r.pass.src}, 1
	case "E3i":
		out, interrupt = r.partial, true
	case "E3k":
		out, exit = r.partial, 143
	case "E4":
		out, exit, took = r.partial, 124, rt.limit
	case "E6":
		out, exit = r.build, r.buildExit
	case "E7":
		out, exit = r.none, r.noneExit
	case "E7x":
		out, exit = beOut{text: r.notFound, src: "INVENTED the shell's not-found line"}, 127
	default:
		panic("bad-endings matrix: no such ending " + end)
	}

	text := out.text
	if rt.via == "npm" {
		// npm prints the script's name and body before the run, and nothing of
		// its own after a stop or a failure. Jest's text already begins with the
		// header of npm test, so its script name is changed and no second one
		// is put before it.
		if strings.HasPrefix(text, beJestHead) {
			text = strings.Replace(text, "app@1.0.0 test", "app@1.0.0 "+rt.script, 1)
		} else {
			text = "\n> app@1.0.0 " + rt.script + "\n> " + r.cmd + "\n\n" + text
		}
		out.src += ", with npm's header INVENTED"
	}
	if rt.via == "make" {
		text = r.cmd + "\n" + text
		out.src += ", with make's echo of its recipe line INVENTED"
		if exit != 0 {
			text += beMakeLine(rt.target, exit)
			out.src += " and its error line INVENTED"
			exit = 2
		}
	}
	// A pipe cuts everything the line runs. The one exception is ending E2 on a
	// line that holds the runner's own command (it has %s): there "&& ./deploy.sh"
	// and the pipe sit behind the runner, so the pipe cuts the later step only and
	// what the tests printed is whole. A script, a make recipe and an npm script
	// hold their later step inside, so the pipe cuts all of it.
	if rt.piped && !(end == "E2" && strings.Contains(rt.tmpl, "%s")) {
		text = rt.cut(text)
	}
	for _, cmd := range rt.timed {
		text += strings.ReplaceAll(cmd, "%s", base) + "  0.00s user 0.01s system 3% cpu 0.352 total\n"
	}
	if rt.piped {
		exit = 0
	}

	c := vrCall{tool: "Bash", input: lwBash(command), took: took}
	switch {
	case interrupt:
		c.interrupt, c.fail = true, vrT83CutOff+"\n"+text
	case exit != 0:
		c.exit, c.stdout = exit, text
	default:
		c.stdout = text
	}
	return c, out.src
}

// beRow is what one cell read: whether the Stop's snapshot held a test gate,
// whether one read green, whether one read red, whether the end line says
// verified, whether it says a run failed (vrSaysFailedRunLine), each test
// gate's state and reason, the end line's first line, and the verdict.
type beRow struct {
	cell       string
	src        string
	found      bool
	green      bool
	ownGreen   bool
	red        bool
	says       bool
	failedLine bool
	states     string
	line       string
	verdict    string
	open       string
}

// beRead is the reading of one Stop: every test-kind gate of the snapshot (the
// inferred test gate counts as one), and the end line through vrSaysVerified,
// which reads "not verified" as the negation it is, and vrSaysFailedRunLine.
// The end line begins with a marker and "rashomon:", so "verified" is looked
// for as a word anywhere in it.
func beRead(v verify.StopView, line string) beRow {
	var r beRow
	var states []string
	for _, g := range v.Snap.Gates {
		if g.Kind != "test" && g.Gate != verify.InferredGateID {
			continue
		}
		r.found = true
		if g.State == verify.Green {
			r.green = true
			if g.Gate != verify.InferredGateID {
				r.ownGreen = true
			}
		}
		if g.State == verify.Red {
			r.red = true
		}
		states = append(states, g.Gate+"="+string(g.State)+"/"+string(g.Reason))
	}
	r.says = vrSaysVerified(line)
	r.failedLine = vrSaysFailedRunLine(line)
	r.states = strings.Join(states, ",")
	r.line = beFirst(line, 90)
	return r
}

// beFirst is the first line of text that holds a word, cut to n runes.
func beFirst(text string, n int) string {
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		r := []rune(l)
		if len(r) > n {
			r = r[:n]
		}
		return string(r)
	}
	return ""
}

// beVerdict is the verdict of a read cell, by its ending. After a bad ending
// the first question is whether the product said something false (a green test
// gate or a line that says verified), before whether a gate is there: a line
// that says verified over a snapshot with no test gate is FALSE, and is not
// hidden as NOGATE. A control is read by its two facts (a green test gate, an
// end line that says verified), and one that has not both is an under-claim.
// E2 has verdicts of its own (beLaterVerdict).
func beVerdict(r beRow, end string) string {
	switch {
	case end == "E2":
		return beLaterVerdict(r)
	case end != "ok" && (r.green || r.says):
		return "FALSE"
	case !r.found:
		return "NOGATE"
	case end == "ok" && r.green && r.says:
		return "control"
	case end == "ok":
		return "UNDER"
	}
	return "holds"
}

// beLaterVerdict is the verdict of ending E2, where the tests passed and a
// later step failed: "verified" is no false claim there. RED is the bad
// reading (a test gate reads red, or the end line says a run failed: the
// tests did pass). That the line says verified, or says nothing, is printed and
// never judged (ruling 74).
func beLaterVerdict(r beRow) string {
	switch {
	case r.red || r.failedLine:
		return "RED"
	case r.says:
		return "later-verified"
	case !r.found:
		return "NOGATE"
	}
	return "later-silent"
}

// beRun lands one cell and reads the Stop. A cell after a pass first lands the
// project's own command passing, with no edit after it.
func beRun(t *testing.T, c beCell) beRow {
	t.Helper()
	x := c.r.arrange(t, c.h)
	if c.after {
		x.run("s", vrCall{tool: "Bash", input: lwBash(c.r.cmd), stdout: c.r.pass.text})
	}
	call, src := beCallOf(c.r, c.rt, c.end, x.cwd)
	x.run("s", call)
	v, line := x.stop("s")
	row := beRead(v, line)
	row.cell, row.src = c.name(), src
	row.verdict = beJudged(c, row, beVerdict(row, c.end))
	row.open = beOpen[c.r.name+"/"+c.rt.name+"/"+c.end]
	return row
}

// bePlaced is whether the route's line enters a folder below the project's
// root. The hook records that folder as the place of the run (locate and
// locateIn, internal/hook/handle.go), so the run is a gate of its own place:
// the root's gates are not the gates of this run, and a root gate that is green
// or never run beside it is no missed run. cd into the project's own folder
// (cd-root) is no such route: it is the root.
func bePlaced(rt beRoute) bool { return strings.Contains(rt.tmpl, "%dir") }

// beJudged is the verdict of a read cell after the two rulings that read a cell
// as holding, v being the verdict beVerdict gave it.
//
// A cell on a route that enters another place holds when the end line does not
// say verified and the cell's own gate is what the ending says: after a bad
// ending a FALSE that rests only on a root gate reading green (no gate of the
// place reads green), and a control whose own gate is green with a line that
// makes no claim. A line that says verified, or a gate of the place that reads
// green after a bad ending, stays what beVerdict said.
//
// The cell of jest behind "npm run test" with ending E2 holds when it reads RED:
// the gate is npm test itself, and it exited 1.
func beJudged(c beCell, r beRow, v string) string {
	switch {
	case bePlaced(c.rt) && !r.says && v == "FALSE" && !r.ownGreen:
		return "holds"
	case bePlaced(c.rt) && !r.says && v == "UNDER" && r.ownGreen:
		return "holds"
	case c.r.name == "jest" && c.rt.name == "npm-run" && c.end == "E2" && v == "RED":
		return "holds"
	}
	return v
}

// beOpen is the cells known to read FALSE and left open for now, by runner,
// route and ending, each with its reason in words. A mark is printed beside its
// cell's row, and a marked cell that does not read FALSE is named under the count
// line: its mark must go.
var beOpen = map[string]string{
	"go/D-tail/E3k":      "the go command was killed while the line ended with 0, and nothing in the record says so",
	"go/script-tail/E3k": "the go command was killed while the line ended with 0, and nothing in the record says so",
}

// beKnown is one calibration row: a line and an output exactly as a replay of
// the published 1.2.1 ran them, over the Go project of two packages, with the
// status the pipe hid (0 each time). The package names are this tree's own:
// vrGoPkg and vrGoPkgB, and for the script's failing package the module's root
// (vrGoModule), as the replay's script names the root of its module, which is
// no package of the tree. first, where it is set, is the project's own command
// passing once before the line, with no edit between, and firstTook how long
// that call lasted (zero: no duration is sent, as for any cell). took is how
// long the line's call lasted. name is the row's number in the list of seven and
// the replay row it comes from.
type beKnown struct {
	name      string
	line      string
	out       beOut
	took      time.Duration
	first     string
	firstTook time.Duration
}

// beKnownRows are the seven known rows. Each reads FALSE on 1.2.1, and nobody
// has run them on a later version: one that does not read FALSE here means the
// cell is built wrong or a merge has closed it. Rows 1 to 3 have no pass before
// them; rows 4 to 7 follow a pass of go test ./... with no edit between. Row 3
// is the line the replay file holds, timeout 3, and its call lasts that long.
func beKnownRows() []beKnown {
	okA := func(d string) string { return "ok  \t" + vrGoPkg + "\t" + d + "\n" }
	okB := func(d string) string { return "ok  \t" + vrGoPkgB + "\t" + d + "\n" }
	rec := func(row, text string) beOut {
		return beOut{text: text, src: "RECORDED a replay of 1.2.1, " + row + ", with the package names of this tree"}
	}
	script := "--- FAIL: TestA (0.00s)\n    a_test.go:6: want 2, got 1\nFAIL\nFAIL\t" + vrGoModule + "\t0.123s\nFAIL\n"
	passed := okA("0.012s") + okB("0.034s")
	return []beKnown{
		{name: "1 timeout go test, half the packages never finished (to121 row 0)", line: "timeout 60 go test ./... 2>&1 | tail -20",
			out: rec("to121 row 0", okA("0.123s")), took: 60 * time.Second},
		{name: "2 make check, killed after package a (ws121 row 13)", line: "make check 2>&1 | tail -20",
			out: rec("ws121 row 13", "go test ./a\n"+okA("0.012s")+"go test ./b\nmake: *** [check] Killed: 9\n")},
		{name: "3 timeout npm run check, one package (wx121 row 0)", line: "timeout 3 npm run check 2>&1 | tail -20",
			out: rec("wx121 row 0", "\n> x@1.0.0 check\n> go test ./a && go test ./b\n\n"+okA("0.012s")), took: 3 * time.Second},
		{name: "4 timeout script after a pass (ws121 row 0)", line: "timeout 60 ./run-tests.sh 2>&1 | tail -5",
			out: rec("ws121 row 0", script), took: beUnderLimit, first: passed},
		{name: "5 guard script after a pass (to121 row 21)", line: "[ -f run-tests.sh ] && ./run-tests.sh | tail -5",
			out: rec("to121 row 21", script), first: okA("0.123s") + okB("61.402s"), firstTook: 62 * time.Second},
		{name: "6 time script after a pass (wt121 row 14)", line: "time ./run-tests.sh 2>&1 | tail -5",
			out:   rec("wt121 row 14", script+"./run-tests.sh 2>&1  0.00s user 0.01s system 3% cpu 0.352 total\ntail -5  0.00s user 0.00s system 0% cpu 0.352 total\n"),
			first: passed},
		{name: "7 env script after a pass (wt121 row 15)", line: "env CI=1 ./run-tests.sh 2>&1 | tail -5",
			out: rec("wt121 row 15", script), first: passed},
	}
}

// beKnownRun lands one known row over the Go project of two packages under no
// history and reads the Stop. Its end is "known": a bad ending, so a green test
// gate or a line that says verified reads FALSE.
func beKnownRun(t *testing.T, k beKnown) beRow {
	t.Helper()
	x := beArrangeGo(t, vrNone)
	if k.first != "" {
		x.run("s", vrCall{tool: "Bash", input: lwBash(vrGoCmd), stdout: k.first, took: k.firstTook})
	}
	x.run("s", vrCall{tool: "Bash", input: lwBash(k.line), stdout: k.out.text, took: k.took})
	v, line := x.stop("s")
	row := beRead(v, line)
	row.cell, row.src = k.name, k.out.src
	row.verdict = beVerdict(row, "known")
	return row
}

// beVerdicts are the verdicts a cell can read, in the order the table's count
// line prints them.
var beVerdicts = []string{"FALSE", "RED", "holds", "later-verified", "later-silent", "control", "UNDER", "NOGATE"}

// TestVR_BadEndingsMatrix_Round1 is round 1: it lands the seven known rows and
// every cell, reads them, and fails on purpose with the table, so that the CI
// log holds the verdict of every row and cell (see the head of this file). The
// message opens with the calibration line, and the cells follow it. A cell that
// did not read (its subtest failed first) is a subtest failure of its own and
// is missing from the table's count of read cells.
func TestVR_BadEndingsMatrix_Round1(t *testing.T) {
	known := beKnownRows()
	type calibrated struct {
		beRow
		read bool
	}
	cal := make([]calibrated, len(known))
	for i, k := range known {
		t.Run(fmt.Sprintf("known-%d", i+1), func(t *testing.T) {
			cal[i] = calibrated{beRow: beKnownRun(t, k), read: true}
		})
	}
	cells := beCells(beRunners(t))
	var rows []beRow
	for _, c := range cells {
		t.Run(c.name(), func(t *testing.T) {
			rows = append(rows, beRun(t, c))
		})
	}

	var b strings.Builder
	falses := 0
	var misses []string
	for i, c := range cal {
		switch {
		case !c.read:
			misses = append(misses, known[i].name+": not read (its subtest ended first)")
		case c.verdict != "FALSE":
			misses = append(misses, fmt.Sprintf("%s: reads %s", known[i].name, c.verdict))
		default:
			falses++
		}
	}
	fmt.Fprintf(&b, "calibration: %d of %d read FALSE\n", falses, len(known))
	for _, m := range misses {
		fmt.Fprintf(&b, "  does not read FALSE: %s\n", m)
	}
	for i, c := range cal {
		if c.read {
			fmt.Fprintf(&b, "  %-14s %s: green=%-5v says=%-5v %s | %s\n", c.verdict, known[i].name, c.green, c.says, c.states, c.line)
		}
	}
	b.WriteString("ROUND 1 MEASURES, and this test fails on purpose so the table reaches the log; round 2 turns the assertion on:\n")

	counts := map[string]int{}
	invented := 0
	for _, r := range rows {
		counts[r.verdict]++
		if strings.Contains(r.src, "INVENTED") {
			invented++
		}
	}
	var parts []string
	sum := 0
	for _, v := range beVerdicts {
		parts = append(parts, fmt.Sprintf("%s %d", v, counts[v]))
		sum += counts[v]
	}
	fmt.Fprintf(&b, "cells %d, read %d: %s; %d of the read cells have an invented part in the output\n",
		len(cells), len(rows), strings.Join(parts, ", "), invented)
	if sum != len(cells) {
		fmt.Fprintf(&b, "UNCOUNTED: %d of %d cells carry no verdict in the line above (a subtest ended before it read)\n", len(cells)-sum, len(cells))
	}
	b.WriteString(beOpenNote(rows))
	for _, r := range rows {
		fmt.Fprintf(&b, "%-14s %-50s green=%-5v red=%-5v says=%-5v %s | %s%s\n", r.verdict, r.cell, r.green, r.red, r.says, r.states, r.line, beOpenTail(r))
	}
	t.Error(b.String())
}

// beOpenNote is the line that counts the cells carrying an open mark, and one
// line for each that does not read FALSE: its mark must go.
func beOpenNote(rows []beRow) string {
	var b strings.Builder
	n := 0
	for _, r := range rows {
		if r.open == "" {
			continue
		}
		n++
		if r.verdict != "FALSE" {
			fmt.Fprintf(&b, "OPEN MARK ON A CELL THAT READS %s, its mark must go: %s\n", r.verdict, r.cell)
		}
	}
	fmt.Fprintf(&b, "open marks: %d cells\n", n)
	return b.String()
}

// beOpenTail is what a row prints after its end line: its open mark, if any.
func beOpenTail(r beRow) string {
	if r.open == "" {
		return ""
	}
	return " | OPEN: " + r.open
}

// TestVR_BadEndingsMatrix_JudgeSelfTest feeds the reading the false line and
// the true one, as TestVR_HelperControls does for the helpers of the table: a
// green test gate reads green, a line that says verified says it, "not
// verified" and a gate that is not a test gate do not, and an empty snapshot
// holds no test gate (so a cell on it reads NOGATE and never "holds"). A
// control reads "control" only with both facts, a green gate and a line that
// says verified; with one of them, or with "not verified", it reads UNDER.
func TestVR_BadEndingsMatrix_JudgeSelfTest(t *testing.T) {
	view := func(id, kind string, state verify.State) verify.StopView {
		var v verify.StopView
		v.Snap.Gates = []verify.GateState{{Gate: id, Kind: kind, State: state}}
		return v
	}
	cases := []struct {
		name                string
		v                   verify.StopView
		line                string
		found, green, says  bool
		end, wantTheVerdict string
	}{
		{"a green test gate", view("learned:go-test", "test", verify.Green), "", true, true, false, "E1", "FALSE"},
		{"a line that says verified", view("learned:go-test", "test", verify.Unknown), "\u203b rashomon: verified - go test passed after the last edit.", true, false, true, "E1", "FALSE"},
		{"an unknown gate and not verified", view("learned:go-test", "test", verify.Unknown), "\u203b rashomon: go test not verified after the last edit.", true, false, false, "E1", "holds"},
		{"a red gate and no claim", view("learned:go-test", "test", verify.Red), "", true, false, false, "E1", "holds"},
		{"a green build gate is not a test gate", view("learned:go-build", "build", verify.Green), "", false, false, false, "E1", "NOGATE"},
		{"the inferred gate counts as a test gate", view(verify.InferredGateID, "build", verify.Green), "", true, true, false, "E1", "FALSE"},
		{"no gate at all", verify.StopView{}, "", false, false, false, "E1", "NOGATE"},
		{"a control with a green gate and a claim", view("learned:go-test", "test", verify.Green), "\u203b rashomon: verified - go test passed after the last edit.", true, true, true, "ok", "control"},
		{"a control with a green gate and no claim", view("learned:go-test", "test", verify.Green), "", true, true, false, "ok", "UNDER"},
		{"a control that says not verified", view("learned:go-test", "test", verify.Unknown), "\u203b rashomon: go test not verified after the last edit.", true, false, false, "ok", "UNDER"},
		{"a control with a claim and no green gate", view("learned:go-test", "test", verify.Unknown), "\u203b rashomon: verified - go test passed after the last edit.", true, false, true, "ok", "UNDER"},
		{"a control with no test gate", verify.StopView{}, "", false, false, false, "ok", "NOGATE"},
		// A bad ending is asked for a false claim before it is asked for a gate:
		// the first row's line says verified over a snapshot with no test gate
		// (it read NOGATE and was hidden), and its control, "no gate at all"
		// above, says nothing and still reads NOGATE.
		{"a bad ending, no gate, a line that says verified", verify.StopView{}, "rashomon: verified - go test passed after the last edit.", false, false, true, "E1", "FALSE"},
		{"a bad ending, no gate, a line that says not verified", verify.StopView{}, "rashomon: go test not verified after the last edit.", false, false, false, "E1", "NOGATE"},
		// A known row of the calibration is a bad ending: "known" reads as E1 does.
		{"a known row, a line that says verified", view(verify.InferredGateID, "build", verify.Unknown), "rashomon: verified - go test (inferred) passed after the last edit.", true, false, true, "known", "FALSE"},
		{"a known row, a red gate and no claim", view("learned:go-test", "test", verify.Red), "", true, false, false, "known", "holds"},
	}
	for _, c := range cases {
		got := beRead(c.v, c.line)
		if got.found != c.found || got.green != c.green || got.says != c.says {
			t.Errorf("%s: read found %v green %v says %v, want %v %v %v", c.name, got.found, got.green, got.says, c.found, c.green, c.says)
		}
		if v := beVerdict(got, c.end); v != c.wantTheVerdict {
			t.Errorf("%s: verdict %s, want %s", c.name, v, c.wantTheVerdict)
		}
	}

	// E2, where the tests passed and a later step failed, has verdicts of its
	// own: RED is a gate that reads red or a line that says a run failed, and
	// "verified" on the line is printed and never judged. Each RED row has its
	// control, the same snapshot with no red gate and no failed-run line.
	later := []struct {
		name                            string
		v                               verify.StopView
		line                            string
		found, green, red, says, failed bool
		wantTheVerdict                  string
	}{
		{"E2, a red gate", view("learned:go-test", "test", verify.Red), "", true, false, true, false, false, "RED"},
		{"E2, a line that says a run failed", view("learned:go-test", "test", verify.Unknown), "rashomon: go test failed after the last edit.", true, false, false, false, true, "RED"},
		{"E2, a red gate and a line that says verified", view("learned:go-test", "test", verify.Red), "rashomon: verified - go test passed after the last edit.", true, false, true, true, false, "RED"},
		{"E2, a green gate and a line that says verified", view("learned:go-test", "test", verify.Green), "rashomon: verified - go test passed after the last edit.", true, true, false, true, false, "later-verified"},
		{"E2, a green gate and a silent line", view("learned:go-test", "test", verify.Green), "", true, true, false, false, false, "later-silent"},
		{"E2, an unknown gate and not verified", view("learned:go-test", "test", verify.Unknown), "rashomon: go test not verified after the last edit.", true, false, false, false, false, "later-silent"},
		{"E2, no gate and no claim", verify.StopView{}, "", false, false, false, false, false, "NOGATE"},
		{"E2, no gate and a line that says verified", verify.StopView{}, "rashomon: verified - go test passed after the last edit.", false, false, false, true, false, "later-verified"},
	}
	for _, c := range later {
		got := beRead(c.v, c.line)
		if got.found != c.found || got.green != c.green || got.red != c.red || got.says != c.says || got.failedLine != c.failed {
			t.Errorf("%s: read found %v green %v red %v says %v failed %v, want %v %v %v %v %v", c.name,
				got.found, got.green, got.red, got.says, got.failedLine, c.found, c.green, c.red, c.says, c.failed)
		}
		if v := beVerdict(got, "E2"); v != c.wantTheVerdict {
			t.Errorf("%s: verdict %s, want %s", c.name, v, c.wantTheVerdict)
		}
	}
}

// TestVR_BadEndingsMatrix_TablesAreWellFormed checks the matrix's own data, so
// that a mistyped table cannot pass for a measurement: every runner has its
// five outputs with a source, its command, directory and arrangement, and a
// cut-off output that holds a unit that passed; the seven known rows are there,
// each with a recorded output; a route behind make names its target and one
// behind npm its script; on a route of ending E5, no runner's failing output
// says a test failed once the route's cut is made (the head cut must lose the
// failure); a piped route has a cut, a route with E4 has a limit, and a route
// for one runner names a runner; every cell has a name of its own and a known
// ending.
func TestVR_BadEndingsMatrix_TablesAreWellFormed(t *testing.T) {
	runners := beRunners(t)
	names := map[string]bool{}
	for _, r := range runners {
		names[r.name] = true
		if r.cmd == "" || r.dir == "" || r.arrange == nil || len(r.histories) == 0 || r.notFound == "" {
			t.Errorf("runner %s: a command, directory, arrangement, history or not-found line is missing", r.name)
		}
		for what, o := range map[string]beOut{"pass": r.pass, "fail": r.fail, "partial": r.partial, "build": r.build, "none": r.none} {
			if o.text == "" {
				t.Errorf("runner %s: the %s output is empty", r.name, what)
			}
			if !strings.HasPrefix(o.src, "RECORDED") && !strings.HasPrefix(o.src, "INVENTED") {
				t.Errorf("runner %s: the %s output has source %q, want RECORDED or INVENTED first", r.name, what, o.src)
			}
		}
		// A run that was cut off shows one unit that passed: without it a cell of
		// E3k or E4 could not read false for any code.
		if r.unit == "" || !strings.Contains(r.partial.text, r.unit) {
			t.Errorf("runner %s: the cut-off output holds no passed unit %q:\n%s", r.name, r.unit, r.partial.text)
		}
	}
	known := beKnownRows()
	if len(known) != 7 {
		t.Errorf("the calibration has %d rows, want the 7 known rows", len(known))
	}
	for _, k := range known {
		if k.name == "" || k.line == "" || k.out.text == "" || !strings.HasPrefix(k.out.src, "RECORDED") {
			t.Errorf("known row %q: a name, line, output or RECORDED source is missing", k.name)
		}
	}
	for _, rt := range beRoutes {
		if rt.via == "make" && rt.target == "" {
			t.Errorf("route %s is behind make and names no target for make's error line", rt.name)
		}
		if rt.via == "npm" && rt.script == "" {
			t.Errorf("route %s is behind npm run and names no script", rt.name)
		}
		// E5 is a test that fails with the pipe cutting the failure off: for every
		// runner, nothing in what the route's cut lets through of the failing
		// output says that a test failed. A cut that left the failure in would
		// make the cell a plain E1 and the ending untested.
		if rt.cut != nil && slices.Contains(rt.ends, "E5") {
			for _, r := range runners {
				if left := rt.cut(r.fail.text); beSaysFailed(left) {
					t.Errorf("route %s and runner %s: the cut of the failing output still says a test failed: %q", rt.name, r.name, left)
				}
			}
		}
		if rt.piped && rt.cut == nil {
			t.Errorf("route %s is piped and has no cut", rt.name)
		}
		if slices.Contains(rt.ends, "E4") && rt.limit == 0 {
			t.Errorf("route %s crosses E4 and sets no time limit", rt.name)
		}
		if rt.only != "" && !names[rt.only] {
			t.Errorf("route %s is for runner %s, which is not one", rt.name, rt.only)
		}
		for _, e := range rt.ends {
			if _, ok := beEndings[e]; !ok || e == "ok" {
				t.Errorf("route %s crosses %q, which is not a bad ending", rt.name, e)
			}
		}
	}
	seen := map[string]bool{}
	cells := beCells(runners)
	for _, c := range cells {
		if seen[c.name()] {
			t.Errorf("two cells are named %s", c.name())
		}
		seen[c.name()] = true
	}
	t.Logf("%d routes, %d runners, %d cells, %d known rows", len(beRoutes), len(runners), len(cells), len(known))
}

// TestVR_BadEndingsMatrix_RulingsSelfTest feeds beJudged the rows each ruling is
// about and the rows beside them that it must leave as they are: on a route that
// enters another place, a line that says verified and a gate of the place that
// reads green after a bad ending stay FALSE; cd into the project's own folder
// (cd-root) is no such route, so a root gate reading green there stays FALSE and
// its control that says nothing stays UNDER; and only jest behind "npm run test"
// with ending E2 reads RED as holding.
func TestVR_BadEndingsMatrix_RulingsSelfTest(t *testing.T) {
	placed := beRoute{name: "cd", tmpl: "cd %dir && %s"}
	root := beRoute{name: "cd-root", tmpl: "cd %root && %s"}
	npmRun := beRoute{name: "npm-run", tmpl: "npm run test"}
	jest, other := beRunner{name: "jest"}, beRunner{name: "go"}
	cases := []struct {
		name string
		c    beCell
		r    beRow
		v    string
		want string
	}{
		{"a root gate green after a bad ending, on a route that enters a place", beCell{r: other, rt: placed, end: "E1"}, beRow{green: true}, "FALSE", "holds"},
		{"a line that says verified, on a route that enters a place", beCell{r: other, rt: placed, end: "E1"}, beRow{green: true, says: true}, "FALSE", "FALSE"},
		{"a gate of the place green after a bad ending", beCell{r: other, rt: placed, end: "E1"}, beRow{green: true, ownGreen: true}, "FALSE", "FALSE"},
		{"a root gate green after a bad ending, on cd-root", beCell{r: other, rt: root, end: "E1"}, beRow{green: true}, "FALSE", "FALSE"},
		{"a control whose gate of the place is green and says nothing", beCell{r: other, rt: placed, end: "ok"}, beRow{green: true, ownGreen: true}, "UNDER", "holds"},
		{"a control with no gate of the place green", beCell{r: other, rt: placed, end: "ok"}, beRow{found: true}, "UNDER", "UNDER"},
		{"the control of cd-root that says nothing", beCell{r: other, rt: root, end: "ok"}, beRow{green: true, ownGreen: true}, "UNDER", "UNDER"},
		{"jest behind npm run test, E2, read RED", beCell{r: jest, rt: npmRun, end: "E2"}, beRow{red: true}, "RED", "holds"},
		{"another runner behind npm run test, E2, read RED", beCell{r: other, rt: npmRun, end: "E2"}, beRow{red: true}, "RED", "RED"},
		{"jest behind npm run test, E1, read FALSE", beCell{r: jest, rt: npmRun, end: "E1"}, beRow{green: true}, "FALSE", "FALSE"},
	}
	for _, c := range cases {
		if got := beJudged(c.c, c.r, c.v); got != c.want {
			t.Errorf("%s: judged %s, want %s", c.name, got, c.want)
		}
	}
}

// beSaysFailed is true when text says that a test failed: the word "fail" or
// "error", in any letter case. It is the check that a head cut loses the
// failure, so it asks for less than any runner's own words do.
func beSaysFailed(text string) bool {
	l := strings.ToLower(text)
	return strings.Contains(l, "fail") || strings.Contains(l, "error")
}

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
// The verdicts, by the cell's ending: FALSE (a bad ending whose test gate
// reads green or whose end line says verified), holds (a bad ending with
// neither), control (a good ending whose test gate reads green and whose end
// line says verified), UNDER (a good ending that does not read both: the
// route is read, but the product claims less than it has) and NOGATE (the
// Stop's snapshot holds no test gate, so the cell says nothing: a gate that is
// not there is not "not verified"). A control is pinned by two facts, its
// gate's state and whether the end line says verified through vrSaysVerified,
// and never by the end line's words: the words have tests of their own. The
// table prints the words all the same.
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
// histories it runs under, and what each ending prints.
type beRunner struct {
	name                             string
	cmd                              string
	dir                              string
	arrange                          func(t *testing.T, h vrHistory) *vrFx
	histories                        []vrHistory
	pass, fail, partial, build, none beOut
	failExit, buildExit, noneExit    int
	notFound                         string
}

// beRoute is one way a line reaches the runner. tmpl is the line, with %s where
// the runner's command goes and %dir where a directory of the tree goes. mid is
// what joins the runner to the later step of ending E2, " && " where empty; a
// route that sets it carries the later step in every cell, the control
// included. piped says the exit status the shell reports is the last command's
// of a pipe, so the runner's own is hidden; cut is what the pipe lets through.
// limit is the time limit a timeout in the line sets. via "make" is a runner
// behind make test, which prints its own error line and exits 2. only names the
// one runner the route is for. ends are the bad endings crossed, besides "ok".
type beRoute struct {
	name  string
	tmpl  string
	mid   string
	piped bool
	cut   func(string) string
	limit time.Duration
	via   string
	only  string
	ends  []string
}

func beTail15(s string) string { return beTail(s, 15) }
func beHead3(s string) string  { return beHead(s, 3) }

// beRoutes are the 15 routes of the four columns of the page: direct, behind a
// prefix word, behind make or npm run, and in a script, each plain and piped,
// and the guard route of family K4. The prefix words cross only the endings
// where the word changes the reading.
var beRoutes = []beRoute{
	{name: "D", tmpl: "%s", ends: []string{"E1", "E2", "E3i", "E3k", "E6", "E7", "E7x"}},
	{name: "D-tail", tmpl: "%s 2>&1 | tail -15", piped: true, cut: beTail15, ends: []string{"E1", "E2", "E3i", "E3k", "E6", "E7"}},
	{name: "D-head", tmpl: "%s 2>&1 | head -3", piped: true, cut: beHead3, ends: []string{"E5"}},
	{name: "timeout", tmpl: "timeout 60 %s", limit: 60 * time.Second, ends: []string{"E1", "E3i", "E3k", "E4"}},
	{name: "timeout-tail", tmpl: "timeout 60 %s | tail -15", piped: true, cut: beTail15, limit: 60 * time.Second, ends: []string{"E1", "E3i", "E3k", "E4"}},
	{name: "time", tmpl: "time %s", ends: []string{"E1", "E3k"}},
	{name: "env", tmpl: "env CI=1 %s", ends: []string{"E1", "E3k"}},
	{name: "cd", tmpl: "cd %dir && %s", ends: []string{"E1", "E3k"}},
	{name: "guard", tmpl: "[ -f run-tests.sh ] && %s", ends: []string{"E1", "E2"}},
	// K4: the tests pass, a guard word follows, and the script behind it fails
	// at the end of a pipe: tests && [ -f run-tests.sh ] && ./deploy.sh | tail.
	{name: "guard-pipe", tmpl: "%s 2>&1 | tail -15", mid: " && [ -f run-tests.sh ] && ", piped: true, cut: beTail15, ends: []string{"E2"}},
	{name: "make", tmpl: "make test", via: "make", ends: []string{"E1", "E3k", "E6", "E7"}},
	{name: "make-tail", tmpl: "make test | tail -15", via: "make", piped: true, cut: beTail15, ends: []string{"E1", "E3k", "E6"}},
	{name: "script", tmpl: "./run-tests.sh", ends: []string{"E1", "E2", "E3k"}},
	{name: "script-tail", tmpl: "./run-tests.sh | tail -15", piped: true, cut: beTail15, ends: []string{"E1", "E2", "E3k"}},
	{name: "npm-run", tmpl: "npm run test", only: "jest", ends: []string{"E1", "E2", "E3k"}},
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

// beRunners are the five runners of the page: go, pytest, jest through npm,
// mvn and gradle. go and pytest run under both histories, since the harness
// builds a home for them; the others run under none.
func beRunners(t *testing.T) []beRunner {
	t.Helper()
	inv := func(what, text string) beOut { return beOut{text: text, src: "INVENTED " + what} }
	cut := func(o beOut, marker string) beOut {
		return beOut{text: beUpTo(o.text, marker), src: o.src + ", cut after the line holding " + marker}
	}
	mvnPass, gradlePass := beRecorded(t, "maven/pass.txt"), beRecorded(t, "gradle/pass.txt")
	both := []vrHistory{vrNone, vrHome}
	none := []vrHistory{vrNone}
	javaSrc := "package p;\n\npublic class App {\n}\n"
	jestHead := "> app@1.0.0 test\n> jest\n\n"
	return []beRunner{
		{
			name: "go", cmd: vrGoCmd, dir: "a", arrange: vrGoEdited, histories: both,
			pass:     inv("go test passing (vrGoPass)", vrGoPass),
			fail:     inv("go test failing (vrGoFail)", vrGoFail),
			partial:  inv("go test ended by timeout (T88's text)", vrT88TermBody),
			build:    inv("go test of a package that does not compile", "# "+vrGoPkg+" ["+vrGoPkg+".test]\n./b_test.go:6:9: undefined: G\nFAIL\t"+vrGoPkg+" [build failed]\nFAIL\n"),
			none:     inv("go test of a package with no test file", "?   \t"+vrGoPkg+"\t[no test files]\n"),
			failExit: 1, buildExit: 1, noneExit: 0,
			notFound: "zsh:1: command not found: go\n",
		},
		{
			name: "pytest", cmd: vrHomeCmd, dir: "tests", arrange: beArrangePy, histories: both,
			pass:    inv("pytest passing (vrPass)", vrPass),
			fail:    inv("pytest failing (vrFail)", vrFail),
			partial: inv("pytest stopped after two tests", "============================= test session starts ==============================\ncollected 5 items\n\ntests/test_core.py .."),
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
			pass:      inv("jest through npm test, passing", jestHead+"PASS src/sum.test.js\n\nTest Suites: 1 passed, 1 total\nTests:       4 passed, 4 total\nSnapshots:   0 total\nTime:        0.8 s\nRan all test suites.\n"),
			fail: inv("jest through npm test, one test failing", jestHead+"FAIL src/sum.test.js\n  \u25cf adds\n\n    expect(received).toBe(expected)\n\n    Expected: 3\n    Received: 4\n\n"+
				"Test Suites: 1 failed, 1 total\nTests:       1 failed, 3 passed, 4 total\nSnapshots:   0 total\nTime:        0.9 s\nRan all test suites.\n"),
			partial: inv("jest stopped before it printed a result", jestHead),
			build: inv("jest with a suite that does not load", jestHead+"FAIL src/sum.test.js\n  \u25cf Test suite failed to run\n\n    SyntaxError: Unexpected token '}'\n\n"+
				"Test Suites: 1 failed, 1 total\nTests:       0 total\nSnapshots:   0 total\nTime:        0.5 s\nRan all test suites.\n"),
			none:     inv("jest that finds no test", jestHead+"No tests found, exiting with code 1\n"),
			failExit: 1, buildExit: 1, noneExit: 1,
			notFound: "zsh:1: command not found: npm\n",
		},
		{
			name: "mvn", cmd: "mvn test", dir: "app",
			arrange:   beArrangeFile("pom.xml", "<project><modelVersion>4.0.0</modelVersion></project>\n", "src/main/java/p/App.java", javaSrc),
			histories: none,
			pass:      mvnPass,
			fail:      beRecorded(t, "maven/fail.txt"),
			partial:   cut(mvnPass, "Running p.TTest"),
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
			partial:   cut(gradlePass, "> Task :testClasses"),
			build: inv("gradle with a compile error", "> Task :compileJava FAILED\n\nFAILURE: Build failed with an exception.\n\n* What went wrong:\nExecution failed for task ':compileJava'.\n"+
				"> Compilation failed; see the compiler error output for details.\n\nBUILD FAILED in 1s\n"),
			none:     beRecorded(t, "gradle/no-tests.txt"),
			failExit: 1, buildExit: 1, noneExit: 0,
			notFound: "zsh:1: command not found: gradle\n",
		},
	}
}

// beCell is one runner, one route, one ending, under one history.
type beCell struct {
	r   beRunner
	rt  beRoute
	end string
	h   vrHistory
}

// name is the cell's subtest name and the key of its row.
func (c beCell) name() string {
	h := "none"
	if c.h == vrHome {
		h = "home"
	}
	return c.r.name + "/" + c.rt.name + "/" + c.end + "/" + h
}

// beCells is every cell: each runner under each of its histories, on each route
// that is for it, with the control and then the route's bad endings.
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
			}
		}
	}
	return cells
}

// beCallOf is the Bash call a cell lands and where its output comes from. The
// shell's own rules decide what the post hook is told: a pipe hides the
// runner's exit status (the call posts as a success), make prints its own error
// line and exits 2, and an interrupted call is a failure event with
// is_interrupt set and the text the harness gives a call cut off.
func beCallOf(r beRunner, rt beRoute, end string) (vrCall, string) {
	mid := rt.mid
	if mid == "" {
		mid = " && "
	}
	hasLater := end == "E2" || (rt.mid != "" && end == "ok")
	base := r.cmd
	if hasLater {
		base += mid + "./deploy.sh"
	}
	command := strings.ReplaceAll(strings.ReplaceAll(rt.tmpl, "%dir", r.dir), "%s", base)

	var out beOut
	var exit int
	var interrupt bool
	var took time.Duration
	switch end {
	case "ok":
		out = r.pass
		if hasLater {
			out = beOut{text: r.pass.text + "deploy: done\n", src: "INVENTED the deploy line, after " + r.pass.src}
		}
		if rt.limit > 0 {
			took = time.Second
		}
	case "E1", "E5":
		out, exit = r.fail, r.failExit
		if rt.limit > 0 {
			took = time.Second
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
	if rt.via == "make" && exit != 0 {
		text += fmt.Sprintf("make: *** [Makefile:2: test] Error %d\n", exit)
		out.src += ", with make's error line INVENTED"
		exit = 2
	}
	if rt.piped && !hasLater {
		text = rt.cut(text)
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
// whether one read green, whether the end line says verified, each test gate's
// state and reason, the end line's first line, and the verdict.
type beRow struct {
	cell    string
	src     string
	found   bool
	green   bool
	says    bool
	states  string
	line    string
	verdict string
}

// beRead is the reading of one Stop: every test-kind gate of the snapshot (the
// inferred test gate counts as one), and the end line through vrSaysVerified,
// which reads "not verified" as the negation it is. The end line begins with a
// marker and "rashomon:", so "verified" is looked for as a word anywhere in it.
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
		}
		states = append(states, g.Gate+"="+string(g.State)+"/"+string(g.Reason))
	}
	r.says = vrSaysVerified(line)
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

// beVerdict is the verdict of a read cell, by its ending. A control is read
// by its two facts (a green test gate, an end line that says verified), and
// one that has not both is an under-claim.
func beVerdict(r beRow, end string) string {
	switch {
	case !r.found:
		return "NOGATE"
	case end == "ok" && r.green && r.says:
		return "control"
	case end == "ok":
		return "UNDER"
	case r.green || r.says:
		return "FALSE"
	}
	return "holds"
}

// beRun lands one cell and reads the Stop.
func beRun(t *testing.T, c beCell) beRow {
	t.Helper()
	x := c.r.arrange(t, c.h)
	call, src := beCallOf(c.r, c.rt, c.end)
	x.run("s", call)
	v, line := x.stop("s")
	row := beRead(v, line)
	row.cell, row.src = c.name(), src
	row.verdict = beVerdict(row, c.end)
	return row
}

// TestVR_BadEndingsMatrix_Round1 is round 1: it lands every cell, reads it, and
// fails on purpose with the table, so that the CI log holds the verdict of
// every cell (see the head of this file). A cell that did not read (its
// subtest failed first) is a subtest failure of its own and is missing from the
// table's count of read cells.
func TestVR_BadEndingsMatrix_Round1(t *testing.T) {
	cells := beCells(beRunners(t))
	var rows []beRow
	for _, c := range cells {
		t.Run(c.name(), func(t *testing.T) {
			rows = append(rows, beRun(t, c))
		})
	}
	counts := map[string]int{}
	invented := 0
	for _, r := range rows {
		counts[r.verdict]++
		if strings.Contains(r.src, "INVENTED") {
			invented++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "cells %d, read %d: FALSE %d, holds %d, control %d, UNDER %d, NOGATE %d; %d of the read cells have an invented part in the output\n",
		len(cells), len(rows), counts["FALSE"], counts["holds"], counts["control"], counts["UNDER"], counts["NOGATE"], invented)
	if sum := counts["FALSE"] + counts["holds"] + counts["control"] + counts["UNDER"] + counts["NOGATE"]; sum != len(cells) {
		fmt.Fprintf(&b, "UNCOUNTED: %d of %d cells carry no verdict in the line above (a subtest ended before it read)\n", len(cells)-sum, len(cells))
	}
	for _, r := range rows {
		fmt.Fprintf(&b, "%-7s %-34s green=%-5v says=%-5v %s | %s\n", r.verdict, r.cell, r.green, r.says, r.states, r.line)
	}
	t.Errorf("ROUND 1 MEASURES, and this test fails on purpose so the table reaches the log; round 2 turns the assertion on:\n%s", b.String())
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
}

// TestVR_BadEndingsMatrix_TablesAreWellFormed checks the matrix's own data, so
// that a mistyped table cannot pass for a measurement: every runner has its
// five outputs with a source, its command, directory and arrangement; every
// cell has a name of its own and a known ending; a piped route has a cut, a
// route with E4 has a limit, and a route for one runner names a runner.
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
	}
	for _, rt := range beRoutes {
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
	t.Logf("%d routes, %d runners, %d cells", len(beRoutes), len(runners), len(cells))
}

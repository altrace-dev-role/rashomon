package gateout

import "testing"

// mavenRoutes are the program words a Maven run's output is read through. Each
// has the parser an output that holds no verdict keeps: the word the call named
// (mvn, the project's own mvnw script, or the make that runs it), except through
// Wrapper, which names no runner. own is whether the output is the runner's own,
// as mvn's and mvnw's is, or a script's, as make's and a wrapper's is: the
// build's own failure lines fail only the first.
var mavenRoutes = []struct {
	program, unread string
	own             bool
}{
	{"mvn", "mvn", true}, {"mvnw", "mvnw", true}, {"make", "make", false}, {Wrapper, Wrapper, false},
}

// TestMO1_MavenIsReadByItsRecordedRuns: mvn test prints surefire's own lines.
// The files are Maven 3.10.2 with surefire 3.5.2 (java 17.0.21.1), recorded on
// the CI runner (image ubuntu24 20261129.29.1), stdout, with stderr empty. Two
// things in them are rewritten and nothing else: the runner's home directory is
// written ~, and the probe's own project name, which is the artifact id and the
// work directory's last name, is written app (~/work/_temp/w/app). The project
// has two tests: none (no-tests), two that pass (pass), two that are disabled
// (all-disabled), a run with -DskipTests (skip-tests-flag), one that passes
// beside one that fails (fail, exit 1; quiet-fail with -q, exit 1;
// failure-ignored with -Dmaven.test.failure.ignore=true, which prints the
// failure and exits 0), and a
// filter that matches no test (filter-matches-nothing, exit 1; with
// -Dsurefire.failIfNoSpecifiedTests=false, exit 0, which prints no word of the
// tests). Two modules, one of them with no test, read as the pass of the one
// that ran. The three -tail files are the last 15 lines of a pass, of a failure
// and of those two modules, as `bash -c 'mvn test 2>&1 | tail -15'` keeps them
// (exit 0): the pass total and the goal's failure line survive the cut, and the
// two modules' last lines hold no total.
//
// Each file has two readings: the runner's own, through mvn and its wrapper
// script, and a script's, through make and a wrapper's output. They differ in
// two files. The filter that matches no test fails the build and prints no test
// line, so the runner's own output reads as a failure by that build failure, and
// a script's, which may have run the build and failed a step that is no test's,
// reads as no summary. The run with -DskipTests prints "Tests are skipped.",
// which is no signature line (a build that runs no tests prints it too), so a
// script's output is read by no row: a limit, named here. A -q run that passes
// prints nothing, and nothing reads as no summary. Break: drop a pattern, the
// alias, the tally or the end line, or read a build failure as a failure
// anywhere but in the runner's own output.
func TestMO1_MavenIsReadByItsRecordedRuns(t *testing.T) {
	for _, tc := range []struct{ file, own, script string }{
		{"no-tests.txt", "empty_run", "empty_run"}, {"all-disabled.txt", "empty_run", "empty_run"}, {"skip-tests-flag.txt", "empty_run", "no_summary"},
		{"pass.txt", "summary_pass", "summary_pass"}, {"pass-tail.txt", "summary_pass", "summary_pass"}, {"two-modules-one-without-tests.txt", "summary_pass", "summary_pass"},
		{"fail.txt", "summary_fail", "summary_fail"}, {"quiet-fail.txt", "summary_fail", "summary_fail"}, {"failure-ignored.txt", "summary_fail", "summary_fail"}, {"fail-tail.txt", "summary_fail", "summary_fail"},
		{"filter-matches-nothing.txt", "summary_fail", "no_summary"}, {"filter-matches-nothing-failure-off.txt", "no_summary", "no_summary"}, {"two-modules-tail.txt", "no_summary", "no_summary"},
	} {
		data := recorded(t, "maven", tc.file)
		for _, route := range mavenRoutes {
			kind := tc.script
			if route.own {
				kind = tc.own
			}
			parser := "mvn"
			if kind == "no_summary" {
				parser = route.unread
			}
			t.Run(route.program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", route.program, data), kind, parser, nil)
			})
		}
	}
}

// TestMO1_AMavenLineIsReadWhole: a total reads as a pass only where it counts
// a test that was not skipped and no failure or error, as empty only where every
// test it counts was skipped, and as nothing where it counts none, more skipped
// than counted, or a number past nine digits (the helper reads two numbers and
// compares them: a pattern cannot). A pass or an empty run is a reading only
// where the build's own end line, "BUILD SUCCESS", stands after the last result
// line: a run that printed a total and was then cut (a timeout, a tail), or went
// on to a module that printed another, has not ended well. A failure is a total
// that counts one, a failure or an error, under [ERROR], and the goal's
// "There are test failures." line; the two total forms end at the Skipped count
// or at a Flakes count after it, so a class line, which ends with its time, is
// no failure (the Flakes ending is surefire's, from memory and not recorded). In
// the runner's own output, "BUILD FAILURE" and a failed goal are failures
// too: the run did not end well, whatever it printed before. A count of none
// failed is no failure. Each line is read whole: words before or after the
// marker say nothing. One module's no-test line does not make the run empty
// where another's total says tests ran, in either order. A script's output
// counts where a signature line is: a total, the goal's failure line, or "No
// tests to run."; the build's own lines are no signature, since a build that
// ran no test prints them, and a failure of the build is a script's failure
// only if a test failed. Break: loosen an anchor, a count or a bound, drop the
// end line, or read the build's failure in a script's output.
func TestMO1_AMavenLineIsReadWhole(t *testing.T) {
	for _, tc := range []struct{ name, program, output, kind, parser string }{
		{"a zero inside the count", "mvn", "[INFO] Tests run: 10, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"a total with no end line", "mvn", "[INFO] Tests run: 10, Failures: 0, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"every test skipped", "mvn", "[INFO] Tests run: 10, Failures: 0, Errors: 0, Skipped: 10\n[INFO] BUILD SUCCESS\n", "empty_run", "mvn"},
		{"every test skipped, no end line", "mvn", "[INFO] Tests run: 10, Failures: 0, Errors: 0, Skipped: 10\n", "no_summary", "mvn"},
		{"one of three skipped", "mvn", "[WARNING] Tests run: 3, Failures: 0, Errors: 0, Skipped: 1\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"none counted", "mvn", "[INFO] Tests run: 0, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"more skipped than counted", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 3\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"a count of ten digits", "mvn", "[INFO] Tests run: 1000000000, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"twenty digits, both alike", "mvn", "[INFO] Tests run: 99999999999999999999, Failures: 0, Errors: 0, Skipped: 99999999999999999999\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"nine digits are a count", "mvn", "[INFO] Tests run: 999999999, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"a failure counted", "mvn", "[ERROR] Tests run: 5, Failures: 1, Errors: 0, Skipped: 0\n", "summary_fail", "mvn"},
		{"an error counted", "mvn", "[ERROR] Tests run: 5, Failures: 0, Errors: 1, Skipped: 0\n", "summary_fail", "mvn"},
		{"a failure counted, a Flakes count after", "mvn", "[ERROR] Tests run: 5, Failures: 1, Errors: 0, Skipped: 0, Flakes: 1\n", "summary_fail", "mvn"},
		{"an error counted, a Flakes count after", "mvn", "[ERROR] Tests run: 5, Failures: 0, Errors: 1, Skipped: 0, Flakes: 1\n", "summary_fail", "mvn"},
		{"text before a failing total", "mvn", "x [ERROR] Tests run: 5, Failures: 1, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"text before an erroring total", "mvn", "x [ERROR] Tests run: 5, Failures: 0, Errors: 1, Skipped: 0\n", "no_summary", "mvn"},
		{"no failure under ERROR", "mvn", "[ERROR] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"the failures line", "mvn", "[ERROR] There are test failures.\n", "summary_fail", "mvn"},
		{"a class line alone", "mvn", "[INFO] Tests run: 1, Failures: 0, Errors: 0, Skipped: 0, Time elapsed: 0.039 s -- in p.TTest\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"a failing class line is no failure", "mvn", "[ERROR] Tests run: 1, Failures: 1, Errors: 0, Skipped: 0, Time elapsed: 0.05 s <<< FAILURE! -- in p.TTest\n", "no_summary", "mvn"},
		{"an erroring class line is no failure", "mvn", "[ERROR] Tests run: 1, Failures: 0, Errors: 1, Skipped: 0, Time elapsed: 0.05 s <<< ERROR! -- in p.TTest\n", "no_summary", "mvn"},
		{"a flaky total", "mvn", "[WARNING] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0, Flakes: 1\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"a failing class line, a flaky total, build success", "mvn", "[ERROR] Tests run: 1, Failures: 1, Errors: 0, Skipped: 0, Time elapsed: 0.05 s <<< FAILURE! -- in p.TTest\n[WARNING] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0, Flakes: 1\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"empty text", "mvn", "", "no_summary", "mvn"},
		{"text before a count", "mvn", "build: [INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"text before no tests", "mvn", "x [INFO] No tests to run.\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"text after no tests", "mvn", "[INFO] No tests to run. x\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"text before skipped", "mvn", "x [INFO] Tests are skipped.\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"text after skipped", "mvn", "[INFO] Tests are skipped. x\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"no tests", "mvn", "[INFO] No tests to run.\n[INFO] BUILD SUCCESS\n", "empty_run", "mvn"},
		{"no tests, no end line", "mvn", "[INFO] No tests to run.\n", "no_summary", "mvn"},
		{"tests skipped", "mvn", "[INFO] Tests are skipped.\n[INFO] BUILD SUCCESS\n", "empty_run", "mvn"},
		{"tests skipped, no end line", "mvn", "[INFO] Tests are skipped.\n", "no_summary", "mvn"},
		{"a count and a failure", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] There are test failures.\n", "summary_fail", "mvn"},
		{"no tests in one module, a count in another", "mvn", "[INFO] No tests to run.\n[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"no tests after a count", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] No tests to run.\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"all skipped beside a count", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 2\n[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"build success, nothing else", "mvn", "[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"a total after the end line", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"two runs, each ended", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"a build failure fails the run", "mvn", "[ERROR] BUILD FAILURE\n", "summary_fail", "mvn"},
		{"a build failure under INFO fails the run", "mvn", "[INFO] BUILD FAILURE\n", "summary_fail", "mvn"},
		{"a total, then a build failure", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] BUILD FAILURE\n", "summary_fail", "mvn"},
		{"a failed goal fails the run", "mvn", "[ERROR] Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.13.0:compile (default-compile) on project b: Compilation failure\n", "summary_fail", "mvn"},
		{"a total, then a module that does not compile", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] BUILD FAILURE\n[ERROR] Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.13.0:compile (default-compile) on project b: Compilation failure\n", "summary_fail", "mvn"},
		{"text before a build failure", "mvn", "x [ERROR] BUILD FAILURE\n", "no_summary", "mvn"},
		{"text after a build failure", "mvn", "[ERROR] BUILD FAILURE x\n", "no_summary", "mvn"},
		{"text before a failed goal", "mvn", "x [ERROR] Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.13.0:compile (default-compile) on project b: Compilation failure\n", "no_summary", "mvn"},
		{"text before the end line", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\nx [INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"text after the end line", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS x\n", "no_summary", "mvn"},
		{"the end line under ERROR", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"no tests after the end line", "mvn", "[INFO] No tests to run.\n[INFO] BUILD SUCCESS\n[INFO] No tests to run.\n", "no_summary", "mvn"},
		{"a failure under WARNING is no pass", "mvn", "[WARNING] Tests run: 3, Failures: 1, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"an error under INFO is no pass", "mvn", "[INFO] Tests run: 3, Failures: 0, Errors: 1, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"wrapper: a total alone", Wrapper, "[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"wrapper: a total and the end line", Wrapper, "[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"wrapper: a warned total and the end line", Wrapper, "[WARNING] Tests run: 3, Failures: 0, Errors: 0, Skipped: 1\n[INFO] BUILD SUCCESS\n", "summary_pass", "mvn"},
		{"wrapper: a warned total alone", Wrapper, "[WARNING] Tests run: 3, Failures: 0, Errors: 0, Skipped: 1\n", "no_summary", "mvn"},
		{"wrapper: a failing total", Wrapper, "[ERROR] Tests run: 5, Failures: 1, Errors: 0, Skipped: 0\n", "summary_fail", "mvn"},
		{"wrapper: the goal's failure line", Wrapper, "[ERROR] Failed to execute goal org.apache.maven.plugins:maven-surefire-plugin:3.5.2:test (default-test) on project app: There are test failures.\n", "summary_fail", "mvn"},
		{"wrapper: build success alone", Wrapper, "[INFO] BUILD SUCCESS\n", "no_summary", Wrapper},
		{"wrapper: build failure alone", Wrapper, "[ERROR] BUILD FAILURE\n", "no_summary", Wrapper},
		{"wrapper: tests are skipped", Wrapper, "[INFO] Tests are skipped.\n[INFO] BUILD SUCCESS\n", "no_summary", Wrapper},
		{"wrapper: no tests", Wrapper, "[INFO] No tests to run.\n[INFO] BUILD SUCCESS\n", "empty_run", "mvn"},
		{"wrapper: no tests, no end line", Wrapper, "[INFO] No tests to run.\n", "no_summary", "mvn"},
		{"wrapper: a total, then a build failure", Wrapper, "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] BUILD FAILURE\n", "no_summary", "mvn"},
		{"wrapper: a total, a build failure, a deploy goal", Wrapper, "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] BUILD FAILURE\n[ERROR] Failed to execute goal org.apache.maven.plugins:maven-deploy-plugin:3.1.1:deploy (default-deploy) on project app: Failed to deploy artifacts\n", "no_summary", "mvn"},
		{"wrapper: a total after the end line", Wrapper, "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"wrapper: a class line alone", Wrapper, "[INFO] Tests run: 1, Failures: 0, Errors: 0, Skipped: 0, Time elapsed: 0.039 s -- in p.TTest\n[INFO] BUILD SUCCESS\n", "no_summary", Wrapper},
		{"wrapper: text before a total", Wrapper, "x [INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", Wrapper},
		{"wrapper: text before no tests", Wrapper, "x [INFO] No tests to run.\n[INFO] BUILD SUCCESS\n", "no_summary", Wrapper},
		{"wrapper: text before the goal's failure line", Wrapper, "x [ERROR] Failed to execute goal org.apache.maven.plugins:maven-surefire-plugin:3.5.2:test (default-test) on project app: There are test failures.\n", "no_summary", Wrapper},
		{"wrapper: another runner's end line", Wrapper, "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n> Task :test SKIPPED\nBUILD SUCCESSFUL in 1s\n", "no_summary", "mvn"},
		{"wrapper: empty text", Wrapper, "", "no_summary", Wrapper},
		{"make: a total alone", "make", "[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 3\n", "no_summary", "make"},
		{"make: a total and the end line", "make", "[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 3\n[INFO] BUILD SUCCESS\n", "empty_run", "mvn"},
		{"make: no tests", "make", "[INFO] No tests to run.\n[INFO] BUILD SUCCESS\n", "empty_run", "mvn"},
		{"make: no tests, no end line", "make", "[INFO] No tests to run.\n", "no_summary", "make"},
		{"make: tests are skipped", "make", "[INFO] Tests are skipped.\n[INFO] BUILD SUCCESS\n", "no_summary", "make"},
		{"make: a total, then a build failure", "make", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] BUILD FAILURE\n", "no_summary", "make"},
		{"make: a total, then a failed goal", "make", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] Failed to execute goal org.apache.maven.plugins:maven-deploy-plugin:3.1.1:deploy (default-deploy) on project app: Failed to deploy artifacts\n", "no_summary", "make"},
		{"a total, the end line, then a build failure", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[ERROR] BUILD FAILURE\n", "summary_fail", "mvn"},
		{"wrapper: a total, the end line, then a build failure", Wrapper, "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[ERROR] BUILD FAILURE\n", "no_summary", "mvn"},
		{"wrapper: a build failure, then a total and the end line", Wrapper, "[ERROR] BUILD FAILURE\n[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"wrapper: a total, the end line, then a failed goal", Wrapper, "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[ERROR] Failed to execute goal org.apache.maven.plugins:maven-deploy-plugin:3.1.1:deploy (default-deploy) on project app: Failed to deploy artifacts\n", "no_summary", "mvn"},
		{"wrapper: no tests, the end line, then a build failure", Wrapper, "[INFO] No tests to run.\n[INFO] BUILD SUCCESS\n[ERROR] BUILD FAILURE\n", "no_summary", "mvn"},
		{"wrapper: a failing total and a build failure", Wrapper, "[ERROR] Tests run: 5, Failures: 1, Errors: 0, Skipped: 0\n[ERROR] BUILD FAILURE\n", "summary_fail", "mvn"},
		{"make: a total, the end line, then a build failure", "make", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[ERROR] BUILD FAILURE\n", "no_summary", "make"},
		{"make: a build failure, then a total and the end line", "make", "[ERROR] BUILD FAILURE\n[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n", "no_summary", "make"},
		{"make: a failing total and a build failure", "make", "[ERROR] Tests run: 5, Failures: 1, Errors: 0, Skipped: 0\n[ERROR] BUILD FAILURE\n", "summary_fail", "mvn"},
		{"the empty word names no row", "", "[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n", "unattributable", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", tc.program, []byte(tc.output)), tc.kind, tc.parser, nil)
		})
	}
}

// TestMO1_AMavenWrapperScriptAnswersAsItsRow: the project's own mvnw script is
// the row's alias, so every question the tables answer by a program word has
// the row's answer for it: a runner, not a delegate, one result per module,
// with no exit of its own and a fail line that does not decide alone. Break:
// drop the alias, or let an alias name a delegate.
func TestMO1_AMavenWrapperScriptAnswersAsItsRow(t *testing.T) {
	for _, word := range []string{"mvn", "mvnw"} {
		if !Runner(word) || Delegated(word) || !PerUnit(word) || NoTestExit(word) != 0 || FailLineDecides(word) {
			t.Errorf("%q: Runner=%v Delegated=%v PerUnit=%v NoTestExit=%d FailLineDecides=%v, want true false true 0 false",
				word, Runner(word), Delegated(word), PerUnit(word), NoTestExit(word), FailLineDecides(word))
		}
	}
	if Runner("") || PerUnit("") || Delegated("") {
		t.Error("the empty word names a row")
	}
}

// TestMO1_EndLineRowsFitTheirTrack: classify holds the results of the rows that
// have end lines in an array of maxEnded places, one for each, in table order
// (endSlot). A row added past the array must fail here, not read nothing in a
// run, and a row without end lines has no place. Break: count the places another
// way, or let a row past the array take one.
func TestMO1_EndLineRowsFitTheirTrack(t *testing.T) {
	with := 0
	for _, row := range tables() {
		slot := endSlot(row.program)
		if len(row.ends) == 0 {
			if slot != -1 {
				t.Errorf("%s has no end lines and the place %d", row.program, slot)
			}
			continue
		}
		if slot != with {
			t.Errorf("%s has the place %d, want %d", row.program, slot, with)
		}
		with++
	}
	if with < 2 || with > maxEnded {
		t.Errorf("%d rows have end lines, want from 2 (maven, gradle) to %d", with, maxEnded)
	}
}

// TestMO1_ARowThatMarksARunHasEndLines: a failure line of a script's output
// (directFail) and an unproven line leave a run unproven by a mark in the place
// of their row (endTrack.note), and a row with no end lines has no place, so
// the mark would be dropped and its pass read as before. Break: give a row such
// lines and no end line.
func TestMO1_ARowThatMarksARunHasEndLines(t *testing.T) {
	for _, row := range tables() {
		if (len(row.directFail) != 0 || len(row.unproven) != 0) && len(row.ends) == 0 {
			t.Errorf("%s has failure or unproven lines and no end lines: its mark has no place", row.program)
		}
	}
}

// TestMO1_ARowPastTheTrackReadsNothing: a row whose place is past the array
// records nothing, so none of its results is ever read as a pass and the array
// is not indexed past its end. Break: drop the bound, or record the result.
func TestMO1_ARowPastTheTrackReadsNothing(t *testing.T) {
	var track endTrack
	for _, result := range []string{"pass", "empty", "ended", "unproven"} {
		track.note(maxEnded, "x", result, 1)
	}
	for i, g := range track {
		if g.program != "" || g.pass || g.empty || g.unproven || g.result != 0 || g.end != 0 {
			t.Errorf("place %d holds %+v after a row past the array", i, g)
		}
	}
}

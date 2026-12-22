package gateout

import "testing"

// mavenRoutes are the program words a Maven run's output is read through, each
// with the parser an output that holds no verdict keeps: the word the call
// named (mvn, the project's own mvnw script, or the make that runs it), except
// through Wrapper, which names the row whose signature line it found.
var mavenRoutes = []struct{ program, unread string }{
	{"mvn", "mvn"}, {"mvnw", "mvnw"}, {"make", "make"}, {Wrapper, "mvn"},
}

// TestMO1_MavenIsReadByItsRecordedRuns: mvn test prints surefire's own lines.
// The files are Maven 3.10.2 with surefire 3.5.2 (java 17.0.21.1), recorded on
// the CI runner (image ubuntu24 20261129.29.1), stdout, with stderr empty. Two
// things in them are rewritten and nothing else: the runner's home directory is
// written ~, and the probe's own project name, which is the artifact id and the
// work directory's last name, is written app (~/work/_temp/w/app). The project
// has two tests: none (no-tests), two that pass (pass), two that are disabled
// (all-disabled), a
// run with -DskipTests (skip-tests-flag), one that passes beside one that fails
// (fail, exit 1; quiet-fail with -q, exit 1; failure-ignored with
// -Dmaven.test.failure.ignore=true, which prints the failure and exits 0), and a
// filter that matches no test (filter-matches-nothing, exit 1; with
// -Dsurefire.failIfNoSpecifiedTests=false, exit 0, which prints no word of the
// tests). Two modules, one of them with no test, read as the pass of the one
// that ran. The three -tail files are the last 15 lines of a pass, of a failure
// and of those two modules, as `bash -c 'mvn test 2>&1 | tail -15'` keeps them
// (exit 0): the pass total and the goal's failure line survive the cut, and the
// two modules' last lines hold no total. Each reads as the same kind through
// the row's word, its wrapper script's, a delegate and a wrapper's output. A -q
// run that passes prints nothing, and nothing reads as no summary. Break: drop
// a pattern, the alias, or the tally, or read a build failure as a failed test.
func TestMO1_MavenIsReadByItsRecordedRuns(t *testing.T) {
	for _, tc := range []struct{ file, kind string }{
		{"no-tests.txt", "empty_run"}, {"all-disabled.txt", "empty_run"}, {"skip-tests-flag.txt", "empty_run"},
		{"pass.txt", "summary_pass"}, {"pass-tail.txt", "summary_pass"}, {"two-modules-one-without-tests.txt", "summary_pass"},
		{"fail.txt", "summary_fail"}, {"quiet-fail.txt", "summary_fail"}, {"failure-ignored.txt", "summary_fail"}, {"fail-tail.txt", "summary_fail"},
		{"filter-matches-nothing.txt", "no_summary"}, {"filter-matches-nothing-failure-off.txt", "no_summary"}, {"two-modules-tail.txt", "no_summary"},
	} {
		data := recorded(t, "maven", tc.file)
		for _, route := range mavenRoutes {
			parser := "mvn"
			if tc.kind == "no_summary" {
				parser = route.unread
			}
			t.Run(route.program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", route.program, data), tc.kind, parser, nil)
			})
		}
	}
}

// TestMO1_AMavenLineIsReadWhole: a total reads as a pass only where it counts
// a test that was not skipped and no failure or error, as empty only where every
// test it counts was skipped, and as nothing where it counts none, more skipped
// than counted, or a number past nine digits (the helper reads two numbers and
// compares them: a pattern cannot). A failure is a total that counts one, a
// failure or an error, under [ERROR]; a build failure is no failed test, and a
// count of none failed is no failure. Each line is read whole: a surefire class
// line, which ends with its time, a total that ends with Flakes, and a line with
// words before or after the marker say nothing. One module's no-test line does
// not make the run empty where another's total says tests ran, in either order. A
// wrapper's output counts where a signature line is: the build's verdict, a
// total, or the goal's failure line. Break: loosen an anchor, a count or a
// bound, or read the empty word as a row.
func TestMO1_AMavenLineIsReadWhole(t *testing.T) {
	for _, tc := range []struct{ name, program, output, kind, parser string }{
		{"a zero inside the count", "mvn", "[INFO] Tests run: 10, Failures: 0, Errors: 0, Skipped: 0\n", "summary_pass", "mvn"},
		{"every test skipped", "mvn", "[INFO] Tests run: 10, Failures: 0, Errors: 0, Skipped: 10\n", "empty_run", "mvn"},
		{"one of three skipped", "mvn", "[WARNING] Tests run: 3, Failures: 0, Errors: 0, Skipped: 1\n", "summary_pass", "mvn"},
		{"none counted", "mvn", "[INFO] Tests run: 0, Failures: 0, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"more skipped than counted", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 3\n", "no_summary", "mvn"},
		{"a count of ten digits", "mvn", "[INFO] Tests run: 1000000000, Failures: 0, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"twenty digits, both alike", "mvn", "[INFO] Tests run: 99999999999999999999, Failures: 0, Errors: 0, Skipped: 99999999999999999999\n", "no_summary", "mvn"},
		{"nine digits are a count", "mvn", "[INFO] Tests run: 999999999, Failures: 0, Errors: 0, Skipped: 0\n", "summary_pass", "mvn"},
		{"a failure counted", "mvn", "[ERROR] Tests run: 5, Failures: 1, Errors: 0, Skipped: 0\n", "summary_fail", "mvn"},
		{"an error counted", "mvn", "[ERROR] Tests run: 5, Failures: 0, Errors: 1, Skipped: 0\n", "summary_fail", "mvn"},
		{"no failure under ERROR", "mvn", "[ERROR] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"the failures line", "mvn", "[ERROR] There are test failures.\n", "summary_fail", "mvn"},
		{"a class line alone", "mvn", "[INFO] Tests run: 1, Failures: 0, Errors: 0, Skipped: 0, Time elapsed: 0.039 s -- in p.TTest\n", "no_summary", "mvn"},
		{"a flaky total", "mvn", "[WARNING] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0, Flakes: 1\n", "no_summary", "mvn"},
		{"empty text", "mvn", "", "no_summary", "mvn"},
		{"text before a count", "mvn", "build: [INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"text before no tests", "mvn", "x [INFO] No tests to run.\n", "no_summary", "mvn"},
		{"text after no tests", "mvn", "[INFO] No tests to run. x\n", "no_summary", "mvn"},
		{"text after skipped", "mvn", "[INFO] Tests are skipped. x\n", "no_summary", "mvn"},
		{"no tests", "mvn", "[INFO] No tests to run.\n", "empty_run", "mvn"},
		{"tests skipped", "mvn", "[INFO] Tests are skipped.\n", "empty_run", "mvn"},
		{"a count and a failure", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[ERROR] There are test failures.\n", "summary_fail", "mvn"},
		{"no tests in one module, a count in another", "mvn", "[INFO] No tests to run.\n[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n", "summary_pass", "mvn"},
		{"no tests after a count", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] No tests to run.\n", "summary_pass", "mvn"},
		{"all skipped beside a count", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 2\n[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n", "summary_pass", "mvn"},
		{"build success, nothing else", "mvn", "[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"a build failure is no failed test", "mvn", "[ERROR] BUILD FAILURE\n", "no_summary", "mvn"},
		{"wrapper: a total alone", Wrapper, "[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 0\n", "summary_pass", "mvn"},
		{"wrapper: a warned total", Wrapper, "[WARNING] Tests run: 3, Failures: 0, Errors: 0, Skipped: 1\n", "summary_pass", "mvn"},
		{"wrapper: a failing total", Wrapper, "[ERROR] Tests run: 5, Failures: 1, Errors: 0, Skipped: 0\n", "summary_fail", "mvn"},
		{"wrapper: build success alone", Wrapper, "[INFO] BUILD SUCCESS\n", "no_summary", "mvn"},
		{"wrapper: build failure alone", Wrapper, "[ERROR] BUILD FAILURE\n", "no_summary", "mvn"},
		{"wrapper: no signature line", Wrapper, "[INFO] Tests are skipped.\n", "no_summary", Wrapper},
		{"wrapper: empty text", Wrapper, "", "no_summary", Wrapper},
		{"make: a total alone", "make", "[INFO] Tests run: 3, Failures: 0, Errors: 0, Skipped: 3\n", "empty_run", "mvn"},
		{"a failure under WARNING is no pass", "mvn", "[WARNING] Tests run: 3, Failures: 1, Errors: 0, Skipped: 0\n", "no_summary", "mvn"},
		{"an error under INFO is no pass", "mvn", "[INFO] Tests run: 3, Failures: 0, Errors: 1, Skipped: 0\n", "no_summary", "mvn"},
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

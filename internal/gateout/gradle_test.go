package gateout

import (
	"bytes"
	"testing"
)

// gradleRoutes are the program words a Gradle run's output is read through, each
// with the parser an output that holds no verdict keeps: the word the call
// named (gradle, the project's own gradlew script, or the make that runs it),
// except through Wrapper, which names no runner.
var gradleRoutes = []struct{ program, unread string }{
	{"gradle", "gradle"}, {"gradlew", "gradlew"}, {"make", "make"}, {Wrapper, Wrapper},
}

// TestMO1_GradleIsReadByItsRecordedRuns: gradle test prints a line for each task
// it runs, and the test task's line is its result. The files are Gradle 9.9.3 on
// Java 17.0.21.1 with JUnit 5.11.4, recorded on the CI runner (image ubuntu24
// 20261129.29.1), each a run's stdout followed by its stderr, which is empty but
// for a failure. Two
// things in them are rewritten and nothing else, and only in the three runs that
// fail, whose report is named by a file:// address: the runner's home directory
// is written ~, and the probe's name for its run, the work directory's last name,
// is written app (~/work/_temp/w/app). The project has no test (no-tests), two
// tests that pass (pass), the same run again with nothing changed
// (pass-up-to-date), two tests that are disabled (all-disabled), and one test
// that passes beside one that fails (fail, exit 1; quiet-fail with -q, exit 1,
// whose lines are all stderr). test-task-excluded is `gradle build -x test`,
// exit 0, which prints no word of the tests. Two projects, one of them with no
// test, read as the pass of the one that ran (two-projects-one-without-tests);
// two-projects-tail is the last 15 lines of that run again with nothing changed,
// and fail-tail the last 15 lines of the failing run, both as `bash -c 'gradle
// test 2>&1 | tail -15'` keeps them (exit 0): the tail of the failure cuts the
// failed task's own line, and the count line and the failing-tests line carry the
// failure. A run whose tests are all disabled prints what a run that passed
// prints (the two files are equal), so no line tells them apart and it reads as
// a pass. A -q run that passes prints nothing and reads as no summary; it has no
// file, an empty file being a poor fixture, and its case is in
// TestMO1_AGradleLineIsReadWhole. Each reads as the same kind through the row's
// word, its wrapper script's, a delegate's and a wrapper's output, since each
// holds a test task's line or the count line that signs it, and the build line
// that ends a good run follows each pass; an output that holds no verdict keeps
// the route's word, and through Wrapper, which names no runner, that word. Break:
// drop a pattern, the alias or the end line, read the build's failure as a failed
// test in a script's output, or let the signature match the bare build line Ant
// prints.
func TestMO1_GradleIsReadByItsRecordedRuns(t *testing.T) {
	if !bytes.Equal(recorded(t, "gradle", "all-disabled.txt"), recorded(t, "gradle", "pass.txt")) {
		t.Error("all-disabled.txt and pass.txt differ: a run of disabled tests prints something a pass does not, which a row can now read")
	}
	for _, tc := range []struct{ file, kind string }{
		{"no-tests.txt", "empty_run"},
		{"pass.txt", "summary_pass"}, {"pass-up-to-date.txt", "summary_pass"}, {"all-disabled.txt", "summary_pass"},
		{"two-projects-one-without-tests.txt", "summary_pass"}, {"two-projects-tail.txt", "summary_pass"},
		{"fail.txt", "summary_fail"}, {"quiet-fail.txt", "summary_fail"}, {"fail-tail.txt", "summary_fail"},
		{"test-task-excluded.txt", "no_summary"},
	} {
		data := recorded(t, "gradle", tc.file)
		for _, route := range gradleRoutes {
			parser := "gradle"
			if tc.kind == "no_summary" {
				parser = route.unread
			}
			t.Run(route.program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", route.program, data), tc.kind, parser, nil)
			})
		}
	}
}

// TestMO1_AGradleLineIsReadWhole: a recording cannot show each pattern alone,
// since a failed run prints its three failure lines together, so each is a line
// built here. A test task's own line is its result in any project (:test,
// :app:test, :a:b:test): bare or UP-TO-DATE is a pass, NO-SOURCE is empty, FAILED
// is a failure. The count line ("N tests completed, M failed") is a failure only
// where M is not zero, and the failing-tests line is one. A pass or an empty run
// is a reading only where the build's end line ("BUILD SUCCESSFUL in 1s")
// stands after the last result line: the bare task line is also printed as a
// header where a long task first writes something (from memory, not recorded),
// so a run cut after it, or a second project's task line after the end line,
// has not ended well. Each line is read whole: a task that only starts with test
// (testClasses, a variant's unit test task, integrationTest), the test compile
// task, a status the row does not read (SKIPPED, FROM-CACHE, a word after the
// status), an indented line, and a count or a failing-tests line with words
// before it, say nothing, and each of those rows carries its end line, so a
// reading of it as a pass would show. In the runner's own output "BUILD FAILED
// in 1s" is a failure too (the exit a pipe hid is 1, and a project that did not
// compile fails the build while another's tests passed), where Ant's bare line
// and one with words around it are not. One project's NO-SOURCE does not make
// the run empty where another's line says it ran, in either order, and a failure
// in any project makes it a failure. A wrapper's or a delegate's output counts
// where a test task's line with any result is, or the count line, or the
// failing-tests line, never a build line, since a build that ran no test prints
// them (./gradlew assemble); its build failure leaves a pass unproven and is no
// failure of its own, for a script may pass its tests and fail a step of its
// own. The build line ends with a time (a number and a unit, in any number of
// parts) and is not the bare line Ant prints. A run that passes under -q prints
// nothing, which is empty text. Break: loosen an anchor or the count's guard,
// drop the end line, read the build failure as a failed test in a script's
// output, or let the signature drop its time.
func TestMO1_AGradleLineIsReadWhole(t *testing.T) {
	for _, tc := range []struct{ name, program, output, kind, parser string }{
		{"a pass", "gradle", "> Task :test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"a pass with no end line", "gradle", "> Task :test\n", "no_summary", "gradle"},
		{"a pass in a nested project", "gradle", "> Task :a:b:test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"up to date, in a subproject", "gradle", "> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"no source, in a nested project", "gradle", "> Task :a:b:test NO-SOURCE\nBUILD SUCCESSFUL in 1s\n", "empty_run", "gradle"},
		{"no source alone, as a tail leaves it", "gradle", "> Task :app:test NO-SOURCE\nBUILD SUCCESSFUL in 1s\n", "empty_run", "gradle"},
		{"no source with no end line", "gradle", "> Task :app:test NO-SOURCE\n", "no_summary", "gradle"},
		{"the test task failed, in a subproject", "gradle", "> Task :app:test FAILED\n", "summary_fail", "gradle"},
		{"the count line alone", "gradle", "3 tests completed, 1 failed, 1 skipped\n", "summary_fail", "gradle"},
		{"the count line, one test", "gradle", "1 test completed, 1 failed\n", "summary_fail", "gradle"},
		{"the count line, ten failures", "gradle", "10 tests completed, 10 failed\n", "summary_fail", "gradle"},
		{"none failed in the count line", "gradle", "5 tests completed, 0 failed\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"none failed beside a pass", "gradle", "5 tests completed, 0 failed\n> Task :test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"the failing-tests line alone", "gradle", "> There were failing tests. See the report at: file:///x/index.html\n", "summary_fail", "gradle"},
		{"text before the count line", "gradle", "x 3 tests completed, 1 failed\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"text before the failing-tests line", "gradle", "x > There were failing tests.\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"one project fails beside another that passes", "gradle", "> Task :app:test\n> Task :lib:test FAILED\n", "summary_fail", "gradle"},
		{"no source in one project, a pass in another", "gradle", "> Task :app:test NO-SOURCE\n> Task :lib:test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"no source after a pass", "gradle", "> Task :lib:test\n> Task :app:test NO-SOURCE\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"no source beside a failure", "gradle", "> Task :app:test NO-SOURCE\n> Task :lib:test FAILED\n", "summary_fail", "gradle"},
		{"a task that only starts with test", "gradle", "> Task :testClasses\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"the test compile task", "gradle", "> Task :compileTestJava\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"another test task", "gradle", "> Task :integrationTest\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"a variant's unit test task", "gradle", "> Task :app:testDebugUnitTest\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"the test task skipped", "gradle", "> Task :test SKIPPED\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"the test task from the cache", "gradle", "> Task :test FROM-CACHE\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"a word after the status", "gradle", "> Task :test EXTRA\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"an indented task line", "gradle", "  > Task :test\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"an indented no-source line", "gradle", "  > Task :test NO-SOURCE\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"an indented failed line", "gradle", "  > Task :test FAILED\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"a word after no source", "gradle", "> Task :test NO-SOURCE EXTRA\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"a word after failed", "gradle", "> Task :test FAILED EXTRA\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"a project named test, its compile task", "gradle", "> Task :test:compileJava\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"a project named test, its test task", "gradle", "> Task :test:test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"the build line alone", "gradle", "BUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"a pass after the end line", "gradle", "> Task :test\nBUILD SUCCESSFUL in 1s\n> Task :test\n", "no_summary", "gradle"},
		{"two runs, each ended", "gradle", "> Task :test\nBUILD SUCCESSFUL in 1s\n> Task :test\nBUILD SUCCESSFUL in 2s\n", "summary_pass", "gradle"},
		{"a pass, then a project's task line with no end", "gradle", "> Task :a:test\n> Task :b:test\n", "no_summary", "gradle"},
		{"a build failure fails the run", "gradle", "BUILD FAILED in 1s\n", "summary_fail", "gradle"},
		{"a pass, then a build failure", "gradle", "> Task :test\nBUILD FAILED in 1s\n", "summary_fail", "gradle"},
		{"a pass in one project, another does not compile", "gradle", "> Task :a:test\n> Task :b:compileJava FAILED\nBUILD FAILED in 1s\n", "summary_fail", "gradle"},
		{"a build failure with minutes", "gradle", "BUILD FAILED in 1m 5s\n", "summary_fail", "gradle"},
		{"text before a build failure", "gradle", "x BUILD FAILED in 1s\n", "no_summary", "gradle"},
		{"a build failure with no time", "gradle", "BUILD FAILED\n", "no_summary", "gradle"},
		{"text after a build failure", "gradle", "BUILD FAILED in 1s x\n", "no_summary", "gradle"},
		{"a build failure with a time that has no unit", "gradle", "BUILD FAILED in 1\n", "no_summary", "gradle"},
		{"empty text, as a quiet pass prints", "gradle", "", "no_summary", "gradle"},
		{"wrapper: a pass and the build line", Wrapper, "> Task :test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"wrapper: a build line with minutes", Wrapper, "> Task :test\nBUILD SUCCESSFUL in 1m 5s\n", "summary_pass", "gradle"},
		{"wrapper: a failure count and the build line", Wrapper, "2 tests completed, 1 failed\nBUILD FAILED in 1s\n", "summary_fail", "gradle"},
		{"wrapper: the test task failed", Wrapper, "> Task :app:test FAILED\n", "summary_fail", "gradle"},
		{"wrapper: up to date and the build line", Wrapper, "> Task :test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"wrapper: the test task from the cache and the build line", Wrapper, "> Task :test FROM-CACHE\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"wrapper: the failing-tests line alone", Wrapper, "> There were failing tests. See the report at: file:///x/index.html\n", "summary_fail", "gradle"},
		{"wrapper: a failing-tests line with no report", Wrapper, "> There were failing tests.\n", "no_summary", Wrapper},
		{"wrapper: text before the failing-tests line", Wrapper, "x > There were failing tests. See the report at: file:///x/index.html\n", "no_summary", Wrapper},
		{"wrapper: a count line with skipped tests", Wrapper, "3 tests completed, 1 failed, 1 skipped\n", "summary_fail", "gradle"},
		{"wrapper: none failed in the count line", Wrapper, "5 tests completed, 0 failed\nBUILD SUCCESSFUL in 1s\n", "no_summary", Wrapper},
		{"wrapper: text before the count line", Wrapper, "x 3 tests completed, 1 failed\nBUILD FAILED in 1s\n", "no_summary", Wrapper},
		{"wrapper: a count line with words after it", Wrapper, "2 tests completed, 1 failed x\nBUILD FAILED in 1s\n", "no_summary", Wrapper},
		{"wrapper: a pass line alone", Wrapper, "> Task :test\n", "no_summary", "gradle"},
		{"wrapper: Ant's bare build line", Wrapper, "> Task :test\nBUILD SUCCESSFUL\n", "no_summary", "gradle"},
		{"wrapper: no source, no build line", Wrapper, "> Task :app:test NO-SOURCE\n", "no_summary", "gradle"},
		{"wrapper: no source and the build line", Wrapper, "> Task :app:test NO-SOURCE\nBUILD SUCCESSFUL in 1s\n", "empty_run", "gradle"},
		{"wrapper: the build line alone", Wrapper, "BUILD SUCCESSFUL in 1s\n", "no_summary", Wrapper},
		{"wrapper: a build failure alone", Wrapper, "BUILD FAILED in 1s\n", "no_summary", Wrapper},
		{"wrapper: a build task and the build line", Wrapper, "> Task :assemble\nBUILD SUCCESSFUL in 1s\n", "no_summary", Wrapper},
		{"wrapper: a task that only starts with test", Wrapper, "> Task :testClasses\nBUILD SUCCESSFUL in 1s\n", "no_summary", Wrapper},
		{"wrapper: text before the test task line", Wrapper, "x > Task :test\nBUILD SUCCESSFUL in 1s\n", "no_summary", Wrapper},
		{"wrapper: a skipped test task and the build line", Wrapper, "> Task :test SKIPPED\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"wrapper: a pass, then a build failure", Wrapper, "> Task :test\nBUILD FAILED in 1s\n", "no_summary", "gradle"},
		{"wrapper: a pass in one project, another does not compile", Wrapper, "> Task :a:test\n> Task :b:compileJava FAILED\nBUILD FAILED in 1s\n", "no_summary", "gradle"},
		{"wrapper: a pass after the end line", Wrapper, "> Task :test\nBUILD SUCCESSFUL in 1s\n> Task :test\n", "no_summary", "gradle"},
		{"wrapper: empty text", Wrapper, "", "no_summary", Wrapper},
		{"make: a pass and the build line", "make", "> Task :test\nBUILD SUCCESSFUL in 1m 5s\n", "summary_pass", "gradle"},
		{"make: a time of three parts", "make", "> Task :test\nBUILD SUCCESSFUL in 1h 2m 3s\n", "summary_pass", "gradle"},
		{"make: a time with no unit", "make", "> Task :test\nBUILD SUCCESSFUL in 1\n", "no_summary", "make"},
		{"make: text before the build line", "make", "> Task :test\nx BUILD SUCCESSFUL in 1s\n", "no_summary", "make"},
		{"make: text after the time", "make", "> Task :test\nBUILD SUCCESSFUL in 1s x\n", "no_summary", "make"},
		{"make: a pass line alone", "make", "> Task :test\n", "no_summary", "make"},
		{"make: no source and the build line", "make", "> Task :test NO-SOURCE\nBUILD SUCCESSFUL in 1s\n", "empty_run", "gradle"},
		{"make: a failure count and the build line", "make", "2 tests completed, 1 failed\nBUILD FAILED in 1s\n", "summary_fail", "gradle"},
		{"make: a pass, then a build failure", "make", "> Task :test\nBUILD FAILED in 1s\n", "no_summary", "make"},
		{"make: a build task and the build line", "make", "> Task :assemble\nBUILD SUCCESSFUL in 1s\n", "no_summary", "make"},
		{"a pass, the build line, then a build failure", "gradle", "> Task :test\nBUILD SUCCESSFUL in 1s\nBUILD FAILED in 1s\n", "summary_fail", "gradle"},
		{"wrapper: a pass, the build line, then a build failure", Wrapper, "> Task :test\nBUILD SUCCESSFUL in 1s\nBUILD FAILED in 1s\n", "no_summary", "gradle"},
		{"wrapper: a build failure, then a pass and the build line", Wrapper, "BUILD FAILED in 1s\n> Task :test\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"wrapper: no source, the build line, then a build failure", Wrapper, "> Task :app:test NO-SOURCE\nBUILD SUCCESSFUL in 1s\nBUILD FAILED in 1s\n", "no_summary", "gradle"},
		{"make: a pass, the build line, then a build failure", "make", "> Task :test\nBUILD SUCCESSFUL in 1s\nBUILD FAILED in 1s\n", "no_summary", "make"},
		{"make: a build failure, then a pass and the build line", "make", "BUILD FAILED in 1s\n> Task :test\nBUILD SUCCESSFUL in 1s\n", "no_summary", "make"},
		{"android: both variants have no source", "gradle", "> Task :app:testDebugUnitTest NO-SOURCE\n> Task :app:testReleaseUnitTest NO-SOURCE\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"android: the variants ran", "gradle", "> Task :app:testDebugUnitTest\n> Task :app:testReleaseUnitTest\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"android: a variant failed, and the count line", "gradle", "> Task :app:testDebugUnitTest FAILED\n2 tests completed, 1 failed\nBUILD FAILED in 1s\n", "summary_fail", "gradle"},
		{"android: a variant of the root project", "gradle", "> Task :testDebugUnitTest NO-SOURCE\n> Task :test\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"android: a variant line after the end line", "gradle", "> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n> Task :app:testDebugUnitTest\n", "no_summary", "gradle"},
		{"wrapper: android, both variants have no source", Wrapper, "> Task :app:testDebugUnitTest NO-SOURCE\n> Task :app:testReleaseUnitTest NO-SOURCE\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"wrapper: android, the variants ran", Wrapper, "> Task :app:testDebugUnitTest\n> Task :app:testReleaseUnitTest\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "no_summary", "gradle"},
		{"wrapper: android, a variant failed, and the count line", Wrapper, "> Task :app:testDebugUnitTest FAILED\n2 tests completed, 1 failed\nBUILD FAILED in 1s\n", "summary_fail", "gradle"},
		{"make: android, both variants have no source", "make", "> Task :app:testDebugUnitTest NO-SOURCE\n> Task :app:testReleaseUnitTest NO-SOURCE\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "no_summary", "make"},
		{"text before a variant's task line", "gradle", "x > Task :app:testDebugUnitTest\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"a lower-case word after a variant's task line", "gradle", "> Task :app:testDebugUnitTest extra\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"a word after a variant's status", "gradle", "> Task :app:testDebugUnitTest NO-SOURCE EXTRA\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"wrapper: text before a variant's task line", Wrapper, "x > Task :app:testDebugUnitTest\n> Task :app:test UP-TO-DATE\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"a task that starts with test and is no variant's unit test", "gradle", "> Task :app:testFixtures\n> Task :app:test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"a java project: test resources, classes and the test task", "gradle", "> Task :processTestResources NO-SOURCE\n> Task :testClasses\n> Task :test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"wrapper: a java project: test resources, classes and the test task", Wrapper, "> Task :processTestResources NO-SOURCE\n> Task :testClasses\n> Task :test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"make: a java project: test resources, classes and the test task", "make", "> Task :processTestResources NO-SOURCE\n> Task :testClasses\n> Task :test\nBUILD SUCCESSFUL in 1s\n", "summary_pass", "gradle"},
		{"the empty word names no row", "", "> Task :test\nBUILD SUCCESSFUL in 1s\n", "unattributable", ""},
	} {
		programs := []string{tc.program}
		if tc.program == "gradle" {
			programs = append(programs, "gradlew")
		}
		for _, program := range programs {
			parser := tc.parser
			if tc.program == "gradle" && tc.kind == "no_summary" {
				parser = program
			}
			t.Run(program+"/"+tc.name, func(t *testing.T) {
				want(t, Classify("test", program, []byte(tc.output)), tc.kind, parser, nil)
			})
		}
	}
}

// TestMO1_AGradleWrapperScriptAnswersAsItsRow: the project's own gradlew script
// is the row's alias, so every question the tables answer by a program word has
// the row's answer for it: a runner, not a delegate, one result for each project,
// with no exit of its own and a fail line that does not decide alone. Break: drop
// the alias, or let an alias name a delegate.
func TestMO1_AGradleWrapperScriptAnswersAsItsRow(t *testing.T) {
	for _, word := range []string{"gradle", "gradlew"} {
		if !Runner(word) || Delegated(word) || !PerUnit(word) || NoTestExit(word) != 0 || FailLineDecides(word) {
			t.Errorf("%q: Runner=%v Delegated=%v PerUnit=%v NoTestExit=%d FailLineDecides=%v, want true false true 0 false",
				word, Runner(word), Delegated(word), PerUnit(word), NoTestExit(word), FailLineDecides(word))
		}
	}
}

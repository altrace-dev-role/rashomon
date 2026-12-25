package gateout

import (
	"regexp"
	"strings"
	"sync"
)

type table struct {
	program string
	// kind is the runner kind whose output the row reads: "" is "test", and a
	// check runner's row says "lint", "typecheck" or "scan" (rowKind). A row
	// reads a run of its own kind alone (countsIn), so ruff's "All checks
	// passed!" in a test script's output is no test's pass. A delegate's row has
	// none: its failure marker is its own whatever it ran. The word is in the
	// table's digest only on a row that has it.
	kind                        string
	pass, fail, failLine, empty []*regexp.Regexp
	// sig is lines only this runner prints, each anchored at both ends. In a
	// delegate's or a wrapper's output, which may hold any program's lines,
	// the row's other lines count only where one of them is there too: the
	// runner ran in it (WRAPPER-RUN1). A row with none counts in a delegate's
	// output as it did before signatures, and never in a wrapper's.
	sig []*regexp.Regexp
	// failSig is signature lines of a failing run alone, for a row with no sig:
	// jest's count line where a test failed. In a wrapper's output it signs the
	// row as sig does, so the failure is read there and a passing run still
	// signs nothing. It is no sig, since a row with one counts in a delegate's
	// output only where it is signed, and npm test's passing jest would then be
	// no read. The group is in the table's digest only on a row that has it.
	failSig []*regexp.Regexp
	// ran is lines that say tests ran and carry no verdict: unittest's "Ran 5
	// tests in 0.1s", printed by a run that failed as by one that passed. A
	// line like it is no pass line, since a pipe may keep it without the verdict
	// that follows ("| grep Ran"), but it says the run is not empty, so it
	// stands against an empty line anywhere in the output, as a pass line
	// does: a zero-test run beside a run that ran says nothing of the whole.
	// Rows with a pass line of their own, whose pass line has the verdict in
	// it, need none.
	ran []*regexp.Regexp
	// delegatedPass is the row's pass lines in a delegate's or a wrapper's
	// output, where it has its own; a row with none reads a pass there by its
	// pass lines. pytest's are its whole summary line with passed among its
	// outcomes, bare or between rules, each anchored at both ends: its pass
	// lines match a line by its start ("5 passed in 0.1s and more"), and such
	// output may hold any program's lines. go's is its package line with ok:
	// the package, then a time with three decimals or "(cached)", and an
	// optional tail, the ok side of its first signature; its pass line
	// matches any line that starts "ok " ("ok all checks done"). Each is a
	// signature too, so a line that passes there signs the row. Fail lines
	// stay as loose there: a loose fail errs toward not verified.
	delegatedPass []*regexp.Regexp
	delegate      bool
	// perUnit marks a runner that prints one result for each package or target
	// it ran and none for the run (go test ./... a line for each package, cargo
	// test a block for each target). It is written on the row it describes, and
	// PerUnit reads it there, so a row added decides it where the row is
	// written and no list of program words is kept beside the rows.
	perUnit bool
	// noTestExit is the exit status the runner gives on its own for a run in
	// which it ran no test: pytest's 5, and unittest's from Python 3.12 (its
	// "NO TESTS RAN"), 0 for a row that has none. A run whose output says no
	// test ran and whose exit is some other failure did not stop at the
	// runner's no-test exit, so its failure is not the empty run's: verify
	// reads it as a failed run (NoTestExit). The mark is the row's own, as
	// perUnit is, and is in the table's digest.
	noTestExit int
	// alias is the other word the runner is launched by, where it has one: the
	// project's own wrapper script of the tool (mvnw for mvn). A run's runner
	// name is the row of the runner list its line matched, "mvnw test" and not
	// "mvn test", so a row found only by its program word is never reached by
	// the wrapper's run (ProgramFor). The alias is the row's own mark, as
	// perUnit is, and is in the table's digest; the row's output is parsed and
	// recorded as program, never as alias.
	alias string
	// tally is lines that count the tests of a run: the first capture is the
	// tests that ran and each one after it, if the pattern has any, how many of
	// them were skipped or checked nothing for another reason (tallied). A count
	// with a test that was not skipped is a pass, one whose every test was
	// skipped is an empty run, and a count of none says nothing. A pattern cannot compare its own two numbers, so
	// Maven's "Tests run: 2, ..., Skipped: 2", which is no pass, is told from
	// its "Skipped: 0" here and not by a pattern. A row with tally lines has no
	// pass lines, since a pass line would read the zero count tally leaves out.
	tally []*regexp.Regexp
	// directFail is fail lines that are the row's only where the output is the
	// run's own: the call named the runner (mvn, mvnw, gradle, gradlew), so a
	// line that ends the build badly stands in for the exit status a pipe hid.
	// In a delegate's or a wrapper's output they are no fail lines: the script
	// that ran the runner may have passed its tests and failed a step of its own
	// (a deploy goal), and there such a line only leaves a pass unproven (ends).
	// The lines of fail stay failures on every route. The group is in the table's
	// digest only on a row that has it.
	directFail []*regexp.Regexp
	// ends is the lines that end a good run, anchored at both ends: Maven's
	// "[INFO] BUILD SUCCESS", Gradle's "BUILD SUCCESSFUL in 1s". A row with them
	// prints one result for each unit and its own end after the last (perUnit),
	// so a result line, a pass or an empty line, is no word on the run until an
	// end line stands after the row's last result line: a run cut by a tail, by
	// a timeout or by a later module that did not compile is not a pass of the
	// units that printed before the cut (endTrack). A row with none reads as it
	// always has. The group is in the table's digest only on a row that has it.
	ends []*regexp.Regexp
	// unproven is lines that leave the row's pass and its empty run unproven on
	// every route, wherever they stand, before or after the end line: Gradle's
	// unit test task of an Android variant ("> Task :app:testDebugUnitTest
	// NO-SOURCE"), after which the module prints the bare lifecycle line
	// ("> Task :app:test"), a line that runs no test itself, so a module with no
	// unit test at all prints what a pass prints. A line that fails stays a fail
	// line: the failure lines are read before these. A directFail line of a
	// script's or a delegate's output marks the row the same way (matchRow). The
	// mark is the track's (endTrack.note). The group is in the table's digest only
	// on a row that has it.
	unproven []*regexp.Regexp
	// skipList is the two patterns that find the tests a run skipped where the
	// count line does not say: first the heading of a block of the lines after
	// the count line, then one entry of it, a test that was skipped. ctest's count
	// line ("100% tests passed out of 2") counts a skipped test among those it ran
	// and gives no skipped count, and the block "The following tests did not run:"
	// lists each test it did not run one to a line, a disabled test as well, which
	// the count line leaves out. Only a line that matches the entry pattern counts,
	// so that count of skipped is the tally's second number for a row that has no
	// capture for it (tallied, skippedListed). A pattern cannot compare a number on
	// one line with the lines below it, which is why the block is read by a function
	// and not by a pattern. The group is in the table's digest only on a row that
	// has it.
	skipList []*regexp.Regexp
	// total is the two patterns that find a run's own count where every part of
	// the run prints one like it: the heading of the whole run, then the count,
	// read only on the line after that heading (totalled). XCTest prints "Test
	// Suite 'AlphaTests' passed at ..." and a count for each suite and "Test Suite
	// 'All tests' passed at ..." and a count for the run, so the count alone does
	// not say whose it is. The group is in the table's digest only on a row that
	// has it.
	total []*regexp.Regexp
	// verdict is the two patterns of a runner that prints its count on one line
	// and its verdict on the next that is not blank (worded): the count line,
	// whose capture is the tests that ran, then the verdict of a good run, whose
	// capture, where it took part, is how many of them were skipped. unittest
	// prints "Ran 5 tests in 0.1s", a blank line and "OK", "OK (skipped=2)" or "OK
	// (expected failures=1)", where every test ran.
	// Neither line is a pass alone: a pipe may keep the count without the FAILED
	// under it, and any program may print OK. The group is in the table's digest
	// only on a row that has it.
	verdict []*regexp.Regexp
}

// pytestOutcomes are the words pytest's summary counts, in its terminal
// reporter's order; pytestSummary is the summary's body, a count of each
// outcome, then the time, and past a minute the time again as h:mm:ss.
// pytestUnchecked is a summary whose only outcomes check no test: deselected,
// skipped and warnings. Such a run checked nothing, as one that says "no
// tests ran" did. xfailed and xpassed are tests that ran, so they are not in
// it. pytestPassed is a summary with passed among its outcomes.
//
// pytestSubtests is the one subtests phrase pytest's summary prints (pytest
// 9.0.3, recorded: "2 failed, 1 passed, 2 subtests passed in 0.02s" and "2
// passed, 1 skipped, 2 subtests passed in 0.00s"). A failed or skipped subtest
// is counted under the plain word, so no recorded summary says "subtests
// failed" or "subtests skipped". It is an outcome of the summary's form and
// never a pass by itself: pytestPassed still needs the plain passed count, and
// a summary carrying it keeps no counts (pytestCounts).
const pytestSubtests = "subtests passed"

const (
	pytestOutcomes       = `(failed|passed|skipped|deselected|xfailed|xpassed|warnings?|errors?|rerun|` + pytestSubtests + `)`
	pytestSummary        = `(\d+ ` + pytestOutcomes + `, )*\d+ ` + pytestOutcomes + ` in \d+(\.\d+)?s( \(\d+:\d\d:\d\d\))?`
	pytestPassed         = `(\d+ ` + pytestOutcomes + `, )*\d+ passed(, \d+ ` + pytestOutcomes + `)* in \d+(\.\d+)?s( \(\d+:\d\d:\d\d\))?`
	pytestUncheckedWords = `(skipped|deselected|warnings?)`
	pytestUnchecked      = `(\d+ ` + pytestUncheckedWords + `, )*\d+ ` + pytestUncheckedWords + ` in \d+(\.\d+)?s( \(\d+:\d\d:\d\d\))?`
)

// goPackageRest is go's package line after its ok or FAIL: the package, then
// the time as go prints it, digits, a dot and three digits before s (go 1.27.4
// cmd/go/internal/test/test.go: "%.3fs"), or "(cached)", and an optional tail
// (a coverage line). A line that states its time another way ("ok lint 3s", a
// script's own echo) is not go's. go's first signature is either side of it;
// its delegated pass is the ok side.
const goPackageRest = `\s+\S+\s+(\(cached\)|\d+\.\d{3}s)(\s.*)?$`

// tables returns the runner tables, compiled on the first call and never at
// init (RES-2): the post hook links this package and runs on every tool call,
// and only a gate run's or a wrapper's output is classified. Source patterns are fixed and
// are validated against spec's RE2 bounds by TestGO10_TablesPinned. Each
// signature is a line of a real run of the tool, recorded: the files under
// testdata (wr1 on this machine, node on a CI runner, unittest on this
// machine under three Python versions) name the command, the tool and its
// version in the tests that read them.
//
// pytest's fail forms are its summary line, as its pass forms are, with a
// count of at least 1: a delegated run is matched against every table, so a
// bare count read another tool's "0 failed" or "0 errors", or a test's own log
// line, as a failure, and the gate went red over a run that passed
// (GATEOUT-ZERO1).
func tables() []table {
	rowsOnce.Do(func() {
		rowsOnce.v = []table{
			{program: "go", perUnit: true, pass: compile(`^ok\s`), fail: compile(`^FAIL\s`, `^FAIL$`), failLine: compile(`^--- FAIL`), empty: compile(`\[no test files\]`, `\[no tests to run\]`),
				sig:           compile(`^(ok|FAIL)`+goPackageRest, `^FAIL\s+\S+ \[(build|setup) failed\]$`, `^\?\s+\S+\s+\[no test files\]$`, `^--- (FAIL|PASS|SKIP): \S+ \(\d+(\.\d+)?s\)$`),
				delegatedPass: compile(`^ok` + goPackageRest)},
			// jest and vitest count tests and the files that hold them apart. A
			// file that did not load ran none of its tests, so "Tests: 3 passed"
			// stands under "Test Suites: 1 failed, 1 passed": the file count is a
			// fail line of its own, and a count of 0 is neither word.
			{program: "jest", pass: compile(`^Tests:.*\b[1-9]\d* passed`), fail: compile(`^Tests:.*\b[1-9]\d* failed`, `^Test Suites:.*\b[1-9]\d* failed`),
				failSig: compile(`^Tests:\s+(\d+ \w+, )*[1-9]\d* failed, (\d+ \w+, )*\d+ total$`, `^Test Suites:\s+(\d+ \w+, )*[1-9]\d* failed, (\d+ \w+, )*\d+ (of \d+ )?total$`)},
			{program: "vitest", pass: compile(`^\s*Tests\s+.*\b[1-9]\d* passed`), fail: compile(`^\s*Tests\s+.*\b[1-9]\d* failed`, `^\s*Test Files\s+.*\b[1-9]\d* failed`),
				sig: compile(`^\s*Test Files\s+(\d+ \w+ \| )*\d+ \w+ \(\d+\)$`, `^\s*Tests\s+(\d+ \w+ \| )*\d+ \w+ \(\d+\)$`)},
			{program: "pytest", pass: compile(`^(\d+ \w+, )*\d+ passed(, [^=]*)? in \d`, `^=+ .*\d+ passed.* in \d[\d.]*s.* =+$`), fail: compile(`^(\d+ \w+, )*[1-9]\d* (failed|errors?)(, [^=]*)? in \d`, `^=+ .*[1-9]\d* (failed|errors?).* in \d[\d.]*s.* =+$`, `Fatal Python error`, `^Killed`), empty: compile(`no tests ran`, `^`+pytestUnchecked+`$`, `^=+ `+pytestUnchecked+` =+$`),
				sig:           compile(`^=+ test session starts =+$`, `^=+ `+pytestSummary+` =+$`, `^=+ no tests ran in \d+(\.\d+)?s =+$`, `^`+pytestSummary+`$`, `^no tests ran in \d+(\.\d+)?s$`),
				delegatedPass: compile(`^`+pytestPassed+`$`, `^=+ `+pytestPassed+` =+$`),
				noTestExit:    5},
			// cargo prints "test result: ok. 0 passed" for a target with no test
			// (every crate's doc tests, often), so ok is a pass only with a count.
			{program: "cargo", perUnit: true, pass: compile(`^test result: ok\. [1-9]\d* passed`), empty: compile(`^test result: ok\. 0 passed`), fail: compile(`^test result: FAILED`, `^error: test failed`, `^error: \d+ targets? failed`),
				sig: compile(`^test result: (ok|FAILED)\. \d+ passed; \d+ failed; `)},
			// unittest has no pass line. Its verdict line, OK, ends a run of
			// zero tests too on Python 3.9 to 3.11 ("Ran 0 tests in 0.000s", a
			// blank line, "OK", exit 0), and a pass line anywhere in the output
			// outranks an empty one, so an OK pass line would read that run as
			// verified. Its count line is no pass either (see ran). The two are
			// read together (verdict): a count of one or more with OK under it
			// is a pass, one whose every test was skipped ("Ran 2 tests", "OK
			// (skipped=2)") is an empty run, and either line without the other
			// is no verdict. Python 3.12 and later print "NO TESTS RAN" and exit
			// 5 for the zero run.
			{program: "unittest", fail: compile(`^FAILED \(`), empty: compile(`^Ran 0 tests in \d+(\.\d+)?s$`, `^NO TESTS RAN$`),
				ran:        compile(`^Ran [1-9]\d* tests? in \d+(\.\d+)?s$`),
				verdict:    compile(`^Ran ([1-9]\d*) tests? in \d+(?:\.\d+)?s$`, `^OK(?: \((?:.*skipped=(\d+).*|expected failures=\d+)\))?$`),
				sig:        compile(`^Ran \d+ tests? in \d+(\.\d+)?s$`),
				noTestExit: 5},
			// node's test runner (node --test) prints one set of count lines for
			// the whole run, tests, suites, pass, fail, cancelled, skipped, todo
			// and duration_ms, behind "# " in TAP (the default off a terminal
			// through node 22) and behind U+2139 and a space in the spec reporter
			// (node 24's default). A test skipped or marked todo is outside pass,
			// so "pass 0" is a run in which no test passed and, with fail and
			// cancelled outranking it, none failed. The signature is the one
			// count line another TAP printer does not print: tape prints
			// "# tests 2" and "# pass  2".
			{program: "node", pass: compile(`^[#\x{2139}] pass [1-9]\d*$`), fail: compile(`^[#\x{2139}] fail [1-9]\d*$`, `^[#\x{2139}] cancelled [1-9]\d*$`),
				empty: compile(`^[#\x{2139}] pass 0$`),
				sig:   compile(`^[#\x{2139}] duration_ms \d+(\.\d+)?$`)},
			// Maven prints a total line for each module that ran tests (surefire
			// 3.5.2: "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0"),
			// "[WARNING]" in its place where a test was skipped and "[ERROR]"
			// where one failed, and "[INFO] No tests to run." for a module with
			// none. The total is read by its counts (tally). A line for each test
			// class ends with the time and the class ("-- in p.TTest"), so the end
			// of the pattern keeps it out: a class can count a failure that a rerun
			// then passes (rerunFailingTestsCount, exit 0), so only the total, which
			// may end with ", Flakes: 1", says a test failed (surefire's Flakes
			// ending is from memory, not recorded). One run prints a total for each
			// module (perUnit), so a module's "No tests to run." beside another's
			// total is no word on the run, and a result line is no word on it either
			// until "[INFO] BUILD SUCCESS" stands after the last of them (ends): a
			// run that a tail or a timeout cut after one module, or whose next module
			// did not compile, printed a total that is not the run's. Where the output
			// is the run's own (mvn, mvnw), "BUILD FAILURE" and a failed goal of any
			// plugin are failures (directFail), since the exit a pipe hid is 1; in a
			// script's or a delegate's output they are not, for the script may pass its
			// tests and fail a goal of its own, and there they leave a pass unproven. A
			// failing total and "There are test failures." fail on every route. The
			// signature is what a run of tests prints, a total, the goal's failure line
			// and "No tests to run.", never a build line, which any Maven run prints
			// (./deploy.sh -DskipTests); "Tests are skipped." is no signature either, so
			// a delegate whose only word is that reads none. A filter that matched no
			// test fails the build and prints none of the total lines (-Dtest=NoSuch,
			// exit 1): BUILD FAILURE reads it, so no row reads it as an empty run.
			{program: "mvn", alias: "mvnw", perUnit: true,
				empty: compile(`^\[INFO\] No tests to run\.$`, `^\[INFO\] Tests are skipped\.$`),
				tally: compile(`^\[(?:INFO|WARNING)\] Tests run: (\d+), Failures: 0, Errors: 0, Skipped: (\d+)$`),
				fail: compile(`^\[ERROR\] Tests run: \d+, Failures: [1-9]\d*, Errors: \d+, Skipped: \d+(?:, Flakes: \d+)?$`,
					`^\[ERROR\] Tests run: \d+, Failures: \d+, Errors: [1-9]\d*, Skipped: \d+(?:, Flakes: \d+)?$`,
					`^\[ERROR\] There are test failures\.$`, `^\[ERROR\] Failed to execute goal .* There are test failures\.$`),
				directFail: compile(`^\[(?:INFO|ERROR)\] BUILD FAILURE$`, `^\[ERROR\] Failed to execute goal `),
				ends:       compile(`^\[INFO\] BUILD SUCCESS$`),
				sig: compile(`^\[(?:INFO|WARNING|ERROR)\] Tests run: \d+, Failures: \d+, Errors: \d+, Skipped: \d+$`,
					`^\[ERROR\] Failed to execute goal .* There are test failures\.$`, `^\[INFO\] No tests to run\.$`)},
			// Gradle prints a line for each task it runs, and the test task's line is
			// its result: "> Task :test" for a run (":app:test" in a subproject),
			// with UP-TO-DATE where its inputs have not changed since a run that
			// passed, NO-SOURCE where the project has no test, and FAILED where a
			// test failed. A pass prints nothing more, and -q prints no line for it,
			// so a quiet pass is no read. From memory, not recorded: the bare line is
			// also printed as a header where a long task first writes something, and
			// "> Task :test FAILED" follows it, so no result line is a word on the run
			// until "BUILD SUCCESSFUL in 1s" stands after the last of them (ends). A
			// failed test also prints "N tests completed, M failed" and "There were
			// failing tests." on stderr, the lines -q and a tail keep where the FAILED
			// line goes. One run prints a line for each project (perUnit), so one
			// project's NO-SOURCE beside another's pass is no word on the run. Where
			// the output is the run's own (gradle, gradlew), "BUILD FAILED in 1s" is a
			// failure (directFail): the exit a pipe hid is 1, and a project that did not
			// compile fails the build while another's tests passed. In a script's or a
			// delegate's output it is not one, and no build line is a signature: the
			// test task's own line with any result, and the two failure lines, are,
			// since ./gradlew assemble in a script is no test run. The build lines end
			// with their time, which Ant's bare "BUILD SUCCESSFUL" does not. A run whose
			// every test is disabled prints what a run that passed does, so it reads as
			// one, and UP-TO-DATE after a run with ignoreFailures = true was not probed.
			// A task that was skipped (SKIPPED) or restored from the build cache
			// (FROM-CACHE) is unread, as is testClasses. An Android module prints a
			// line for each variant's unit test task ("> Task :app:testDebugUnitTest
			// NO-SOURCE") and then the bare lifecycle line, which runs no test
			// itself (from memory, not recorded), so one such line anywhere leaves
			// the pass and the empty run unproven (unproven); a variant's own failure
			// is still read by the count line and "There were failing tests.".
			{program: "gradle", alias: "gradlew", perUnit: true,
				empty: compile(`^> Task :(\S+:)?test NO-SOURCE$`),
				pass:  compile(`^> Task :(\S+:)?test( UP-TO-DATE)?$`),
				fail: compile(`^> Task :(\S+:)?test FAILED$`, `^\d+ tests? completed, [1-9]\d* failed`,
					`^> There were failing tests\.`),
				directFail: compile(`^BUILD FAILED in (\d+[a-z]+ ?)+$`),
				ends:       compile(`^BUILD SUCCESSFUL in (\d+[a-z]+ ?)+$`),
				unproven:   compile(`^> Task :(\S+:)?test[A-Z]\w*UnitTest( [A-Z-]+)?$`),
				sig: compile(`^> Task :(\S+:)?test( UP-TO-DATE| NO-SOURCE| FAILED| SKIPPED| FROM-CACHE)?$`,
					`^\d+ tests? completed, [1-9]\d* failed(, \d+ skipped)?$`, `^> There were failing tests\. See the report at: \S+$`)},
			// CTest (CMake 3.31.6 and 4.4.3, recorded) prints one summary for the run,
			// and its count line has two forms: "100% tests passed, 0 tests failed out
			// of 2" through 3.31 and "100% tests passed out of 2" in 4.4, with "50% tests
			// passed, 1 tests failed out of 2" for a run with a failure in both. The
			// count is read by its number (tally), and the tests a run skipped are
			// read from the block that follows it ("The following tests did not run:",
			// then a tab, an index, a dash, the test and "(Skipped)"), where a count of
			// as many skipped as tests is an empty run, fewer is a pass, and more says
			// nothing (skipList). A skipped test is in the count line's total and a
			// disabled one is in neither the total nor the passed (cmCTestMultiProcessHandler.cxx,
			// CMake 3.31.6 and 4.0.0, read, not run), and the block lists both kinds,
			// which is why only an entry that ends "(Skipped)" counts. A run whose every
			// test is disabled prints "No tests were found!!!" on stderr and no count
			// line (recorded, exit 0). That line is not the row's empty line alone: with
			// --no-tests=error the same line is followed by "Errors while running CTest"
			// and exit 8 (recorded), so the failure lines outrank it as any fail line
			// outranks an empty one (classify). A failing run prints the count with the
			// failed tests under "The following tests FAILED:", and "Errors while
			// running CTest" on stderr, and the last two are the lines `2>&1 | tail -8`
			// keeps where the count line is cut (recorded), so each of them is a fail
			// line. The signature is the project line, the time line and the two forms
			// of the count, none of which another runner prints. Not recorded, so from
			// memory: an entry of the block that ends in another reason than "(Skipped)"
			// and "(Disabled)", the index of the entry padded to three places (so an entry
			// from the tenth has fewer spaces before it), a failing count with its
			// percent rounded down to 99, and a "Label Time Summary:" block between the
			// count line and the total time, which is why the heading is looked for to
			// the next count line and not in a fixed number of lines. Known gap, not
			// closed: a pipe that cuts the output inside the block after the count line
			// (`| head`) leaves fewer entries than were printed, and a count with fewer
			// skipped than tests reads as a pass.
			{program: "ctest", empty: compile(`^No tests were found!!!$`),
				tally:    compile(`^100% tests passed(?:, 0 tests failed)? out of (\d+)$`),
				skipList: compile(`^The following tests did not run:$`, `^\t *\d+ - .+ \(Skipped\)$`),
				fail: compile(`^\d+% tests passed, [1-9]\d* tests failed out of \d+$`, `^The following tests FAILED:$`,
					`^Errors while running CTest$`),
				sig: compile(`^Test project .+$`, `^Total Test time \(real\) = +\d+\.\d\d sec$`,
					`^100% tests passed(?:, 0 tests failed)? out of \d+$`, `^\d+% tests passed, \d+ tests failed out of \d+$`)},
			// Pest and php artisan test: one summary in two forms (pest.go).
			{program: "pest", alias: "artisan", empty: compile(pestNone, pestNoneRisky, pestNoTests, paoNone),
				fail:  compile(pestFailed, paoTool+`"failed"`),
				tally: compile(pestPassed, paoUnasserted, paoCounts),
				sig:   compile(pestRecap, paoTool+`"(?:passed|failed)","tests":\d+,`), noTestExit: 1},
			// swift test: a total for each of the two libraries it runs (swift.go).
			{program: "swift", perUnit: true, total: compile(swiftTotal, swiftCount),
				fail: compile(swiftFailed, swiftRunFailed, swiftRunCrashed),
				ran:  compile(swiftRunTested), sig: compile(swiftSuite, swiftExecuted, swiftRun)},
			// dotnet test: VSTest's summary line for each test assembly (dotnet.go).
			{program: "dotnet", perUnit: true, pass: compile(dotnetPass), fail: compile(dotnetFail, dotnetRunF),
				empty: compile(dotnetZero, dotnetNoAv, dotnetTot0), sig: compile(dotnetSig)},
			// mix test: ExUnit's count line for each app of the project (mix.go).
			{program: "mix", perUnit: true, tally: compile(mixTally), fail: compile(mixFail),
				empty: compile(mixZero, mixNone), sig: compile(mixTime, mixSeed)},
			{program: "make", delegate: true, fail: compile(`^make(\[\d+\])?: \*\*\*`)},
			{program: "npm", delegate: true, fail: compile(`^npm (ERR!|error)`, `ELIFECYCLE`)},
			// bun is two rows. bun test runs bun's own runner, whose summary counts
			// what passed and failed on lines of their own and ends with the line
			// that signs it, "Ran 2 tests across 1 file. [15.00ms]"; its "1 error" is
			// a file that did not load. A test skipped or still to be written is
			// outside pass. bun run is a delegate, as npm run is: it runs a script of
			// the package, which may be another runner's, and says how it failed. The
			// lines are from memory, not recorded (testdata/bun, bun_test.go).
			{program: "bun", pass: compile(`^\s*[1-9]\d* pass$`), fail: compile(`^\s*[1-9]\d* fail$`, `^\s*[1-9]\d* errors?$`), empty: compile(`^\s*0 pass$`), sig: compile(`^Ran \d+ tests? across \d+ files?\. \[\d+(\.\d+)?m?s\]$`)}, {program: "yarn", delegate: true, fail: compile(`^error Command failed`)},
			//
			// tsc and cargo clippy are check rows (the last rows below) whose words
			// name a language: LANG-0 counts the lines that do, and these add none.
			{program: "pnpm", delegate: true, fail: compile(`^ERR_PNPM`)}, {program: "bun run", delegate: true, fail: compile(`^error: script "[^"]*" exited with code \d+`)}, {program: "tsc", kind: "typecheck", fail: compile(`error TS\d+:`, `^Found [1-9]\d* errors?\.`), sig: compile(`error TS\d+:`)}, {program: "cargo clippy", kind: "lint", fail: compile(`^error(\[E\d+\])?:`, `^error: could not compile`), sig: compile(`^error: could not compile`)},
			// tox and nox run each env or session's commands, a test
			// runner's among them: delegates with no marker of their own,
			// so only a runner's lines decide (item 11b).
			{program: "tox", delegate: true},
			{program: "nox", delegate: true},
			// The check runners (table.kind). ruff, golangci-lint, mypy and
			// govulncheck end a clean run with a line of their own. tsc, eslint
			// and cargo clippy print nothing a clean run can be told by, so their
			// rows have no pass line: a clean run reads no_summary, and its exit
			// status decides it where the line shows one. eslint's summary counts
			// warnings beside errors ("3 problems (0 errors, 3 warnings)", exit
			// 0), so only a count of errors is a failure. govulncheck lists a
			// vulnerability the code never calls as it lists one it does ("-show
			// verbose", exit 0), so its count of those that affect the code is the
			// failure and a listed one signs the row alone. The lines are from
			// memory, not recorded.
			{program: "ruff", kind: "lint", pass: compile(`^All checks passed!$`), fail: compile(`^Found [1-9]\d* errors?\.$`),
				sig: compile(`^All checks passed!$`, `^Found [1-9]\d* errors?\.$`)},
			{program: "golangci-lint", kind: "lint", pass: compile(`^0 issues\.$`), fail: compile(`^[1-9]\d* issues:$`),
				sig: compile(`^0 issues\.$`, `^[1-9]\d* issues:$`)},
			{program: "eslint", kind: "lint", fail: compile(`^\x{2716} [1-9]\d* problems? \([1-9]\d* errors?,`),
				sig: compile(`^\x{2716} [1-9]\d* problems? \([1-9]\d* errors?,`)},
			{program: "mypy", kind: "typecheck", pass: compile(`^Success: no issues found in [1-9]\d* source files?$`), fail: compile(`^Found [1-9]\d* errors? in [1-9]\d* files?`),
				sig: compile(`^Success: no issues found in [1-9]\d* source files?$`, `^Found [1-9]\d* errors? in [1-9]\d* files?`)},
			{program: "govulncheck", kind: "scan", pass: compile(`^No vulnerabilities found\.$`), fail: compile(`^Your code is affected by [1-9]\d* vulnerabilit`),
				sig: compile(`^No vulnerabilities found\.$`, `^Vulnerability #\d+:`, `^Your code is affected by [1-9]\d* vulnerabilit`)},
		}
	})
	return rowsOnce.v
}

// rowsOnce holds what tables returns.
var rowsOnce struct {
	sync.Once
	v []table
}

func compile(sources ...string) []*regexp.Regexp {
	patterns := make([]*regexp.Regexp, 0, len(sources))
	for _, source := range sources {
		patterns = append(patterns, regexp.MustCompile(source))
	}
	return patterns
}

// findProgram is the row whose word is program, or whose alias is (mvnw for
// the mvn row). The empty word is no row's, so a row with no alias is not
// found by it.
func findProgram(program string) *table {
	rows := tables()
	for i := range rows {
		if rows[i].program == program || program != "" && rows[i].alias == program {
			return &rows[i]
		}
	}
	return nil
}

// rowKind is the runner kind whose output row reads: its kind, or "test" for a
// row that names none.
func rowKind(row *table) string {
	if row.kind == "" {
		return "test"
	}
	return row.kind
}

// countsIn reports whether row's lines count in the output of a run of kind: a
// row of that kind, or a delegate's, whose failure marker is its own in any
// run it started (make's "***" after a lint step as after a test).
func (row *table) countsIn(kind string) bool {
	return row.delegate || rowKind(row) == kind
}

// checks reports whether row reads the output of a check run of kind (lint,
// typecheck or scan). A test run and a build are no check, and a program no
// row names, a nil row, reads none.
func (row *table) checks(kind string) bool {
	return row != nil && kind != "test" && kind != "build" && row.countsIn(kind)
}

// ReadsCheck reports whether Classify scans the output of a check run of kind
// by program: false for flake8 or semgrep, which no row names, for a runner of
// another kind, and for a test run or a build, so a caller need not decode an
// output nothing reads.
func ReadsCheck(kind, program string) bool {
	return findProgram(program).checks(kind)
}

func matches(patterns []*regexp.Regexp, line []byte) bool {
	for _, pattern := range patterns {
		if pattern.Match(line) {
			return true
		}
	}
	return false
}

// ProgramFor is the program word Classify's tables are keyed by for a run
// whose line launched runner: the table's own word, found among the words of
// the runner's row -- "pytest" for "python3 -m pytest", "go" for "go test",
// "jest" for "npx jest" -- else program, the line's first word, which is what
// the tables were keyed by before the line's runner was recorded. runner is
// the shape's runner_name (a row of the binary's runner lists, never a word of
// the command), so the word returned is a table's and not the line's: the
// row's own word where the runner's word is its alias ("mvn" for "mvnw
// test"), so the record, a declared gate and the table name the runner by one
// word. A runner's first two words come before any one of them, since `bun run`
// is a row and so is bun. A runner no table names, `bazel test`, returns
// program as it was, and Classify answers unattributable for it as before.
func ProgramFor(program, runner string) string {
	if i := strings.IndexByte(runner, ' '); i >= 0 {
		pair := runner
		if j := strings.IndexByte(runner[i+1:], ' '); j >= 0 {
			pair = runner[:i+1+j]
		}
		if row := findProgram(pair); row != nil {
			return row.program
		}
	}
	// The words are walked in place: strings.Fields would allocate a slice for
	// every run that names a runner.
	for rest := runner; rest != ""; {
		w := rest
		if i := strings.IndexByte(rest, ' '); i >= 0 {
			w, rest = rest[:i], rest[i+1:]
		} else {
			rest = ""
		}
		if w == "" {
			continue
		}
		if row := findProgram(w); row != nil {
			return row.program
		}
	}
	return program
}

// Delegated reports whether program is a delegate row: a runner that runs
// other runners (make, npm, yarn, pnpm, bun run, tox, nox), whose output holds
// any step's lines.
// A pass line in it is one step's, not the run's, so a reader that takes an
// outcome from the output takes only a failure from a delegated run.
func Delegated(program string) bool {
	row := findProgram(program)
	return row != nil && row.delegate
}

// PerUnit reports whether program prints one result for each package or
// target it ran and none for the run (go test ./... a line for each package,
// cargo test a block for each target): a window that holds only the last lines
// of its output, a `tail`, holds the last units' results. A no-test line in
// that window is one unit's, and the units above it that ran are cut off, so
// it cannot say the run ran nothing. The mark is the row's own (table.perUnit),
// written on the row it describes, so a row added decides it where the row is
// written and no second list of program words is kept beside the rows. It is
// in the table's digest: it decides what a tail's empty run means, so a change
// of it takes a new RulesVersion as every table change does.
func PerUnit(program string) bool {
	row := findProgram(program)
	return row != nil && row.perUnit
}

// WholeRun reports whether program's row reads a pass only beside the
// runner's own word on the whole run: its end line (table.ends) or its total
// (table.total). A pass of such a per-unit runner is the run's even where a
// `tail` cut the units above it; go test and cargo test print no such word.
func WholeRun(program string) bool {
	row := findProgram(program)
	return row != nil && (len(row.ends) > 0 || len(row.total) > 0)
}

// NoTestExit is the exit status program's runner gives on its own for a run
// in which it ran no test (pytest's 5): 0 for a row that has none and for a
// program no row names. A run whose output says no test ran and whose exit is
// another failure, a usage error or a crash, failed for that reason, and a
// reader that takes the run's outcome reads the failure and not the empty run.
// It is the row's own mark (table.noTestExit) and is in the table's digest, so
// a change of it takes a new RulesVersion as every table change does.
func NoTestExit(program string) int {
	row := findProgram(program)
	if row == nil {
		return 0
	}
	return row.noTestExit
}

// Runner reports whether program is a test runner row's word, a parser a
// wrapper's output can be read by: not a delegate's, not a check runner's
// (table.kind), not Wrapper, not "".
func Runner(program string) bool {
	row := findProgram(program)
	return row != nil && !row.delegate && row.kind == ""
}

// FailLineDecides reports whether a bare fail line is all the table has to
// say a run failed: true only for a program whose row has no summary form of
// its own. A reader that steers on a failure rests on summary_fail where the
// table has one, since a fail line is a substring a pipe may have kept without
// the run's verdict (`--- FAIL` out of a test a retry then passed). Every row
// now has a summary form, so this is false for each of them and for a program
// no table names.
func FailLineDecides(program string) bool {
	row := findProgram(program)
	return row != nil && !row.delegate && len(row.fail) == 0
}

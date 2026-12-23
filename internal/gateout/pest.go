package gateout

// Pest's row reads php artisan test too (its alias is artisan): Laravel runs
// PHPUnit or Pest and prints the run through Collision, the printer Pest uses,
// so one summary serves both. The recorded runs are under testdata/pest
// (pest_test.go names the versions). The summary has two forms.
//
// The recap, "  Tests:    1 failed, 1 passed (2 assertions)", is written with
// colour codes even into a pipe by Pest 4 and artisan and without them by Pest 3,
// so a colour code may stand between any two of its words (pestInk). Each outcome
// has a count, in Collision's order, and a test is counted under one word only: a
// test that raised a deprecation, a warning or a notice is not in passed.
//
// The JSON line is laravel/pao's, which prints it in place of the recap where an
// agent runs the tests and the application has the package. Its keys come in one
// order (TestResultParsable.php, laravel/pao 1.1.7). Its passed count holds the
// incomplete and the risky tests, and its result says passed for a run of those
// alone, so the tests that checked nothing are counted and taken from the tests
// that ran (tallied), and passed is not read.
const (
	pestInk  = `(?:\x1b\[[\d;]*m)*`
	pestHead = `^  ` + pestInk + `Tests:` + pestInk + `    ` + pestInk
	pestNext = pestInk + `,` + pestInk + ` ` + pestInk
	// pestTail is the assertions, and what a plugin adds after them.
	pestTail = `(?:, [^()]+)?\)` + pestInk + `$`

	pestUnchecked = `\d+ (?:incomplete|todos?|skipped|pending)`
	pestRisky     = `\d+ (?:risky|incomplete|todos?|skipped|pending)`
	pestOutcome   = `\d+ (?:deprecated|failed|warnings?|risky|incomplete|notices?|todos?|skipped|passed|pending)`
	pestNotFailed = `\d+ (?:deprecated|warnings?|risky|incomplete|notices?|todos?|skipped|pending)`

	// pestFailed is the recap from its start to a failed count, and is not
	// anchored at the end: a failure is one wherever the line was cut.
	pestFailed = pestHead + `(?:` + pestOutcome + pestNext + `)*[1-9]\d* failed`
	// pestPassed counts the tests that passed, so nothing is taken from its count.
	pestPassed = pestHead + `(?:` + pestNotFailed + pestNext + `)*(\d+) passed(?:` + pestNext + `\d+ pending)?` + pestInk + ` \(\d+ assertions` + pestTail
	// pestNone is a recap in which no test checked anything. A risky test made no
	// assertion or did something else amiss, so it is one of them only where the
	// run made none.
	pestNone      = pestHead + `(?:` + pestUnchecked + pestNext + `)*` + pestUnchecked + pestInk + ` \(\d+ assertions` + pestTail
	pestNoneRisky = pestHead + `(?:` + pestRisky + pestNext + `)*` + pestRisky + pestInk + ` \(0 assertions` + pestTail
	pestRecap     = pestHead + `(?:` + pestOutcome + pestNext + `)*` + pestOutcome + pestInk + ` \(\d+ assertions` + pestTail
	pestNoTests   = `^  ` + pestInk + ` INFO ` + pestInk + ` No tests found\.$`

	paoTool = `^\{"tool":"(?:phpunit|pest|paratest)","result":`
	// paoNone is a run that found no test, whatever its result: failed is a filter
	// that matched none. Text the run printed may follow in raw.
	paoNone = paoTool + `"(?:passed|failed)","tests":0,.*"raw":\["No tests found\."[],]`
	// paoCounts counts the skipped and the incomplete tests of a run that made an
	// assertion, and paoUnasserted the risky ones too, of a run that made none.
	paoCounts     = paoTool + `"passed","tests":(\d+),"passed":\d+,"assertions":[1-9]\d*,"duration_ms":\d+` + paoUnchecked + `(?:,.*)?\}$`
	paoUnasserted = paoTool + `"passed","tests":(\d+),"passed":\d+,"assertions":0,"duration_ms":\d+` + paoUnchecked + `(?:,.*?"risky":(\d+))?(?:,.*)?\}$`
	paoUnchecked  = `(?:,"skipped":(\d+))?(?:,"incomplete":(\d+))?`
)

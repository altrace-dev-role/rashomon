package gateout

// swift test runs two libraries, XCTest and, from Swift 6, swift-testing after
// it. Each prints a result of its own and nothing is printed for both, so the row
// is per-unit (table.perUnit). XCTest's lines are recorded from its own printer
// (testdata/swift, swift_test.go). swift-testing's line and SwiftPM's line for a
// crash are read from their source at Swift 6.2, not recorded.
//
// Every XCTest suite prints "Test Suite 'X' passed at" and then its count, and
// the run's own suite, "All tests" or with a filter "Selected tests", does it
// last. A run that crashed printed the counts of the suites before it, so only the
// run's own suite is its total (table.total), while a failure in any suite is a
// failure. Apple's printer ends the heading with a full stop (from memory).
//
// swift-testing's line counts a disabled test among the tests that ran and does
// not say how many there were, so it is never a pass. It says tests ran, which
// stands against the empty total XCTest prints in a package with no XCTest.
const (
	swiftWhen     = ` at \S+ \S+$`
	swiftTotal    = `^Test Suite '(?:All|Selected) tests' passed` + swiftWhen
	swiftSuite    = `^Test Suite '.+' (?:started|passed|failed)` + swiftWhen
	swiftTook     = ` \(\d+ unexpected\) in [\d.]+ \([\d.]+\) seconds$`
	swiftCount    = `^\t Executed (\d+) tests?, with (?:(\d+) tests? skipped and )?0 failures` + swiftTook
	swiftExecuted = `^\t Executed \d+ tests?, with (?:\d+ tests? skipped and )?\d+ failures?` + swiftTook
	swiftFailed   = `^\t Executed \d+ tests?, with (?:\d+ tests? skipped and )?[1-9]\d* failures?`

	swiftSuites     = ` tests?(?: in \d+ suites?)? `
	swiftRun        = `^\S+ +Test run with \d+` + swiftSuites + `(?:passed|failed) after `
	swiftRunFailed  = `^\S+ +Test run with \d+` + swiftSuites + `failed after `
	swiftRunTested  = `^\S+ +Test run with [1-9]\d*` + swiftSuites + `passed after `
	swiftRunCrashed = `^error: .*Exited with unexpected signal code \d+`
)

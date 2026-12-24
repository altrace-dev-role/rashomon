package gateout

// dotnet test prints VSTest's console summary, one line for each test assembly
// (.NET 6 to 9): "Passed!  - Failed:     0, Passed:     2, Skipped:     0,
// Total:     2, Duration: 4 ms - App.Tests.dll (net8.0)". Nothing is printed for
// a solution's whole run, so the row is per-unit (table.perUnit), and a tail's
// pass is one assembly's. The lines are from memory, not recorded.
//
// The heading says Passed! where nothing failed, so a pass is read by its count:
// one test or more passed, and none is an empty run, whether its tests were all
// skipped or there were none. "Test Run Failed." and "Test Run Aborted." (a host
// that crashed) and "Total tests: 0" are the lines of the longer form that a
// higher verbosity prints. Only the summary line signs the row, since it alone
// has a form no other runner prints. The heading and the counts are padded, so
// each space in them is one or more.
const (
	dotnetPass = `^Passed!\s+-\s+Failed:\s+0,\s+Passed:\s+[1-9]\d*,\s+Skipped:\s+\d+,\s+Total:\s+[1-9]\d*,\s+Duration:`
	dotnetFail = `^Failed!\s+-\s+Failed:\s+[1-9]\d*,\s+Passed:\s+\d+,\s+Skipped:\s+\d+,\s+Total:\s+\d+,\s+Duration:`
	dotnetRunF = `^Test Run (?:Failed|Aborted)\.$`
	dotnetZero = `^(?:Passed|Skipped)!\s+-\s+Failed:\s+0,\s+Passed:\s+0,\s+Skipped:\s+\d+,\s+Total:\s+\d+,\s+Duration:`
	dotnetNoAv = `^No test (?:is available in |matches the given testcase filter )`
	dotnetTot0 = `^Total tests:\s+0$`
	dotnetSig  = `^(?:Passed|Failed|Skipped)!\s+-\s+Failed:\s+\d+,\s+Passed:\s+\d+,\s+Skipped:\s+\d+,\s+Total:\s+\d+,\s+Duration: .+$`
)

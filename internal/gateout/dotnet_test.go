package gateout

import "testing"

// The row for dotnet test, whose summary is VSTest's console line, one for each
// test assembly. The lines are from memory, not recorded: no file under testdata
// holds a real run of it.
const (
	dotnetPassed  = "Passed!  - Failed:     0, Passed:     2, Skipped:     0, Total:     2, Duration: 4 ms - App.Tests.dll (net8.0)\n"
	dotnetPartly  = "Passed!  - Failed:     0, Passed:     1, Skipped:     1, Total:     2, Duration: 4 ms - App.Tests.dll (net8.0)\n"
	dotnetFailed  = "Failed!  - Failed:     1, Passed:     1, Skipped:     0, Total:     2, Duration: 31 ms - Api.Tests.dll (net8.0)\n"
	dotnetSkipped = "Passed!  - Failed:     0, Passed:     0, Skipped:     2, Total:     2, Duration: 1 ms - Old.Tests.dll (net8.0)\n"
	dotnetNone    = "Passed!  - Failed:     0, Passed:     0, Skipped:     0, Total:     0, Duration: 1 ms - Old.Tests.dll (net8.0)\n"
	dotnetNoTest  = "No test is available in /w/Old.Tests/bin/Debug/net8.0/Old.Tests.dll. Make sure that test discoverer & executors are registered.\n"
)

func wantDotnet(t *testing.T, name, output, kind string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		want(t, Classify("test", "dotnet", []byte(output)), kind, "dotnet", nil)
	})
}

// TestPG2_DotnetSummaryPass: a summary line with a test that passed is a pass,
// beside skipped ones too, and a line that only starts like one is none. Break:
// drop the pass pattern, or unanchor it.
func TestPG2_DotnetSummaryPass(t *testing.T) {
	wantDotnet(t, "pass", "  Determining projects to restore...\n"+dotnetPassed, "summary_pass")
	wantDotnet(t, "pass with skips", dotnetPartly, "summary_pass")
	wantDotnet(t, "inside another line", "log: "+dotnetPassed, "no_summary")
	wantDotnet(t, "cut before its duration", "Passed!  - Failed:     0, Passed:     2, Skipped:     0\n", "no_summary")
	wantDotnet(t, "a build that failed", "Build FAILED.\n    1 Error(s)\n", "no_summary")
}

// TestPG2_DotnetAllSkippedIsEmptyRun: the heading says Passed! for a run in
// which no test ran, so the count decides. Break: read a count of 0
// as a pass, or drop an empty pattern.
func TestPG2_DotnetAllSkippedIsEmptyRun(t *testing.T) {
	wantDotnet(t, "every test skipped", dotnetSkipped, "empty_run")
	wantDotnet(t, "Skipped! heading", "Skipped!  - Failed:     0, Passed:     0, Skipped:     2, Total:     2, Duration: 1 ms - Old.Tests.dll (net8.0)\n", "empty_run")
	wantDotnet(t, "no test", dotnetNone, "empty_run")
	wantDotnet(t, "no test available", dotnetNoTest, "empty_run")
	wantDotnet(t, "a total of none", "Total tests: 0\n", "empty_run")
	wantDotnet(t, "a total of some", "Total tests: 10\n", "no_summary")
}

// TestPG2_DotnetSummaryFail: the summary line of an assembly with a failed test
// is a failure, and so is the line of the longer form for a run that failed or
// was aborted, each on its own. Break: drop either fail pattern.
func TestPG2_DotnetSummaryFail(t *testing.T) {
	wantDotnet(t, "summary line", dotnetFailed, "summary_fail")
	wantDotnet(t, "Test Run Failed.", "Test Run Failed.\nTotal tests: 2\n     Passed: 1\n     Failed: 1\n", "summary_fail")
	wantDotnet(t, "Test Run Aborted.", "Test Run Aborted.\n", "summary_fail")
	wantDotnet(t, "aborted with no test counted", "Test Run Aborted.\nTotal tests: 0\n", "summary_fail")
	wantDotnet(t, "the words in another line", "Test Run Failed. See the log\n", "no_summary")
}

// TestPG2_DotnetIsPerUnit: a solution prints a line for each assembly, so one
// failure outranks the passes around it and one pass the empty ones, in either
// order, and no line is the run's own. Break: drop the per-unit mark.
func TestPG2_DotnetIsPerUnit(t *testing.T) {
	wantDotnet(t, "fail then pass", dotnetFailed+dotnetPassed, "summary_fail")
	wantDotnet(t, "pass then fail", dotnetPassed+dotnetFailed, "summary_fail")
	wantDotnet(t, "empty then pass", dotnetSkipped+dotnetNoTest+dotnetPassed, "summary_pass")
	wantDotnet(t, "pass then empty", dotnetPassed+dotnetNone, "summary_pass")
	if !PerUnit("dotnet") {
		t.Error(`PerUnit("dotnet") = false, want true: it prints one result for each assembly`)
	}
	if WholeRun("dotnet") {
		t.Error(`WholeRun("dotnet") = true, want false: no line of it speaks for the whole run`)
	}
}

// TestPG2_DotnetDelegatedAndWrapped: a delegate's and a wrapper's output is read
// by the row where the summary line signs it, and the lines another program may
// print sign nothing alone. Break: drop the signature.
func TestPG2_DotnetDelegatedAndWrapped(t *testing.T) {
	for _, program := range []string{"make", "npm", Wrapper} {
		for _, tc := range []struct{ name, output, kind, parser string }{
			{"pass", dotnetPassed, "summary_pass", "dotnet"},
			{"fail", dotnetPassed + dotnetFailed, "summary_fail", "dotnet"},
			{"empty", dotnetSkipped, "empty_run", "dotnet"},
			{"unsigned fail line", "Test Run Failed.\n", "no_summary", program},
			{"unsigned empty line", "Total tests: 0\n", "no_summary", program},
		} {
			t.Run(program+"/"+tc.name, func(t *testing.T) {
				want(t, Classify("test", program, []byte(tc.output)), tc.kind, tc.parser, nil)
			})
		}
	}
}

// TestPG2_DotnetIsNamedByItsRow: the row is a test runner's, found by the
// runner's words. Break: rename the row, or make it a delegate.
func TestPG2_DotnetIsNamedByItsRow(t *testing.T) {
	if !Runner("dotnet") {
		t.Error(`Runner("dotnet") = false, want true`)
	}
	if Delegated("dotnet") {
		t.Error(`Delegated("dotnet") = true, want false`)
	}
	for _, program := range []string{"dotnet", ""} {
		if got := ProgramFor(program, "dotnet test"); got != "dotnet" {
			t.Errorf(`ProgramFor(%q, "dotnet test") = %q, want "dotnet"`, program, got)
		}
	}
}

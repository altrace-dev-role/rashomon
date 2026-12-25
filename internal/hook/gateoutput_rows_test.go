package hook

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The runner rows' own tests through the hook: a run of a runner whose output a
// tail keeps the last lines of, read by the row its output signs. Each test here
// is the end-to-end of one row of gateout's tables, and the fixtures it names are
// that row's recorded runs (gateout's testdata). It stands in a file of its own
// beside gateoutput_test.go, which is near Law 10's file limit.

// TestMO1_CtestIsReadThroughATail: ctest prints one summary for the run, so a
// run of `ctest 2>&1 | tail` is read from the lines the tail keeps as a bare
// `ctest` is (the lines are CMake 4.4.3's, as recorded under gateout's
// testdata/ctest). A pass is green from the output, a failure is red whether the
// tail kept the count line or only the failed block and the error line after it,
// and a run of no test, a run whose every test was skipped (the count line
// counts them and the block after it names them) and a run whose every test was
// disabled verified nothing and are absent. Break: drop the ctest row or its skip
// list, count a disabled test as a skipped one, or drop the failed block's
// heading or the error line from the fail lines.
func TestMO1_CtestIsReadThroughATail(t *testing.T) {
	const (
		project  = "Test project ~/b\n    Start 1: s1\n1/2 Test #1: s1 ...............................***Skipped   0.00 sec\n"
		passed   = "Test project ~/b\n    Start 1: ok1\n1/1 Test #1: ok1 ..............................   Passed    0.00 sec\n\n100% tests passed out of 1\n\nTotal Test time (real) =   0.00 sec\n"
		skipped  = project + "\n100% tests passed out of 2\n\nTotal Test time (real) =   0.00 sec\n\nThe following tests did not run:\n\t  1 - s1 (Skipped)\n\t  2 - s2 (Skipped)\n"
		both     = project + "\n100% tests passed out of 2\n\nTotal Test time (real) =   0.00 sec\n\nThe following tests did not run:\n\t  2 - s1 (Skipped)\n"
		failed   = "\n50% tests passed, 1 tests failed out of 2\n\nTotal Test time (real) =   0.00 sec\n\nThe following tests FAILED:\n\t  2 - bad (Failed)\nErrors while running CTest\n"
		cut      = "\nTotal Test time (real) =   0.00 sec\n\nThe following tests FAILED:\n\t  2 - bad (Failed)\nErrors while running CTest\n"
		none     = "Test project ~/b\nNo tests were found!!!\n"
		disabled = "Test project ~/b\n    Start 1: d1\n1/2 Test #1: d1 ...............................***Not Run (Disabled)   0.00 sec\nNo tests were found!!!\n"
		// unchecked is a word go1gFrom never returns: the case says nothing of
		// where the outcome came from.
		unchecked = "?"
	)
	for _, tc := range []struct {
		name, out, kind string
		state           verify.State
		reason          verify.Reason
		from            string
	}{
		{"passed", passed, "summary_pass", verify.Green, verify.OK, verify.OutcomeFromOutput},
		{"one passed beside one skipped", both, "summary_pass", verify.Green, verify.OK, verify.OutcomeFromOutput},
		{"failed", failed, "summary_fail", verify.Red, verify.FailedOutput, verify.OutcomeFromOutput},
		{"failed, the count line cut off", cut, "summary_fail", verify.Red, verify.FailedOutput, verify.OutcomeFromOutput},
		{"no test", none, "empty_run", verify.Absent, verify.EmptyRun, unchecked},
		{"every test skipped", skipped, "empty_run", verify.Absent, verify.EmptyRun, unchecked},
		{"every test disabled", disabled, "empty_run", verify.Absent, verify.EmptyRun, unchecked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantGateOutput(t, go1Post(t, "PostToolUse", "ctest", streams(tc.out, "")), tc.kind, "ctest", "")
			g, x := go1gGate(t, "ctest 2>&1 | tail -15", tc.out)
			wantGateOutput(t, x, tc.kind, "ctest", "")
			if g.State != tc.state || g.Reason != tc.reason {
				t.Errorf("through a tail: gate %s %s, want %s %s", g.State, g.Reason, tc.state, tc.reason)
			}
			if from := go1gFrom(g); tc.from != unchecked && from != tc.from {
				t.Errorf("through a tail: outcome from %q, want %q", from, tc.from)
			}
		})
	}
}

// TestPG2_DotnetIsReadThroughAPipe: dotnet test prints a summary line for each
// test assembly and none for the run. A tee keeps every line, so its run is read
// whole: green, red, or absent where no test ran. A tail keeps the last
// assemblies' lines, so a failure in them is the run's and a pass or an empty
// line is one assembly's, and the run stays masked. The lines are from memory,
// not recorded. Break: drop the dotnet row, or its per-unit mark.
func TestPG2_DotnetIsReadThroughAPipe(t *testing.T) {
	const (
		passed  = "Passed!  - Failed:     0, Passed:     2, Skipped:     0, Total:     2, Duration: 4 ms - App.Tests.dll (net8.0)\n"
		failed  = "Failed!  - Failed:     1, Passed:     1, Skipped:     0, Total:     2, Duration: 31 ms - Api.Tests.dll (net8.0)\n"
		skipped = "Passed!  - Failed:     0, Passed:     0, Skipped:     2, Total:     2, Duration: 1 ms - Old.Tests.dll (net8.0)\n"
	)
	for _, tc := range []struct {
		name, cmd, out, kind string
		state                verify.State
		reason               verify.Reason
	}{
		{"tee, passed", "dotnet test | tee out.log", passed, "summary_pass", verify.Green, verify.OK},
		{"tee, failed", "dotnet test | tee out.log", failed + passed, "summary_fail", verify.Red, verify.FailedOutput},
		{"tee, every test skipped", "dotnet test | tee out.log", skipped, "empty_run", verify.Absent, verify.EmptyRun},
		{"tail, failed", "dotnet test | tail -5", failed + passed, "summary_fail", verify.Red, verify.FailedOutput},
		{"tail, passed", "dotnet test | tail -5", passed, "summary_pass", verify.MaskedInconclusive, verify.MaskedWithSuccessLine},
		{"tail, every test skipped", "dotnet test | tail -5", skipped, "empty_run", verify.MaskedInconclusive, verify.MaskedNoSuccessLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, x := go1gGate(t, tc.cmd, tc.out)
			wantGateOutput(t, x, tc.kind, "dotnet", "")
			if g.State != tc.state || g.Reason != tc.reason {
				t.Errorf("gate %s %s, want %s %s", g.State, g.Reason, tc.state, tc.reason)
			}
		})
	}
}

// TestPG2_MixIsReadThroughAPipe: mix test prints ExUnit's count line for each
// app of an umbrella project and none for the run. A tee keeps every line, so
// its run is read whole: green, red, or absent where every test was excluded. A
// tail keeps the last apps' lines, so a failure in them is the run's and a pass
// or an empty line is one app's, and the run stays masked. Behind a stage that
// drops lines (head, grep) no summary decides, a failing one included: the run
// stays masked. The lines are from memory, not recorded. Break: drop the mix
// row, or its per-unit mark.
func TestPG2_MixIsReadThroughAPipe(t *testing.T) {
	const (
		timed    = "Finished in 0.04 seconds (0.00s async, 0.04s sync)\n"
		passed   = timed + "1 doctest, 5 tests, 0 failures\n"
		failed   = timed + "5 tests, 2 failures\n"
		excluded = timed + "5 tests, 0 failures, 5 excluded\n"
	)
	for _, tc := range []struct {
		name, cmd, out, kind string
		state                verify.State
		reason               verify.Reason
	}{
		{"tee, passed", "mix test | tee out.log", passed, "summary_pass", verify.Green, verify.OK},
		{"tee, failed", "mix test | tee out.log", failed + passed, "summary_fail", verify.Red, verify.FailedOutput},
		{"tee, every test excluded", "mix test | tee out.log", excluded, "empty_run", verify.Absent, verify.EmptyRun},
		{"tail, failed", "mix test | tail -5", failed + passed, "summary_fail", verify.Red, verify.FailedOutput},
		{"tail, passed", "mix test | tail -5", passed, "summary_pass", verify.MaskedInconclusive, verify.MaskedWithSuccessLine},
		{"tail, every test excluded", "mix test | tail -5", excluded, "empty_run", verify.MaskedInconclusive, verify.MaskedNoSuccessLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, x := go1gGate(t, tc.cmd, tc.out)
			wantGateOutput(t, x, tc.kind, "mix", "")
			if g.State != tc.state || g.Reason != tc.reason {
				t.Errorf("gate %s %s, want %s %s", g.State, g.Reason, tc.state, tc.reason)
			}
		})
	}
	// The owner's ruling (Wave VIII): a stage that drops lines keeps the run
	// masked for a failure as for a pass.
	for _, cmd := range []string{"mix test | head -5", "mix test | grep failures"} {
		for _, out := range []string{passed, failed} {
			if g, _ := go1gGate(t, cmd, out); g.State != verify.MaskedInconclusive {
				t.Errorf("%s: gate %s %s, want it masked", cmd, g.State, g.Reason)
			}
		}
	}
}

// TestPHP1_PestAndSwiftAreReadThroughATail: the runs Pest, php artisan test and
// swift test print, piped into a tail that hides the exit, are read from the
// summary the tail keeps. The output of each is its recorded file under gateout's
// testdata. A run in which no test checked anything is absent, whatever word its
// own summary gives it: Laravel's line of JSON says "passed" for a run whose one
// test is incomplete. swift test prints a total for each of its two libraries and
// none for the run, so an empty total a tail kept decides nothing. Break: drop a
// row from the runner list or from the tables, or the alias artisan, or the mark
// that says swift prints a result for each part.
func TestPHP1_PestAndSwiftAreReadThroughATail(t *testing.T) {
	for _, tc := range []struct {
		cmd, file, kind, parser string
		state                   verify.State
		reason                  verify.Reason
	}{
		{"php artisan test", "pest/artisan-pass", "summary_pass", "pest", verify.Green, verify.OK},
		{"php artisan test", "pest/artisan-fail", "summary_fail", "pest", verify.Red, verify.FailedOutput},
		{"php artisan test", "pest/artisan-none", "empty_run", "pest", verify.Absent, verify.EmptyRun},
		{"php artisan test", "pest/artisan-agent-pass", "summary_pass", "pest", verify.Green, verify.OK},
		{"php artisan test", "pest/artisan-agent-fail", "summary_fail", "pest", verify.Red, verify.FailedOutput},
		{"php artisan test", "pest/artisan-agent-inc", "empty_run", "pest", verify.Absent, verify.EmptyRun},
		{"vendor/bin/pest", "pest/pest3-pass", "summary_pass", "pest", verify.Green, verify.OK},
		{"./vendor/bin/pest", "pest/pest4-fail", "summary_fail", "pest", verify.Red, verify.FailedOutput},
		{"pest", "pest/pest4-skip", "empty_run", "pest", verify.Absent, verify.EmptyRun},
		{"swift test", "swift/pass", "summary_pass", "swift", verify.Green, verify.OK},
		{"swift test", "swift/fail", "summary_fail", "swift", verify.Red, verify.FailedOutput},
		{"swift test", "swift/none", "empty_run", "swift", verify.MaskedInconclusive, verify.MaskedNoSuccessLine},
	} {
		t.Run(tc.cmd+"/"+tc.file, func(t *testing.T) {
			out, err := os.ReadFile(filepath.Join("..", "gateout", "testdata", tc.file+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			g, x := go1gGate(t, tc.cmd+" 2>&1 | tail -40", string(out))
			wantGateOutput(t, x, tc.kind, tc.parser, "")
			if g.State != tc.state || g.Reason != tc.reason {
				t.Errorf("through a tail: gate %s %s, want %s %s", g.State, g.Reason, tc.state, tc.reason)
			}
		})
	}
}

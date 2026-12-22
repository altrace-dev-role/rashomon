package gateout

import "testing"

// The row for RSpec. A run that ran no example (no spec file, every example
// pending) reads empty_run, a run that failed reads summary_fail, and a run
// that ran examples reads summary_pass, each by the count line of the summary
// rspec prints for the run. Every file under testdata/rspec is a real run's
// stdout (stderr was empty), recorded with RSpec 3.13.0 in a project of two
// examples: none (no spec file, exit 0), two that pass (exit 0), two that are
// pending (exit 0), one that passes beside one that is pending (exit 0), one
// that passes beside one that fails (exit 1), the same with --failure-exit-code
// 0 (exit 0), and a spec file that raises while it loads (exit 1).

// TestMO1_RSpecIsReadByItsCountLine: each file reads as the same kind by its
// own row, through npm and as a wrapper's output. Break: drop a count pattern,
// the empty pattern, or the row's signature.
func TestMO1_RSpecIsReadByItsCountLine(t *testing.T) {
	for _, tc := range []struct{ file, kind string }{
		{"empty.txt", "empty_run"}, {"pass.txt", "summary_pass"},
		{"all-pending.txt", "empty_run"}, {"pass-and-pending.txt", "summary_pass"},
		{"fail.txt", "summary_fail"}, {"fail-exit-zero.txt", "summary_fail"},
		{"load-error.txt", "summary_fail"},
	} {
		data := recorded(t, "rspec", tc.file)
		for _, program := range []string{"rspec", "npm", Wrapper} {
			t.Run(program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", program, data), tc.kind, "rspec", nil)
			})
		}
	}
}

// TestMO1_ARSpecCountLineSaysWhatRan: a run is empty at zero examples or where
// every example is pending, a failure outranks that at any count of one or
// more, and an error outside the examples fails whatever the example count
// says. Break: read "0 examples" as a pass, let a pending count of one read as
// all, drop the errors from the fail line, or take "No examples found." as an
// empty line (the run with a load error prints it too, and a pipe may cut the
// count line off, so the line alone says nothing).
func TestMO1_ARSpecCountLineSaysWhatRan(t *testing.T) {
	for _, tc := range []struct{ name, output, kind string }{
		{"two examples", "2 examples, 0 failures\n", "summary_pass"},
		{"one example", "1 example, 0 failures\n", "summary_pass"},
		{"ten examples, a zero inside the count", "10 examples, 0 failures\n", "summary_pass"},
		{"no example", "0 examples, 0 failures\n", "empty_run"},
		{"every example pending", "3 examples, 0 failures, 3 pending\n", "empty_run"},
		{"one example pending", "3 examples, 0 failures, 1 pending\n", "summary_pass"},
		{"more pending than examples", "2 examples, 0 failures, 3 pending\n", "no_summary"},
		{"one failure", "2 examples, 1 failure\n", "summary_fail"},
		{"ten failures, a zero inside the count", "20 examples, 10 failures\n", "summary_fail"},
		{"a failure beside a pending example", "5 examples, 2 failures, 1 pending\n", "summary_fail"},
		{"an error outside the examples", "0 examples, 0 failures, 1 error occurred outside of examples\n", "summary_fail"},
		{"errors outside the examples", "3 examples, 0 failures, 2 errors occurred outside of examples\n", "summary_fail"},
		{"pending and an error outside the examples", "3 examples, 0 failures, 1 pending, 1 error occurred outside of examples\n", "summary_fail"},
		{"a zero error count fails nothing", "2 examples, 0 failures, 0 errors occurred outside of examples\n", "no_summary"},
		{"a rerun line", "rspec ./spec/a_spec.rb:3 # x b\n", "fail_line"},
		{"a rerun line with a nested id", "rspec ./spec/a_spec.rb[1:2] # a b\n", "fail_line"},
		{"a rerun command with no example", "rspec ./spec/a_spec.rb # x b\n", "no_summary"},
		{"no examples found alone", "No examples found.\n", "no_summary"},
		{"a pass line outranks an empty one", "0 examples, 0 failures\n2 examples, 0 failures\n", "summary_pass"},
		{"a failure outranks an empty one", "0 examples, 0 failures\n1 example, 1 failure\n", "summary_fail"},
		{"a rerun line outranks a pass", "2 examples, 0 failures\nrspec ./spec/a_spec.rb:3 # x b\n", "fail_line"},
		{"indented", "  2 examples, 0 failures\n", "no_summary"},
		{"more after the count", "2 examples, 0 failures and more\n", "no_summary"},
		{"a count that is not a number", "many examples, 0 failures\n", "no_summary"},
		{"a count of ten digits", "1234567890 examples, 0 failures\n", "no_summary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", "rspec", []byte(tc.output)), tc.kind, "rspec", nil)
		})
	}
}

// TestMO1_ARSpecRowReadsAnotherOutputOnlyWhereItSigned: in a delegate's or a
// wrapper's output the RSpec row counts where its duration line or its count
// line is, the lines another runner does not print. Crystal's spec prints "0
// errors, 0 pending" after the failures and ExUnit "Finished in 0.03 seconds
// (0.00s async, 0.03s sync)", neither of them RSpec's. A rerun line is a fail
// line a tail may keep without the run's verdict, so it signs nothing. A
// duration over a minute is from memory, not recorded. Break: sign the row by a
// line another runner prints or by a rerun line, or give it no signature.
func TestMO1_ARSpecRowReadsAnotherOutputOnlyWhereItSigned(t *testing.T) {
	crystal := []byte("Finished in 1.2 milliseconds\n2 examples, 0 failures, 0 errors, 0 pending\n")
	exunit := []byte("Finished in 0.03 seconds (0.00s async, 0.03s sync)\n2 tests, 0 failures\n")
	for _, program := range []string{"npm", "make"} {
		want(t, Classify("test", program, crystal), "no_summary", program, nil)
		want(t, Classify("test", program, exunit), "no_summary", program, nil)
	}
	want(t, Classify("test", Wrapper, crystal), "no_summary", Wrapper, nil)
	want(t, Classify("test", Wrapper, exunit), "no_summary", Wrapper, nil)
	// The count line, as a pipe may keep it with no duration line beside it,
	// signs the row.
	for _, program := range []string{"npm", "make", Wrapper} {
		want(t, Classify("test", program, []byte("2 examples, 0 failures\n")), "summary_pass", "rspec", nil)
		want(t, Classify("test", program, []byte("0 examples, 0 failures\n")), "empty_run", "rspec", nil)
		want(t, Classify("test", program, []byte("2 examples, 1 failure\n")), "summary_fail", "rspec", nil)
	}
	// A rerun line alone signs nothing, so it is no run's line here.
	for _, program := range []string{"npm", "make", Wrapper} {
		want(t, Classify("test", program, []byte("rspec ./spec/a_spec.rb:3 # x b\n")), "no_summary", program, nil)
	}
	// The duration line alone signs the row and says nothing of the run.
	for _, duration := range []string{
		"Finished in 0.00218 seconds (files took 0.07349 seconds to load)\n",
		"Finished in 1 minute 2.5 seconds (files took 0.1 seconds to load)\n",
	} {
		want(t, Classify("test", "npm", []byte(duration)), "no_summary", "npm", nil)
		want(t, Classify("test", Wrapper, []byte(duration)), "no_summary", "rspec", nil)
	}
	// A pass line of another runner outranks RSpec's empty one, as in any output.
	want(t, Classify("test", "make", []byte("ok  \tpkg\t0.010s\n0 examples, 0 failures\n")), "summary_pass", "go", nil)
}

package gateout

import "testing"

// The check runners' rows (table.kind): a lint, typecheck or scan run read by
// the summary its runner prints. The lines are from memory, not recorded.

// checkLines is one output of each check row and how a run of the row's kind
// reads it.
var checkLines = []struct{ program, kind, output, want string }{
	{"ruff", "lint", "All checks passed!\n", "summary_pass"},
	{"ruff", "lint", "a.py:1:1: F401 unused\nFound 1 error.\n", "summary_fail"},
	{"ruff", "lint", "Found 12 errors.\n", "summary_fail"},
	{"golangci-lint", "lint", "0 issues.\n", "summary_pass"},
	{"golangci-lint", "lint", "1 issues:\n* unused: 1\n", "summary_fail"},
	{"mypy", "typecheck", "Success: no issues found in 1 source file\n", "summary_pass"},
	{"mypy", "typecheck", "Success: no issues found in 40 source files\n", "summary_pass"},
	{"mypy", "typecheck", "Found 1 error in 1 file (checked 4 source files)\n", "summary_fail"},
	{"govulncheck", "scan", "No vulnerabilities found.\n", "summary_pass"},
	{"govulncheck", "scan", "Vulnerability #1: GO-2026-0001\n\nYour code is affected by 1 vulnerability from 1 module.\n", "summary_fail"},
	{"govulncheck", "scan", "Your code is affected by 2 vulnerabilities from 1 module.\n", "summary_fail"},
	{"tsc", "typecheck", "src/a.ts(1,2): error TS2307: Cannot find module 'x'.\n", "summary_fail"},
	{"eslint", "lint", "\u2716 1 problem (1 error, 0 warnings)\n", "summary_fail"},
	{"cargo clippy", "lint", "error: could not compile `m` (lib) due to 1 previous error\n", "summary_fail"},
}

// TestPG2_ACheckRunIsReadByItsRow: a run of each check runner is read by its
// own row, and through make by the row its output signs. Break: drop a row, a
// pattern or a signature.
func TestPG2_ACheckRunIsReadByItsRow(t *testing.T) {
	for _, tc := range checkLines {
		t.Run(tc.program+"/"+tc.output, func(t *testing.T) {
			for _, program := range []string{tc.program, "make"} {
				want(t, Classify(tc.kind, program, []byte(tc.output)), tc.want, tc.program, nil)
			}
		})
	}
	want(t, Classify("typecheck", "tsc", []byte("Found 2 errors.\n")), "summary_fail", "tsc", nil)
	want(t, Classify("lint", "cargo clippy", []byte("error[E0308]: mismatched types\n")), "summary_fail", "cargo clippy", nil)
}

// TestPG2_ARunnerSilentOnAPassNeverPasses: tsc, eslint and cargo clippy print
// nothing that says a run was clean, so an output with no failure in it says
// nothing, and eslint's summary of warnings alone, which exits 0, is no
// failure. Break: give a silent row a pass line, or count eslint's warnings.
func TestPG2_ARunnerSilentOnAPassNeverPasses(t *testing.T) {
	for _, tc := range []struct{ program, kind, output string }{
		{"tsc", "typecheck", ""}, {"tsc", "typecheck", "\n"}, {"tsc", "typecheck", "Found 0 errors.\n"},
		{"eslint", "lint", ""}, {"eslint", "lint", "\n"},
		{"eslint", "lint", "\u2716 3 problems (0 errors, 3 warnings)\n"},
		{"cargo clippy", "lint", "    Finished `dev` profile [unoptimized + debuginfo] target(s) in 0.10s\n"},
		{"cargo clippy", "lint", "warning: unused variable: `x`\n"},
	} {
		want(t, Classify(tc.kind, tc.program, []byte(tc.output)), "no_summary", tc.program, nil)
	}
}

// TestPG2_AVulnerabilityTheCodeNeverCallsIsNoFailure: govulncheck -show verbose
// lists the vulnerabilities of packages the code imports and never calls, and
// exits 0. Such a listing alone says nothing, and beside the clean line of the
// code's own symbols the run passed. Break: read a listed vulnerability as a
// failure.
func TestPG2_AVulnerabilityTheCodeNeverCallsIsNoFailure(t *testing.T) {
	const listed = "=== Package Results ===\n\nVulnerability #1: GO-2026-0001\n    Found in: example.com/m@v1.0.0\n\n" +
		"Your code is affected by 0 vulnerabilities.\nThis scan also found 1 vulnerability in packages you import.\n"
	want(t, Classify("scan", "govulncheck", []byte(listed)), "no_summary", "govulncheck", nil)
	want(t, Classify("scan", "govulncheck", []byte("=== Symbol Results ===\n\nNo vulnerabilities found.\n\n"+listed)), "summary_pass", "govulncheck", nil)
}

// TestPG2_ACheckRowReadsNoOtherKind: a check row's lines count in a run of its
// own kind and in no other. A test script or make test that runs ruff first is
// no test's pass, a lint target that prints a test runner's lines is no lint's,
// and a check runner's word is no parser a wrapper's output is kept under.
// Break: let every row count in every run, or name a check row a Runner.
func TestPG2_ACheckRowReadsNoOtherKind(t *testing.T) {
	for _, tc := range checkLines {
		text := []byte(tc.output)
		for _, program := range []string{"make", "npm", Wrapper} {
			want(t, Classify("test", program, text), "no_summary", program, nil)
		}
		want(t, Classify("test", tc.program, text), "unattributable", "", nil)
		want(t, Classify("build", tc.program, text), "no_summary", tc.program, nil)
		for _, kind := range []string{"lint", "typecheck", "scan"} {
			if kind != tc.kind {
				want(t, Classify(kind, tc.program, text), "no_summary", tc.program, nil)
				want(t, Classify(kind, "make", text), "no_summary", "make", nil)
			}
		}
		if Runner(tc.program) {
			t.Errorf("Runner(%q) = true, want false for a check runner", tc.program)
		}
	}
	want(t, Classify("lint", "make", []byte("ok  \tpkg\t0.010s\n")), "no_summary", "make", nil)
	want(t, Classify("lint", "npm", []byte("Tests: 4 passed, 4 total\n")), "no_summary", "npm", nil)
}

// TestPG2_ADelegatesMarkerFailsACheckRun: make's and npm's own failure markers
// decide a lint target as they decide a test target, so a step that failed
// after ruff passed is not ruff's pass. Break: count a delegate's row in a test
// run alone.
func TestPG2_ADelegatesMarkerFailsACheckRun(t *testing.T) {
	want(t, Classify("lint", "make", []byte("All checks passed!\nmake: *** [lint] Error 1\n")), "summary_fail", "make", nil)
	want(t, Classify("typecheck", "npm", []byte("npm error code 2\n")), "summary_fail", "npm", nil)
}

// TestPG2_ReadsCheckNamesTheRunsClassifyScans: a check run is read where a row
// of its kind, or a delegate's, names its program.
func TestPG2_ReadsCheckNamesTheRunsClassifyScans(t *testing.T) {
	for _, tc := range []struct {
		kind, program string
		want          bool
	}{
		{"lint", "ruff", true}, {"typecheck", "tsc", true}, {"scan", "govulncheck", true}, {"lint", "make", true},
		{"typecheck", "ruff", false}, {"lint", "flake8", false}, {"scan", "semgrep", false}, {"lint", "go", false},
		{"test", "go", false}, {"test", "make", false}, {"build", "make", false}, {"lint", "", false},
	} {
		if got := ReadsCheck(tc.kind, tc.program); got != tc.want {
			t.Errorf("ReadsCheck(%q, %q) = %v, want %v", tc.kind, tc.program, got, tc.want)
		}
	}
}

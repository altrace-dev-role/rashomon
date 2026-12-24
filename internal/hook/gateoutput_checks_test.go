package hook

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The lint, typecheck and scan runs through the hook, each read by its own
// runner's row (gateout's table.kind).

// TestPG2_ACheckRunsOutputIsClassified: the post reads a check run's output as
// a run of its own kind, on either stream, and names the row's word as the
// parser. A runner no row names is not read at all, so an output past the cap is
// no unread there. A script that runs ruff is no gate run and keeps nothing.
// Break: classify a check run as a test, or read one no row names.
func TestPG2_ACheckRunsOutputIsClassified(t *testing.T) {
	over := strings.Repeat("a", gateout.MaxScanBytes) + "\n"
	for _, tc := range []struct{ cmd, stdout, stderr, kind, parser string }{
		{"ruff check .", "All checks passed!\n", "", "summary_pass", "ruff"},
		{"ruff check .", "Found 3 errors.\n", "", "summary_fail", "ruff"},
		{"golangci-lint run", "0 issues.\n", "", "summary_pass", "golangci-lint"},
		{"python3 -m mypy src", "Found 1 error in 1 file (checked 4 source files)\n", "", "summary_fail", "mypy"},
		{"npx tsc --noEmit", "a.ts(1,2): error TS2307: Cannot find module 'x'.\n", "", "summary_fail", "tsc"},
		{"npx tsc --noEmit", "", "", "no_summary", "tsc"},
		{"npx eslint .", "\u2716 2 problems (1 error, 1 warning)\n", "", "summary_fail", "eslint"},
		{"cargo clippy", "", "error: could not compile `m` (lib) due to 1 previous error\n", "summary_fail", "cargo clippy"},
		{"govulncheck ./...", "No vulnerabilities found.\n", "", "summary_pass", "govulncheck"},
		{"make lint", "ruff check .\nAll checks passed!\n", "", "summary_pass", "ruff"},
		{"make lint", "ruff check .\nAll checks passed!\n", "make: *** [lint] Error 1\n", "summary_fail", "make"},
		{"flake8 src", over, "", "no_summary", "flake8"},
	} {
		t.Run(tc.cmd+"/"+tc.kind, func(t *testing.T) {
			wantGateOutput(t, go1Post(t, "PostToolUse", tc.cmd, streams(tc.stdout, tc.stderr)), tc.kind, tc.parser, "")
		})
	}
	if x := go1Post(t, "PostToolUse", "bash scripts/test.sh", streams("All checks passed!\n", "")); x.GateOutput != nil {
		t.Errorf("gate_output %+v on a script that ran ruff, want nil", *x.GateOutput)
	}
}

// TestPG2_ACheckRunIsReadThroughATail: a lint run whose exit a tail hid is read
// from the summary the tail kept, green or red.
func TestPG2_ACheckRunIsReadThroughATail(t *testing.T) {
	for _, tc := range []struct {
		out   string
		state verify.State
	}{
		{"All checks passed!\n", verify.Green},
		{"a.py:1:1: F401 unused\nFound 1 error.\n", verify.Red},
	} {
		g, _ := go1gGate(t, "ruff check . 2>&1 | tail -5", tc.out)
		if g.State != tc.state || go1gFrom(g) != verify.OutcomeFromOutput {
			t.Errorf("%q: gate %s from %q, want %s from %s", tc.out, g.State, go1gFrom(g), tc.state, verify.OutcomeFromOutput)
		}
	}
}

// TestPG2_APrintedZeroKeepsACheckRunsRead: a printed 0 does not replace a
// failing summary a check runner printed, so the gate is red, and it does
// replace a read that states no outcome. A printed failure replaces any read.
// Break: let the printed status replace a check kind's read (keepsRead).
func TestPG2_APrintedZeroKeepsACheckRunsRead(t *testing.T) {
	const echo = `; echo "EXIT: $?"`
	for _, tc := range []struct {
		cmd, out, kind, parser string
		state                  verify.State
	}{
		{"ruff check ." + echo, "Found 3 errors.\nEXIT: 0\n", "summary_fail", "ruff", verify.Red},
		{"mypy src" + echo, "Found 1 error in 1 file (checked 4 source files)\nEXIT: 0\n", "summary_fail", "mypy", verify.Red},
		{"govulncheck ./..." + echo, "Your code is affected by 1 vulnerability from 1 module.\nEXIT: 0\n", "summary_fail", "govulncheck", verify.Red},
		{"ruff check ." + echo, "All checks passed!\nEXIT: 0\n", "summary_pass", "ruff", verify.Green},
		{"npx tsc --noEmit" + echo, "EXIT: 0\n", gateout.KindPrintedPass, gateout.ParserExitStatus, verify.Green},
		{"ruff check ." + echo, "All checks passed!\nEXIT: 1\n", gateout.KindPrintedFail, gateout.ParserExitStatus, verify.Red},
	} {
		t.Run(tc.cmd+"/"+tc.kind, func(t *testing.T) {
			g, x := go1gGate(t, tc.cmd, tc.out)
			wantGateOutput(t, x, tc.kind, tc.parser, "")
			if g.State != tc.state {
				t.Errorf("gate %s %s, want %s", g.State, g.Reason, tc.state)
			}
		})
	}
}

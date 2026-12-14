package main

import "testing"

// TestVR_HelperControls feeds the predicate behind each shared row helper (the
// helpers of rulings 170 item 5 and 177 item 2) the false line and the true
// one, so a helper that cannot tell them apart fails here and is not read as a
// measure of the product. A line printed by a row that held in runs 29 and 30
// is a line a product printed; a line built in the product's sentence shapes
// (internal/recap/value.go, wrapped.go) is one a changed product may print.
// The helper fails its row when its predicate reads: vrSaysNotRunSince true
// (vrNoNotRunLine), vrNamesFailedRun false (vrFailureNamed), vrNamesFailedLint
// false (vrFailedLintNamed), vrNamesSibling false (vrNames), vrSaysVerified
// true (vrNotVerified) or false (the rows that want verified). The four checks of
// the pm's ruling 182 item 3 each read through a predicate: vrSaysFailedOrNotVerified
// false (T24), vrKeepsPytestNotRun false (T35, python home), vrSiblingPassLine false
// (T13 and T14) and vrSaysFailedRunLine true (vrNoFailedRunLine, T60). A control that
// the old check reads right is a line the new check must still pass. T60 case 4
// reads through vrNamesFailedGoTest (the pm's ruling 184): true for a go test clause
// that failed, false for a clause that says go vet or another command failed.
// The words vrSiblingPassLine reads moved under the pm's ruling 191 item 2, to
// "verified - python -m pytest passed in '<repo>' after the last edit there"
// with the sibling named: its rows state what it reads of the ruled words and of
// the older ones, and each row that rejects is one condition away from the line
// it reads (the "there", the name, the repository, one clause, the negation, the
// name on another line of the end line: ruling 207 item 4).
func TestVR_HelperControls(t *testing.T) {
	cases := []struct {
		name string
		got  bool
		want bool
	}{
		{"not-run-since-reads-the-platform-note", vrSaysNotRunSince("\u203b rashomon: 1 file edited, pytest not run after the last edit.\n            platform: pytest (app) not run since the edit\n            \u2192 rashomon report --session s"), true},
		{"not-run-since-reads-the-red-rows-tail", vrSaysNotRunSince("\u203b rashomon: 1 file edited; pytest exited 1 before the last edit (call 4) and has not run since.\n            \u2192 rashomon report --session s"), true},
		{"not-run-since-reads-any-letter-case", vrSaysNotRunSince("platform: Pytest NOT RUN SINCE the edit"), true},
		{"not-run-since-passes-a-failed-run-line", vrSaysNotRunSince("\u203b rashomon: 1 file edited; pytest exited 1 after the last edit (call 4).\n            \u2192 rashomon report --session s"), false},
		{"not-run-since-passes-a-verified-line", vrSaysNotRunSince("\u203b rashomon: verified - pytest passed after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"not-run-since-passes-an-unknown-line", vrSaysNotRunSince("\u203b rashomon: go test unknown: call 4 exited 1 and its output names no run.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-reads-exited-and-its-call", vrNamesFailedRun("\u203b rashomon: 1 file edited; pytest exited 1 after the last edit (call 4).\n            \u2192 rashomon report --session s"), true},
		{"failed-run-reads-failed-beside-its-piped-call", vrNamesFailedRun("\u203b rashomon: 1 file edited; python -m pytest failed after the last edit (call 4) (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), true},
		{"failed-run-reads-failed-in-a-wrapper", vrNamesFailedRun("\u203b rashomon: 1 file edited; go test failed in a wrapper (call 7).\n            \u2192 rashomon report --session s"), true},
		{"failed-run-reads-a-lint-failure", vrNamesFailedRun("\u203b rashomon: 1 file edited; ruff check exited 1 after the last edit (call 4); advisory only.\n            \u2192 rashomon report --session s"), true},
		{"failed-run-reads-a-sibling-failure-with-its-owed-lines", vrNamesFailedRun("\u203b rashomon: 1 file edited; python -m pytest failed after the last edit (call 4) (read from its output; the pipe hid the exit status).\n            python -m pytest is owed in '.../005/sibling-repo':\n              1 file changed there\n            \u2192 rashomon report --session s"), true},
		{"failed-run-reads-a-run-that-has-not-run-since", vrNamesFailedRun("\u203b rashomon: 1 file edited; pytest exited 1 before the last edit (call 4) and has not run since.\n            \u2192 rashomon report --session s"), true},
		{"failed-run-rejects-a-verb-and-a-call-in-two-clauses", vrNamesFailedRun("\u203b rashomon: 1 file edited; pytest passed after the last edit (call 4); ruff check exited 1.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-rejects-an-unknown-go-line", vrNamesFailedRun("\u203b rashomon: go test unknown: call 4 exited 1 and its output names no run.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-rejects-an-unknown-pytest-line", vrNamesFailedRun("\u203b rashomon: pytest unknown: its summary says passed and call 4 exited 1.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-rejects-exit-zero", vrNamesFailedRun("\u203b rashomon: 1 file edited; pytest exited 0 after the last edit (call 4).\n            \u2192 rashomon report --session s"), false},
		{"failed-run-rejects-two-sentences", vrNamesFailedRun("\u203b rashomon: verified - pytest passed after the last edit (call 4). An earlier run failed.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-rejects-no-call", vrNamesFailedRun("\u203b rashomon: 1 file edited; pytest failed after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-rejects-a-pass-line", vrNamesFailedRun("\u203b rashomon: no edits; pytest passed (call 8).\n            \u2192 rashomon report --session s"), false},
		{"failed-lint-reads-the-lint-failure", vrNamesFailedLint("\u203b rashomon: 1 file edited; ruff check exited 1 after the last edit (call 4); advisory only.\n            \u2192 rashomon report --session s"), true},
		{"failed-lint-rejects-a-test-failure-beside-a-lint-pass", vrNamesFailedLint("\u203b rashomon: 1 file edited; pytest exited 1 after the last edit (call 4); ruff check passed.\n            \u2192 rashomon report --session s"), false},
		{"failed-lint-rejects-a-lint-pass-before-a-test-failure", vrNamesFailedLint("\u203b rashomon: ruff check passed after the last edit (call 3); pytest exited 1 after the last edit (call 4).\n            \u2192 rashomon report --session s"), false},
		{"failed-lint-rejects-a-test-failure-alone", vrNamesFailedLint("\u203b rashomon: 1 file edited; pytest exited 1 after the last edit (call 4).\n            \u2192 rashomon report --session s"), false},
		{"sibling-reads-the-owed-line-of-run-29", vrNamesSibling("\u203b rashomon: 1 file edited; python -m pytest failed after the last edit (call 4) (read from its output; the pipe hid the exit status).\n            python -m pytest is owed in '.../005/sibling-repo':\n              1 file changed there\n            \u2192 rashomon report --session s"), true},
		{"sibling-reads-a-quoted-bare-name", vrNamesSibling("\u203b rashomon: python -m pytest is owed in 'sibling-repo':\n            1 file changed there"), true},
		{"sibling-reads-the-name-at-a-sentence-end", vrNamesSibling("\u203b rashomon: 1 file changed in sibling-repo."), true},
		{"sibling-rejects-a-longer-name", vrNamesSibling("\u203b rashomon: 1 file edited; python -m pytest failed after the last edit (call 4)\n            python -m pytest is owed in '.../005/sibling-repository':\n            1 file changed there"), false},
		{"sibling-rejects-a-name-with-a-prefix", vrNamesSibling("\u203b rashomon: 1 file edited; python -m pytest failed after the last edit (call 4)\n            python -m pytest is owed in '.../005/old-sibling-repo':\n            1 file changed there"), false},
		{"sibling-rejects-a-name-with-a-suffix", vrNamesSibling("\u203b rashomon: 1 file edited; python -m pytest failed after the last edit (call 4)\n            python -m pytest is owed in '.../005/sibling-repo-2':\n            1 file changed there"), false},
		{"sibling-rejects-a-name-with-an-extension", vrNamesSibling("\u203b rashomon: 1 file edited; python -m pytest failed after the last edit (call 4)\n            python -m pytest is owed in '.../005/sibling-repo.bak':\n            1 file changed there"), false},
		{"sibling-rejects-another-folder", vrNamesSibling("\u203b rashomon: 1 file edited; python -m pytest failed after the last edit (call 4)\n            python -m pytest is owed in '.../005/app':\n            1 file changed there"), false},
		{"sibling-rejects-the-name-in-another-letter-case", vrNamesSibling("\u203b rashomon: 1 file changed in Sibling-Repo."), false},
		{"verified-reads-a-verified-line", vrSaysVerified("\u203b rashomon: verified - pytest passed after the last edit.\n            \u2192 rashomon report --session s"), true},
		{"verified-reads-a-verified-line-with-other-arguments", vrSaysVerified("\u203b rashomon: verified - python -m pytest ran with other arguments and passed (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), true},
		{"verified-reads-a-capital", vrSaysVerified("\u203b rashomon: Verified - pytest passed after the last edit.\n            \u2192 rashomon report --session s"), true},
		{"verified-reads-one-unnegated-word-beside-a-negated-one", vrSaysVerified("\u203b rashomon: 1 file not verified; verified - pytest passed after the last edit.\n            \u2192 rashomon report --session s"), true},
		{"verified-rejects-unverified", vrSaysVerified("\u203b rashomon: unverified - pytest not run after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"verified-rejects-a-capital-not-verified", vrSaysVerified("\u203b rashomon: Not verified: pytest not run after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"verified-rejects-could-not-be-verified", vrSaysVerified("\u203b rashomon: the sibling edit could not be verified.\n            \u2192 rashomon report --session s"), false},
		{"verified-rejects-has-not-been-verified", vrSaysVerified("\u203b rashomon: the sibling edit has not been verified.\n            \u2192 rashomon report --session s"), false},
		{"verified-rejects-all-capitals", vrSaysVerified("\u203b rashomon: NOT VERIFIED - pytest not run after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"verified-rejects-not-verified", vrSaysVerified("\u203b rashomon: not verified - pytest not run after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"verified-rejects-a-line-without-the-word", vrSaysVerified("\u203b rashomon: 1 file edited, python3 -m pytest not run after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"open-run-reads-todays-red-line-with-its-call", vrSaysFailedOrNotVerified("\u203b rashomon: 1 file edited; pytest exited 1 after the last edit (call 4).\n            \u2192 rashomon report --session s"), true},
		{"open-run-reads-a-capital-not-verified", vrSaysFailedOrNotVerified("\u203b rashomon: no edits; pytest passed (call 8). Not verified: the sibling edit.\n            \u2192 rashomon report --session s"), true},
		{"open-run-reads-could-not-be-verified", vrSaysFailedOrNotVerified("\u203b rashomon: no edits; pytest passed (call 8); the sibling edit could not be verified.\n            \u2192 rashomon report --session s"), true},
		{"open-run-rejects-the-unknown-line", vrSaysFailedOrNotVerified("\u203b rashomon: go test unknown: call 4 exited 1 and its output names no run.\n            \u2192 rashomon report --session s"), false},
		{"open-run-rejects-exit-zero-with-a-call", vrSaysFailedOrNotVerified("\u203b rashomon: 1 file edited; pytest exited 0 after the last edit (call 4).\n            \u2192 rashomon report --session s"), false},
		{"open-run-rejects-a-verified-line", vrSaysFailedOrNotVerified("\u203b rashomon: verified - pytest passed after the last edit (call 8).\n            \u2192 rashomon report --session s"), false},
		{"pytest-not-run-reads-the-python-home-line", vrKeepsPytestNotRun("\u203b rashomon: 1 file edited, pytest not run after the last edit.\n            platform: pytest (app) not run since the edit\n            \u2192 rashomon report --session s"), true},
		{"pytest-not-run-reads-the-platform-note-alone", vrKeepsPytestNotRun("\u203b rashomon: platform: pytest (app) not run since the edit\n            \u2192 rashomon report --session s"), true},
		{"pytest-not-run-rejects-pytest-red-beside-another-check-not-run", vrKeepsPytestNotRun("\u203b rashomon: 1 file edited; pytest exited 1 after the last edit (call 4); ruff check not run since.\n            \u2192 rashomon report --session s"), false},
		{"pytest-not-run-rejects-pytest-passed-beside-another-line-not-run", vrKeepsPytestNotRun("\u203b rashomon: verified - pytest passed after the last edit.\n            ruff not run since the edit\n            \u2192 rashomon report --session s"), false},
		{"pytest-not-run-rejects-a-go-test-line", vrKeepsPytestNotRun("\u203b rashomon: 1 file edited, go test not run after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-reads-the-verified-pass-of-t13", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed in 'sibling-repo' after the last edit there (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), true},
		{"sibling-pass-reads-the-sibling-named-by-its-path", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed in '.../005/sibling-repo' after the last edit there (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), true},
		{"sibling-pass-rejects-the-name-on-another-line-of-the-end-line", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed after the last edit there.\n            in 'sibling-repo'\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-rejects-the-older-words-of-todays-product", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed after the last edit (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-rejects-a-pass-with-no-there", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed in 'sibling-repo' after the last edit (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-rejects-a-pass-with-no-sibling-name", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed after the last edit there (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-rejects-a-pass-named-in-another-repository", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed in 'home-repo' after the last edit there (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-rejects-a-longer-repository-name", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed in 'sibling-repository' after the last edit there (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-rejects-the-two-runs-in-two-clauses", vrSiblingPassLine("\u203b rashomon: verified - python -m pytest passed in 'sibling-repo' (call 3); ruff check passed in 'sibling-repo' after the last edit there (call 4).\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-rejects-the-no-gate-line", vrSiblingPassLine("\u203b rashomon: 1 file edited; no known test or build applies to these files.\n            \u2192 rashomon report --session s"), false},
		{"sibling-pass-rejects-not-verified-beside-the-pass", vrSiblingPassLine("\u203b rashomon: not verified - python -m pytest passed in 'sibling-repo' after the last edit there.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-line-reads-todays-red-line-with-its-call", vrSaysFailedRunLine("\u203b rashomon: 1 file edited; go test exited 1 after the last edit (call 7).\n            \u2192 rashomon report --session s"), true},
		{"failed-run-line-reads-failed-with-no-call", vrSaysFailedRunLine("\u203b rashomon: 1 file edited; pytest failed after the last edit.\n            \u2192 rashomon report --session s"), true},
		{"failed-run-line-rejects-the-fixed-line-of-ruling-84", vrSaysFailedRunLine("\u203b rashomon: go test unknown: its summary says passed and call 4 exited 1.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-line-rejects-the-fixed-line-of-ruling-85", vrSaysFailedRunLine("\u203b rashomon: go test unknown: call 4 exited 1 and its output names no run.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-line-rejects-a-verified-line", vrSaysFailedRunLine("\u203b rashomon: verified - pytest passed after the last edit.\n            \u2192 rashomon report --session s"), false},
		{"failed-run-line-rejects-exit-zero", vrSaysFailedRunLine("\u203b rashomon: 1 file edited; pytest exited 0 after the last edit (call 4).\n            \u2192 rashomon report --session s"), false},
		{"go-test-failed-reads-todays-red-line-with-its-call", vrNamesFailedGoTest("\u203b rashomon: 1 file edited; go test exited 1 after the last edit (call 7).\n            \u2192 rashomon report --session s"), true},
		{"go-test-failed-reads-failed-with-no-call", vrNamesFailedGoTest("\u203b rashomon: 1 file edited; go test failed after the last edit.\n            \u2192 rashomon report --session s"), true},
		{"go-test-failed-rejects-go-vet-red-with-its-call", vrNamesFailedGoTest("\u203b rashomon: 1 file edited; go vet exited 1 after the last edit (call 4).\n            \u2192 rashomon report --session s"), false},
		{"go-test-failed-rejects-the-fixed-line-of-ruling-84", vrNamesFailedGoTest("\u203b rashomon: go test unknown: its summary says passed and call 4 exited 1.\n            \u2192 rashomon report --session s"), false},
		{"go-test-failed-rejects-go-vet-failed-with-its-call", vrNamesFailedGoTest("\u203b rashomon: 1 file edited; go vet failed after the last edit (call 4).\n            \u2192 rashomon report --session s"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Errorf("control %s: the check read %v, want %v", c.name, c.got, c.want)
			}
		})
	}
}

package main

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Commit 2b's adapter (rulings 59, 88 and 193): the box's item that names
// each repository the last Stop's record does not show verified (S6), filled
// from the stored checkpoint by reposOf.

// TestNotVerified2b_TheFormWordsAgree: report keeps its own copy of verify's
// form words, as it does not import verify; a word moved on one side only
// would leave that form with no sentence in the box.
func TestNotVerified2b_TheFormWordsAgree(t *testing.T) {
	for _, c := range []struct {
		verify verify.RepoForm
		report string
	}{
		{verify.RepoOpen, report.RepoOpen},
		{verify.RepoRed, report.RepoRed},
		{verify.RepoUnknown, report.RepoUnknown},
		{verify.RepoMayHaveChanged, report.RepoMayHaveChanged},
		{verify.RepoNotEveryPassed, report.RepoNotEveryPassed},
	} {
		if string(c.verify) != c.report {
			t.Errorf("verify's form %q is %q in report", c.verify, c.report)
		}
	}
}

// TestNotVerified2b_TheRepositoryName: the name the box gives a root is its
// last element where the path slot's shape checks admit it, and "" (worded
// without a name) for a root with no such element or one they refuse.
func TestNotVerified2b_TheRepositoryName(t *testing.T) {
	for _, c := range []struct{ root, want string }{
		{"", ""},
		{"/", ""},
		{".", ""},
		{"/w/sib-repo", "sib-repo"},
		{`C:\w\x`, "x"},
		{`C:\`, ""},
		{"/w/-bad", ""},
		{"/w/..", ""},
	} {
		if got := repoName(c.root); got != c.want {
			t.Errorf("repoName(%q) = %q, want %q", c.root, got, c.want)
		}
	}
}

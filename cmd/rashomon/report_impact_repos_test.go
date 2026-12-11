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

// TestNotVerified7c_TheBoxStatesTheFloorTheStartupLineStates (ruling 232 item
// 4(c)): where the checkpoint's cut took gates and kept no green row, the
// repositories its rows name are a floor, and reposOf hands the box that
// floor from the one result the startup line reads. A green row kept proves
// no other row was cut (the cut takes every green row first), so the list is
// whole there; a marker's floor is the startup line's alone.
func TestNotVerified7c_TheBoxStatesTheFloorTheStartupLineStates(t *testing.T) {
	const home, bare = "/w/home", "/w/bare-repo"
	i := func(n int64) *int64 { return &n }
	stale := verify.CheckpointGate{Gate: "pytest", Required: true, State: verify.Stale, Reason: verify.WritesAfterGreen,
		LastRunSeq: i(3), LastWriteSeq: i(7), WritesSinceGreen: 1}
	green := verify.CheckpointGate{Gate: "go vet", Required: true, State: verify.Green, Reason: verify.OK, LastRunSeq: i(10)}
	oversize := verify.WrittenOversize
	edited := []verify.WrittenRoot{{Root: bare, LastWriteSeq: 4, Edited: true}}
	for _, c := range []struct {
		name    string
		cp      verify.Checkpoint
		atLeast bool
		repos   int
	}{
		{"the cut took gates and left no green row", verify.Checkpoint{ProjectRoot: home,
			Gates: []verify.CheckpointGate{stale}, Written: []verify.WrittenRoot{}, GatesOmitted: 4}, true, 1},
		{"the cut left a green row", verify.Checkpoint{ProjectRoot: home,
			Gates: []verify.CheckpointGate{stale, green}, Written: []verify.WrittenRoot{}, GatesOmitted: 4}, false, 1},
		{"the cut and a repository only the written field names", verify.Checkpoint{ProjectRoot: home,
			Written: edited, GatesOmitted: 2}, true, 1},
		{"no cut", verify.Checkpoint{ProjectRoot: home, Gates: []verify.CheckpointGate{stale},
			Written: []verify.WrittenRoot{}}, false, 1},
		{"a marker's floor is the startup line's alone", verify.Checkpoint{ProjectRoot: home,
			Written: []verify.WrittenRoot{}, WrittenUnknown: &oversize}, false, 0},
		{"a record written before the written field", verify.Checkpoint{ProjectRoot: home, GatesOmitted: 5}, false, 0},
	} {
		got := reposOf(&c.cp)
		if got.AtLeast != c.atLeast || len(got.List) != c.repos {
			t.Errorf("%s: AtLeast %v with %d repositories, want %v with %d", c.name, got.AtLeast, len(got.List), c.atLeast, c.repos)
		}
	}
}

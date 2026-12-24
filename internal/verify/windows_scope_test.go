package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestPG13_CommitWindowStartsAfterSince: a commit's window is the calls after
// the boundary before it, the record's own last `git commit` that ended ok
// where the caller names none; the point's own call is no such boundary, and
// with none the window is the session's.
func TestPG13_CommitWindowStartsAfterSince(t *testing.T) {
	r := ordered(t, edit(1, "pkg/a.go"), shc(2, "git -C sub commit -m one"), edit(3, "pkg/b.go"), greenRun(4))
	at, since := lastSeqOf(r), landedAt(t, r, 2)
	if got := LastBoundarySeq(r, PointCommit, at); got != since {
		t.Fatalf("LastBoundarySeq %d, want the commit's %d", got, since)
	}
	want := Window{Scope: ScopeCommit, From: declSeq(r, 2), To: at}
	if w := CommitWindow(r, since, at); w != want {
		t.Errorf("window %+v, want %+v", w, want)
	}
	want.From = declSeq(r, 0)
	if w := CommitWindow(r, 0, at); w != want {
		t.Errorf("with no boundary the window is %+v, want the session's %+v", w, want)
	}
	if !CommitWindow(r, at, at).Empty() {
		t.Error("a window with no call after its boundary should be empty")
	}
	if got := LastBoundarySeq(r, PointCommit, since); got != 0 {
		t.Errorf("the point's own commit counts as the boundary before it: %d", got)
	}
}

// TestPG13_LastBoundarySeqKinds: which calls end a window at each kind of
// point: one that ended ok, whose line the record holds, and that is no dry
// run.
func TestPG13_LastBoundarySeqKinds(t *testing.T) {
	failed := shc(1, "git commit -m one")
	failed.outcome, failed.exit = store.ExecFailed, 1
	noLine := shc(1, "git commit -m one")
	noLine.line = ""
	for _, c := range []struct {
		name string
		call call
		kind string
		want bool
	}{
		{"a commit", shc(1, "git add . && git commit -m one"), PointCommit, true},
		{"a commit past its hooks", shc(1, "git commit -n -m one"), PointCommit, true},
		{"a failed commit", failed, PointCommit, false},
		{"a dry run", shc(1, "git commit --dry-run"), PointCommit, false},
		{"no line recorded", noLine, PointCommit, false},
		{"another verb", shc(1, "git commit-tree HEAD"), PointCommit, false},
		{"a commit at a push", shc(1, "git commit -m one"), PointPush, false},
		{"a push", shc(1, "git push origin main"), PointPush, true},
		{"a push's dry run", shc(1, "git push -n"), PointPush, false},
		{"a pull request", shc(1, "gh pr create --fill"), PointPR, true},
	} {
		if got := LastBoundarySeq(ordered(t, c.call, edit(2, "pkg/a.go")), c.kind, 100); (got > 0) != c.want {
			t.Errorf("%s: LastBoundarySeq %d, want a boundary %t", c.name, got, c.want)
		}
	}
}

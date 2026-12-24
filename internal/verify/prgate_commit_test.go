package verify

import (
	"strings"
	"testing"
)

// TestPG13_ClaimSourceFollowsThePoint: a subagent's stop reads that
// subagent's message, every other point the session's final one.
func TestPG13_ClaimSourceFollowsThePoint(t *testing.T) {
	for _, kind := range PointKinds {
		want := SourceFinalMessage
		if kind == PointSubagentStop {
			want = SourceSubagentStop
		}
		if got := claimSourceFor(kind); got != want {
			t.Errorf("%s: source %s, want %s", kind, got, want)
		}
	}
}

// TestPG13_AtBoundaryCommitPoint: before a commit the note names the commit
// and is of kind commit, so a check told there is told again at the push;
// each boundary is judged at its own kind of point.
func TestPG13_AtBoundaryCommitPoint(t *testing.T) {
	r := runOf(t, edit(1, "pkg/a.go"), redRun(2))
	keys := map[string]bool{}
	for _, c := range []struct {
		b                  Boundary
		point, kind, words string
	}{
		{Boundary{Commit: true}, PointCommit, "commit", "this commit"},
		{Boundary{}, PointPush, "push", "this push"},
		{Boundary{PullRequest: true}, PointPR, "pr", "this pull request"},
	} {
		if got := c.b.PointKind(); got != c.point {
			t.Errorf("%s: judged at %s, want %s", c.kind, got, c.point)
		}
		found := AtBoundary(r, nil, nil, nil, "", Point{Seq: lastSeqOf(r), SessionID: "s1"}, stopNow, c.b)
		if len(found) != 1 {
			t.Fatalf("%s: findings %+v, want the red gate's", c.kind, found)
		}
		if f := found[0]; string(f.Kind) != c.kind || !strings.Contains(f.Message.Text(), c.words) {
			t.Errorf("%s: kind %s, note %q, want %q", c.kind, f.Kind, f.Message.Text(), c.words)
		}
		keys[found[0].Key] = true
	}
	if len(keys) != 3 {
		t.Errorf("keys %v, want one for each kind of boundary", keys)
	}
}

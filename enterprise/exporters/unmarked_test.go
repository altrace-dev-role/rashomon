package exporters

import (
	"slices"
	"testing"
	"time"
)

// unmarked is a repository that records no agent: the check fails on a commit
// with no mark, and passes on the next one.
func unmarked() Bundle {
	b := bundle()
	b.Commits[0].Agent = false
	b.Checks = append(b.Checks, Check{Name: "api-compat", Conclusion: "success", HeadSHA: "e5f6a7b8", At: day.Add(2 * time.Hour)})
	return b
}

func TestAFailedCheckPairsWithTheCommitThatPassedItWithoutAnyAgentMark(t *testing.T) {
	cs, skipped := Corrections(unmarked())
	if len(cs) != 1 {
		t.Fatalf("%d corrections, skipped %v", len(cs), skipped)
	}
	if c := cs[0]; c.Failed.SHA != "a1b2c3d4" || c.Failed.Agent || c.Fix.SHA != "e5f6a7b8" || len(c.Reviews) != 1 {
		t.Errorf("correction %+v, failed %+v: want the failure and the fix, the commit not called the agent's", c, c.Failed)
	}
}

// An unrelated commit pushed between the failure and the fix is not the fix.
func TestTheFixIsTheCommitTheCheckPassedOn(t *testing.T) {
	b := unmarked()
	b.Commits = slices.Insert(b.Commits, 1, Commit{SHA: "0ddc0ffee", At: day.Add(30 * time.Minute)})
	if cs, _ := Corrections(b); len(cs) != 1 || cs[0].Fix.SHA != "e5f6a7b8" {
		t.Errorf("corrections %+v, want the fix e5f6a7b8", cs)
	}
}

// Without a mark, only the check passing shows that a later commit fixed it.
func TestWithoutAMarkALaterCommitAloneIsNoFix(t *testing.T) {
	for name, change := range map[string]func(*Bundle){
		"nothing passed":         func(b *Bundle) { b.Checks = b.Checks[:1] },
		"another check passed":   func(b *Bundle) { b.Checks[1].Name = "lint" },
		"it passed only before":  func(b *Bundle) { b.Checks[1].HeadSHA = "0ddc0ffee" },
		"the later one is a bot": func(b *Bundle) { b.Commits[1].Agent = true },
	} {
		b := unmarked()
		change(&b)
		cs, skipped := Corrections(b)
		if len(cs) != 0 || len(skipped) != 1 {
			t.Errorf("%s: corrections %+v, skipped %v, want the failure reported as left out", name, cs, skipped)
		}
	}
}

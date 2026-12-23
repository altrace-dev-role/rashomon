package exporters

import (
	"testing"
	"time"
)

// reviewed is a pull request whose checks passed: the agent added a line, a
// member objected to it, and a person took it out.
func reviewed() Bundle {
	commit := func(sha string, agent bool, at time.Duration, patch string) Commit {
		return Commit{SHA: sha, Agent: agent, At: day.Add(at), Files: []File{{Path: "api/approved.txt", Patch: patch}}}
	}
	return Bundle{
		Repo: "github.com/sample-co/orders", PR: 9,
		Checks: []Check{{Name: "contract", Conclusion: "success", HeadSHA: "a1b2c3d4", At: day.Add(-30 * time.Minute)}},
		Commits: []Commit{
			commit("a1b2c3d4", true, -time.Hour, "@@ -1 +1,2 @@\n kept\n+removed fax"),
			commit("e5f6a7b8", false, time.Hour, "@@ -1,2 +1 @@\n kept\n-removed fax"),
		},
		Comments: []Comment{{ID: "c1", Association: "OWNER", Path: "api/approved.txt", At: day, Body: "Not approved."}},
	}
}

func TestAnAgentsLineAReviewerHadRemovedIsACorrection(t *testing.T) {
	b := reviewed()
	b.Comments = append(b.Comments, Comment{ID: "c2", Association: "MEMBER", Path: "api/approved.txt", At: day.Add(time.Minute), Body: "Agreed."})
	cs := ReviewCorrections(b)
	if len(cs) != 1 {
		t.Fatalf("%d corrections, want one for the two comments: %+v", len(cs), cs)
	}
	if c := cs[0]; c.Failed == nil || c.Failed.SHA != "a1b2c3d4" || c.Fix.SHA != "e5f6a7b8" || len(c.Reviews) != 2 || c.Check.Name != "" || c.PR != 9 {
		t.Errorf("correction %+v", c)
	}
}

// A comment alone says nothing: it may be praise. Each of these is the
// correction above but for the one thing named.
func TestACommentIsNoCorrectionWithoutTheRemoval(t *testing.T) {
	if len(ReviewCorrections(reviewed())) != 1 {
		t.Error("premise: the unchanged pull request has no correction")
	}
	for name, change := range map[string]func(*Bundle){
		"an outsider's comment":        func(b *Bundle) { b.Comments[0].Association = "NONE" },
		"a comment on another file":    func(b *Bundle) { b.Comments[0].Path = "api/other.txt" },
		"a comment before the commit":  func(b *Bundle) { b.Comments[0].At = day.Add(-2 * time.Hour) },
		"the person kept the line":     func(b *Bundle) { b.Commits[1].Files[0].Patch = "+another line" },
		"the person only moved it":     func(b *Bundle) { b.Commits[1].Files[0].Patch = "-removed fax\n kept\n+removed fax" },
		"the agent removed it itself":  func(b *Bundle) { b.Commits[1].Agent = true },
		"the line was not the agent's": func(b *Bundle) { b.Commits[0].Agent = false },
		"the removal came before it":   func(b *Bundle) { b.Commits[1].At = day.Add(-time.Minute) },
	} {
		b := reviewed()
		change(&b)
		if cs := ReviewCorrections(b); len(cs) != 0 {
			t.Errorf("%s: %+v, want no correction", name, cs)
		}
	}
}

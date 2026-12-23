package graphview

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// The page lights the steps of a node in the order-of-work graph, so both have
// to name an act the same way.
func TestAFrameCarriesTheNameItsActHasInTheOrderOfWork(t *testing.T) {
	steps := append(ran("cd /x && git status", false, false), ran("make check", false, false)...)
	got := frames(steps, "/work/x", Deps{})
	flow := FlowOf([][]trace.Step{steps})
	names := map[string]bool{}
	for _, n := range flow.Nodes {
		names[n.Name] = true
	}
	if len(got) != 2 || got[0].Step != "git status" || got[1].Step != "make check" || !names[got[0].Step] || !names[got[1].Step] {
		t.Errorf("frames %+v, flow %+v", got, flow.Nodes)
	}
	side := ran("make check", false, false)
	side[0].Sidechain = true
	if got := frames(side, "/work/x", Deps{}); len(got) != 1 || got[0].Step != "" {
		t.Errorf("a subagent's call is not in the order of work: %+v", got)
	}
}

// The import shortens a long clause and leaves no mark, so the page adds one
// where the row's own text runs on.
func TestAClauseTheImportShortenedIsMarkedAsCut(t *testing.T) {
	for name, c := range map[string]struct{ clause, text, want string }{
		"cut at a space":    {"the caller names CopyBody(id, projectKey", "the caller names CopyBody(id, projectKey, dir) too", "the caller names CopyBody(id, projectKey …"},
		"a whole sentence":  {"Keep it small.", "Keep it small. Then more.", "Keep it small."},
		"all of the text":   {"keep it small", "keep it small", "keep it small"},
		"ends before a dot": {"keep it small", "keep it small. More.", "keep it small"},
		"a heading's title": {"two layers", "The paragraph under it.", "two layers"},
	} {
		rows := []knowledge.Row{{ID: "D1", Clause: c.clause, Text: c.text, AppliesTo: []string{"file:a/x"}}}
		got := notes(rows, map[string]string{"a": "edited"}, Deps{Units: map[string]bool{"a": true}})
		if len(got) != 1 || got[0].Title != c.want {
			t.Errorf("%s: %+v, want %q", name, got, c.want)
		}
	}
}

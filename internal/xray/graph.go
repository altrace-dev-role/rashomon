package xray

import (
	"errors"

	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
)

// workingRev is the revision an in-memory index is built at.
const workingRev = "working-tree"

// Graph is the platform index the page reads, and where it came from.
type Graph struct {
	Store *graph.Store
	Rev   graph.Rev
	Rows  []knowledge.Row
	// From says which index this is, in words for the page.
	From string
}

// LoadGraph reads root's saved index, or builds one in memory when there is
// none. It writes nothing. A graph that cannot be built is not an error: the
// page says it has none.
func LoadGraph(root string) (Graph, error) {
	g := Graph{From: "no index: nothing here says what depends on what"}
	rows, err := knowledge.ReadDir(root)
	if err != nil {
		return g, err
	}
	g.Rows = rows
	st, h, err := graph.LoadFile(root)
	switch {
	case err == nil:
		g.Store, g.Rev, g.From = st, graph.RevCommit(h.Rev.Commit), "saved index at "+pagetext.Clean(h.Rev.Commit, 12)
		return g, nil
	case !errors.Is(err, graph.ErrNoGraph):
		return g, err
	}
	c, err := index.ReadConfig(root)
	if err != nil {
		inf, ierr := index.Infer(root)
		if ierr != nil {
			return g, nil //nolint:nilerr // no project here to index
		}
		c = inf.Config
	}
	r, err := index.Build(root, workingRev, c)
	if err != nil {
		return g, nil //nolint:nilerr // the page states that there is no index
	}
	g.Store, g.Rev, g.From = r.Store, graph.RevCommit(workingRev), "indexed in memory just now"
	return g, nil
}

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// addForeign asserts a reader of table in another repository, as a
// workspace join writes it: named with the words of the prompts here.
func addForeign(s *graph.Store, rev graph.Rev, table graph.ID) graph.ID {
	id := graph.GlobalID("host.example/org/api", "sym:py:app:func:app.session_expiry_override")
	s.AssertNode(graph.Node{ID: id, Kind: "foreign", Tier: graph.Algorithmic, Conf: 0.7, Rev: rev,
		Attrs: map[string]string{"repo": "host.example/org/api", "name": "app.session_expiry_override", "sig": "session_expiry_override(org, timeout)"}})
	s.AssertEdge(graph.Edge{Src: id, Pred: graph.Reads, Dst: table, Tier: graph.Algorithmic, Conf: 0.7, Rev: rev})
	return id
}

// TestForeign_IsNotInTheCorpus: a node of another repository is reached
// through what it joins and never by its own words, as a lesson is not: the
// prompt's seeds, the rows it scored and the weight of each of its words
// are the ones the repository's own code gives.
func TestForeign_IsNotInTheCorpus(t *testing.T) {
	const prompt = "make session expiry respect the org-level timeout override."
	sp := graphtest.New(t)
	rev := graph.RevCommit(graphtest.Commit)
	seeds, rows, weights := Scope(sp.Store, rev, prompt, Options{IDF: true})
	addForeign(sp.Store, rev, "tbl:sessions")
	seeds2, rows2, weights2 := Scope(sp.Store, rev, prompt, Options{IDF: true})
	if !reflect.DeepEqual(seeds, seeds2) || !reflect.DeepEqual(rows, rows2) || !reflect.DeepEqual(weights, weights2) {
		t.Errorf("a foreign node changed the scope:\nbefore %+v %v\nafter  %+v %v", seeds, weights, seeds2, weights2)
	}
}

// TestForeign_IsOutside: another repository's code is outside every working
// directory of this one, the index root included, and so is a table one of
// its functions reads.
func TestForeign_IsOutside(t *testing.T) {
	sp := graphtest.New(t)
	rev := graph.RevCommit(graphtest.Commit)
	outside := Outside(sp.Store, rev, func(p string) string { return p })
	table := graph.ID("")
	for _, n := range sp.Store.Nodes(rev) {
		if n.Kind == "table" {
			table = n.ID
			break
		}
	}
	if table == "" || outside(table) {
		t.Fatalf("the premise: the fixture's table %q is not outside the root", table)
	}
	id := addForeign(sp.Store, rev, table)
	if !outside(id) || !outside(table) {
		t.Errorf("outside(%s) = %v, outside(%s) = %v; want both true", id, outside(id), table, outside(table))
	}
}

// TestForeign_ATableLineNamesItInItsRepository: a table line names a reader
// of another repository by its name there and the repository's, less the
// host, apart from this repository's own; and one of a repository with no
// origin, whose id is a digest, is counted among those the line does not
// name. Breaks: name it as this repository's, print the global id or the
// host, or drop one with no name uncounted.
func TestForeign_ATableLineNamesItInItsRepository(t *testing.T) {
	const table = graph.ID("tbl:public.sessions")
	for _, c := range []struct{ name, rid, local, want string }{
		{"a symbol", "host.example/org/api", "sym:py:app:func:app.session_expiry_override", "'app.session_expiry_override' in repo 'org/api'"},
		{"a file", "host.example/org/api", "file:db/purge.sql", "'db/purge.sql' in repo 'org/api'"},
		{"a group above the owner", "host.example/group/org/api", "sym:py:app:func:app.run", "'app.run' in repo 'org/api'"},
		{"no owner", "host.example/api", "sym:py:app:func:app.run", "'app.run' in repo 'api'"},
		{"no origin", "path:" + strings.Repeat("0a", 32), "sym:py:app:func:app.run", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			sp := graphtest.New(t)
			rev := graph.RevCommit(graphtest.Commit)
			users := func() ([]slot.Ident, slot.Counts, string) {
				t.Helper()
				bound, err := slot.Bind(lineFact(sp.Store, rev, Line{Key: table}, nil, func(p string) string { return p }))
				if err != nil {
					t.Fatal(err)
				}
				l := bound.(slot.GraphLine)
				f, _ := l.Table()
				return f.Readers, l.More(), l.Text()
			}
			readers, more, _ := users()
			id := graph.GlobalID(c.rid, graph.ID(c.local))
			sp.Store.AssertNode(graph.Node{ID: id, Kind: "foreign", Tier: graph.Algorithmic, Conf: 0.7, Rev: rev, Attrs: map[string]string{"repo": c.rid}})
			sp.Store.AssertEdge(graph.Edge{Src: id, Pred: graph.Reads, Dst: table, Tier: graph.Algorithmic, Conf: 0.7, Rev: rev})
			after, moreAfter, text := users()
			if c.want == "" {
				if len(after) != len(readers) || moreAfter.Readers != more.Readers+1 || strings.Contains(text, "0a0a") {
					t.Errorf("a reader with no repository name: %d readers named and %d more, before %d and %d:\n%s", len(after), moreAfter.Readers, len(readers), more.Readers, text)
				}
				return
			}
			if len(after) != len(readers)+1 || moreAfter != more || !strings.Contains(text, c.want) || strings.Contains(text, "host.example") {
				t.Errorf("the table line reads:\n%s\nwant it to name %s", text, c.want)
			}
		})
	}
}

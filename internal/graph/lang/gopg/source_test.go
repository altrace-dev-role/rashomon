package gopg

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/platform"
)

// plant writes files, by slash path, under a new root.
func plant(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// goFiles is every .go file under root, as the index hands them over.
func goFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".go") {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// unsynced is the shapes fixture without its sync.
func unsynced(t *testing.T) string {
	t.Helper()
	files := map[string]string{}
	for _, rel := range append(goFiles(t, shapes(t)), "go.mod") {
		b, err := os.ReadFile(filepath.Join(shapes(t), filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		files[rel] = string(b)
	}
	return plant(t, files)
}

// inProcess is the source's records of every file under root, as nodes by
// id and edges by key; a refusal is the error.
func inProcess(t *testing.T, root string) (map[graph.ID]graph.Node, map[string]graph.Edge, error) {
	t.Helper()
	recs, err := Resolver{}.ExtractInProcess(root, goFiles(t, root), graph.RevCommit("c1"))
	nodes, edges := split(recs)
	return nodes, edges, err
}

// TestSource_IsReadOnlyWhereThereIsNoSync (S18): with a sync the records
// are the sync's own, proven and all; with none the source is read, and
// Extract, which `rashomon graph index` calls, still answers that there is
// no sync. A sync that is there and does not read is an error, never a
// reason to read less.
func TestSource_IsReadOnlyWhereThereIsNoSync(t *testing.T) {
	var _ lang.InProcess = Resolver{}
	rev := graph.RevCommit("c1")
	synced, err := Resolver{}.Extract(shapes(t), nil, rev)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolver{}.ExtractInProcess(shapes(t), nil, rev)
	if err != nil || len(got) != len(synced) || got[0].Node.Tier != graph.Proven {
		t.Errorf("with a sync: %d records, %v; want its own %d, proven", len(got), err, len(synced))
	}

	root := unsynced(t)
	if _, err := (Resolver{}).Extract(root, goFiles(t, root), rev); !errors.Is(err, platform.ErrNotSynced) {
		t.Errorf("Extract with no sync = %v; want ErrNotSynced", err)
	}
	nodes, _, err := inProcess(t, root)
	if err != nil || len(nodes) == 0 {
		t.Errorf("with no sync: %d nodes, %v; want the source's", len(nodes), err)
	}

	if err := os.CopyFS(filepath.Join(root, ".pgraph"), os.DirFS(filepath.Join(shapes(t), ".pgraph"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pgraph", "pgraph.symbols"), []byte("cut"), 0o600); err != nil {
		t.Fatal(err)
	}
	if nodes, _, err := inProcess(t, root); err == nil || errors.Is(err, platform.ErrNotSynced) || len(nodes) != 0 {
		t.Errorf("a sync that does not read: %d nodes, %v; want its error and no records", len(nodes), err)
	}
}

// TestSource_NothingIsProven (S18): pgraph is the one producer of a proven
// Go fact, so no record of the source is proven, each names the reader that
// made it, and neither pgraph's name nor the overlay's is that reader's.
func TestSource_NothingIsProven(t *testing.T) {
	nodes, edges, err := inProcess(t, unsynced(t))
	if err != nil || len(nodes) == 0 || len(edges) == 0 {
		t.Fatalf("%d nodes, %d edges, %v", len(nodes), len(edges), err)
	}
	check := func(what string, tier graph.Tier, p graph.Prov) {
		if tier != graph.Algorithmic && tier != graph.Inferred {
			t.Errorf("%s is %s; want algorithmic or inferred", what, tier)
		}
		if p.Extractor != srcProv.Extractor || p.Version != srcProv.Version || p.Extractor == prov.Extractor || p.Extractor == overlayProv.Extractor {
			t.Errorf("%s is from %+v; want the source reader's own name", what, p)
		}
	}
	for id, n := range nodes {
		check(string(id), n.Tier, n.Prov)
	}
	for k, e := range edges {
		check(k, e.Tier, e.Prov)
	}
}

// TestSource_AgreesWithTheSync (S18): over the fixture the source gives
// every node the sync gives, under the same id with the same attributes,
// and every edge: what the parse of a file can know (contains, declares,
// imports, embedded types and calls) and, inferred, which type implements
// which interface and so what a call may reach.
func TestSource_AgreesWithTheSync(t *testing.T) {
	recs, err := Resolver{}.Extract(shapes(t), nil, graph.RevCommit("c1"))
	if err != nil {
		t.Fatal(err)
	}
	wantNodes, wantEdges := split(recs)
	nodes, edges, err := inProcess(t, unsynced(t))
	if err != nil {
		t.Fatal(err)
	}
	for id, w := range wantNodes {
		if n, ok := nodes[id]; !ok || n.Kind != w.Kind || !maps.Equal(n.Attrs, w.Attrs) {
			t.Errorf("node %s = %s %v; want %s %v", id, n.Kind, n.Attrs, w.Kind, w.Attrs)
		}
	}
	for id := range nodes {
		if _, ok := wantNodes[id]; !ok {
			t.Errorf("node %s is not the sync's", id)
		}
	}
	for k := range wantEdges {
		if _, ok := edges[k]; !ok {
			t.Errorf("no edge %q", k)
		}
	}
	for k, e := range edges {
		if _, ok := wantEdges[k]; !ok {
			t.Errorf("edge %q (%s) is not the sync's", k, e.Tier)
		}
	}
}

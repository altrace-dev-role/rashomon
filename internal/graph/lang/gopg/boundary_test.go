package gopg

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/platform"
)

// shapesWith is a copy of the shapes sync with facts, "subject predicate
// object tier" each, after its log's own, vouched for by its walk file, and
// files written beside its sources, which the sync did not read.
func shapesWith(t *testing.T, files map[string]string, facts ...string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(shapes(t))); err != nil {
		t.Fatal(err)
	}
	write := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	log := read(platform.LogPath(root))
	walk := filepath.Join(filepath.Dir(platform.LogPath(root)), "pgraph.walk")
	vouched := read(walk)
	if !strings.Contains(vouched, sum(log)) {
		t.Fatalf("premise: the walk file %q does not name the log's sha256", vouched)
	}
	more := log
	for _, f := range facts {
		more += "+\t" + strings.ReplaceAll(f, " ", "\t") + "\tdarwin/arm64/cgo=0/tags=\ttree:a73911fee673cfce\tgotypes@v2\n"
	}
	write(platform.LogPath(root), more)
	write(walk, strings.Replace(vouched, sum(log), sum(more), 1))
	for rel, body := range files {
		write(filepath.Join(root, filepath.FromSlash(rel)), body)
	}
	return root
}

// TestPL11_FileNodesCarryTheirCallBoundary (PF-PL11): the file that declares
// a caller of reflect carries the reflect boundary, and a package with a file
// that imports "C", which no sync reads, carries cgo on its first file, as it
// carries reflect for a call its own initialiser makes. A model-proposed call
// and a read of a type are none, and the sync as it was has none at all.
// Break: leave the attribute off, and the graph counts no caller where the
// platform's own read says it cannot.
func TestPL11_FileNodesCarryTheirCallBoundary(t *testing.T) {
	const run, app, shape = "func:example.com/shapes/app.Run", "file:app/app.go", "file:shape/shape.go"
	cgo := map[string]string{"shape/c.go": "package shape\n\nimport \"C\"\n"}
	for _, c := range []struct {
		name       string
		files      map[string]string
		facts      []string
		app, shape string
	}{
		{"none", nil, nil, "", ""},
		{"a call into reflect", nil, []string{run + " calls method:reflect.Value.Call PROVEN"}, "reflect", ""},
		{"an initialiser's", nil, []string{"pkg:example.com/shapes/shape calls func:reflect.MakeFunc PROVEN"}, "", "reflect"},
		{"cgo", cgo, nil, "", "cgo"},
		{"both", cgo, []string{"pkg:example.com/shapes/shape calls func:reflect.MakeFunc PROVEN"}, "", "reflect,cgo"},
		{"a proposed call", nil, []string{run + " calls method:reflect.Value.Call model-proposed"}, "", ""},
		{"a type read", nil, []string{run + " calls func:reflect.TypeOf PROVEN"}, "", ""},
	} {
		recs, err := Resolver{}.Extract(shapesWith(t, c.files, c.facts...), nil, graph.RevCommit("c1"))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		nodes, _ := split(recs)
		for id, want := range map[graph.ID]string{app: c.app, shape: c.shape} {
			n, ok := nodes[id]
			if got, has := n.Attrs["boundary"]; !ok || got != want || has != (want != "") {
				t.Errorf("%s: %s has the boundary %q (node held %v), want %q", c.name, id, got, ok, want)
			}
		}
	}
}

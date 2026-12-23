package pylite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// contractTree plants files under a new root and extracts them.
func contractTree(t *testing.T, files map[string]string) []graph.Record {
	t.Helper()
	root := t.TempDir()
	var rels []string
	for rel, src := range files {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, rel), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		rels = append(rels, rel)
	}
	recs, err := Resolver{Units: []Unit{{Path: "svc"}}}.Extract(root, rels, graph.RevCommit("c1"))
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

// TestVD1b_TheEdgesAContractIsWrittenUnder: a route is the def's below its
// decorators, or the def's around them, and under the unit that serves it; a
// request is under no scope and unresolved. None is certain.
func TestVD1b_TheEdgesAContractIsWrittenUnder(t *testing.T) {
	recs := contractTree(t, map[string]string{
		"svc/api.py": "@app.get('/a')\n@app.get('/b')\nasync def show():\n    bus.publish('a.shown')\n    bus.publish('a.shown')\n\ndef make(app):\n    @app.get('/c')\n    def inner():\n        pass\n\nrequests.get('/top')\n",
	})
	got := map[string]string{}
	for _, r := range recs {
		switch {
		case r.Edge != nil && strings.HasPrefix(string(r.Edge.Dst), "contract:"):
			e := r.Edge
			key := string(e.Src) + " " + string(e.Pred) + " " + string(e.Dst)
			if _, twice := got[key]; twice {
				t.Errorf("%s is written twice", key)
			}
			got[key] = e.Attrs["line"]
			if e.Conf >= graph.CertainConf {
				t.Errorf("%s is certain", key)
			}
		case r.Node != nil && r.Node.Kind == "contract":
			if served := strings.HasPrefix(string(r.Node.ID), "contract:http:comp:svc:"); (r.Node.Status == graph.Unresolved) == served {
				t.Errorf("%s has status %q", r.Node.ID, r.Node.Status)
			}
		}
	}
	want := map[string]string{
		"sym:py:svc:func:svc.api.show exposes contract:http:comp:svc:GET:/a": "1",
		"sym:py:svc:func:svc.api.show exposes contract:http:comp:svc:GET:/b": "2",
		"sym:py:svc:func:svc.api.show publishes contract:event:?:a.shown":    "4",
		"sym:py:svc:func:svc.api.make exposes contract:http:comp:svc:GET:/c": "8",
		"file:svc/api.py consumes contract:http:?:GET:/top":                  "12",
	}
	for k, line := range want {
		if got[k] != line {
			t.Errorf("%s at line %q, want %s", k, got[k], line)
		}
	}
	if len(got) != len(want) {
		t.Errorf("edges %v, want %v", got, want)
	}
}

// TestVD1c_TwoBasesBindNeither: one node stands for every request of a
// route, so where two are built from different bases it names none, and each
// edge names its own.
func TestVD1c_TwoBasesBindNeither(t *testing.T) {
	recs := contractTree(t, map[string]string{
		"svc/a.py": "def a():\n    requests.get(f'{ONE_URL}/h')\n    requests.get(f'{ONE_URL}/one')\n",
		"svc/b.py": "def b():\n    requests.get(f'{TWO_URL}/h')\n",
	})
	edges := map[string]bool{}
	for _, r := range recs {
		if r.Node != nil && r.Node.Kind == "contract" {
			want := ""
			if strings.HasSuffix(string(r.Node.ID), "/one") {
				want = "ONE_URL"
			}
			if b := r.Node.Attrs[graph.ConsumerBaseAttr]; b != want {
				t.Errorf("%s names the base %q, want %q", r.Node.ID, b, want)
			}
		}
		if r.Edge != nil && r.Edge.Pred == graph.Consumes {
			edges[r.Edge.Attrs[graph.ConsumerBaseAttr]] = true
		}
	}
	if len(edges) != 2 || !edges["ONE_URL"] || !edges["TWO_URL"] {
		t.Errorf("the edges name %v, want ONE_URL and TWO_URL", edges)
	}
}

// TestVD1d_AnOverlayCarriesNoContract: a hook's reading of one edited file
// writes none, so the index's stand.
func TestVD1d_AnOverlayCarriesNoContract(t *testing.T) {
	recs, err := Resolver{Units: []Unit{{Path: "svc"}}}.Overlay("svc/a.py", []byte("@app.get('/a')\ndef a():\n    pass\n"), graph.RevCommit("c1"), 1)
	if err != nil || len(recs) == 0 {
		t.Fatalf("%d records, %v", len(recs), err)
	}
	for _, r := range recs {
		if r.Node != nil && r.Node.Kind == "contract" {
			t.Errorf("the overlay writes %s", r.Node.ID)
		}
	}
}

package scip

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// realUses is what scip-typescript's own index binds in testdata/real-ts.
const realUses = `api:class:src/store.Store references api:type:src/store.Sink proven line=7
api:class:src/store.Store resolves_to api:type:src/store.Sink proven
api:func:src/store.open calls api:class:src/store.Store proven argc=0 line=21
api:func:src/store.open references api:class:src/store.Store proven line=20
api:func:src/use.run calls api:func:src/store.open proven argc=0 line=4
api:func:src/use.run calls api:method:src/store.Store.size proven argc=0 line=7
api:func:src/use.run calls api:method:src/store.Store.write proven argc=1 line=5
api:func:src/use.run may_call api:method:src/store.Store.write algorithmic argc=1 line=6
api:func:src/use.run references api:type:src/store.Sink proven line=3
api:method:src/store.Store.size references api:class:src/store.Store proven line=15
api:method:src/store.Store.write references api:class:src/store.Store proven line=11
f:api/src/use.ts references api:func:src/store.open proven line=1
f:api/src/use.ts references api:type:src/store.Sink proven line=1
f:web/src/page.ts references api:func:src/store.open proven line=1
web:func:src/page.page calls api:func:src/store.open proven argc=0 line=4
web:func:src/page.page calls api:method:src/store.Store.size proven argc=0 line=4`

// TestExtract_RealSCIPTypescriptIndex (PF-PL2): the index scip-typescript
// itself wrote of a workspace of two packages (testdata/real-ts,
// PROVENANCE.txt) is read whole. No file is refused; every declaration, call
// and import it binds is proven, by this package, across the packages too; and
// no word of a doc comment, which the index does hold, is in a record. An edit
// of a file the index describes is refused as stale, and what it calls is not
// known. Every other test here reads an index this package's own encoder wrote,
// which can agree with the reader and be wrong. Break: read a range as two
// numbers, or take a document for current whatever its file holds.
func TestExtract_RealSCIPTypescriptIndex(t *testing.T) {
	const store, use, page = "packages/api/src/store.ts", "packages/api/src/use.ts", "packages/web/src/page.ts"
	files := []string{store, use, page}
	src := filepath.Join("testdata", "real-ts")
	index, err := os.ReadFile(filepath.Join(src, Sidecar))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"scip-typescript", "SECRETWORD"} {
		if !bytes.Contains(index, []byte(want)) {
			t.Fatalf("premise: the index does not hold %q", want)
		}
	}

	recs, refused := extract(t, src, files)
	if len(refused) > 0 {
		t.Fatalf("refused %v", refused)
	}
	if got := edges(recs, uses...); got != realUses {
		t.Errorf("uses:\n%s\nwant:\n%s", got, realUses)
	}
	// The index binds the module 'api' names, which the structural reader
	// knows as a unit alone.
	const imports = "f:api/src/use.ts imports api:mod:src/store proven\n" +
		"f:web/src/page.ts imports api:mod:src/store proven\n" +
		"f:web/src/page.ts imports unit:ts:packages/api algorithmic"
	if got := edges(recs, graph.Imports); got != imports {
		t.Errorf("imports:\n%s\nwant:\n%s", got, imports)
	}
	declared := map[graph.ID]bool{}
	for _, r := range recs {
		if n := r.Node; n != nil {
			declared[n.ID] = true
			if n.Tier != graph.Proven || n.Conf != 1 || n.Prov.Extractor != provExtractor {
				t.Errorf("node %s is %s at %v by %v, want proven by the index", n.ID, n.Tier, n.Conf, n.Prov)
			}
		}
		e := r.Edge
		if e == nil {
			continue
		}
		switch {
		case e.Tier == graph.Proven && e.Prov.Extractor != provExtractor:
			t.Errorf("edge %s is proven by %v, want the index", e.Key(), e.Prov)
		case (e.Pred == graph.Declares || e.Pred == graph.Contains || e.Pred == graph.Calls) && e.Tier != graph.Proven:
			t.Errorf("edge %s is %s, want proven", e.Key(), e.Tier)
		}
	}
	for _, id := range []graph.ID{"type:src/store.Sink", "class:src/store.Store", "method:src/store.Store.write",
		"method:src/store.Store.size", "func:src/store.open", "func:src/use.run"} {
		if id = "sym:ts:packages/api:" + id; !declared[id] {
			t.Errorf("no node %s", id)
		}
	}
	b, err := json.Marshal(recs)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("SECRETWORD")) {
		t.Error("a record holds the documentation the index keeps of a symbol")
	}

	// The same workspace with one file edited since.
	at := map[string]string{Sidecar: string(index)}
	for _, rel := range append([]string{"packages/api/package.json", "packages/web/package.json"}, files...) {
		b, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		at[rel] = string(b)
	}
	if _, refused := extract(t, repo(t, at), files); len(refused) > 0 {
		t.Fatalf("premise: the copy, not yet edited, is refused %v", refused)
	}
	at[store] = "// note\n" + at[store]
	recs, refused = extract(t, repo(t, at), files)
	if len(refused) != 1 || refused[0].Path != store || refused[0].Reason != staleReason {
		t.Errorf("refused %v, want %s as stale", refused, store)
	}
	got := edges(recs, uses...)
	if want := "api:func:src/use.run calls api:func:src/store.open algorithmic argc=0 line=4"; !strings.Contains(got, want) {
		t.Errorf("no edge %q into the edited file, by its name, in\n%s", want, got)
	}
	if strings.Contains(got, "src/store.open calls") {
		t.Errorf("a call out of the edited file is told as known:\n%s", got)
	}
}

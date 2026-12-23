package index

import (
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/scip"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
)

// TestBuild_PyProducerIsTheReadersOwn: the producer string Build writes
// for py is the one pylite's resolver states (Producer), which a hook
// compares with the header's (lang.Registry, Unindexed), and it is the
// provenance of every symbol pylite wrote. Break: write another string in
// the header, and every .py edit under an index this build wrote says the
// unindexed line; or state one the records do not carry, and a new version
// of the records reads as the old.
func TestBuild_PyProducerIsTheReadersOwn(t *testing.T) {
	root := filepath.Join(t.TempDir(), "r")
	put(t, filepath.Join(root, "py", "app.py"), "def run():\n    return 1\n")
	r, err := Build(root, "c1", pyUnit)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := r.Header.Producers[pylite.Lang]
	if !ok {
		t.Fatalf("the header's producers %v name no %s producer; want the one its records carry", r.Header.Producers, pylite.Lang)
	}
	v, ok := any(pylite.Resolver{}).(interface{ Producer() string })
	if !ok {
		t.Fatal("pylite.Resolver states no producer string (no Producer method)")
	}
	if want := v.Producer(); got != want {
		t.Errorf("Build wrote py producer %q; the reader states %q", got, want)
	}
	syms := 0
	for _, n := range r.Store.Nodes(graph.RevCommit("c1")) {
		if n.Kind != "sym" {
			continue
		}
		syms++
		if p := n.Prov.Extractor + "/" + n.Prov.Version; p != v.Producer() {
			t.Errorf("%s is by %q; the reader states %q", n.ID, p, v.Producer())
		}
	}
	if syms == 0 {
		t.Error("premise: Build wrote no symbol")
	}
}

// TestProducerOf_AReaderOverAnotherIsNamedByItsOwnString: package scip's
// records carry two extractors, its own and treesit's, and with no SCIP
// index beside the source they carry treesit's alone. The header names the
// string the reader states, since that is the one a hook compares
// (lang.Registry, Unindexed), and no producer where nothing was written.
// Break: name the first record's extractor, and every edit under an index
// this build wrote says the unindexed line, which indexing again never ends.
func TestProducerOf_AReaderOverAnotherIsNamedByItsOwnString(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "u", "a.ts"), "export function total(n: number) {\n  return n\n}\n")
	r := scip.Resolver{Resolver: treesit.Resolver{Of: "ts", Units: []string{"u"}}}
	recs, err := r.Extract(root, []string{"u/a.ts"}, graph.RevCommit("c1"))
	if err != nil || len(recs) == 0 {
		t.Fatalf("premise: Extract = %d records, %v", len(recs), err)
	}
	if got, ok := producerOf(r, recs); !ok || got != r.Producer() {
		t.Errorf("producerOf = %q, %v; the reader states %q", got, ok, r.Producer())
	}
	if got, ok := producerOf(r, nil); ok {
		t.Errorf("producerOf of no record = %q; want none", got)
	}
}

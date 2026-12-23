package graphtest

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/gopg"
)

// agentKeys are the Claude Code payload names no core package may read:
// an adapter's words (internal/hookio) that a core read would bind the
// engine to one agent (R12, AD9).
var agentKeys = []string{"tool_input", "transcript_path", "hook_event_name"}

// corePackages are the trees the tripwire covers, relative to the module
// root, each with every directory below it but the adapters.
var corePackages = []string{
	"internal/graph", "internal/verify", "internal/learn", "internal/trace", "internal/events",
	"internal/gad", "internal/wrap", "internal/xray", "internal/ui",
}

// unlanded are the core packages the tree may not hold yet. A package of
// corePackages that is not among them and holds no file is one the tripwire
// lost, by a rename or a move.
var unlanded = []string{"internal/xray", "internal/ui"}

// adapters are the directories where one agent's words belong, by name: a
// new agent's adapter joins the list on purpose, and until it does, a key in
// it is a key in the core. internal/hookio is the first agent's own, so it
// is one for an import, though the walk of the core never enters it.
var adapters = []string{
	"internal/trace/claudecode", "internal/trace/codex", "internal/trace/cursor", "internal/trace/gemini",
	"internal/hookio", "internal/hookio/codex", "internal/hookio/cursor", "internal/hookio/gemini",
}

// tables are the core packages whose one job is to list every adapter, so a
// caller of theirs names no agent. A table may import adapters and is read for
// an agent's keys like any other core package.
var tables = []string{"internal/trace/readers"}

// owedImports are the imports of an adapter a core file still holds, each
// "<file> <adapter>" with the change that takes it out. One whose file no
// longer holds it fails the test, so no row outlives its import; a file the
// tree does not hold is one that has not landed.
var owedImports = map[string]string{
	"internal/xray/session.go internal/trace/claudecode": "a table of trace readers, so xray names no agent (spec S4 of the 2026-12 sprint)",
}

// coreScan is what the tripwire found under one root: the files read of each
// core package, each place an agent's word stands in the core, and the
// imports of owedImports it met.
type coreScan struct {
	files map[string]int
	sites []string
	owed  map[string]bool
}

// scanCore reads every non-test Go file of the core under root. A core
// package root does not hold has no files, and is no error.
func scanCore(root string) (coreScan, error) {
	sc := coreScan{files: map[string]int{}, owed: map[string]bool{}}
	fset := token.NewFileSet()
	for _, pkg := range corePackages {
		top := filepath.Join(root, filepath.FromSlash(pkg))
		if _, err := os.Stat(top); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if d.Name() == "testdata" || slices.Contains(adapters, rel) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			af, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			sc.files[pkg]++
			sc.file(fset, rel, af)
			return nil
		})
		if err != nil {
			return sc, err
		}
	}
	return sc, nil
}

// file enters what one core file holds of an agent's: an import of an
// adapter, or a key in a string.
func (sc *coreScan) file(fset *token.FileSet, rel string, af *ast.File) {
	for _, im := range af.Imports {
		path, _ := strconv.Unquote(im.Path.Value)
		for _, a := range adapters {
			if !strings.HasSuffix(path, "/"+a) || slices.Contains(tables, filepath.ToSlash(filepath.Dir(rel))) {
				continue
			}
			if _, ok := owedImports[rel+" "+a]; ok {
				sc.owed[rel+" "+a] = true
				continue
			}
			sc.sites = append(sc.sites, fmt.Sprintf("%s imports the agent adapter %s", rel, a))
		}
	}
	ast.Inspect(af, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			s = lit.Value
		}
		for _, k := range agentKeys {
			if strings.Contains(s, k) {
				sc.sites = append(sc.sites, fmt.Sprintf("%s:%d holds the agent key %q", rel, fset.Position(lit.Pos()).Line, k))
			}
		}
		return true
	})
}

// TestCore_NoAgentKeys (W-M1.7, R12, AC-X.2): no non-test Go file under the
// core trees, at any depth, imports an agent's adapter or holds an agent key
// in a string literal. The baseline at 8593061d was zero, so the test is
// strict, not a ratchet; the imports still owed are named, one by one.
func TestCore_NoAgentKeys(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := scanCore(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sc.sites {
		t.Error(s)
	}
	checked := 0
	for _, pkg := range corePackages {
		checked += sc.files[pkg]
		if sc.files[pkg] == 0 && !slices.Contains(unlanded, pkg) {
			t.Errorf("no file of %s was checked; the tripwire lost the package", pkg)
		}
	}
	if checked < 30 {
		t.Fatalf("%d core files checked; want the core trees", checked)
	}
	for row, why := range owedImports {
		file, _, _ := strings.Cut(row, " ")
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); err == nil && !sc.owed[row] {
			t.Errorf("%q is no longer imported (%s): take its row out of owedImports", row, why)
		}
	}
}

// TestCore_AKeyBelowACorePackageIsCaught: the tripwire over a tree with a key
// planted in a directory of each core package, in an adapter no list names
// and in each adapter that one does. Every planted key of the core is a
// site, the unnamed adapter's too, and none of a named adapter's is; a table
// may import an adapter and still hold no key; a core package the tree does
// not hold is no error.
func TestCore_AKeyBelowACorePackageIsCaught(t *testing.T) {
	root := t.TempDir()
	plant := func(dir, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(dir))
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "x.go"), []byte("package x\n\n"+body+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const key = `var k = "tool_input"`
	var want []string
	for _, pkg := range corePackages {
		if pkg == "internal/ui" {
			continue // not in this tree
		}
		plant(pkg+"/deep/er", key)
		want = append(want, pkg+`/deep/er/x.go:3 holds the agent key "tool_input"`)
	}
	plant("internal/trace/newagent", key)
	want = append(want, `internal/trace/newagent/x.go:3 holds the agent key "tool_input"`)
	for _, a := range adapters {
		plant(a, key)
	}
	plant("internal/gad/payload", `import _ "example.com/m/internal/hookio/codex"`)
	want = append(want, "internal/gad/payload/x.go imports the agent adapter internal/hookio/codex")
	for _, tb := range tables {
		plant(tb, `import _ "example.com/m/internal/trace/codex"`+"\n\n"+key)
		want = append(want, tb+`/x.go:5 holds the agent key "tool_input"`)
	}

	sc, err := scanCore(root)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(want)
	slices.Sort(sc.sites)
	if !slices.Equal(sc.sites, want) {
		t.Errorf("sites:\n%s\nwant:\n%s", strings.Join(sc.sites, "\n"), strings.Join(want, "\n"))
	}
}

// TestPredicates_EveryStoreEdgeListed (W-M1.7, AC-X.5): every edge each
// producer writes carries a predicate of the closed vocabulary: the
// specimen (pylite), the shapes fixture (gopg) and a knowledge row's
// records.
func TestPredicates_EveryStoreEdgeListed(t *testing.T) {
	sp := New(t)
	edges := sp.Store.Edges(graph.RevCommit(Commit))
	shapes, err := filepath.Abs(filepath.Join("..", "lang", "gopg", "testdata", "shapes"))
	if err != nil {
		t.Fatal(err)
	}
	recs, err := gopg.Resolver{}.Extract(shapes, nil, graph.RevCommit("c1"))
	if err != nil {
		t.Fatal(err)
	}
	row := knowledge.Row{Schema: knowledge.Schema, ID: "B1", Kind: knowledge.KindLesson, Title: "t", Status: knowledge.StatusCandidate,
		Tier: knowledge.TierInferred, AppliesTo: []string{string(graph.GlobalID("r", "file:a.py"))}}
	recs = append(recs, knowledge.Records([]knowledge.Row{row}, "r", graph.RevCommit("c1"))...)
	for _, r := range recs {
		if r.Edge != nil {
			edges = append(edges, *r.Edge)
		}
	}
	if len(edges) < 20 {
		t.Fatalf("%d edges; want the three producers' edges", len(edges))
	}
	seen := map[graph.Pred]int{}
	for _, e := range edges {
		seen[e.Pred]++
		if !graph.IsPredicate(e.Pred) {
			t.Errorf("edge %s -%s-> %s: predicate outside graph.Predicates", e.Src, e.Pred, e.Dst)
		}
	}
	for _, p := range []graph.Pred{graph.Calls, graph.MayCall, graph.AppliesTo} {
		if seen[p] == 0 {
			t.Errorf("no %s edge among the producers' records", p)
		}
	}
}

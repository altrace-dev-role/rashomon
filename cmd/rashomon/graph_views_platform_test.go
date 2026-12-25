package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/platform"
)

func writePgraphSymbols(t *testing.T, root string, rows []string) {
	t.Helper()
	writePgraphSync(t, root, nil, rows)
}

// writePgraphSync writes a pgraph sync under root: a digests file of
// digestRows ("package path sha256"), a symbols file of rows chained to it,
// an empty log, and the walk file that vouches for the three. A package is
// in the index read from the sync only where a digest row names a file of
// it: with no digest row the sync's symbols are places and no node.
func writePgraphSync(t *testing.T, root string, digestRows, rows []string) {
	t.Helper()
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	logData := platform.LogHeader + "\n"
	digData := platform.DigestsHeader + "\n"
	for _, r := range digestRows {
		digData += r + "\n"
	}
	symData := platform.SymbolsHeader + "\ndigests\t" + sum(digData) + "\n" + strings.Join(rows, "\n") + "\n"
	walkData := "pgraph-walk v0\nwalk\t" + sum("w") + "\nlog\t" + sum(logData) + "\ndigests\t" + sum(digData) + "\nsymbols\t" + sum(symData) + "\n"

	dir := filepath.Join(root, ".pgraph")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"pgraph.log":     logData,
		"pgraph.digests": digData,
		"pgraph.symbols": symData,
		"pgraph.walk":    walkData,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPL8_GraphImpactUsesPlatformResolveWhenSynced(t *testing.T) {
	// 1. Unique synced Go symbol not yet in the graph index names its synced location.
	dir := t.TempDir()
	webProject(t, dir, true)
	writePgraphSymbols(t, dir, []string{
		"func:example.com/m/a.SyncedOnly\texample.com/m/a\ta/a.go\t12\tdoc",
	})
	_, errs, code := said(t, "graph", "impact", "SyncedOnly", dir)
	if code != exitFail {
		t.Fatalf("exit %d, want fail", code)
	}
	has(t, errs, "pgraph sync has func:example.com/m/a.SyncedOnly at a/a.go:12; run rashomon graph index")

	// 2. Ambiguous name with >10 synced candidates lists all of them via platform.Resolve.
	dir2 := t.TempDir()
	files := map[string]string{}
	var symRows []string
	for i := range 12 {
		pkg := fmt.Sprintf("p%02d", i)
		files[pkg+"/go.mod"] = fmt.Sprintf("module example.com/m/%s\n\ngo 1.25\n", pkg)
		files[pkg+"/do.go"] = fmt.Sprintf("package %s\n\nfunc Do() {}\n", pkg)
		symRows = append(symRows, fmt.Sprintf("func:example.com/m/%s.Do\texample.com/m/%s\t%s/do.go\t3\tdoc", pkg, pkg, pkg))
	}
	putFiles(t, dir2, files)
	writePgraphSymbols(t, dir2, symRows)
	_, errs, code = said(t, "graph", "impact", "Do", dir2)
	if code != exitFail {
		t.Fatalf("Do: exit %d, want fail", code)
	}
	for i := range 12 {
		want := fmt.Sprintf("p%02d", i)
		if !strings.Contains(errs, want) {
			t.Errorf("missing candidate %s in refusal:\n%s", want, errs)
		}
	}

}

// pl8Twelve is a project of twelve packages, p00 to p11, each a module of its
// own declaring func Do, synced: the sync's symbols file names all twelve,
// and its digests file names each package's one file. The Go reader takes a
// synced root's packages from the digests (gopg's mapper: a package's
// directory is its first file's), so with the file named the index holds
// sym:go:pNN:func:Do for each, and with none it would hold the twelve units
// and no symbol. onlySynced is more rows of the symbols file, of packages no
// digest row names: symbols the sync holds and the index has no node for.
func pl8Twelve(t *testing.T, onlySynced ...string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{}
	var digRows, symRows []string
	for i := range 12 {
		pkg := fmt.Sprintf("p%02d", i)
		src := fmt.Sprintf("package %s\n\nfunc Do() {}\n", pkg)
		files[pkg+"/go.mod"] = fmt.Sprintf("module example.com/m/%s\n\ngo 1.25\n", pkg)
		files[pkg+"/do.go"] = src
		sum := sha256.Sum256([]byte(src))
		digRows = append(digRows, fmt.Sprintf("example.com/m/%s\t%s/do.go\t%s", pkg, pkg, hex.EncodeToString(sum[:])))
		symRows = append(symRows, fmt.Sprintf("func:example.com/m/%s.Do\texample.com/m/%s\t%s/do.go\t3\tdoc", pkg, pkg, pkg))
	}
	putFiles(t, dir, files)
	writePgraphSync(t, dir, digRows, append(symRows, onlySynced...))
	return dir
}

// TestPL8_MoreFromPlatformComparesRealGraphIDs (PL8-1): the index names a
// symbol sym:<lang>:<dir>:<kind>:<Name> (graph.SymID, as gopg writes it) and
// the sync names it <kind>:<import path>.<Name>, so the ten nodes the refusal
// lists are told from the sync's twelve by kind, name and the path's end, and
// exactly the two not listed are added. Premise: the ids are the ones the
// index holds for this project. Break: compare the two ids as text, which
// matched none and listed all twelve again.
func TestPL8_MoreFromPlatformComparesRealGraphIDs(t *testing.T) {
	dir := pl8Twelve(t)
	rg, err := graphAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ten []graph.ID
	for i := range 10 {
		id := graph.ID(fmt.Sprintf("sym:go:p%02d:func:Do", i))
		if _, ok := rg.s.Node(id, rg.rev); !ok {
			_, ierr := rg.impact("Do")
			t.Fatalf("premise: the index holds no node %s (%v)", id, ierr)
		}
		ten = append(ten, id)
	}
	extra := rg.moreFromPlatform("Do", ten)
	if want := []string{"func:example.com/m/p10.Do", "func:example.com/m/p11.Do"}; !slices.Equal(extra, want) {
		t.Errorf("moreFromPlatform = %v, want exactly %v", extra, want)
	}

	// A node of another kind, another name or another directory is no
	// candidate's, and one node accounts for one candidate.
	for _, c := range []struct {
		id   graph.ID
		cand string
		want bool
	}{
		{"sym:go:p00:func:Do", "func:example.com/m/p00.Do", true},
		{"sym:go:svc/p00:func:Do", "func:example.com/m/svc/p00.Do", true},
		{"sym:go:p00:method:T.Do", "method:example.com/m/p00.T.Do", true},
		{"sym:go:p00:func:Do", "method:example.com/m/p00.Do", false},
		{"sym:go:p00:func:Do", "func:example.com/m/p00.Undo", false},
		{"sym:go:p00:func:Do", "func:example.com/m/xp00.Do", false},
		{"sym:go:.:func:Do", "func:example.com/m.Do", false},
		{"file:p00/do.go", "func:example.com/m/p00.Do", false},
	} {
		if got := hasCandidate(c.id, c.cand); got != c.want {
			t.Errorf("hasCandidate(%s, %s) = %v, want %v", c.id, c.cand, got, c.want)
		}
	}
	both := rg.moreFromPlatform("Do", []graph.ID{"sym:go:p00:func:Do", "sym:go:p00:func:Do"})
	if len(both) != 11 {
		t.Errorf("one node listed twice left %d candidates, want the eleven it is not", len(both))
	}
}

// TestPL8_TheRefusalStillCountsWhatTheSyncDoesNotHold (PL8-1): the sync holds
// one language's symbols, so the candidates it adds are not all the refusal
// cut. With five nodes cut, two of them the sync's, the text names those two
// as the sync's ids and still says three more are unnamed. Before, any
// candidate from the sync dropped the count. With none of the cut nodes the
// sync's, the count is whole, as it was.
func TestPL8_TheRefusalStillCountsWhatTheSyncDoesNotHold(t *testing.T) {
	dir := pl8Twelve(t)
	rg, err := graphAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ten, twelve []graph.ID
	for i := range 12 {
		id := graph.ID(fmt.Sprintf("sym:go:p%02d:func:Do", i))
		if twelve = append(twelve, id); i < 10 {
			ten = append(ten, id)
		}
	}
	text := rg.nameRefused("Do", &engine.NameRefused{Name: "Do", Near: ten, More: 5}).Error()
	for _, want := range []string{"sym:go:p09:func:Do", "by its own ids", "func:example.com/m/p10.Do", "func:example.com/m/p11.Do", "\n  and 3 more"} {
		if !strings.Contains(text, want) {
			t.Errorf("the refusal lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "func:example.com/m/p00.Do") {
		t.Errorf("the refusal names p00 again by the sync's id:\n%s", text)
	}
	whole := rg.nameRefused("Do", &engine.NameRefused{Name: "Do", Near: twelve, More: 4}).Error()
	if !strings.Contains(whole, "\n  and 4 more") || strings.Contains(whole, "by its own ids") {
		t.Errorf("with every candidate of the sync listed, the refusal is not the list and its count:\n%s", whole)
	}
}

// TestPL8_ASyncIdThatIsNoCutNodeLeavesTheCount (PL8-1, W8-C): the refusal's
// count is of the index's nodes it did not list, and the sync may hold a
// symbol the index has no node for (one declared since the index was made).
// Its id is a line more and none of the nodes cut, so it leaves the count as
// it was. Five nodes cut and the sync adding three ids, two of them nodes of
// the index: three are unnamed still. Before, every id the sync added left
// the count, and the text said two. A node the refusal lists is none of the
// cut either. Break: take len(extra) from the count.
func TestPL8_ASyncIdThatIsNoCutNodeLeavesTheCount(t *testing.T) {
	const p12 = "func:example.com/m/p12.Do"
	dir := pl8Twelve(t, p12+"\texample.com/m/p12\tp12/do.go\t3\tdoc")
	rg, err := graphAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	var twelve []graph.ID
	for i := range 12 {
		twelve = append(twelve, graph.ID(fmt.Sprintf("sym:go:p%02d:func:Do", i)))
	}
	ten := twelve[:10]
	extra := rg.moreFromPlatform("Do", ten)
	if want := []string{"func:example.com/m/p10.Do", "func:example.com/m/p11.Do", p12}; !slices.Equal(extra, want) {
		t.Fatalf("premise: the sync adds %v, want %v", extra, want)
	}
	if _, ok := rg.s.Node("sym:go:p12:func:Do", rg.rev); ok {
		t.Fatal("premise: the index holds a node for p12, which only the sync should")
	}
	for _, c := range []struct {
		near []graph.ID
		want int
	}{{ten, 2}, {twelve[:11], 1}, {twelve, 0}} {
		if got := rg.cutNamed("Do", extra, c.near); got != c.want {
			t.Errorf("with %d nodes listed, %d of the sync's ids are cut nodes, want %d", len(c.near), got, c.want)
		}
	}
	text := rg.nameRefused("Do", &engine.NameRefused{Name: "Do", Near: ten, More: 5}).Error()
	for _, want := range []string{"func:example.com/m/p10.Do", "func:example.com/m/p11.Do", p12, "\n  and 3 more"} {
		if !strings.Contains(text, want) {
			t.Errorf("the refusal lacks %q:\n%s", want, text)
		}
	}
	// The one id the sync adds is no node: the count is whole.
	only := rg.nameRefused("Do", &engine.NameRefused{Name: "Do", Near: twelve, More: 4}).Error()
	if !strings.Contains(only, p12) || !strings.Contains(only, "\n  and 4 more") {
		t.Errorf("with the sync adding one id that is no node, the refusal is not that id and the whole count:\n%s", only)
	}
}

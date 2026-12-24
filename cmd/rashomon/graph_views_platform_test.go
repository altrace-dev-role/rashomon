package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/platform"
)

func writePgraphSymbols(t *testing.T, root string, rows []string) {
	t.Helper()
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	logData := platform.LogHeader + "\n"
	digData := platform.DigestsHeader + "\n"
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

	// 3. When engine.Impact caps shownNear at 10, moreFromPlatform returns the remaining 2.
	rg := readGraph{impactView: impactView{root: dir2}}
	var ten []graph.ID
	for i := range 10 {
		ten = append(ten, graph.ID(fmt.Sprintf("sym:go:p%02d:func:example.com/m/p%02d.Do", i, i)))
	}
	extra := rg.moreFromPlatform("Do", ten)
	if len(extra) != 2 || !strings.Contains(extra[0], "p10") || !strings.Contains(extra[1], "p11") {
		t.Errorf("moreFromPlatform returned %v, want p10 and p11", extra)
	}
}

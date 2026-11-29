package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// pyPlatformRead is StopInput.PyPlatform (parity row 6): the Python unit of
// each written path, placed under root, by the graph index at or above root
// and its own claim rule (index.UnitOf), as stopUnitOf maps a path; one
// family per unit, sorted by Package, the unit's local id. Dir is the
// unit's directory and ModuleDir its project's (pylite.ProjectDir), both
// relative to root, "." where one lies at or above it. Facts is FactsStale:
// the session wrote the unit's files after the index read them, and no hash
// is kept. Tests is true: the rows are judged only under a pytest gate. None
// where no index is found, its configuration does not read, or it holds no
// Python unit. It reads the configuration alone, never the graph.
func pyPlatformRead(root string, written []string) []verify.PlatformFamily {
	at := graph.FindIndex(root)
	if at == "" {
		return nil
	}
	c, err := index.ReadConfig(at)
	if err != nil {
		return nil
	}
	units := map[string]pylite.Unit{}
	for _, u := range c.Units {
		if u.Lang == pylite.Lang {
			units[u.Path] = pylite.Unit{Path: u.Path, ModRoot: u.ModRoot}
		}
	}
	if len(units) == 0 {
		return nil
	}
	unit, err := index.UnitOf(c)
	if err != nil {
		return nil
	}
	prefix := string(graph.UnitID(pylite.Lang, ""))
	seen := map[string]bool{}
	var out []verify.PlatformFamily
	for _, rel := range written {
		under, err := filepath.Rel(at, filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || !filepath.IsLocal(under) {
			continue
		}
		id, ok := unit(at, filepath.ToSlash(under))
		p, isPy := strings.CutPrefix(string(id), prefix)
		u, known := units[p]
		if !ok || !isPy || !known || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, verify.PlatformFamily{Package: string(id), Dir: rootRel(at, root, u.Path),
			ModuleDir: rootRel(at, root, pylite.ProjectDir(u)), Facts: verify.FactsStale, Tests: true, Lang: verify.PlatformPython})
	}
	slices.SortFunc(out, func(a, b verify.PlatformFamily) int { return strings.Compare(a.Package, b.Package) })
	return out
}

// rootRel is p, a slash path relative to the index root at, made relative
// to root and slash-separated: "." where p is root or lies above it.
func rootRel(at, root, p string) string {
	r, err := filepath.Rel(root, filepath.Join(at, filepath.FromSlash(p)))
	if err != nil || !filepath.IsLocal(r) {
		return "."
	}
	return filepath.ToSlash(r)
}

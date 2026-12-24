package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The Python platform read (parity row 6) over configurations written by
// hand, each beside an empty graph.jsonl: FindIndex stats that file, and
// pyPlatformRead reads the configuration alone, never the graph.

// row6Family is the family pyPlatformRead gives for the unit at unit,
// relative to the index, with dir and mod its folder and its project's,
// relative to the root the Stop gave.
func row6Family(unit, dir, mod string) verify.PlatformFamily {
	return verify.PlatformFamily{Package: string(graph.UnitID(pylite.Lang, unit)), Dir: dir, ModuleDir: mod,
		Facts: verify.FactsStale, Tests: true, Lang: verify.PlatformPython}
}

// row6Index is a folder holding an index: an empty graph.jsonl, and config
// as its configuration.
func row6Index(t *testing.T, config string) string {
	t.Helper()
	return setupTree(t, map[string]string{graph.GraphFile: "", index.ConfigFile: config})
}

// TestROW6_PyPlatformReadFamilies: one family per unit a written path is
// in, the unit whose path is the path's longest prefix, sorted by Package,
// the unit's id relative to the index; its folder and its project's are
// relative to the root, "." at or above it. A path in no unit, a file
// pylite does not claim and a Go unit's file give none. Break: place Dir
// or ModuleDir relative to the index, not the root, and the index above
// the root reads svc/src/app and svc.
func TestROW6_PyPlatformReadFamilies(t *testing.T) {
	const twoUnits = `{"units":[{"path":"svc/src/app","mod_root":"svc/src","modules":["app"],"lang":"py"},` +
		`{"path":"src/core","mod_root":"src","modules":["core"],"lang":"py"}]}`
	const nested = `{"units":[{"path":"src/app","mod_root":"src","modules":["app"],"lang":"py"},` +
		`{"path":"src/app/plugins","mod_root":"src","modules":["plugins"],"lang":"py"}]}`
	const roots = `{"units":[{"path":"services/auth","mod_root":"services/auth","modules":["auth"],"lang":"py"},` +
		`{"path":"jobs","mod_root":"","modules":["jobs"],"lang":"py"}]}`
	const mixed = `{"units":[{"path":"cmd","lang":"go"},{"path":"src/app","mod_root":"src","modules":["app"],"lang":"py"}]}`
	for _, c := range []struct {
		name, config, sub string
		written           []string
		want              []verify.PlatformFamily
	}{
		{"one unit, the index at the root", setupConfig, "",
			[]string{"src/app/core.py", "src/app/__init__.py", "README.md", "tests/test_core.py"},
			[]verify.PlatformFamily{row6Family("src/app", "src/app", ".")}},
		{"two units, sorted by Package", twoUnits, "", []string{"svc/src/app/a.py", "src/core/b.py"},
			[]verify.PlatformFamily{row6Family("src/core", "src/core", "."), row6Family("svc/src/app", "svc/src/app", "svc")}},
		{"the index above the root", twoUnits, "svc", []string{"src/app/core.py"},
			[]verify.PlatformFamily{row6Family("svc/src/app", "src/app", ".")}},
		{"nested units, the longest path", nested, "", []string{"src/app/plugins/p.py"},
			[]verify.PlatformFamily{row6Family("src/app/plugins", "src/app/plugins", ".")}},
		{"a module root at the unit, and none", roots, "", []string{"services/auth/x.py", "jobs/run.py"},
			[]verify.PlatformFamily{row6Family("jobs", "jobs", "."), row6Family("services/auth", "services/auth", "services/auth")}},
		{"a Go unit beside", mixed, "", []string{"cmd/main.go", "src/app/core.py"},
			[]verify.PlatformFamily{row6Family("src/app", "src/app", ".")}},
	} {
		got := pyPlatformRead(filepath.Join(row6Index(t, c.config), c.sub), c.written)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestROW6_PyPlatformReadNone: no family where no index is at or above the
// root, a configuration lies there with no graph.jsonl beside it, the
// configuration does not read, it holds Go units alone, or no written
// path is in a unit. TestROW6_PyPlatformReadFamilies is the control: the
// same configuration with an index gives a family. Break: read a
// configuration with no index file, and the second case gives a family.
func TestROW6_PyPlatformReadNone(t *testing.T) {
	written := []string{"src/app/core.py"}
	for _, c := range []struct {
		name    string
		files   map[string]string
		written []string
	}{
		{"no index", map[string]string{"src/app/core.py": ""}, written},
		{"a configuration with no graph.jsonl", map[string]string{index.ConfigFile: setupConfig}, written},
		{"a configuration that does not read", map[string]string{graph.GraphFile: "", index.ConfigFile: `{"units":[`}, written},
		{"Go units alone", map[string]string{graph.GraphFile: "", index.ConfigFile: `{"units":[{"path":"src","lang":"go"}]}`}, written},
		{"no written path in a unit", map[string]string{graph.GraphFile: "", index.ConfigFile: setupConfig}, []string{"tests/test_core.py", "README.md"}},
		{"nothing written", map[string]string{graph.GraphFile: "", index.ConfigFile: setupConfig}, nil},
	} {
		if got := pyPlatformRead(setupTree(t, c.files), c.written); len(got) != 0 {
			t.Errorf("%s: %+v, want none", c.name, got)
		}
	}
}

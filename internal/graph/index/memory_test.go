package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/gopg"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
	"github.com/altrace-dev-role/rashomon/internal/platform"
)

// everyReader is the reading of a repository in each language there is a
// reader for, the structural reader's among them, which Wire registers once
// it is wired for them.
func everyReader() reading {
	reg := &lang.Registry{}
	reg.Register(gopg.Resolver{})
	reg.Register(pylite.Resolver{})
	for _, l := range treesit.Langs() {
		if l != pylite.Lang {
			reg.Register(treesit.Resolver{Of: l})
		}
	}
	m := inMemory()
	m.reg = reg
	m.resolver = func(name string, c Config) (lang.Resolver, error) {
		if name == gopg.Lang || name == pylite.Lang {
			return resolverFor(name, c)
		}
		r := treesit.Resolver{Of: name}
		for _, u := range c.Units {
			if u.Lang == name {
				r.Units = append(r.Units, u.Path)
			}
		}
		return r, nil
	}
	return m
}

// eightProjects is one project of each language, each in a directory with
// the manifest its tools write, and the function or method it declares.
var eightProjects = []struct{ lang, manifest, file, text string }{
	{"go", "svc/go.mod", "svc/a.go", "package svc\n\nfunc total(n int) int { return n }\n"},
	{"py", "tool/pyproject.toml", "tool/tool/__init__.py", "def total(n):\n    return n\n"},
	{"ts", "web/package.json", "web/a.ts", "export function total(n: number) {\n  return n\n}\n"},
	{"rust", "core/Cargo.toml", "core/src/lib.rs", "pub fn total(n: u32) -> u32 {\n    n\n}\n"},
	{"java", "api/pom.xml", "api/src/A.java", "class A {\n  int total(int n) { return n; }\n}\n"},
	{"php", "shop/composer.json", "shop/a.php", "<?php\nfunction total($n) {\n  return $n;\n}\n"},
	{"ruby", "jobs/Gemfile", "jobs/a.rb", "def total(n)\n  n\nend\n"},
	{"cpp", "lib/CMakeLists.txt", "lib/a.cc", "int total(int n) {\n  return n;\n}\n"},
}

func eightFiles() map[string]string {
	files := map[string]string{}
	for _, p := range eightProjects {
		files[p.manifest], files[p.file] = "", p.text
	}
	files["svc/go.mod"] = "module example.com/svc\n"
	files["web/package.json"] = "{}"
	return files
}

// TestS18_AnyRepositoryIsReadWithNothingSetUp (S18): a repository with a
// project in each of eight languages, no configuration, no sync and no
// index, is a graph in memory: each project a unit, each file's function a
// node of it, no fact of a file proven, and nothing written under the root.
func TestS18_AnyRepositoryIsReadWithNothingSetUp(t *testing.T) {
	root := wireRoot(t, eightFiles())
	before := tree(t, root)
	r, err := everyReader().build(root, "working-tree")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Refused) != 0 || r.Files != len(eightProjects) {
		t.Errorf("%d files read, refused %v; want %d and none", r.Files, r.Refused, len(eightProjects))
	}
	rev := graph.RevCommit("working-tree")
	for _, p := range eightProjects {
		file := graph.FileID(p.file)
		found := false
		for _, e := range r.Store.Out(file, rev, graph.Declares) {
			n, ok := r.Store.Node(e.Dst, rev)
			found = found || ok && strings.HasSuffix(string(e.Dst), "total")
			if n.Tier == graph.Proven || e.Tier == graph.Proven {
				t.Errorf("%s: %s is proven", p.lang, e.Dst)
			}
		}
		if !found {
			t.Errorf("%s: %s declares no total", p.lang, p.file)
		}
		if r.Header.Producers[p.lang] == "" {
			t.Errorf("%s: the header names no producer", p.lang)
		}
	}
	if after := tree(t, root); !slices.Equal(before, after) {
		t.Errorf("the build wrote: %q; was %q", after, before)
	}
}

// tree is every path under root.
func tree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, _ os.DirEntry, err error) error {
		out = append(out, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestS18_UnitsAreFoundByTheirManifests (S18): discovery gives one unit a
// project, in the language its manifest is of, and names no unit where no
// manifest and no source is: that is ErrNoConfig, naming what was looked
// for.
func TestS18_UnitsAreFoundByTheirManifests(t *testing.T) {
	units, _, err := everyReader().discover(wireRoot(t, eightFiles()))
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, u := range units {
		got = append(got, u.Lang+" "+u.Path)
	}
	for _, p := range eightProjects {
		dir := filepath.ToSlash(filepath.Dir(p.manifest))
		if p.lang == pylite.Lang {
			dir += "/tool"
		}
		want = append(want, p.lang+" "+dir)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("units = %q\n want %q", got, want)
	}

	if units, err := DiscoverUnits(wireRoot(t, map[string]string{"README": "x"})); !errors.Is(err, ErrNoConfig) || !strings.Contains(err.Error(), "go.mod") || len(units) != 0 {
		t.Errorf("no project: %v, %v; want ErrNoConfig naming go.mod", units, err)
	}
	units, err = DiscoverUnits(wireRoot(t, eightFiles()))
	if err != nil || !slices.ContainsFunc(units, func(u Unit) bool { return u.Lang == gopg.Lang && u.Path == "svc" }) {
		t.Errorf("DiscoverUnits = %v, %v; want svc's go unit among them", units, err)
	}
}

// TestS18_AFreshGoRepositoryHasItsCalls (S18): with no sync a Go repository
// is read from its source in memory, its calls among it, and the header
// names that reader; Build, which writes the saved index, still answers
// that there is no sync.
func TestS18_AFreshGoRepositoryHasItsCalls(t *testing.T) {
	root := wireRoot(t, map[string]string{"go.mod": "module example.com/m\n", "a.go": "package m\n\nfunc A() { b() }\n\nfunc b() {}\n"})
	r, err := BuildInMemory(root, "c1")
	if err != nil {
		t.Fatal(err)
	}
	e, ok := r.Store.Edge("sym:go:.:func:A", graph.Calls, "sym:go:.:func:b", graph.RevCommit("c1"))
	if !ok || e.Tier != graph.Algorithmic {
		t.Errorf("A calls b = %+v, %v; want it, algorithmic", e, ok)
	}
	if p := r.Header.Producers[gopg.Lang]; p != "gosource/v1" {
		t.Errorf("the producer is %q; want the source reader's", p)
	}
	if _, err := Build(root, "c1", Config{Units: []Unit{{Path: ".", Lang: gopg.Lang}}}); !errors.Is(err, platform.ErrNotSynced) {
		t.Errorf("Build = %v; want ErrNotSynced", err)
	}
}

// TestS18_AConfigurationIsTheAnswerWhereThereIsOne (S18): the units a
// person declared are the units read, no other is looked for, and a
// configuration that does not read is the error, never a reason to guess.
func TestS18_AConfigurationIsTheAnswerWhereThereIsOne(t *testing.T) {
	files := eightFiles()
	files[ConfigFile] = `{"units":[{"path":"svc","mod_root":"svc","lang":"go"}]}`
	root := wireRoot(t, files)
	r, err := BuildInMemory(root, "c1")
	if err != nil || r.Files != 1 {
		t.Errorf("%d files, %v; want svc's one", r.Files, err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(ConfigFile)), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildInMemory(root, "c1"); err == nil || errors.Is(err, ErrNoConfig) {
		t.Errorf("a configuration that does not read: %v; want its error", err)
	}
}

// TestS18_AFileOfNoProjectIsNamed (S18): source that no manifest is over is
// in no unit, and what the index left out names where it is, so its absence
// is not read as there being none.
func TestS18_AFileOfNoProjectIsNamed(t *testing.T) {
	root := wireRoot(t, map[string]string{"go.mod": "module example.com/m\n", "a.go": "package m\n", "scripts/run.rb": "def go\nend\n"})
	r, err := everyReader().build(root, "c1")
	if err != nil || r.Files != 1 {
		t.Fatalf("%d files read, %v; want a.go alone", r.Files, err)
	}
	if len(r.Left) != 1 || !strings.HasPrefix(r.Left[0].Path, "scripts") || !strings.Contains(r.Left[0].Why, lang.LeftNoProject) || r.Header.LeftOut != 1 {
		t.Errorf("left out %+v, the header says %d; want scripts, for want of a project", r.Left, r.Header.LeftOut)
	}
}

// TestS18_WhatIsNotLookedAtIsNamed (S18): past its bound the walk goes no
// further, and since it goes a level at a time what is near the root is
// found first, however much one directory before it in the alphabet holds.
// Each directory not opened is named among what the index left out, and no
// file below one is read.
func TestS18_WhatIsNotLookedAtIsNamed(t *testing.T) {
	files := map[string]string{"go.mod": "module example.com/m\n", "z/z.go": "package z\n\nfunc Z() {}\n"}
	for i := range 40 {
		files[fmt.Sprintf("a/deep/d%02d/f.go", i)] = "package f\n\nfunc F() {}\n"
	}
	root := wireRoot(t, files)
	m := inMemory()
	m.most = 12
	r, err := m.build(root, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Store.Node("sym:go:z:func:Z", graph.RevCommit("c1")); !ok || r.Files != 1 {
		t.Errorf("%d files read; want z/z.go alone", r.Files)
	}
	if len(r.Left) != 40 || r.Header.LeftOut != 40 {
		t.Fatalf("%d directories left out, the header says %d; want the 40 not opened", len(r.Left), r.Header.LeftOut)
	}
	if l := r.Left[0]; l.Path != "a/deep/d00" || !strings.Contains(l.Why, "12") {
		t.Errorf("the first left out = %+v; want a/deep/d00, and the bound in why", l)
	}
	if r, err := inMemory().build(root, "c1"); err != nil || r.Files != 41 || len(r.Left) != 0 {
		t.Errorf("under the usual bound: %d files, left %v, %v; want all 41 and none", r.Files, r.Left, err)
	}
}

package pgraph

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const cm = "example.com/c"

// cacheModule is five packages: b imports a, c imports b, and a.T (a
// directory whose path a's symbols spell a prefix of) and d import nothing,
// though d's P satisfies a's interface.
var cacheModule = map[string]string{
	"go.mod":     "module " + cm + "\n\ngo 1.25.0\n",
	"a/a.go":     "package a\n\ntype I interface{ M() }\n\ntype T struct{}\n\nfunc (T) M() {}\n\nfunc New() T { return T{} }\n",
	"a/extra.go": "package a\n\nfunc Extra() { New() }\n",
	"a.T/at.go":  "package at\n\ntype Z struct{}\n\nfunc (Z) M() { N() }\n\nfunc M() { N() }\n\nfunc N() {}\n",
	"b/b.go":     "package b\n\nimport (\n\t\"fmt\"\n\n\t\"" + cm + "/a\"\n)\n\ntype W struct{ a.T }\n\nfunc G() { a.New().M(); fmt.Sprint() }\n",
	"c/c.go":     "package c\n\nimport \"" + cm + "/b\"\n\nfunc H() { b.G() }\n",
	"d/d.go":     "package d\n\ntype P struct{}\n\nfunc (*P) M() {}\n",
}

// put writes body at the slash path rel under root.
func put(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// priorSync is what a sync of progs under root leaves: its log and its
// digests, each through its stored form.
func priorSync(t *testing.T, root string, progs ...*Program) (*Log, map[string]map[string]string) {
	t.Helper()
	var l Log
	var ts []Triple
	for _, p := range progs {
		ts = append(ts, Extract(p)...)
	}
	if _, err := l.Reconcile(gotypesProducer(), progs[0].cfg.String(), "c0", ts); err != nil {
		t.Fatal(err)
	}
	stored, err := DecodeLog(l.Encode())
	if err != nil {
		t.Fatal(err)
	}
	b, err := EncodeDigests(root, progs)
	if err != nil {
		t.Fatal(err)
	}
	digests, err := DecodeDigests(b)
	if err != nil {
		t.Fatal(err)
	}
	return stored, digests
}

// sameAsExtract holds ExtractCached to Extract, triple for triple in order,
// and to the packages it may reuse.
func sameAsExtract(t *testing.T, p *Program, prev *Log, digests map[string]map[string]string, cached int) []Triple {
	t.Helper()
	want := Extract(p)
	got, st := ExtractCached(p, prev, digests)
	if !slices.Equal(got, want) {
		diffTriples(t, got, want)
		t.Errorf("ExtractCached gave %d triples, Extract %d, or another order", len(got), len(want))
	}
	if n := len(p.pkgs); st != (ExtractStats{PkgsTotal: n, PkgsCached: cached, PkgsExtracted: n - cached}) {
		t.Errorf("stats %+v, want %d of %d cached", st, cached, n)
	}
	return got
}

// TestPL6_CachedExtractionEqualsAFullOne (PF-PL6): after each edit
// ExtractCached gives Extract's bytes, and walks exactly the packages whose
// files changed and those that import them. Break: judge a package by its own
// files alone, and "a method now promoted" keeps b's call to a method T no
// longer declares; reuse a satisfaction fact where one side is clean, and
// "an interface edit" keeps d.P implementing a.I.
func TestPL6_CachedExtractionEqualsAFullOne(t *testing.T) {
	for _, c := range []struct {
		name   string
		edit   func(t *testing.T, root string)
		cached int
		now    []Triple // facts the edit makes
		gone   []Triple // facts the edit ends
	}{
		{name: "an unchanged tree", edit: func(*testing.T, string) {}, cached: 5},
		{name: "a body edit in the middle", cached: 3,
			edit: func(t *testing.T, root string) {
				put(t, root, "b/b.go", "package b\n\nimport \""+cm+"/a\"\n\ntype W struct{ a.T }\n\nfunc G() { a.Extra() }\n")
			},
			now:  []Triple{{"func:" + cm + "/b.G", Calls, "func:" + cm + "/a.Extra"}},
			gone: []Triple{{"func:" + cm + "/b.G", Calls, "func:fmt.Sprint"}}},
		{name: "a body edit no package depends on", cached: 4,
			edit: func(t *testing.T, root string) { put(t, root, "c/c.go", "package c\n\nfunc H() {}\n") },
			gone: []Triple{{"func:" + cm + "/c.H", Calls, "func:" + cm + "/b.G"}}},
		{name: "a method now promoted", cached: 2,
			edit: func(t *testing.T, root string) {
				put(t, root, "a/a.go", "package a\n\ntype I interface{ M() }\n\ntype Base struct{}\n\nfunc (Base) M() {}\n\ntype T struct{ Base }\n\nfunc New() T { return T{} }\n")
			},
			now:  []Triple{{"func:" + cm + "/b.G", Calls, "method:" + cm + "/a.Base.M"}},
			gone: []Triple{{"func:" + cm + "/b.G", Calls, "method:" + cm + "/a.T.M"}}},
		{name: "an interface edit", cached: 2,
			edit: func(t *testing.T, root string) {
				put(t, root, "a/a.go", "package a\n\ntype I interface{ M(); N() }\n\ntype T struct{}\n\nfunc (T) M() {}\n\nfunc New() T { return T{} }\n")
			},
			gone: []Triple{{"type:" + cm + "/d.P", ImplementsViaPointer, "type:" + cm + "/a.I"}}},
		{name: "a deleted file", cached: 2,
			edit: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, "a", "extra.go")); err != nil {
					t.Fatal(err)
				}
			},
			gone: []Triple{{"pkg:" + cm + "/a", Declares, "func:" + cm + "/a.Extra"}}},
		{name: "a deleted package", cached: 4,
			edit: func(t *testing.T, root string) {
				if err := os.RemoveAll(filepath.Join(root, "d")); err != nil {
					t.Fatal(err)
				}
			},
			gone: []Triple{{"pkg:" + cm + "/d", Declares, "type:" + cm + "/d.P"},
				{"type:" + cm + "/d.P", ImplementsViaPointer, "type:" + cm + "/a.I"}}},
		{name: "a new package", cached: 5,
			edit: func(t *testing.T, root string) {
				put(t, root, "e/e.go", "package e\n\ntype Q struct{}\n\nfunc (Q) M() {}\n")
			},
			now: []Triple{{"type:" + cm + "/e.Q", Implements, "type:" + cm + "/a.I"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := writeTree(t, cacheModule)
			before := loadT(t, root)
			prev, digests := priorSync(t, root, before)
			c.edit(t, root)
			old, got := set(Extract(before)), set(sameAsExtract(t, loadT(t, root), prev, digests, c.cached))
			for _, f := range c.now {
				if old[f] || !got[f] {
					t.Errorf("%v: before %v, after %v; the edit makes it", f, old[f], got[f])
				}
			}
			for _, f := range c.gone {
				if !old[f] || got[f] {
					t.Errorf("%v: before %v, after %v; the edit ends it", f, old[f], got[f])
				}
			}
		})
	}
}

// TestPL6_NothingIsReusedOnDoubt: with no log, no digests, a log that also
// holds facts of another config, or a package whose facts carry another
// extractor version, the packages in doubt are walked and the result is
// Extract's. Break: harvest by the current label alone, and the facts an
// earlier version wrote are missing from the result.
func TestPL6_NothingIsReusedOnDoubt(t *testing.T) {
	root := writeTree(t, cacheModule)
	p := loadT(t, root)
	prev, digests := priorSync(t, root, p)
	sameAsExtract(t, p, nil, digests, 0)
	sameAsExtract(t, p, prev, nil, 0)
	sameAsExtract(t, p, &Log{}, digests, 0)
	sameAsExtract(t, p, prev, digests, 5) // the control

	if _, err := prev.Reconcile(gotypesProducer(), Config{GOOS: "plan9", GOARCH: "amd64"}.String(), "c1", []Triple{tri("pkg:x", Declares, "func:x.F")}); err != nil {
		t.Fatal(err)
	}
	sameAsExtract(t, p, prev, digests, 0)

	// A log from before Reconcile moved a fact to the version that found it
	// again: d's facts under two labels.
	whole, digests := priorSync(t, root, p)
	was := "+\tpkg:" + cm + "/d\tdeclares\ttype:" + cm + "/d.P\tPROVEN\t" + p.cfg.String() + "\tc0\tgotypes@"
	if text := string(whole.Encode()); strings.Count(text, was+ExtractorVersion+"\n") == 1 {
		mixed, err := DecodeLog([]byte(strings.Replace(text, was+ExtractorVersion+"\n", was+"v1\n", 1)))
		if err != nil {
			t.Fatal(err)
		}
		sameAsExtract(t, p, mixed, digests, 4)
	} else {
		t.Fatalf("premise: no one line %q in\n%s", was, text)
	}
}

// TestPL6_EveryModuleOfASyncIsReused: a nested module's digests are named
// from the sync root and its program's files from its own, and both modules'
// packages are still reused; a resync appends nothing. Break: compare the two
// paths as they are, and no nested module's package is ever clean.
func TestPL6_EveryModuleOfASyncIsReused(t *testing.T) {
	root := twoModules(t)
	progs := []*Program{loadDepsT(t, root), loadDepsT(t, filepath.Join(root, "sub"))}
	var l Log
	if _, _, err := SyncPrograms(&l, progs, "c1"); err != nil {
		t.Fatal(err)
	}
	_, digests := priorSync(t, root, progs...)
	n := l.Len()
	r, err := SyncIncremental(&l, progs, "c2", SyncOptions{Prev: digests})
	if err != nil || r.Stats != (ExtractStats{PkgsTotal: 2, PkgsCached: 2}) || l.Len() != n {
		t.Errorf("resync: %+v %v, %d records appended; want both packages reused and none", r, err, l.Len()-n)
	}
	// Dispatch left as it is needs no dependency bodies.
	fast := []*Program{loadT(t, root), loadT(t, filepath.Join(root, "sub"))}
	if !l.HoldsDispatch(Config{}) || l.HoldsDispatch(Config{GOOS: "plan9"}) {
		t.Error("HoldsDispatch does not name the config the log was synced under")
	}
	if r, err := SyncIncremental(&l, fast, "c3", SyncOptions{Prev: digests, KeepDispatch: true}); err != nil || r.Algorithmic != (Delta{}) || l.Len() != n {
		t.Errorf("dispatch kept: %+v %v, %d records appended; want none", r, err, l.Len()-n)
	}
	if _, err := SyncIncremental(&l, fast, "c4", SyncOptions{Prev: digests}); err == nil {
		t.Error("dispatch from a program with no dependency bodies: want Dispatch's refusal")
	}
}

// TestPL6_AReplacedModuleIsNeverTakenAsFixed: a package that imports another
// module of the tree through a replace is walked, since that module's files
// are not its program's. Break: take every import outside the program as
// unchanged, and p's call keeps the method q.T no longer declares.
func TestPL6_AReplacedModuleIsNeverTakenAsFixed(t *testing.T) {
	root := writeTree(t, map[string]string{
		"go.mod":     "module example.com/r\n\ngo 1.25.0\n\nrequire example.com/s v0.0.0\n\nreplace example.com/s => ./sub\n",
		"p/p.go":     "package p\n\nimport \"example.com/s/q\"\n\nfunc F() { q.T{}.M() }\n",
		"sub/go.mod": "module example.com/s\n\ngo 1.25.0\n",
		"sub/q/q.go": "package q\n\ntype T struct{}\n\nfunc (T) M() {}\n",
	})
	prev, digests := priorSync(t, root, loadT(t, root), loadT(t, filepath.Join(root, "sub")))
	put(t, root, "sub/q/q.go", "package q\n\ntype B struct{}\n\nfunc (B) M() {}\n\ntype T struct{ B }\n")
	got := sameAsExtract(t, loadT(t, root), prev, digests, 0)
	if want := (Triple{"func:example.com/r/p.F", Calls, "method:example.com/s/q.B.M"}); !slices.Contains(got, want) {
		t.Errorf("no %v in %v", want, got)
	}
	delete(digests, "example.com/s/q") // a replaced directory no sync scanned
	sameAsExtract(t, loadT(t, root), prev, digests, 0)
}

// TestPL6_AReplacedModuleWithNoDotIsNotTheStandardLibrary: a module named with
// no dot, checked out beside the program under a directory called src, has the
// path a standard library package has in the Go root, and is walked all the
// same; the package that imports the real one alone is still reused. Break:
// tell the standard library by a path that ends in /src/ and the import path,
// and p's call keeps the method mylib.T no longer declares.
func TestPL6_AReplacedModuleWithNoDotIsNotTheStandardLibrary(t *testing.T) {
	root := writeTree(t, map[string]string{
		"src/app/go.mod":     "module example.com/r\n\ngo 1.25.0\n\nrequire mylib v0.0.0\n\nreplace mylib => ../mylib\n",
		"src/app/p/p.go":     "package p\n\nimport \"mylib\"\n\nfunc F() { mylib.T{}.M() }\n",
		"src/app/up/up.go":   "package up\n\nimport \"example.com/r/p\"\n\nfunc G() { p.F() }\n",
		"src/app/std/std.go": "package std\n\nimport \"fmt\"\n\nfunc H() { fmt.Sprint() }\n",
		"src/mylib/go.mod":   "module mylib\n\ngo 1.25.0\n",
		"src/mylib/mylib.go": "package mylib\n\ntype T struct{}\n\nfunc (T) M() {}\n",
	})
	app := filepath.Join(root, "src", "app")
	prev, digests := priorSync(t, app, loadT(t, app))
	put(t, root, "src/mylib/mylib.go", "package mylib\n\ntype B struct{}\n\nfunc (B) M() {}\n\ntype T struct{ B }\n")
	got := sameAsExtract(t, loadT(t, app), prev, digests, 1)
	if want := (Triple{"func:example.com/r/p.F", Calls, "method:mylib.B.M"}); !slices.Contains(got, want) {
		t.Errorf("no %v in %v", want, got)
	}
}

// TestPL6_TheStandardLibraryIsFoundWithNoGoRoot: the directory the load read
// package runtime from is the Go root's src, which is what a binary built with
// -trimpath goes by; and nothing lies under a root that is not known. Break:
// find none, and a release reuses no package that imports the standard library.
func TestPL6_TheStandardLibraryIsFoundWithNoGoRoot(t *testing.T) {
	p := loadT(t, writeTree(t, cacheModule))
	real, err := filepath.EvalSymlinks(loadedStd(p.pkgs))
	if err != nil {
		t.Fatal(err)
	}
	if want := stdRoot(p.pkgs); real != want || !under(want, filepath.Join(real, "fmt")) {
		t.Errorf("the load's standard library is at %q, the Go root's at %q", real, want)
	}
	if under("", real) || under(filepath.Join(real, "fmt"), filepath.Join(real, "os")) {
		t.Error("a directory lies under no root, or under another's")
	}
}

// TestPL6_OwnerPackage: an id's package is read from the right, so one whose
// path another's symbol spells is not taken for it.
func TestPL6_OwnerPackage(t *testing.T) {
	for id, want := range map[string]string{
		"pkg:example.com/m/a.b":                 "example.com/m/a.b",
		"func:example.com/m/a.b.F":              "example.com/m/a.b",
		"func:example.com/m/a.init#9f2c4a7e1b3": "example.com/m/a",
		"type:example.com/m/a.T":                "example.com/m/a",
		"method:example.com/m/a.b.T.M":          "example.com/m/a.b",
		"method:example.com/m/a.b.M":            "example.com/m/a",
		"method:M":                              "",
		"var:example.com/m/a.V":                 "",
		"":                                      "",
	} {
		if got := ownerPackage(id); got != want {
			t.Errorf("ownerPackage(%q) = %q, want %q", id, got, want)
		}
	}
}

// TestPL6_DecodeDigests: what encodeDigests writes decodes to the same
// lines, and nothing else decodes.
func TestPL6_DecodeDigests(t *testing.T) {
	a, b := sumOf("a"), sumOf("b")
	enc, err := encodeDigests([]digestLine{{"m/b", "b/b.go", b}, {"m/a", "a/a.go", a}, {"m/a", "a/z.go", b}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDigests(enc)
	want := map[string]map[string]string{"m/a": {"a/a.go": a, "a/z.go": b}, "m/b": {"b/b.go": b}}
	if err != nil || !maps.EqualFunc(got, want, maps.Equal[map[string]string, map[string]string]) {
		t.Errorf("DecodeDigests = %v, %v; want %v", got, err, want)
	}
	if got, err := DecodeDigests([]byte(DigestsHeader + "\n")); err != nil || len(got) != 0 {
		t.Errorf("a header alone = %v, %v; want no files", got, err)
	}
	head := DigestsHeader + "\n"
	for name, bad := range map[string]string{
		"empty":            "",
		"another header":   "pgraph-digests v1\nm\ta.go\t" + a + "\n",
		"no final newline": head + "m\ta.go\t" + a,
		"two fields":       head + "m\ta.go\n",
		"four fields":      head + "m\ta.go\t" + a + "\tx\n",
		"an empty field":   head + "\ta.go\t" + a + "\n",
		"a blank line":     head + "\n",
		"a short sum":      head + "m\ta.go\t" + a[:62] + "\n",
		"not hex":          head + "m\ta.go\t" + strings.Repeat("z", 64) + "\n",
		"upper-case hex":   head + "m\ta.go\t" + strings.Repeat("A", 64) + "\n",
		"a file twice":     head + "m\ta.go\t" + a + "\nm\ta.go\t" + b + "\n",
	} {
		if got, err := DecodeDigests([]byte(bad)); err == nil {
			t.Errorf("%s: decoded to %v, want an error", name, got)
		}
	}
}

// TestPL6_TreeBeforeIsTheLastWalk: Before gives back the digest the last
// sync walked where only the files the digests name were edited, added or
// deleted, and another where a go.mod, a go.sum or a file no program compiles
// changed. Break: leave the walk's other files out of it, and a dependency
// moved to another version keeps the facts of the old one.
func TestPL6_TreeBeforeIsTheLastWalk(t *testing.T) {
	files := func(m map[string]string) map[string]map[string]string {
		sums := map[string]string{}
		for rel, body := range m {
			sums[rel] = sumOf(body)
		}
		return map[string]map[string]string{"example.com/m": sums}
	}
	base := map[string]string{"go.mod": "module example.com/m\n", "a.go": "package m\n", "b.go": "package m\n\nfunc B() {}\n", "tagged.go": "//go:build never\n\npackage m\n"}
	compiled := map[string]string{"a.go": base["a.go"], "b.go": base["b.go"]}
	for _, c := range []struct {
		name string
		edit func(root string, now map[string]string)
		same bool
	}{
		{"nothing", func(string, map[string]string) {}, true},
		{"compiled files edited, added and deleted", func(root string, now map[string]string) {
			now["a.go"], now["new.go"] = "package m\n\nfunc A() {}\n", "package m\n\nfunc New() {}\n"
			put(t, root, "a.go", now["a.go"])
			put(t, root, "new.go", now["new.go"])
			delete(now, "b.go")
			if err := os.Remove(filepath.Join(root, "b.go")); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"go.mod edited", func(root string, _ map[string]string) {
			put(t, root, "go.mod", "module example.com/m\n\ngo 1.25.0\n")
		}, false},
		{"go.sum added", func(root string, _ map[string]string) { put(t, root, "go.sum", "x v1.0.0 h1:x\n") }, false},
		{"a file no program compiles edited", func(root string, _ map[string]string) {
			put(t, root, "tagged.go", "//go:build never\n\npackage m\n\nfunc X() {}\n")
		}, false},
	} {
		root := writeTree(t, base)
		was, err := WalkDigest(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		now := maps.Clone(compiled)
		c.edit(root, now)
		tree, err := WalkTree(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		if got := tree.Before(files(now), files(compiled)); (got == was) != c.same {
			t.Errorf("%s: Before gives the last walk %v, want %v", c.name, got == was, c.same)
		}
	}
}

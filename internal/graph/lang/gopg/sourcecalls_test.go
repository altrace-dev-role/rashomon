package gopg

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// callTree is one module of four packages: b and c are imported by a, c
// under another name, and d's package is not named as its directory is.
func callTree(bodies string) map[string]string {
	return map[string]string{
		"go.mod": "module example.com/m\n",
		"b/b.go": "package b\n\ntype Store struct{ Log *Log }\n\nfunc Open() *Store { return nil }\n\nfunc (s *Store) Put() {}\n\n" +
			"func (s *Store) Next() *Other { return nil }\n\ntype Other struct{}\n\nfunc (o *Other) Put() {}\n\ntype Log struct{}\n\nfunc (l Log) Line() {}\n\nvar Std = Open()\n",
		"c/c.go": "package c\n\nfunc Make() {}\n",
		"d/d.go": "package dee\n\nfunc Do() {}\n",
		"a/a.go": `package a

import (
	"fmt"
	"io"
	"iter"

	"example.com/m/b"
	see "example.com/m/c"
	"example.com/m/d"
)

type Runner interface {
	Run(n int) error
	Stopper
}

type Stopper interface{ Stop() }

type base struct{ n int }

func (b *base) Reset() {}

type Hook struct{}

func (h Hook) Fire() {}

type Box[T any] struct{ V T }

func (x Box[T]) Get() T { return x.V }

type Engine struct {
	base
	store *b.Store
	w     io.Writer
	hooks []Hook
	by    map[string]*Hook
	run   Runner
	fn    func() *Hook
	box   Box[Hook]
}

type Named = b.Store

func New() (*Engine, error) { return nil, nil }

func helper() {}

func Map[T any](xs []T) []T { return xs }

func (e *Engine) Go() {}

func (e *Engine) list() []*Engine { return nil }

var reg = &Engine{}

` + bodies}
}

// TestSource_CallsEndAtTheirDeclaration (S18): a call is an edge where the
// source says which declaration it reaches, through a local name's type, a
// field, an element or a result, and no edge where it does not: a name a
// local hides, a value of the standard library, a function a field holds.
func TestSource_CallsEndAtTheirDeclaration(t *testing.T) {
	for _, row := range []struct{ name, body, want string }{
		{"a function of the package", "func F() { helper() }", "a.func:helper"},
		{"a function of an import", "func F() { b.Open() }", "b.func:Open"},
		{"an import under another name", "func F() { see.Make() }", "c.func:Make"},
		{"a package not named as its directory", "func F() { dee.Do() }", "d.func:Do"},
		{"a generic function", "func F() { Map[int](nil); (helper)() }", "a.func:Map a.func:helper"},
		{"inside a function literal", "func F() { go func() { helper() }() }", "a.func:helper"},
		{"the receiver's method", "func (e *Engine) F() { e.Go() }", "a.method:Engine.Go"},
		{"a parameter's method", "func F(e Engine, s *b.Store) { e.Go(); s.Put() }", "a.method:Engine.Go b.method:Store.Put"},
		{"a method the embedded type declares", "func F(e *Engine) { e.Reset() }", "a.method:base.Reset"},
		{"a field's method, through two", "func F(e *Engine) { e.store.Log.Line() }", "b.method:Log.Line"},
		{"an element's method", "func F(e *Engine) { e.hooks[0].Fire() }", "a.method:Hook.Fire"},
		{"a map's element, ranged over", "func F(e *Engine) { for _, h := range e.by { h.Fire() } }", "a.method:Hook.Fire"},
		{"the first of two results", "func F() { e, err := New(); e.Go(); _ = err }", "a.func:New a.method:Engine.Go"},
		{"a result's method", "func F() { b.Open().Next().Put() }", "b.func:Open b.method:Other.Put b.method:Store.Next"},
		{"a function value's result", "func F(e *Engine) { e.fn().Fire() }", "a.method:Hook.Fire"},
		{"a literal's method", "func F() { Hook{}.Fire(); (&Engine{}).Go(); new(Engine).Reset() }", "a.method:Engine.Go a.method:Hook.Fire a.method:base.Reset"},
		{"a package variable's method", "func F() { reg.Go(); b.Std.Put() }", "a.method:Engine.Go b.method:Store.Put"},
		{"an alias's method", "func F(n *Named) { n.Put() }", "b.method:Store.Put"},
		{"an interface's method", "func F(e *Engine) { e.run.Run(1) }", "a.method:Runner.Run"},
		{"a method of an embedded interface", "func F(r Runner) { r.Stop() }", "a.method:Stopper.Stop"},
		{"a type assertion", "func F(x any) { x.(*Engine).Go(); if h, ok := x.(Hook); ok { h.Fire() } }", "a.method:Engine.Go a.method:Hook.Fire"},
		{"a type switch", "func F(x any) { switch v := x.(type) { case *Engine: v.Go(); case Hook: v.Fire(); case *b.Store, *b.Other: v.Put() } }", "a.method:Engine.Go a.method:Hook.Fire"},
		{"a declared variable", "func F() { var e, f *Engine; var s = b.Open(); e.Go(); s.Put(); _ = f }", "a.method:Engine.Go b.func:Open b.method:Store.Put"},
		{"a typed constant's method", "type K int\n\nfunc (k K) id() {}\n\nconst (\n\tone K = iota\n\ttwo\n\tthree = \"\"\n)\n\nfunc F() { two.id(); three.id() }", "a.method:K.id"},
		{"a conversion, then its method", "func F(x any) { (*Engine)(nil).Go(); Hook(x).Fire() }", "a.method:Engine.Go a.method:Hook.Fire"},

		{"an iterator's element", "func some() iter.Seq[Hook] { return nil }\n\nfunc pairs() iter.Seq2[int, *Hook] { return nil }\n\nfunc F() { for h := range some() { h.Fire() }; for _, h := range pairs() { h.Fire() } }", "a.func:pairs a.func:some a.method:Hook.Fire"},
		{"what a ranged function yields", "func (e *Engine) each(yield func(int, *b.Store) bool) {}\n\nfunc F(e *Engine) { for _, s := range e.each { s.Put() } }", "b.method:Store.Put"},
		{"a generic receiver's own", "type tree[T any] struct { top *Hook; sub *tree[T]; v T }\n\nfunc (t *tree[T]) grow() {}\n\nfunc (t *tree[T]) F() { t.sub.grow(); t.top.Fire(); t.v.Fire() }", "a.method:Hook.Fire a.method:tree.grow"},
		{"a type spelled with a type parameter", "func F[T any](x Box[T], ys []T) { x.Get(); ys[0].Fire() }", "a.method:Box.Get"},
		{"a variable of one group in the next", "func F() { var ( s = b.Open(); o = s.Next() ); o.Put() }", "b.func:Open b.method:Other.Put b.method:Store.Next"},
		{"below an embedded number", "type code uint8\n\nfunc (c code) ok() {}\n\ntype raw []byte\n\ntype in struct{ Hook }\n\ntype file struct { code; raw; in }\n\nfunc F(f file) { f.ok(); f.Fire() }", "a.method:Hook.Fire a.method:code.ok"},
		{"a type switch on its own name", "func F(r Runner) { switch r := r.(type) { case *Engine: r.Go(); case nil, Stopper: r.Run(1); default: r.Stop() } }", "a.method:Engine.Go a.method:Runner.Run a.method:Stopper.Stop"},

		{"below another project's type", "type in struct{ Hook }\n\ntype out struct { io.Writer; in }\n\nfunc F(o out) { o.Fire() }", ""},
		{"below an error", "type in struct{ Hook }\n\ntype out struct { error; in }\n\nfunc F(o out) { o.Fire() }", ""},
		{"hidden by a local", "func F() { helper := func() {}; helper() }", ""},
		{"hidden by a parameter", "func F(helper func(), b *Engine) { helper(); b.Go() }", "a.method:Engine.Go"},
		{"hidden in an inner block alone", "func F() { { helper := func() {}; helper() }; helper() }", "a.func:helper"},
		{"hidden from the next statement on", "func F(s *b.Store) { { s := s.Next(); s.Put() }; s.Put() }", "b.method:Other.Put b.method:Store.Next b.method:Store.Put"},
		{"ranged over by its own name", "func F(e *Engine) { for _, e := range e.list() { e.Go() } }", "a.method:Engine.Go a.method:Engine.list"},
		{"hidden by a type parameter", "func F[Engine interface{ Go() }](e Engine) { e.Go() }", ""},
		{"a local type of a package type's name", "func F() { type Hook struct{}; Hook{}.Fire() }", ""},
		{"a type parameter's method", "func F(e *Engine) { e.box.Get().Fire() }", "a.method:Box.Get"},
		{"another package's", "func F(e *Engine) { fmt.Println(); e.w.Write(nil); see.Absent() }", ""},
		{"a function a field holds", "func F(e *Engine) { e.fn() }", ""},
		{"a builtin and a conversion", "func F(x any) { _ = Hook(x); _ = len(\"\") }", ""},
		{"a value of no known type", "func F(x any) { x.Fire() }", ""},
		{"a constant past the values it repeats", "const (\n\tone = 1\n\ttwo, three\n)\n\nfunc F() { two.id(); three.id() }", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			nodes, edges, err := inProcess(t, plant(t, callTree(row.body)))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range edges {
				if e.Pred != graph.Calls {
					continue
				}
				src, dst := string(e.Src), strings.TrimPrefix(string(e.Dst), "sym:go:")
				if !strings.HasSuffix(src, ":F") && !strings.HasSuffix(src, ".F") {
					continue
				}
				if e.Tier != graph.Algorithmic || e.Conf >= 1 {
					t.Errorf("%s is %s at %.1f; want algorithmic below 1", dst, e.Tier, e.Conf)
				}
				if _, ok := nodes[e.Dst]; !ok {
					t.Errorf("%s has no node", dst)
				}
				got = append(got, strings.Replace(dst, ":", ".", 1))
			}
			slices.Sort(got)
			if s := strings.Join(got, " "); s != row.want {
				t.Errorf("%s\ncalls %q\n want %q", row.body, s, row.want)
			}
		})
	}
}

// TestSource_WhatMayStandBehindAnInterface (S18): a type whose methods,
// its embedded types' among them, take and give as many values as each of
// an interface's may be what a call through the interface reaches: an
// inferred resolves_to and an inferred may_call, never more. One method
// short, or one that takes another number of values, is no edge, and an
// interface holding another project's is not asked, since what it asks for
// is not in the source. A name with no capital is its own package's alone,
// so two packages' methods of one such name are not the same method.
func TestSource_WhatMayStandBehindAnInterface(t *testing.T) {
	_, edges, err := inProcess(t, plant(t, map[string]string{
		"go.mod": "module example.com/m\n",
		"api/api.go": "package api\n\nimport \"io\"\n\ntype Door interface {\n\tKnob\n\tOpen(wide bool, by int) error\n}\n\ntype Knob interface{ Turn() }\n\n" +
			"type Any interface{}\n\ntype Hid interface{ own() }\n\ntype Apart interface {\n\tio.Closer\n\tTurn()\n}\n\n" +
			"func Use(d Door, a Apart) { d.Open(true, 1); a.Turn() }\n",
		"impl/impl.go": "package impl\n\ntype base struct{}\n\nfunc (base) Turn() {}\n\ntype Good struct{ base }\n\nfunc (g *Good) Open(wide bool, by int) error { return nil }\n\n" +
			"type Short struct{}\n\nfunc (Short) Open(wide bool, by int) error { return nil }\n\n" +
			"type Odd struct{ base }\n\nfunc (Odd) Open(wide bool) error { return nil }\n\ntype Mute struct{ base }\n\nfunc (Mute) Open(wide bool, by int) {}\n\n" +
			"type Hid interface{ own() }\n\ntype Own struct{}\n\nfunc (Own) own() {}\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range edges {
		if e.Pred != graph.ResolvesTo && e.Pred != graph.MayCall {
			continue
		}
		if e.Tier != graph.Inferred || e.Conf != mayCallConf {
			t.Errorf("%s %s %s is %s at %.1f; want inferred at %.1f", e.Src, e.Pred, e.Dst, e.Tier, e.Conf, mayCallConf)
		}
		got = append(got, strings.ReplaceAll(string(e.Src)+" "+string(e.Pred)+" "+string(e.Dst), "sym:go:", ""))
	}
	slices.Sort(got)
	want := []string{
		"api:func:Use may_call impl:method:Good.Open",
		"impl:type:Good resolves_to api:type:Door",
		"impl:type:Good resolves_to api:type:Knob",
		"impl:type:Mute resolves_to api:type:Knob",
		"impl:type:Odd resolves_to api:type:Knob",
		"impl:type:Own resolves_to impl:type:Hid",
		"impl:type:base resolves_to api:type:Knob",
	}
	if !slices.Equal(got, want) {
		t.Errorf("edges:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
}

// TestSource_EmbedsAreReferences (S18): a type refers to each type of the
// repository that what it is made of embeds, a struct's and an interface's,
// a pointer's and a generic one's, and those of the type it is declared by.
// A field with a name is no embedded type.
func TestSource_EmbedsAreReferences(t *testing.T) {
	_, edges, err := inProcess(t, plant(t, map[string]string{
		"go.mod": "module example.com/m\n",
		"p/p.go": "package p\n\nimport \"io\"\n\ntype A struct{}\n\ntype B[T any] struct{}\n\ntype I interface{ M() }\n\n" +
			"type S struct {\n\t*A\n\tB[int]\n\tio.Reader\n\ti I\n}\n\ntype J interface {\n\tI\n\tio.Closer\n}\n\ntype T S\n\ntype P *S\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range edges {
		if e.Pred == graph.References {
			got = append(got, strings.ReplaceAll(string(e.Src)+" "+string(e.Dst), "sym:go:p:type:", ""))
		}
	}
	slices.Sort(got)
	if want := []string{"J I", "S A", "S B", "T A", "T B"}; !slices.Equal(got, want) {
		t.Errorf("references = %q; want %q", got, want)
	}
}

// TestSource_EachModuleNamesItsOwnPackages (S18): an import path is a
// directory of whichever module of the repository it starts with, the
// longest first, so a call crosses from one module of a repository to
// another though the second's path does not follow its directory.
func TestSource_EachModuleNamesItsOwnPackages(t *testing.T) {
	nodes, edges, err := inProcess(t, plant(t, map[string]string{
		"svc/go.mod":       "module example.com/svc\n",
		"svc/main.go":      "package main\n\nimport (\n\t\"example.com/lib/kit\"\n\t\"example.com/svc/kit\"\n)\n\nfunc main() { kit.Go() }\n",
		"svc/kit/kit.go":   "package kit\n\nfunc Go() {}\n",
		"shared/go.mod":    "module example.com/lib\n",
		"shared/kit/k.go":  "package kit\n\nfunc Go() {}\n",
		"shared/kit/k2.go": "package kit\n\nimport \"example.com/libother\"\n\nvar _ = libother.X\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, to := range []graph.ID{"unit:go:shared/kit", "unit:go:svc/kit"} {
		if _, ok := edges[key("file:svc/main.go", graph.Imports, to)]; !ok {
			t.Errorf("svc/main.go does not import %s", to)
		}
	}
	if p := nodes["unit:go:shared/kit"].Attrs["pkg"]; p != "example.com/lib/kit" {
		t.Errorf("shared/kit is package %q; want example.com/lib/kit", p)
	}
	if n := nodes["sym:go:svc:func:main"]; n.Kind != "sym" {
		t.Errorf("main has no node")
	}
}

// TestSource_AModulePathHeldTwiceIsNeithers (S18): where two directories
// say they are one module, as a fork beside its original does, which of
// them another module's import ends in is no fact of the source, so it ends
// in neither; a file of one of the two still ends in its own.
func TestSource_AModulePathHeldTwiceIsNeithers(t *testing.T) {
	const use = "import \"example.com/lib/kit\"\n\nvar _ = kit.Go\n"
	_, edges, err := inProcess(t, plant(t, map[string]string{
		"svc/go.mod":   "module example.com/svc\n",
		"svc/main.go":  "package main\n\n" + use,
		"a/go.mod":     "module example.com/lib\n",
		"a/use.go":     "package lib\n\n" + use,
		"a/kit/kit.go": "package kit\n\nfunc Go() {}\n",
		"b/go.mod":     "module example.com/lib\n",
		"b/use.go":     "package lib\n\n" + use,
		"b/kit/kit.go": "package kit\n\nfunc Go() {}\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		file, unit graph.ID
		want       bool
	}{
		{"file:svc/main.go", "unit:go:a/kit", false}, {"file:svc/main.go", "unit:go:b/kit", false},
		{"file:a/use.go", "unit:go:a/kit", true}, {"file:a/use.go", "unit:go:b/kit", false},
		{"file:b/use.go", "unit:go:a/kit", false}, {"file:b/use.go", "unit:go:b/kit", true},
	} {
		if _, ok := edges[key(c.file, graph.Imports, c.unit)]; ok != c.want {
			t.Errorf("%s imports %s: %v; want %v", c.file, c.unit, ok, c.want)
		}
	}
}

// TestSource_ReadsWhatPgraphLoads (S18): a test file, a file under
// testdata, vendor or a directory starting with _, and an init function,
// which no call can name, are in no sync and in no reading of the source;
// a file for another platform is, since which one it is for is no fact of
// the source.
func TestSource_ReadsWhatPgraphLoads(t *testing.T) {
	nodes, edges, err := inProcess(t, plant(t, map[string]string{
		"go.mod":              "module example.com/m\n",
		"p/lock_unix.go":      "//go:build unix\n\npackage p\n\nfunc lock() { one() }\n\nfunc one() {}\n\nfunc init() {}\n",
		"p/lock_windows.go":   "package p\n\nfunc lock() { two() }\n\nfunc two() {}\n\nvar _ = 1\n",
		"p/p_test.go":         "package p\n\nfunc TestP() {}\n",
		"p/testdata/x.go":     "package x\n\nfunc X() {}\n",
		"_old/o.go":           "package old\n\nfunc O() {}\n",
		"vendor/v/v.go":       "package v\n\nfunc V() {}\n",
		"p/testdatas/keep.go": "package testdatas\n\nfunc Keep() {}\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for id := range nodes {
		got = append(got, string(id))
	}
	slices.Sort(got)
	want := []string{"file:p/lock_unix.go", "file:p/lock_windows.go", "file:p/testdatas/keep.go",
		"sym:go:p/testdatas:func:Keep", "sym:go:p:func:lock", "sym:go:p:func:one", "sym:go:p:func:two",
		"unit:go:p", "unit:go:p/testdatas"}
	if !slices.Equal(got, want) {
		t.Errorf("nodes = %q\n want %q", got, want)
	}
	if n := nodes["sym:go:p:func:lock"]; n.Attrs["line"] != "5" {
		t.Errorf("lock, declared by two files, is at line %q; want the first file's, 5", n.Attrs["line"])
	}
	for _, e := range []string{
		key("file:p/lock_unix.go", graph.Declares, "sym:go:p:func:lock"), key("file:p/lock_windows.go", graph.Declares, "sym:go:p:func:lock"),
		key("sym:go:p:func:lock", graph.Calls, "sym:go:p:func:one"), key("sym:go:p:func:lock", graph.Calls, "sym:go:p:func:two"),
	} {
		if _, ok := edges[e]; !ok {
			t.Errorf("no edge %q", e)
		}
	}
}

// TestSource_AFileThatDoesNotReadIsNamed (S18): a file that does not parse
// is a refusal at its line and one that cannot be read a refusal with none,
// neither of them a zero, and the rest of the repository is read.
func TestSource_AFileThatDoesNotReadIsNamed(t *testing.T) {
	root := plant(t, map[string]string{
		"go.mod": "module example.com/m\n",
		"p/a.go": "package p\n\nfunc A() { B() }\n",
		"p/b.go": "package p\n\nfunc B( {}\n",
	})
	recs, err := Resolver{}.ExtractInProcess(root, []string{"p/a.go", "p/b.go", "p/gone.go"}, graph.RevCommit("c1"))
	var rf graph.Refusals
	if !errors.As(err, &rf) || len(rf) != 2 || rf[0].Path != "p/b.go" || rf[0].Line != 3 || rf[0].Reason == "" ||
		rf[1].Path != "p/gone.go" || rf[1].Line != 0 || strings.Contains(rf[1].Reason, root) {
		t.Fatalf("refusals = %+v (%v); want p/b.go at line 3 and p/gone.go, with no path in its reason", rf, err)
	}
	nodes, edges := split(recs)
	if _, ok := nodes["sym:go:p:func:A"]; !ok || len(nodes) != 3 {
		t.Errorf("nodes = %v; want the unit, p/a.go and A", nodes)
	}
	for k, e := range edges {
		if e.Pred == graph.Calls {
			t.Errorf("a call into the refused file: %q", k)
		}
	}
}

// TestSource_StatesItsCalls (S18): the reader states the calls it carries
// and that it proves none, so a count of them is never read as a proven
// one, and an edited file's calls are not read again.
func TestSource_StatesItsCalls(t *testing.T) {
	for _, u := range (Resolver{}).Uses() {
		if u.Extractor != srcProv.Extractor {
			continue
		}
		if !u.Carried.Has(graph.Calls) || u.Carried.Has(graph.References) || u.Proves || len(u.Edited) != 0 {
			t.Errorf("the source's uses = %+v; want calls, not proven, none read again", u)
		}
		return
	}
	t.Error("the source reader states no uses")
}

package pgraph

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// The regression tests of the Wave XI audit of this package, one per finding,
// each named by the finding's id.

// allocated is the bytes f allocates, freed since or not.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// depModule is a scanned module app that imports dep, a module beside it, and
// has the one type T of app, whose methods dep reaches by its interfaces.
func depModule(t *testing.T, dep string) *Program {
	t.Helper()
	root := writeTree(t, map[string]string{
		"app/go.mod": "module example.test/app\n\ngo 1.25.0\n\nrequire example.test/dep v0.0.0\n\nreplace example.test/dep => ../dep\n",
		"app/app.go": "package app\n\nimport \"example.test/dep\"\n\ntype T struct{}\n\nfunc (T) One()   {}\nfunc (T) Two()   {}\nfunc (T) Three() {}\n\nvar Used = dep.Used\n",
		"dep/go.mod": "module example.test/dep\n\ngo 1.25.0\n",
		"dep/dep.go": "package dep\n\nconst Used = 1\n\ntype One interface{ One() }\n\ntype Two interface{ Two() }\n\ntype Three interface{ Three() }\n" + dep,
	})
	return loadDepsT(t, filepath.Join(root, "app"))
}

func mayCallT(from, method string) Triple {
	return Triple{from, MayCall, "method:example.test/app.T." + method}
}

// TestW11_H5_ARecursiveHelperKeepsItsDispatch: a dependency's unexported
// function that is called through a func value, and by itself, had a caller
// that led nowhere, so its dispatch was credited to no one and T.One read as a
// method nothing calls. It is the package's, as it is for a function with no
// static call, whether the cycle is of one function or two, and for a helper
// only the cycle reaches. Break: drop the fallback in callers.
func TestW11_H5_ARecursiveHelperKeepsItsDispatch(t *testing.T) {
	got := dispatchOf(t, depModule(t, `
var (
	ones = map[string]func(One, int){}
	twos = map[string]func(Two, int){}
	more = map[string]func(Three, int){}
)

func init() { ones["x"], twos["x"], more["x"] = rec, even, loop }

func rec(n One, d int) {
	n.One()
	if d > 0 {
		rec(n, d-1)
	}
}

func even(n Two, d int) {
	if d > 0 {
		odd(n, d-1)
	}
}

func odd(n Two, d int) {
	n.Two()
	if d > 0 {
		even(n, d-1)
	}
}

func loop(n Three, d int) {
	if d > 0 {
		leaf(n)
		loop(n, d-1)
	}
}

func leaf(n Three) { n.Three() }

func Run(k string, a One, b Two, c Three) { ones[k](a, 3); twos[k](b, 3); more[k](c, 3) }
`))
	const dep = "pkg:example.test/dep"
	diffTriples(t, got, []Triple{mayCallT(dep, "One"), mayCallT(dep, "Two"), mayCallT(dep, "Three")})
}

// TestW11_M3_AClosureInAHelperIsTheHelpersCode: the walk climbed from a closure
// to the function that holds it and then went on from the callers of the
// closure's value, which are none that is static, so what the closure
// dispatches was the package's. It is the exported function's that calls the
// helper, for a closure handed to another function, one inside another, and
// the body of a range-over-func loop, which go/ssa makes a closure. Break: walk
// on from the closure's own node.
func TestW11_M3_AClosureInAHelperIsTheHelpersCode(t *testing.T) {
	got := dispatchOf(t, depModule(t, `
func Each(xs []int, n One) { each(xs, n) }

func each(xs []int, n One) { apply(xs, func(int) { n.One() }) }

func Deep(xs []int, n Two) { deep(xs, n) }

func deep(xs []int, n Two) {
	apply(xs, func(int) { apply(xs, func(int) { n.Two() }) })
}

func apply(xs []int, f func(int)) {
	for _, x := range xs {
		f(x)
	}
}

func Range(k int, n Three) { span(k, n) }

func span(k int, n Three) {
	for range upTo(k) {
		n.Three()
	}
}

func upTo(k int) func(func(int) bool) {
	return func(yield func(int) bool) {
		for i := 0; i < k && yield(i); i++ {
		}
	}
}
`))
	const dep = "func:example.test/dep."
	diffTriples(t, got, []Triple{mayCallT(dep+"Each", "One"), mayCallT(dep+"Deep", "Two"), mayCallT(dep+"Range", "Three")})
}

// TestW11_H6_WhatGenericCodeLeavesOut holds Dispatch's doc comment to what it
// does: the three kinds of true target it says generic code can lose are lost
// here, and no boundary marks them, while the same calls outside generic code
// make their edges. It pins a known gap, not a wanted answer: a Dispatch that
// finds one of the three, or marks it, changes the comment and this test.
func TestW11_H6_WhatGenericCodeLeavesOut(t *testing.T) {
	const gp = "example.test/gen"
	p := loadDepsT(t, writeTree(t, map[string]string{
		"go.mod": "module " + gp + "\n\ngo 1.25.0\n",
		"p.go": `package p

type Handler[T any] interface{ Handle(T) }

type IntH struct{}

func (IntH) Handle(int) {}

// Run calls a method of a parameterised interface.
func Run[T any](h Handler[T], v T) { h.Handle(v) }

func RunInt(h Handler[int]) { h.Handle(1) }

type runner interface{ run() }

type job struct{}

func (job) run() {}

type task struct{}

func (task) run() {}

// wrap converts its type argument to an interface.
func wrap[T runner](x T) runner { return x }

func Wrapped() { wrap(job{}).run() }

func Plain() {
	var r runner = task{}
	r.run()
}

// Go calls a method on a type-parameter receiver.
func Go[T runner](x T) { x.run() }

func Main() { Run[int](IntH{}, 1); Go(task{}) }
`,
	}))
	got := set(dispatchOf(t, p))
	for _, want := range []Triple{
		{"func:" + gp + ".RunInt", MayCall, "method:" + gp + ".IntH.Handle"},
		{"func:" + gp + ".Plain", MayCall, "method:" + gp + ".task.run"},
	} {
		if !got[want] {
			t.Errorf("the control %v is missing, so the rest proves nothing: %v", want, got)
		}
	}
	for what, lost := range map[string]Triple{
		"a parameterised interface":      {"func:" + gp + ".Run", MayCall, "method:" + gp + ".IntH.Handle"},
		"a conversion in a generic body": {"func:" + gp + ".Wrapped", MayCall, "method:" + gp + ".job.run"},
		"a type parameter as a receiver": {"func:" + gp + ".Go", MayCall, "method:" + gp + ".task.run"},
	} {
		if got[lost] {
			t.Errorf("%s makes %v, which Dispatch's comment says it can lose: correct the comment", what, lost)
		}
	}
	if b := CallBoundaries(p); len(b) != 0 {
		t.Errorf("boundaries %+v, and Dispatch's comment says there is none", b)
	}
}

// TestW11_H4_ADigestsLineIsBoundedBeforeItIsSplit: DecodeDigests split the
// whole file at its newlines before it looked at the header, so a committed
// file of nothing else cost a hook sixteen times its size to refuse. A header
// is refused first, then a line by its length and by its count of tabs, and
// what the refusal allocates does not grow with the file. A line whose fields
// are at their cap is a digests line still. Break: split the file first.
func TestW11_H4_ADigestsLineIsBoundedBeforeItIsSplit(t *testing.T) {
	const size = 8 << 20
	for _, c := range []struct{ name, in, want string }{
		{"another header", strings.Repeat("\n", size), "bad digests header"},
		{"one long line", DigestsHeader + "\n" + strings.Repeat("x", size) + "\n", "digests line 2 is over"},
		{"a line of tabs", DigestsHeader + "\n" + strings.Repeat("\t", maxDigestBytes) + "\n", "fields, want 3"},
		{"newlines", DigestsHeader + "\n" + strings.Repeat("\n", size), "digests line 2: 1 fields"},
	} {
		in := []byte(c.in)
		var err error
		got := allocated(func() { _, err = DecodeDigests(in) })
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v; want a refusal that says %q", c.name, err, c.want)
		}
		if got > size/8 {
			t.Errorf("%s: refused after %d bytes of allocation", c.name, got)
		}
	}
	full := strings.Repeat("x", MaxFieldBytes)
	in, err := encodeDigests([]digestLine{{full, full, sumOf("x")}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeDigests(in); err != nil || got[full][full] != sumOf("x") {
		t.Errorf("fields at their cap: %v; want the one line read", err)
	}
}

// TestW11_M4_OnlyTheModuleSaysAPackageIsFixed: a path that holds "@v" was taken
// for the module cache, so a checkout under repo@v2/, or a replace that names
// ./.deps/x@v1.0.0, kept an importer's facts after the module it imports was
// edited. Break: ask the path.
func TestW11_M4_OnlyTheModuleSaysAPackageIsFixed(t *testing.T) {
	for _, c := range []struct{ app, dep, replace string }{
		{"repo@v2/app", "repo@v2/lib", "../lib"},
		{"app", "app/.deps/x@v1.0.0", "./.deps/x@v1.0.0"},
	} {
		root := writeTree(t, map[string]string{
			c.app + "/go.mod": "module example.com/r\n\ngo 1.25.0\n\nrequire example.com/x v1.0.0\n\nreplace example.com/x => " + c.replace + "\n",
			c.app + "/p/p.go": "package p\n\nimport \"example.com/x\"\n\nfunc F() { x.T{}.M() }\n",
			c.dep + "/go.mod": "module example.com/x\n\ngo 1.25.0\n",
			c.dep + "/x.go":   "package x\n\ntype T struct{}\n\nfunc (T) M() {}\n",
		})
		app := filepath.Join(root, filepath.FromSlash(c.app))
		prev, digests := priorSync(t, app, loadT(t, app))
		put(t, root, c.dep+"/x.go", "package x\n\ntype B struct{}\n\nfunc (B) M() {}\n\ntype T struct{ B }\n")
		got := set(sameAsExtract(t, loadT(t, app), prev, digests, 0))
		if want := (Triple{"func:example.com/r/p.F", Calls, "method:example.com/x.B.M"}); !got[want] {
			t.Errorf("%s: no %v", c.replace, want)
		}
	}
	for _, c := range []struct {
		name string
		mod  *packages.Module
		want bool
	}{
		{"a module by its version", &packages.Module{Path: "x", Version: "v1.0.0"}, true},
		{"one replaced by a version", &packages.Module{Path: "x", Version: "v1.0.0", Replace: &packages.Module{Path: "y", Version: "v1.2.0"}}, true},
		{"one replaced by a directory", &packages.Module{Path: "x", Version: "v1.0.0", Replace: &packages.Module{Path: "../y@v1"}}, false},
		{"the main module", &packages.Module{Path: "x", Main: true}, false},
	} {
		pk := &packages.Package{PkgPath: "x", Module: c.mod, CompiledGoFiles: []string{"/cache/x@v1.0.0/x.go"}}
		if got := fixedContent(pk, ""); got != c.want {
			t.Errorf("%s: fixed %v, want %v", c.name, got, c.want)
		}
	}
}

// TestW11_M5_TheWalkCoversWhatALoadReads: a walk covers a load whose every
// file that may change it counted. A replaced module outside the root, and a
// package in a directory the walk skips, it does not; one inside the root it
// does, and the standard library it need not. A load that was refused is asked
// the same. Break: say a replaced module's files are fixed.
func TestW11_M5_TheWalkCoversWhatALoadReads(t *testing.T) {
	const body = "package lib\n\nfunc F() {}\n"
	app := func(mod, imp string) map[string]string {
		return map[string]string{
			"app/go.mod":        "module example.com/r\n\ngo 1.25.0\n" + mod,
			"app/p/p.go":        "package p\n\nimport (\n\t\"fmt\"\n\n\tlib \"" + imp + "\"\n)\n\nfunc F() { lib.F(); fmt.Println() }\n",
			"app/testdata/t.go": body,
			"app/sub/go.mod":    "module example.com/x\n\ngo 1.25.0\n",
			"app/sub/x.go":      body,
			"lib/go.mod":        "module example.com/x\n\ngo 1.25.0\n",
			"lib/x.go":          body,
		}
	}
	const require = "\nrequire example.com/x v0.0.0\n\nreplace example.com/x => "
	for _, c := range []struct {
		name, mod, imp, dir string
		covered             bool
	}{
		{"a module outside the root", require + "../lib\n", "example.com/x", "lib/x.go", false},
		{"a module under the root", require + "./sub\n", "example.com/x", "app/sub/x.go", true},
		{"a directory the walk skips", "", "example.com/r/testdata", "app/testdata/t.go", false},
	} {
		root := writeTree(t, app(c.mod, c.imp))
		dir := filepath.Join(root, "app")
		tree, err := WalkTree(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		for what, p := range map[string]*Program{"Load": loadDepsT(t, dir), "LoadScanRoot": loadT(t, dir)} {
			if got := tree.Covers(dir, []*Program{p}); got != c.covered {
				t.Errorf("%s, %s: covered %v, want %v", c.name, what, got, c.covered)
			}
		}
		put(t, root, c.dir, "package lib\n\nfunc F() { undefined() }\n")
		_, err = Load(t.Context(), dir, Config{})
		var le *LoadError
		if !errors.As(err, &le) {
			t.Fatalf("%s, broken: %v; want a LoadError", c.name, err)
		}
		if got := tree.CoversRefusal(dir, fmt.Errorf("module .: %w", err)); got != c.covered {
			t.Errorf("%s: a refusal covered %v, want %v", c.name, got, c.covered)
		}
	}
	if !(Tree{}).CoversRefusal("/r", &LoadError{[]string{"x"}}) {
		t.Error("a refusal that read no package is not covered")
	}
}

// TestW11_M6_ANewVersionTakesOverTheFactsItConfirms: a fact that still holds
// stayed under the label of the version that first wrote it, so after a bump
// its package was walked on every sync until the log was made again. It is
// retracted and asserted under the new one, counted in both halves of the
// Delta, and the sync after that reuses every package and appends nothing.
// Break: leave the fact as it is.
func TestW11_M6_ANewVersionTakesOverTheFactsItConfirms(t *testing.T) {
	root := writeTree(t, cacheModule)
	p := loadT(t, root)
	_, digests := priorSync(t, root, p)
	facts := Extract(p)
	older, err := newProducer("gotypes", "v2", Proven)
	if err != nil {
		t.Fatal(err)
	}
	var l Log
	if _, err := l.Reconcile(older, p.cfg.String(), "c0", facts); err != nil {
		t.Fatal(err)
	}
	view := string(l.View())
	d, err := Sync(&l, p, "c1")
	if n := len(set(facts)); err != nil || d != (Delta{Asserted: n, Retracted: n}) {
		t.Errorf("the sync after the bump: %+v %v, want %d of each", d, err, n)
	}
	if string(l.View()) != view {
		t.Error("the bump changed the view")
	}
	for _, f := range l.Live() {
		if f.Extractor() != gotypesProducer().String() || f.Commit() != "c1" {
			t.Fatalf("%v is live under %s at %s", f.Triple(), f.Extractor(), f.Commit())
		}
	}
	stored, err := DecodeLog(l.Encode())
	if err != nil {
		t.Fatal(err)
	}
	sameAsExtract(t, p, stored, digests, len(p.pkgs))
	if d, err := Sync(stored, p, "c2"); err != nil || d != (Delta{}) {
		t.Errorf("the sync after that: %+v %v, want nothing", d, err)
	}
}

// TestW11_M7_TheIteratorMethodsOfReflectAreBoundaries: Seq and Seq2 call the
// function a value holds, and the two Methods yield methods by position, so
// each hides what runs from the graph as Call and Method do. Break: drop one.
func TestW11_M7_TheIteratorMethodsOfReflectAreBoundaries(t *testing.T) {
	for _, id := range []string{"method:reflect.Value.Seq", "method:reflect.Value.Seq2", "method:reflect.Value.Methods", "method:reflect.Type.Methods"} {
		if !IsReflectCallTarget(id) {
			t.Errorf("%s is no reflect call", id)
		}
	}
	p := loadT(t, writeTree(t, map[string]string{
		"go.mod": "module example.test/b\n\ngo 1.25.0\n",
		"r.go":   "package r\n\nimport \"reflect\"\n\nfunc Each(v reflect.Value) {\n\tfor range v.Seq() {\n\t}\n\tfor range v.Seq2() {\n\t}\n}\n",
	}))
	var got []string
	for _, b := range CallBoundaries(p) {
		got = append(got, b.Subject+" "+b.Target)
	}
	const each = "func:example.test/b.Each method:reflect.Value."
	if want := each + "Seq\n" + each + "Seq2"; strings.Join(got, "\n") != want {
		t.Errorf("boundaries %q, want %q", got, want)
	}
}

// TestW11_L1_ADecodedFileHoldsABoundedCountOfRecords: the bytes of a log or a
// links file were capped and its records were not, and a record of one-letter
// fields costs many times its bytes once decoded. One at the cap is read, one
// record past it is refused, and the encoder of links refuses what the decoder
// would. Break: drop a cap.
func TestW11_L1_ADecodedFileHoldsABoundedCountOfRecords(t *testing.T) {
	log, links := LogHeader+"\n", LinksHeader+"\n"
	var pairs []SymbolLink
	for _, s := range []string{"a", "b", "c", "d"} {
		if len(pairs) == 3 {
			if l, err := decodeLog([]byte(log), 3); err != nil || l.Len() != 3 {
				t.Errorf("a log at the cap: %v", err)
			}
			if got, err := decodeLinks([]byte(links), 3); err != nil || len(got) != 3 {
				t.Errorf("links at the cap: %v", err)
			}
			// A link named twice is written once, and counts once.
			if got, err := encodeLinks(append(pairs, pairs[0]), 3); err != nil || string(got) != links {
				t.Errorf("encoding links at the cap: %q, %v", got, err)
			}
		}
		log += "+\t" + s + "\tcalls\to\tPROVEN\tc\tc\tgotypes@v1\n"
		links += s + "\tc\tf\tg\n"
		pairs = append(pairs, SymbolLink{s, "c", "f", "g"})
	}
	if _, err := decodeLog([]byte(log), 3); err == nil || !strings.Contains(err.Error(), "line 5 is past the cap of 3 records") {
		t.Errorf("a log one record past the cap: %v", err)
	}
	if _, err := decodeLinks([]byte(links), 3); err == nil || !strings.Contains(err.Error(), "line 5 is past the cap of 3 links") {
		t.Errorf("links one past the cap: %v", err)
	}
	if _, err := encodeLinks(pairs, 3); err == nil || !strings.Contains(err.Error(), "over the cap of 3") {
		t.Errorf("encoding links one past the cap: %v", err)
	}
	if l, err := DecodeLog([]byte(log)); err != nil || l.Len() != 4 {
		t.Errorf("DecodeLog under its own cap: %v", err)
	}
	if got, err := DecodeLinks([]byte(links)); err != nil || len(got) != 4 {
		t.Errorf("DecodeLinks under its own cap: %v", err)
	}
}

// TestW11_L4_AFilesLinksAreResolvedOnce: Symbols resolved the links of a file's
// path once for each symbol the file declares, a dozen system calls each.
// Break: resolve it per symbol, and a file of many costs that many times over.
func TestW11_L4_AFilesLinksAreResolvedOnce(t *testing.T) {
	const n = 2000
	var b strings.Builder
	b.WriteString("package p\n\n")
	for i := range n {
		fmt.Fprintf(&b, "const C%d = %d\n", i, i)
	}
	p := loadT(t, writeTree(t, map[string]string{"go.mod": "module example.test/many\n\ngo 1.25.0\n", "p.go": b.String()}))
	if got := len(Symbols(p)); got != n {
		t.Fatalf("%d symbols, want %d", got, n)
	}
	perSymbol := testing.AllocsPerRun(3, func() { Symbols(p) }) / n
	t.Logf("%.1f allocations per symbol", perSymbol)
	if perSymbol > 12 {
		t.Errorf("%.1f allocations per symbol, want 12 at the most", perSymbol)
	}
}

// TestW11_L4_ACallSiteRepeatedMakesOneFact: Dispatch kept a fact for every
// call site and implementer and dropped the repeats at the end, so a function
// that makes one interface call many times held them all at once. The bound
// lies between the call graph alone, 33 MB here, and that with a list of
// 90,000 facts beside it. Break: collect the facts in a list.
func TestW11_L4_ACallSiteRepeatedMakesOneFact(t *testing.T) {
	const sites, types = 1500, 60
	var b strings.Builder
	b.WriteString("package p\n\ntype I interface{ M() }\n\n")
	for i := range types {
		fmt.Fprintf(&b, "type T%d struct{}\n\nfunc (T%d) M() {}\n\n", i, i)
	}
	b.WriteString("func F(i I) {\n" + strings.Repeat("\ti.M()\n", sites) + "}\n")
	p := loadDepsT(t, writeTree(t, map[string]string{"go.mod": "module example.test/sites\n\ngo 1.25.0\n", "p.go": b.String()}))
	var got []Triple
	bytes := allocated(func() { got = dispatchOf(t, p) })
	t.Logf("%d bytes for %d edges of the call graph", bytes, sites*types)
	if len(got) != types {
		t.Errorf("%d facts, want %d", len(got), types)
	}
	if bytes > 42<<20 {
		t.Errorf("%d bytes allocated, want %d at the most", bytes, 42<<20)
	}
}

// TestW11_M11_CIFuzzesEveryTarget: the Fuzz job of CI stops at this module's
// boundary, so the pgraph job runs its targets itself, and fails where it
// found fewer than there are. The number it wants is this package's count of
// them: a target added without it, or a floor lowered, fails here. Break: lower
// the floor.
func TestW11_M11_CIFuzzesEveryTarget(t *testing.T) {
	ci, err := os.ReadFile(filepath.Join("..", ".github", "workflows", "ci.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("this module is not in its repository here")
	}
	if err != nil {
		t.Fatal(err)
	}
	_, job, ok := strings.Cut(string(ci), "\n  pgraph:\n")
	if !ok {
		t.Fatal("ci.yaml has no pgraph job")
	}
	if next := regexp.MustCompile(`(?m)^  [a-z]`).FindStringIndex(job); next != nil {
		job = job[:next[0]]
	}
	floors := regexp.MustCompile(`(?m)^ +test "\$n" -ge (\d+)$`).FindAllStringSubmatch(job, -1)
	if len(floors) != 1 {
		t.Fatalf("the pgraph job states %d floors for its fuzz targets, want one", len(floors))
	}
	floor, err := strconv.Atoi(floors[0][1])
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	targets := 0
	for _, f := range files {
		targets += len(regexp.MustCompile(`(?m)^func Fuzz\w+\(`).FindAll(mustRead(t, f), -1))
	}
	if targets != floor || targets == 0 {
		t.Errorf("the pgraph job wants %d fuzz targets and this package has %d", floor, targets)
	}
}

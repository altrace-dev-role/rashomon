package gopg

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// mayCalls is, by the name of a function of package api, the methods the
// source of api.go alone says it may call, and what stands behind what.
func mayCalls(t *testing.T, src string) (calls map[string][]string, behind map[string]bool) {
	t.Helper()
	_, edges, err := inProcess(t, plant(t, map[string]string{"go.mod": "module example.com/m\n", "api/api.go": src}))
	if err != nil {
		t.Fatal(err)
	}
	calls, behind = map[string][]string{}, map[string]bool{}
	for _, e := range edges {
		src, dst := strings.TrimPrefix(string(e.Src), "sym:go:api:"), strings.TrimPrefix(string(e.Dst), "sym:go:api:")
		switch e.Pred {
		case graph.MayCall:
			calls[strings.TrimPrefix(src, "func:")] = append(calls[strings.TrimPrefix(src, "func:")], strings.TrimPrefix(dst, "method:"))
		case graph.ResolvesTo:
			behind[strings.TrimPrefix(src, "type:")+" "+strings.TrimPrefix(dst, "type:")] = true
		}
	}
	for _, to := range calls {
		slices.Sort(to)
	}
	return calls, behind
}

// TestM2_AnEmbeddedInterfacePastTheCapIsSaidNothingOf: an interface more
// than maxBehind types may stand behind is said nothing of, and so is its
// method called through an interface that embeds it. Before, the few types
// behind the larger interface were written under the embedded one's method,
// and a call of it read as reaching them alone, of hundreds. Under the cap
// the call reaches every type behind the embedded interface, not only those
// behind the larger. Break: write behind for a method the interface only
// embeds, and Shut may call F.Close.
func TestM2_AnEmbeddedInterfacePastTheCapIsSaidNothingOf(t *testing.T) {
	var b strings.Builder
	b.WriteString("package api\n\ntype Closer interface{ Close() }\n\ntype File interface {\n\tCloser\n\tRead()\n}\n\n")
	b.WriteString("type F struct{}\n\nfunc (F) Close() {}\n\nfunc (F) Read() {}\n\n")
	for k := range maxBehind + 1 {
		fmt.Fprintf(&b, "type T%03d struct{}\n\nfunc (T%03d) Close() {}\n\n", k, k)
	}
	b.WriteString("type Small interface{ M() }\n\ntype Big interface {\n\tSmall\n\tN()\n}\n\n")
	b.WriteString("type A struct{}\n\nfunc (A) M() {}\n\ntype B struct{}\n\nfunc (B) M() {}\n\nfunc (B) N() {}\n\n")
	b.WriteString("func Shut(c Closer) { c.Close() }\n\nfunc Use(f File) {\n\tf.Read()\n\tf.Close()\n}\n\nfunc Under(b Big) { b.M() }\n")
	calls, behind := mayCalls(t, b.String())
	if got := calls["Shut"]; len(got) != 0 {
		t.Errorf("Shut may call %v: a part of the %d types behind Closer, which is past the cap of %d", got, maxBehind+2, maxBehind)
	}
	if got, want := calls["Use"], []string{"F.Read"}; !slices.Equal(got, want) {
		t.Errorf("Use may call %v; want %v, and nothing through Closer", got, want)
	}
	if got, want := calls["Under"], []string{"A.M", "B.M"}; !slices.Equal(got, want) {
		t.Errorf("Under may call %v; want %v, every type behind Small", got, want)
	}
	if !behind["F File"] || behind["F Closer"] || !behind["B Big"] || !behind["A Small"] || !behind["B Small"] {
		t.Errorf("what stands behind what: F File %v, F Closer %v, B Big %v, A Small %v, B Small %v; want all but F Closer",
			behind["F File"], behind["F Closer"], behind["B Big"], behind["A Small"], behind["B Small"])
	}
}

// TestH2_MayCallsAreWrittenToABudget: each function that calls an
// interface's method may reach every method behind it, so a source of many
// such functions asked for their number times maxBehind records, with no
// end. They are written up to maxMayCalls in all, a call's whole or not at
// all, and every call after the first left out is left out. Break: drop the
// budget from reach, and the last functions have their calls too.
func TestH2_MayCallsAreWrittenToABudget(t *testing.T) {
	const kept, funcs = maxMayCalls / maxBehind, maxMayCalls/maxBehind + 24
	var b strings.Builder
	b.WriteString("package api\n\ntype I interface{ M() }\n\n")
	for k := range maxBehind {
		fmt.Fprintf(&b, "type T%03d struct{}\n\nfunc (T%03d) M() {}\n\n", k, k)
	}
	for k := range funcs {
		fmt.Fprintf(&b, "func F%05d(i I) {\n\ti.M()\n\ti.M()\n}\n\n", k)
	}
	calls, _ := mayCalls(t, b.String())
	total := 0
	for k := range funcs {
		got, want := len(calls[fmt.Sprintf("F%05d", k)]), 0
		if k < kept {
			want = maxBehind
		}
		if total += got; got != want {
			t.Fatalf("F%05d may call %d methods; want %d: the first %d functions have all %d, the rest none", k, got, want, kept, maxBehind)
		}
	}
	if total != maxMayCalls {
		t.Errorf("%d calls through the interface are written; want the budget of %d", total, maxMayCalls)
	}
}

// TestH2_ACalleeIsFoundOncePerFunction: what a body calls is each
// declaration once, in the order first called, however often it calls it:
// an interface's method too, which is made anew at each call of it. Before,
// each of a thousand calls of one method was written again with every method
// behind it. Break: append in call without the look at seen.
func TestH2_ACalleeIsFoundOncePerFunction(t *testing.T) {
	src := "package api\n\ntype I interface{ M() }\n\ntype T struct{}\n\nfunc (T) N() {}\n\nfunc helper() {}\n\nfunc Use(i I, t T) {\n" +
		strings.Repeat("\ti.M()\n\thelper()\n\tt.N()\n", 400) + "}\n"
	rt, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close() //nolint:errcheck // a directory handle
	s := &source{rt: rt, fset: token.NewFileSet(), pkgs: map[string][]*srcPkg{}, mods: map[string]goModule{}, isDir: func(string) bool { return false }}
	syntax, err := parser.ParseFile(s.fset, "api/api.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	f := &srcFile{rel: "api/api.go", syntax: syntax}
	s.add(f)
	s.link(f)
	var got []string
	for _, d := range syntax.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "Use" {
			for _, to := range s.calls(f, fn) {
				got = append(got, to.qual)
			}
		}
	}
	if want := []string{"I.M", "helper", "T.N"}; !slices.Equal(got, want) {
		t.Errorf("Use calls %d declarations, %.8v; want %v, each once", len(got), got, want)
	}
}

// TestH2_MethodNamesAreReadToABound: the methods a type has by the types it
// embeds are read maxTypeSteps levels down and no farther, so a line of
// types that each embed the next costs its length and not its square, and a
// type's names are the same whichever of the line is read first: one read
// whole is kept, one cut at the bound is not, and one kept is not used
// where it would reach past the bound. Break: use a kept set at any depth,
// and read last to first the head of the line has the method.
func TestH2_MethodNamesAreReadToABound(t *testing.T) {
	const line = maxTypeSteps + 8
	var b strings.Builder
	b.WriteString("package api\n\ntype I interface{ M() }\n\n")
	for k := range line - 1 {
		fmt.Fprintf(&b, "type C%02d struct{ C%02d }\n\n", k, k+1)
	}
	fmt.Fprintf(&b, "type C%02d struct{}\n\nfunc (C%02d) M() {}\n", line-1, line-1)
	_, behind := mayCalls(t, b.String())
	for k := range line {
		name := fmt.Sprintf("C%02d", k)
		if got, want := behind[name+" I"], k >= line-maxTypeSteps; got != want {
			t.Errorf("%s, %d types from the one with the method, stands behind I: %v; want %v", name, line-1-k, got, want)
		}
	}

	rt, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close() //nolint:errcheck // a directory handle
	s := &source{rt: rt, fset: token.NewFileSet(), pkgs: map[string][]*srcPkg{}, mods: map[string]goModule{}, isDir: func(string) bool { return false }}
	syntax, err := parser.ParseFile(s.fset, "api/api.go", b.String(), parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	f := &srcFile{rel: "api/api.go", syntax: syntax}
	s.add(f)
	s.link(f)
	// Read last to first, each type has the last one's names by a copy of
	// the kept set, and what holds a copy is not kept.
	for order, kept := range map[string]int{"first to last": maxTypeSteps, "last to first": 1} {
		had := &methodSets{kept: map[*srcType]methodSet{}}
		names := make([]string, line)
		for k := range line {
			names[k] = fmt.Sprintf("C%02d", k)
		}
		if order == "last to first" {
			slices.Reverse(names)
		}
		for _, name := range names {
			k := 0
			fmt.Sscanf(name, "C%d", &k) //nolint:errcheck // the names are made above
			if got, want := had.of(f.pkg.types[name])["M"], k >= line-maxTypeSteps; got != want {
				t.Errorf("%s, read %s: has M %v; want %v", name, order, got, want)
			}
		}
		if len(had.kept) != kept {
			t.Errorf("read %s: %d types are kept; want the %d read whole from the types themselves", order, len(had.kept), kept)
		}
	}
}

// linked is the source of api/api.go alone, added and linked as readSource
// does it, and the file.
func linked(t *testing.T, src string) (*source, *srcFile) {
	t.Helper()
	rt, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rt.Close() }) //nolint:errcheck // a directory handle
	s := &source{rt: rt, fset: token.NewFileSet(), pkgs: map[string][]*srcPkg{}, mods: map[string]goModule{}, isDir: func(string) bool { return false }}
	syntax, err := parser.ParseFile(s.fset, "api/api.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	f := &srcFile{rel: "api/api.go", syntax: syntax}
	s.add(f)
	s.link(f)
	return s, f
}

// TestW7C_H2_AFatTypeManyEmbedIsReadToABudget: a type has the methods of
// each type it embeds, so one type of ten thousand methods that ten thousand
// others embed is a hundred million names from a file of half a megabyte:
// each embedder was given a copy, and each copy kept. The types of one
// source are given maxMethodNames names in all; past that the rest are given
// none and no interface is matched, since a part of the types behind one
// would read as all of them. A hundred embedders are under the budget, and
// each stands behind the interface. Break: drop the count from of, and the
// second row allocates gigabytes with the budget never spent; keep what
// holds a copy, and the first row keeps a hundred and one sets.
func TestW7C_H2_AFatTypeManyEmbedIsReadToABudget(t *testing.T) {
	const methods = 10000
	for _, c := range []struct{ types, behind, kept int }{{100, 101, 1}, {10000, 0, 1}} {
		var b strings.Builder
		b.WriteString("package api\n\ntype I interface{ M0000() }\n\ntype L struct{}\n\n")
		for k := range methods {
			fmt.Fprintf(&b, "func (L) M%04d() {}\n", k)
		}
		for k := range c.types {
			fmt.Fprintf(&b, "type T%04d struct{ L }\n", k)
		}
		if b.Len() > maxSourceBytes {
			t.Fatalf("the source is %d bytes; want one file the reader takes, of at most %d", b.Len(), maxSourceBytes)
		}
		s, f := linked(t, b.String())
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		found, _ := s.matchInterfaces()
		runtime.ReadMemStats(&after)
		if len(found) != c.behind {
			t.Errorf("%d types embed L: %d types stand behind I; want %d", c.types, len(found), c.behind)
		}
		if got := (after.TotalAlloc - before.TotalAlloc) >> 20; got > 256 {
			t.Errorf("%d types embed L: %d MiB allocated to match one interface; want under 256", c.types, got)
		}

		had := &methodSets{kept: map[*srcType]methodSet{}}
		for _, name := range slices.Sorted(maps.Keys(f.pkg.types)) {
			if name != "I" {
				had.of(f.pkg.types[name])
			}
		}
		if len(had.kept) != c.kept || had.spent() != (c.behind == 0) {
			t.Errorf("%d types embed L: %d sets are kept, the budget spent %v; want L's alone, and spent %v",
				c.types, len(had.kept), had.spent(), c.behind == 0)
		}
	}
}

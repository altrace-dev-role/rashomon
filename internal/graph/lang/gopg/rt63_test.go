package gopg

import (
	"fmt"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// apiEdges is the edges the source of api.go alone gives, a file of package
// api in the module example.com/m.
func apiEdges(t *testing.T, src string) map[string]graph.Edge {
	t.Helper()
	_, edges, err := inProcess(t, plant(t, map[string]string{"go.mod": "module example.com/m\n", "api/api.go": src}))
	if err != nil {
		t.Fatal(err)
	}
	return edges
}

// behindCount is how many types the edges say may stand behind the interface
// name of package api, and how many methods a call from the function from
// may reach.
func behindCount(edges map[string]graph.Edge, name, from string) (types, reached int) {
	for _, e := range edges {
		switch {
		case e.Pred == graph.ResolvesTo && string(e.Dst) == "sym:go:api:type:"+name:
			types++
		case e.Pred == graph.MayCall && string(e.Src) == "sym:go:api:func:"+from:
			reached++
		}
	}
	return types, reached
}

// TestRT63_H2_TypesBehindOneInterfaceAreBounded: an interface that asks for
// what every type has, as one method named Close is, has every type behind
// it, and each call of its method may reach them all. maxBehind types behind
// one interface are said, each and the method of each; one more and the
// source says nothing of who stands behind it, since a part of the types
// would read as all of them, while an interface beside it is said as before.
// Break: keep the first maxBehind of the types found, and the second row
// says of Closer what it says in the first.
func TestRT63_H2_TypesBehindOneInterfaceAreBounded(t *testing.T) {
	for _, n := range []int{maxBehind, maxBehind + 1} {
		var b strings.Builder
		b.WriteString("package api\n\ntype Closer interface{ Close() }\n\ntype Namer interface{ Name() }\n\n")
		b.WriteString("type N struct{}\n\nfunc (N) Name() {}\n\nfunc Use(c Closer) { c.Close() }\n\nfunc Ask(n Namer) { n.Name() }\n")
		for k := range n {
			fmt.Fprintf(&b, "\ntype T%d struct{}\n\nfunc (T%d) Close() {}\n", k, k)
		}
		edges := apiEdges(t, b.String())
		want := n
		if n > maxBehind {
			want = 0
		}
		if types, reached := behindCount(edges, "Closer", "Use"); types != want || reached != want {
			t.Errorf("%d types with Close: %d stand behind Closer and a call of it may reach %d; want %d of each", n, types, reached, want)
		}
		if types, reached := behindCount(edges, "Namer", "Ask"); types != 1 || reached != 1 {
			t.Errorf("%d types with Close: %d stand behind Namer and a call of it may reach %d; want the one type", n, types, reached)
		}
	}
}

// TestRT63_H2_TypesBehindInterfacesAreBoundedInAll: n interfaces that each
// ask for the one method n types have are n squared pairs, each a record.
// The pairs of one source are kept to maxBehindAll: the interfaces read while
// there is room have every type behind them, and the ones after, none.
// Break: drop the bound, and the last interface has its types behind it.
func TestRT63_H2_TypesBehindInterfacesAreBoundedInAll(t *testing.T) {
	const types = maxBehind - 6
	const ifaces = maxBehindAll/types + 40
	var b strings.Builder
	b.WriteString("package api\n")
	for k := range ifaces {
		fmt.Fprintf(&b, "\ntype I%04d interface{ M() }\n", k)
	}
	for k := range types {
		fmt.Fprintf(&b, "\ntype T%d struct{}\n\nfunc (T%d) M() {}\n", k, k)
	}
	edges := apiEdges(t, b.String())
	kept := maxBehindAll / types
	for _, k := range []int{0, kept - 1, kept, ifaces - 1} {
		want := types
		if k >= kept {
			want = 0
		}
		if got, _ := behindCount(edges, fmt.Sprintf("I%04d", k), ""); got != want {
			t.Errorf("%d types stand behind I%04d, of %d interfaces with %d types each; want %d", got, k, ifaces, types, want)
		}
	}
}

// TestRT63_H2_MethodsAskedOfTypesAreBoundedInAll: a type tried for an
// interface is asked for each method the interface asks for, whether or not
// it has them, so an interface of many methods and many types that have its
// first are the product of the two in work, and no pair to show for it. The
// methods asked are kept to maxAnswered: an interface read before the bound
// is met is matched, and one read after it is not; a few types fewer, and
// the bound is not met and both are. Break: drop the bound, and T stands
// behind Z in both rows.
func TestRT63_H2_MethodsAskedOfTypesAreBoundedInAll(t *testing.T) {
	for _, c := range []struct{ tried, z int }{{maxAnswered/maxAsked + 8, 0}, {maxAnswered/maxAsked - 8, 1}} {
		var b strings.Builder
		b.WriteString("package api\n\ntype A interface{ N() }\n\ntype Z interface{ N() }\n\ntype T struct{}\n\nfunc (T) N() {}\n\ntype B interface {\n")
		for k := range maxAsked {
			fmt.Fprintf(&b, "\tM%d()\n", k)
		}
		b.WriteString("}\n")
		for k := range c.tried {
			fmt.Fprintf(&b, "\ntype C%d struct{}\n\nfunc (C%d) M0() {}\n", k, k)
		}
		edges := apiEdges(t, b.String())
		for name, want := range map[string]int{"A": 1, "B": 0, "Z": c.z} {
			if got, _ := behindCount(edges, name, ""); got != want {
				t.Errorf("%d types tried for B: %d types stand behind %s; want %d", c.tried, got, name, want)
			}
		}
	}
}

// TestRT63_L3_AGoModOverTheCapStillNamesItsModule: the source reads a go.mod
// as ReadModulePath reads the root's, by its complete lines within
// MaxGoModBytes, so a go.mod larger than that still names the module its
// first line states, and a directive past the cap names none.
func TestRT63_L3_AGoModOverTheCapStillNamesItsModule(t *testing.T) {
	pad := strings.Repeat("// a comment line that pads go.mod past its read cap\n", MaxGoModBytes/40)
	for name, c := range map[string]struct{ gomod, pkg string }{
		"a directive before the cap": {"module example.com/m\n" + pad, "example.com/m/api"},
		"a directive past the cap":   {pad + "module example.com/m\n", "api"},
	} {
		nodes, _, err := inProcess(t, plant(t, map[string]string{"go.mod": c.gomod, "api/api.go": "package api\n"}))
		if got := nodes[graph.UnitID(Lang, "api")].Attrs["pkg"]; err != nil || got != c.pkg {
			t.Errorf("%s: the package of api is %q, %v; want %q", name, got, err, c.pkg)
		}
	}
}

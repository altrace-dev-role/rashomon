package gopg

import (
	"fmt"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// standsBehind is the interfaces of package api the type T of it may stand
// behind, by name, as the source of api.go alone says.
func standsBehind(t *testing.T, src string) (map[string]bool, map[string]graph.Edge) {
	t.Helper()
	_, edges, err := inProcess(t, plant(t, map[string]string{"go.mod": "module example.com/m\n", "api/api.go": src}))
	if err != nil {
		t.Fatal(err)
	}
	behind := map[string]bool{}
	for _, e := range edges {
		if name, ok := strings.CutPrefix(string(e.Dst), "sym:go:api:type:"); ok && e.Pred == graph.ResolvesTo && e.Src == "sym:go:api:type:T" {
			behind[name] = true
		}
	}
	return behind, edges
}

// TestSource_ADiamondOfInterfacesIsReadOnce: an interface that embeds two
// which embed the same two, thirty levels down, is read once at each level
// and not once for each way down to it, and one that would ask for more than
// maxAsked methods is not listed. Before, the top of such a diamond was read
// two to the thirtieth times and asked for as many methods, which no machine
// holds. What is listed is as it was: a call through one of the interfaces
// still reaches the method of the type that may stand behind it.
func TestSource_ADiamondOfInterfacesIsReadOnce(t *testing.T) {
	const levels = 30
	var b strings.Builder
	b.WriteString("package api\n\n")
	for k := range levels {
		for _, side := range "IJ" {
			fmt.Fprintf(&b, "type %c%d interface {\n\tI%d\n\tJ%d\n}\n\n", side, k, k+1, k+1)
		}
	}
	fmt.Fprintf(&b, "type I%d interface{ M() }\n\ntype J%d interface{ N() }\n\n", levels, levels)
	fmt.Fprintf(&b, "type T struct{}\n\nfunc (T) M() {}\n\nfunc (T) N() {}\n\nfunc Use(i I%d) { i.M() }\n", levels-3)
	got, edges := standsBehind(t, b.String())

	want := map[string]bool{fmt.Sprintf("I%d", levels): true, fmt.Sprintf("J%d", levels): true}
	for k := range levels {
		if 1<<(levels-k) <= maxAsked {
			want[fmt.Sprintf("I%d", k)], want[fmt.Sprintf("J%d", k)] = true, true
		}
	}
	if len(want) < 20 || want["I0"] {
		t.Fatalf("premise: %d interfaces under the bound, the top among them %v", len(want), want["I0"])
	}
	for name := range want {
		if !got[name] {
			t.Errorf("T does not stand behind %s, which asks for no more than %d methods", name, maxAsked)
		}
	}
	for name := range got {
		if !want[name] {
			t.Errorf("T stands behind %s, which asks for more than %d methods", name, maxAsked)
		}
	}
	found := false
	for _, e := range edges {
		found = found || e.Pred == graph.MayCall && e.Src == "sym:go:api:func:Use" && e.Dst == "sym:go:api:method:T.M"
	}
	if !found {
		t.Error("a call through an interface of the diamond does not reach T.M")
	}
}

// TestSource_AnInterfaceIsListedFromWhereItIsRead: an interface that embeds
// itself, alone or through another, lists nothing, and a line of interfaces
// each embedding the next is followed maxTypeSteps far and no farther, from
// each of them: one near enough to the last is listed whole, as it was
// before what an interface asks for was kept, whichever is read first.
func TestSource_AnInterfaceIsListedFromWhereItIsRead(t *testing.T) {
	const line = maxTypeSteps + 8
	var b strings.Builder
	b.WriteString("package api\n\ntype R interface {\n\tR\n\tM()\n}\n\ntype P interface{ Q }\n\ntype Q interface {\n\tP\n\tM()\n}\n\n")
	for k := range line - 1 {
		fmt.Fprintf(&b, "type C%d interface{ C%d }\n\n", k, k+1)
	}
	fmt.Fprintf(&b, "type C%d interface{ M() }\n\ntype T struct{}\n\nfunc (T) M() {}\n", line-1)
	got, _ := standsBehind(t, b.String())
	for _, name := range []string{"R", "P", "Q", "C0"} {
		if got[name] {
			t.Errorf("T stands behind %s, which the source does not list", name)
		}
	}
	for k := line - maxTypeSteps; k < line; k++ {
		if name := fmt.Sprintf("C%d", k); !got[name] {
			t.Errorf("T does not stand behind %s, %d interfaces from the last", name, line-1-k)
		}
	}
}

// TestSource_InterfacesAskForABoundedNumberInAll: what the interfaces of
// one source ask for is kept up to maxAskedAll methods in all, and the ones
// read past that are not listed: many interfaces that each embed one large
// one would otherwise keep its methods once each.
func TestSource_InterfacesAskForABoundedNumberInAll(t *testing.T) {
	const wrappers = maxAskedAll/maxAsked + 40
	var b strings.Builder
	b.WriteString("package api\n\ntype B interface {\n")
	for k := range maxAsked {
		fmt.Fprintf(&b, "\tM%d()\n", k)
	}
	b.WriteString("}\n\ntype T struct{}\n\n")
	for k := range maxAsked {
		fmt.Fprintf(&b, "func (T) M%d() {}\n", k)
	}
	for k := range wrappers {
		fmt.Fprintf(&b, "\ntype X%04d interface{ B }\n", k)
	}
	got, _ := standsBehind(t, b.String())
	kept := maxAskedAll/maxAsked - 1 // B is read first, by its name
	if !got["B"] || len(got) != kept+1 {
		t.Fatalf("T stands behind %d interfaces, B among them %v; want B and the first %d that embed it", len(got), got["B"], kept)
	}
	for k := range wrappers {
		if name := fmt.Sprintf("X%04d", k); got[name] != (k < kept) {
			t.Errorf("T stands behind %s: %v; want %v", name, got[name], k < kept)
		}
	}
}

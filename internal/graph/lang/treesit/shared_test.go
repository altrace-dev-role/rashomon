package treesit

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// TestCalls_CountsWhatIsPassed: each name a file calls, with the number of
// arguments, -1 where one is spread over many.
func TestCalls_CountsWhatIsPassed(t *testing.T) {
	const src = "a()\nb(1, [2, 3], (x, y) => x)\nc(...rest)\nd(1, ...rest)\ne?.(1)\nf<T, U>(1)\nnew G\nnew H(1, 2)\no.p(1).q()\nconst r = s\n"
	var got []string
	calls := Calls("a.ts", []byte(src))
	for at, n := range calls {
		got = append(got, fmt.Sprintf("%s=%d", src[at:at+1], n))
	}
	slices.Sort(got)
	if g, want := strings.Join(got, " "), "G=0 H=2 a=0 b=3 c=-1 d=-1 e=1 f=1 p=1 q=0"; g != want {
		t.Errorf("calls %s, want %s", g, want)
	}
	if Calls("a.txt", []byte("a()")) != nil || Calls("a.ts", []byte("a((")) != nil {
		t.Error("a file of no language here, or one Scan refuses, has calls")
	}
}

// TestSymbol_IsTheIDExtractGives: the id of a declaration is the one its
// records have, and a file of another language or in no unit has none.
func TestSymbol_IsTheIDExtractGives(t *testing.T) {
	r := Resolver{Of: "ts", Units: []string{"web"}}
	d := Decl{Kind: "method", Name: "get", Qual: "Store.get"}
	if id, ok := r.Symbol("web/src/a.ts", d); !ok || id != graph.ID("sym:ts:web:method:src/a.Store.get") {
		t.Errorf("symbol %q, %v", id, ok)
	}
	if id, ok := r.Module("web/src/index.ts"); !ok || id != graph.ID("sym:ts:web:mod:src") {
		t.Errorf("module %q, %v", id, ok)
	}
	for _, rel := range []string{"web/a.rb", "api/a.ts"} {
		if id, ok := r.Symbol(rel, d); ok {
			t.Errorf("%s has the symbol %q", rel, id)
		}
		if id, ok := r.Module(rel); ok {
			t.Errorf("%s has the module %q", rel, id)
		}
	}
}

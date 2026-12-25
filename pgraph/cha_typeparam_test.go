package pgraph

import (
	"os"
	"path/filepath"
	"testing"
)

// A call on a type-parameter receiver in an uninstantiated generic body must
// not be published: go/ssa without instantiation only indexes unexported
// concrete methods reached by an unrelated static call (Direct here puts A.Ok
// into ssautil.AllFunctions in the unexported case), which disagrees with the
// oracle and breaks partial-program monotonicity.
func TestPL3_TypeParamConstraintCallsAreNotPublished(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.test/tparam\n\ngo 1.25.0\n")
	write("p.go", `package p

type item interface{ Ok() bool }

type A struct{}

func (A) Ok() bool { return true }

type B struct{}

func (B) Ok() bool { return false }

func Check[T item](x T) bool { return x.Ok() }

func Direct(x A) bool { return x.Ok() }

func ViaIface(x item) bool { return x.Ok() }
`)
	p := loadDepsT(t, dir)
	got := dispatchOf(t, p)
	const gp = "example.test/tparam"
	want := []Triple{
		{"func:" + gp + ".ViaIface", MayCall, "method:" + gp + ".A.Ok"},
		{"func:" + gp + ".ViaIface", MayCall, "method:" + gp + ".B.Ok"},
	}
	diffTriples(t, got, want)
	for _, x := range got {
		if x.Subject == "func:"+gp+".Check" {
			t.Errorf("generic type-parameter invoke published as may-call: %v", x)
		}
	}
	diffTriples(t, onlyRootCallers(p, got), rederiveDispatch(t, p))
}

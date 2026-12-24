package pgraph

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestPL11_CallBoundaries: a module's reflect calls and cgo files are its
// boundaries, sorted. reflect.TypeOf calls nothing and is none; a file left
// out of the build for its platform is none; a _test.go file that imports "C"
// is none; and an import of "C" under a name is one. Break: take every call,
// and reflect.TypeOf is a boundary; take every ignored file, and
// other_plan9.go is one.
func TestPL11_CallBoundaries(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"go.mod": "module example.test/b\n\ngo 1.25.0\n",
		"r/r.go": `package r

import "reflect"

type T struct{}

var made = reflect.MakeFunc(reflect.TypeOf(func() {}), nil)

func (T) Run(v reflect.Value) { v.MethodByName("M").Call(nil) }

func Slice(v reflect.Value) { v.Method(0).CallSlice(nil) }

func Types(t reflect.Type) {
	t.Method(0)
	t.MethodByName("M")
}

func Plain(x any) string { return reflect.TypeOf(x).String() }
`,
		"c/c.go":           "package c\n\nfunc F() {}\n",
		"c/cgo.go":         "package c\n\nimport \"C\"\n\nfunc G() {}\n",
		"c/named.go":       "package c\n\nimport c \"C\"\n\nfunc H() {}\n",
		"c/other_plan9.go": "package c\n\nfunc P() {}\n",
		// The go tool refuses a test file that imports "C" unless its
		// constraint leaves it out, and then lists it as ignored.
		"c/cgo_test.go": "//go:build ignore\n\npackage c\n\nimport \"C\"\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const c, r = "example.test/b/c", "example.test/b/r"
	want := []CallBoundary{
		{BoundaryCgo, c, "pkg:" + c, "C", "c/cgo.go"},
		{BoundaryCgo, c, "pkg:" + c, "C", "c/named.go"},
		{BoundaryReflect, r, "func:" + r + ".Slice", "method:reflect.Value.CallSlice", ""},
		{BoundaryReflect, r, "func:" + r + ".Slice", "method:reflect.Value.Method", ""},
		{BoundaryReflect, r, "func:" + r + ".Types", "method:reflect.Type.Method", ""},
		{BoundaryReflect, r, "func:" + r + ".Types", "method:reflect.Type.MethodByName", ""},
		{BoundaryReflect, r, "method:" + r + ".T.Run", "method:reflect.Value.Call", ""},
		{BoundaryReflect, r, "method:" + r + ".T.Run", "method:reflect.Value.MethodByName", ""},
		{BoundaryReflect, r, "pkg:" + r, "func:reflect.MakeFunc", ""},
	}
	p := loadT(t, dir)
	got := CallBoundaries(p)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("boundaries:\n got  %+v\n want %+v", got, want)
	}
	if again := CallBoundaries(p); !reflect.DeepEqual(again, got) {
		t.Errorf("a second read differs:\n%+v\n%+v", again, got)
	}
	for _, id := range []string{"func:reflect.TypeOf", "func:reflect.ValueOf", "method:reflect.Value.Field", "method:example.test/b.Value.Call", ""} {
		if IsReflectCallTarget(id) {
			t.Errorf("%q is taken for a reflect call", id)
		}
	}
}

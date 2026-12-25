package platform

// PF-PL11: past a call through package reflect, or into a file that imports
// "C", the log cannot follow a call. These hold that both are found, that a
// package with one reads call_boundary and never known, and that no figure
// counts none past one.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// rawRecord is one log line whose ids are spelled whole.
func rawRecord(op, subject, predicate, object, tier string) string {
	return op + "\t" + subject + "\t" + predicate + "\t" + object + "\t" + tier + "\t" + cfg + "\tc1\t" + writerOf(tier) + "\n"
}

const reflectCall = "method:reflect.Value.Call"

// dispatchWith is dispatchSynced with raw after the log's own rows, vouched
// for as one sync.
func dispatchWith(t *testing.T, rows, raw string) string {
	t.Helper()
	root := dispatchSynced(t, rows)
	sidecar, err := os.ReadFile(digestsPath(root))
	if err != nil {
		t.Fatal(err)
	}
	text := dispatchLog(t, rows) + raw
	put(t, LogPath(root), []byte(text))
	putWalk(t, root, sumOf(text), sumOf(string(sidecar)))
	return root
}

// TestPL11_BoundaryDetection: the eleven functions of reflect that call, make
// or find a function are targets and nothing else is; a live calls record to
// one counts under its caller, a retracted, a may-call or a model-proposed
// one does not, and a record that is none costs no allocation; a package's
// callers are its own; and a file has the cgo boundary for an import of "C"
// alone, whatever else holds the word. Break: match a target by its prefix,
// leave a retraction uncounted, or read any "C" in a file as the import.
func TestPL11_BoundaryDetection(t *testing.T) {
	for id, want := range map[string]bool{
		reflectCall:                             true,
		"method:reflect.Value.CallSlice":        true,
		"method:reflect.Value.MethodByName":     true,
		"method:reflect.Value.Method":           true,
		"method:reflect.Type.MethodByName":      true,
		"method:reflect.Type.Method":            true,
		"method:reflect.Value.Methods":          true,
		"method:reflect.Value.Seq":              true,
		"method:reflect.Value.Seq2":             true,
		"method:reflect.Type.Methods":           true,
		"func:reflect.MakeFunc":                 true,
		"method:reflect.Value.Kind":             false,
		"func:reflect.TypeOf":                   false,
		"func:reflect.MakeFuncOf":               false,
		"method:example.com/reflect.Value.Call": false,
		"reflect.Value.Call":                    false,
		"":                                      false,
	} {
		if got := IsReflectCallTarget(id); got != want {
			t.Errorf("IsReflectCallTarget(%q) = %v, want %v", id, got, want)
		}
	}

	const a = "example.com/m/a"
	c := &configCounts{}
	note := func(op, subject, predicate, object, tier string) {
		c.noteBoundary([]byte(subject), []byte(predicate), []byte(object), []byte(tier), op == "+")
	}
	note("+", "func:"+a+".F", predDeclares, reflectCall, tierProven)
	note("+", "func:"+a+".F", predMayCall, reflectCall, tierAlgorithmic)
	note("+", "func:"+a+".F", predCalls, reflectCall, tierProposed)
	note("+", "func:"+a+".F", predCalls, "func:reflect.TypeOf", tierProven)
	if c.reflectLive != nil || c.hasReflect() {
		t.Errorf("records that are no call into reflect: %v, want nothing held", c.reflectLive)
	}
	subject, pred, object, tier := []byte("func:"+a+".F"), []byte(predCalls), []byte("func:"+a+".G"), []byte(tierProven)
	if n := allocsNoGC(100, func() { c.noteBoundary(subject, pred, object, tier, true) }); n != 0 {
		t.Errorf("a record that is no boundary: %v allocations, want 0", n)
	}
	(*configCounts)(nil).noteBoundary(subject, pred, []byte(reflectCall), tier, true)

	note("+", "func:"+a+".F", predCalls, reflectCall, tierProven)
	note("+", "method:"+a+".T.M", predCalls, "func:reflect.MakeFunc", tierProven)
	note("+", "pkg:"+a, predCalls, reflectCall, tierProven)
	note("+", "func:"+a+"b.G", predCalls, reflectCall, tierProven)
	note("+", "func:"+a+".Old", predCalls, reflectCall, tierProven)
	note("-", "func:"+a+".Old", predCalls, reflectCall, tierProven)
	if got, want := c.within(a).reflectSubjects(), []string{"func:" + a + ".F", "method:" + a + ".T.M", "pkg:" + a}; !slices.Equal(got, want) {
		t.Errorf("a's callers of reflect: %q, want %q", got, want)
	}
	if got := c.within("example.com/m/c"); got.hasReflect() {
		t.Errorf("a package that calls no reflect: %v, want none", got.reflectLive)
	}

	root := t.TempDir()
	for name, body := range map[string]string{
		"quoted.go":  "package a\n\nimport \"C\"\n",
		"raw.go":     "package a\n\nimport (\n\t\"fmt\"\n\t`C`\n)\n",
		"torn.go":    "package a\n\nimport \"C\"\n\nfunc {\n",
		"string.go":  "package a\n\nvar s = \"C\"\n",
		"comment.go": "package a\n\n// import \"C\"\n",
		"c_test.go":  "package a\n\nimport \"C\"\n",
		"_skip.go":   "package a\n\nimport \"C\"\n",
		".hidden.go": "package a\n\nimport \"C\"\n",
		"notes.txt":  "import \"C\"\n",
	} {
		put(t, filepath.Join(root, "a", name), []byte(body))
	}
	put(t, filepath.Join(root, "b", "b.go"), []byte("package b\n"))
	if got, want := CgoFiles(root, "a"), []string{"a/quoted.go", "a/raw.go", "a/torn.go"}; !slices.Equal(got, want) {
		t.Errorf("files that import \"C\": %q, want %q", got, want)
	}
	for _, tc := range []struct {
		dir   string
		seen  *configCounts
		kind  string
		files int
	}{
		{"b", nil, "", 0},
		{"b", c, BoundaryReflect, 0},
		{"a", nil, BoundaryCgo, 3},
		{"a", c, BoundaryReflect + "," + BoundaryCgo, 3},
		{"gone", nil, "", 0},
	} {
		if kind, files, err := packageBoundary(context.Background(), root, tc.dir, tc.seen); err != nil || kind != tc.kind || len(files) != tc.files {
			t.Errorf("packageBoundary(%s, reflect %v) = %q, %q, %v; want %q and %d files", tc.dir, tc.seen != nil, kind, files, err, tc.kind, tc.files)
		}
	}
}

// readOf is Read's family for package pkg after a write of written.
func readOf(t *testing.T, root, logPath, pkg string, written ...string) verify.PlatformFamily {
	t.Helper()
	r := Read(RunView{Root: root, WrittenPaths: written, LogPath: logPath})
	for _, f := range r.Families {
		if f.Package == pkg && r.Log == verify.LogRead {
			return f
		}
	}
	t.Fatalf("Read of %q: %+v, want the log read and a family for %s", written, r, pkg)
	return verify.PlatformFamily{}
}

// TestPL11_ReflectBoundaryMakesPackageUnknown: a live call into reflect by a
// makes a's facts call_boundary with no hash, and leaves b, which makes none,
// known; the call retracted, a is known again. A written file no tracked
// build compiles is still the reason given first. Break: read the whole log's
// reflect calls for each package, and b is unknown too.
func TestPL11_ReflectBoundaryMakesPackageUnknown(t *testing.T) {
	root, lp := synced(t)
	call := rawRecord("+", "func:"+pkgA+".F", predCalls, reflectCall, tierProven)
	if f := readOf(t, root, lp, pkgA, "a/a.go"); f.Facts != verify.FactsKnown || f.Boundary != "" {
		t.Fatalf("premise: a with no reflect call is %+v, want known", f)
	}
	put(t, lp, append(fixtureLog(t), call...))
	vouchFor(t, root, lp)
	if f := readOf(t, root, lp, pkgA, "a/a.go", "b/b.go"); f.Facts != verify.FactsBoundary || f.Hash != "" || f.Boundary != BoundaryReflect || f.BoundaryFiles != nil {
		t.Errorf("a calls reflect: %+v, want call_boundary by reflect, no hash and no file", f)
	}
	if f := readOf(t, root, lp, pkgB, "a/a.go", "b/b.go"); f.Facts != verify.FactsKnown || f.Boundary != "" {
		t.Errorf("b calls no reflect: %+v, want known", f)
	}
	put(t, filepath.Join(root, "a", "a_windows.go"), []byte("package a\n"))
	if f := readOf(t, root, lp, pkgA, "a/a_windows.go"); f.Facts != verify.FactsUntracked {
		t.Errorf("an untracked file beside a reflect call: %+v, want untracked_config", f)
	}
	put(t, lp, append(append(fixtureLog(t), call...), "-"+call[1:]...))
	vouchFor(t, root, lp)
	if f := readOf(t, root, lp, pkgA, "a/a.go"); f.Facts != verify.FactsKnown || f.Boundary != "" {
		t.Errorf("the reflect call retracted: %+v, want known", f)
	}
}

// TestPL11_CgoBoundaryMakesPackageUnknown: a file of a that imports "C" makes
// a call_boundary and is named, though the session wrote another file of it
// and the log holds no trace of it; b is known. Break: read cgo from the log,
// which no sync writes it in, and a reads known.
func TestPL11_CgoBoundaryMakesPackageUnknown(t *testing.T) {
	root, lp := synced(t)
	put(t, filepath.Join(root, "a", "c.go"), []byte("package a\n\nimport \"C\"\n"))
	f := readOf(t, root, lp, pkgA, "a/a.go", "b/b.go")
	if f.Facts != verify.FactsBoundary || f.Hash != "" || f.Boundary != BoundaryCgo || !slices.Equal(f.BoundaryFiles, []string{"a/c.go"}) {
		t.Errorf("a imports \"C\": %+v, want call_boundary by cgo, no hash and a/c.go named", f)
	}
	if f := readOf(t, root, lp, pkgB, "a/a.go", "b/b.go"); f.Facts != verify.FactsKnown {
		t.Errorf("b imports no \"C\": %+v, want known", f)
	}
}

// TestPL11_FiguresNeverReportsZeroWithBoundary: past a boundary a count of
// none is unknown and a count above it the least it can be. A reflect call
// anywhere may run any function, so it reaches every symbol's callers, and
// what a symbol calls only in its own package; a file that imports "C"
// reaches its own package's symbols alone. The first case is the control: the
// same symbol's zero is known with no boundary. Break: leave the known flag
// on a zero, and "no callers" is read off a log that could not say.
func TestPL11_FiguresNeverReportsZeroWithBoundary(t *testing.T) {
	least := func(proven, inclusive int) figure.Figure {
		f := readFigure(proven, inclusive)
		f.Truncated = true
		return f
	}
	possible := figure.Figure{Inclusive: 5, InclusiveKnown: true, Truncated: true}
	reflects := rawRecord("+", "func:"+dispatchModule+"/app.Total", predCalls, reflectCall, tierProven)
	for _, tc := range []struct {
		label, raw    string
		cgo           bool
		name          string
		boundary      string
		fanIn, fanOut figure.Figure
		packages      int
	}{
		{"no boundary", "", false, "Rect.seal", "", readFigure(0, 0), readFigure(0, 0), 0},
		{"reflect in another package", reflects, false, "Rect.seal", BoundaryReflect, figure.Figure{}, readFigure(0, 0), 0},
		{"reflect, possible callers alone", reflects, false, "Circle.Area", BoundaryReflect, possible, readFigure(0, 0), 0},
		{"reflect in its own package", reflects, false, "Total", BoundaryReflect, least(1, 1), least(2, 5), 1},
		{"cgo in its own package", "", true, "Rect.seal", BoundaryCgo, figure.Figure{}, figure.Figure{}, 0},
		{"cgo in another package", "", true, "Total", "", readFigure(1, 1), readFigure(1, 4), 1},
		{"both", reflects, true, "Rect.seal", BoundaryReflect + "," + BoundaryCgo, figure.Figure{}, figure.Figure{}, 0},
	} {
		root := dispatchWith(t, dispatchRows, tc.raw)
		if tc.cgo {
			put(t, filepath.Join(root, "extra", "c.go"), []byte("package extra\n\nimport \"C\"\n"))
		}
		for _, bound := range []Bound{{}, DefaultBound} {
			got := figuresFor(t, Figures(context.Background(), root, []string{tc.name}, bound), tc.name)
			label := tc.label + ", " + tc.name + " within " + strconv.Itoa(bound.Depth)
			wantFigure(t, label+": fan-in", got.FanIn, tc.fanIn)
			wantFigure(t, label+": fan-out", got.FanOut, tc.fanOut)
			if got.Boundary != tc.boundary || got.CallerPackages != tc.packages {
				t.Errorf("%s: boundary %q and %d caller packages, want %q and %d", label, got.Boundary, got.CallerPackages, tc.boundary, tc.packages)
			}
			if tc.boundary != "" && got.Reach.ProvenKnown && got.Reach.Proven == 0 {
				t.Errorf("%s: reach %+v, want no known count of none", label, got.Reach)
			}
		}
	}
}

// TestPL7_ZeroBoundAllocatesOnlyNamed: a read under the zero Bound, the
// prompt's, holds the named symbol's own records, so 1,024 more calls between
// other symbols cost it nothing that grows with them, and its fan-in and
// fan-out are the ones a whole read gives. The whole read is the control: it
// allocates for each. Break: pass decode no keep under the zero Bound, and a
// hook's memory follows the log.
func TestPL7_ZeroBoundAllocatesOnlyNamed(t *testing.T) {
	const more = 4 * checkEvery
	var raw strings.Builder
	for i := range more {
		n := strconv.Itoa(i)
		raw.WriteString(rawRecord("+", "func:"+dispatchModule+"/app.X"+n, predCalls, "func:"+dispatchModule+"/app.Y"+n, tierProven))
	}
	small, big := dispatchSynced(t, dispatchRows), dispatchWith(t, dispatchRows, raw.String())
	allocs := func(root string, bound Bound) float64 {
		return allocsNoGC(5, func() {
			if got := Figures(context.Background(), root, []string{"Total"}, bound); len(got) != 1 {
				t.Fatalf("Figures gave %+v, want Total alone", got)
			}
		})
	}
	if s, b := allocs(small, DefaultBound), allocs(big, DefaultBound); b < s+more {
		t.Fatalf("premise: a whole read makes %v allocations over %d more records and %v without, want one a record", b, more, s)
	}
	if s, b := allocs(small, Bound{}), allocs(big, Bound{}); b > s+64 {
		t.Errorf("a read under the zero Bound: %v allocations over %d more records, %v without", b, more, s)
	}
	for _, name := range []string{"Total", "Circle.Area", "RunAll"} {
		zero := figuresFor(t, Figures(context.Background(), big, []string{name}, Bound{}), name)
		whole := figuresFor(t, Figures(context.Background(), big, []string{name}, DefaultBound), name)
		wantFigure(t, name+": fan-in under the zero Bound", zero.FanIn, whole.FanIn)
		wantFigure(t, name+": fan-out under the zero Bound", zero.FanOut, whole.FanOut)
	}
}

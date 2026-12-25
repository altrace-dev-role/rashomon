package pgraph

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The regression tests of the Wave VIII-A3 review of this package, one per
// finding, each named by the finding's id.

// TestW8A3_P1_DecodeBindsATierToItsProducer: a log is read from a file a
// repository can carry, so a PROVEN record is taken only from gotypes and an
// ALGORITHMIC one only from cha, under any version, since Reconcile retracts
// only what its own producer holds and any other name at those tiers would
// be believed and never retracted. A model-proposed record may carry any
// name. Break: accept any name@version at any tier, and "evil@1" writes a
// PROVEN fact that outlives every sync.
func TestW8A3_P1_DecodeBindsATierToItsProducer(t *testing.T) {
	for _, c := range []struct {
		tier, extractor string
		ok              bool
	}{
		{"PROVEN", "gotypes@" + ExtractorVersion, true},
		{"PROVEN", "gotypes@v0", true}, // an older version, which the next sync migrates
		{"PROVEN", "evil@1", false},
		{"PROVEN", "cha@" + CHAVersion, false},
		{"PROVEN", "gotypes2@v2", false},
		{"PROVEN", "Gotypes@v2", false},
		{"ALGORITHMIC", "cha@" + CHAVersion, true},
		{"ALGORITHMIC", "cha@v0", true},
		{"ALGORITHMIC", "gotypes@" + ExtractorVersion, false},
		{"ALGORITHMIC", "evil@1", false},
		{"model-proposed", "evil@1", true},
		{"model-proposed", "gotypes@1", true},
	} {
		in := LogHeader + "\n+\tfunc:m.A\tcalls\tfunc:m.B\t" + c.tier + "\t" + cfgA + "\ttree:x\t" + c.extractor + "\n"
		l, err := DecodeLog([]byte(in))
		if (err == nil) != c.ok {
			t.Errorf("a %s record from %s: err=%v, want accepted=%v", c.tier, c.extractor, err, c.ok)
		}
		if err == nil && string(l.Encode()) != in {
			t.Errorf("a %s record from %s does not encode back to itself", c.tier, c.extractor)
		}
	}
	// The review's case A: the forged fact rides behind real ones, and the
	// whole log is refused, not read without that line.
	var l Log
	if _, err := l.Reconcile(gotypesProducer(), cfgA, "c1", []Triple{tri("func:m.A", Calls, "func:m.C")}); err != nil {
		t.Fatal(err)
	}
	forged := string(l.Encode()) + "+\tfunc:m.A\tcalls\tfunc:m.B\tPROVEN\t" + cfgA + "\ttree:x\tevil@1\n"
	if got, err := DecodeLog([]byte(forged)); err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Errorf("a log with a forged PROVEN line: %v, %v; want line 3 refused", got, err)
	}
}

// TestW8A3_P9_ReconcileRefusesAFactAnotherProducerHolds: a fact's identity
// holds no producer, so a triple live under one name cannot be held by a
// second as well. Before, the second's Reconcile added nothing and the
// first's next one retracted a fact the second still asserted. Now the second
// is an error that appends nothing, and each producer retracts only its own.
// Break: add only the keys that are not live and say nothing of the rest,
// and b's reconcile here returns no error.
func TestW8A3_P9_ReconcileRefusesAFactAnotherProducerHolds(t *testing.T) {
	var l Log
	a, b := mustProposed(t, "a"), mustProposed(t, "b")
	x, y := tri("s", Calls, "o"), tri("s", Calls, "p")
	if _, err := l.Reconcile(a, cfgA, "c1", []Triple{x}); err != nil {
		t.Fatal(err)
	}
	n := l.Len()
	_, err := l.Reconcile(b, cfgA, "c2", []Triple{y, x})
	if err == nil || !strings.Contains(err.Error(), "a@1") || !strings.Contains(err.Error(), "b@1") {
		t.Fatalf("b asserting what a holds: %v; want an error naming both", err)
	}
	if l.Len() != n {
		t.Fatalf("a refused reconcile appended %d records", l.Len()-n)
	}
	// What is not held by another is no error: another config, another tier,
	// and the same name under another version.
	if _, err := l.Reconcile(b, "windows/amd64/cgo=0/tags=", "c2", []Triple{x}); err != nil {
		t.Errorf("the same triple under another config: %v", err)
	}
	if _, err := l.Reconcile(chaProducer(), cfgA, "c2", []Triple{x}); err != nil {
		t.Errorf("the same triple at another tier: %v", err)
	}
	a2, err := ProposedProducer("a", "2")
	if err != nil {
		t.Fatal(err)
	}
	if d, err := l.Reconcile(a2, cfgA, "c3", []Triple{x}); err != nil || d != (Delta{Asserted: 1, Retracted: 1}) {
		t.Errorf("a's next version over a's own fact: %+v %v; want it moved to that version and no error", d, err)
	}
	// a withdraws; then the fact is b's to assert, and it is b's alone.
	if d, err := l.Reconcile(a, cfgA, "c4", nil); err != nil || d != (Delta{Retracted: 1}) {
		t.Fatalf("a withdrawing: %+v %v", d, err)
	}
	if d, err := l.Reconcile(b, cfgA, "c5", []Triple{x}); err != nil || d != (Delta{Asserted: 1}) {
		t.Fatalf("b asserting what no one holds: %+v %v", d, err)
	}
	if d, err := l.Reconcile(a, cfgA, "c6", nil); err != nil || d != (Delta{}) {
		t.Errorf("a's empty reconcile over b's fact: %+v %v; want it left alone", d, err)
	}
	held := 0
	for _, f := range l.Live() {
		if f.Triple() == x && f.Tier() == Proposed && f.Config() == cfgA {
			held++
			if f.Extractor() != "b@1" {
				t.Errorf("the fact is held by %s, want b@1", f.Extractor())
			}
		}
	}
	if held != 1 {
		t.Errorf("%d live model-proposed facts of the triple under the config, want one", held)
	}
}

// walkOf is root's WalkDigest.
func walkOf(t *testing.T, root string) string {
	t.Helper()
	d, err := WalkDigest(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestW8A3_P3_TheWalkCountsTheFileALinkNames: a load follows a link named
// like source and reads the file it names, so the walk counts that file's
// bytes: an edit of it moves the digest, and the hook syncs again. A link
// that names nothing, or a directory, still counts by its name and is no
// error. Break: count every link as "not-regular", and the edit of the
// linked file leaves the digest where it was.
func TestW8A3_P3_TheWalkCountsTheFileALinkNames(t *testing.T) {
	root := writeTree(t, map[string]string{"go.mod": "module example.com/m\n", "gen/a.go.txt": "package m\n"})
	if err := os.Symlink(filepath.Join("gen", "a.go.txt"), filepath.Join(root, "a.go")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	first := walkOf(t, root)
	put(t, root, "gen/a.go.txt", "package m\n\nfunc A() {}\n")
	second := walkOf(t, root)
	if second == first {
		t.Error("an edit of the file a.go links to left the digest where it was")
	}
	put(t, root, "gen/other.txt", "not linked to\n")
	if walkOf(t, root) != second {
		t.Error("a file no link names moved the digest")
	}
	for name, target := range map[string]string{"dangling.go": "nowhere", "dir.go": "gen"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if third := walkOf(t, root); third == second {
		t.Error("two more links named like source left the digest where it was")
	}
}

// TestW8A3_P4_TheWalkCountsEveryByteOfALargeGoFile: a load now hashes a
// compiled Go file whole, whatever its size (TestPL1_CapsAndFailClosed), so
// the walk does too: were a file over the source cap still counted by its
// size and time, an edit that kept both would leave the digest equal and the
// hook would skip a tree whose facts had changed. Break: stand a large Go
// file's size and time in for its bytes, and the two digests here agree.
func TestW8A3_P4_TheWalkCountsEveryByteOfALargeGoFile(t *testing.T) {
	body := "package m\n//" + strings.Repeat("x", MaxSourceFileBytes)
	root := writeTree(t, map[string]string{"go.mod": "module example.com/m\n", "gen.go": body})
	at := time.Unix(1_000_000_000, 0)
	stamp := func() {
		t.Helper()
		if err := os.Chtimes(filepath.Join(root, "gen.go"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	stamp()
	first := walkOf(t, root)
	put(t, root, "gen.go", body[:len(body)-1]+"y") // the same size
	stamp()
	if walkOf(t, root) == first {
		t.Error("an edit of a Go file over the source cap that kept its size and time left the digest where it was")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := hashStream(ctx, filepath.Join(root, "gen.go")); !errors.Is(err, context.Canceled) {
		t.Errorf("hashStream under an ended context: %v, want it to stop", err)
	}
}

// TestW8A3_P5_TwoModulesOfOnePackagePathAreRefused: ids are spelled from the
// package path, so two modules of one module path under one sync root would
// write their facts and symbols as one package's (func:example.test/m.F
// twice, a symbols file no reader takes). The sync is refused before
// anything is appended, as a LoadError, the tree's own refusal, that names
// both module directories. Break: sync them as they come, and the log holds
// one F for two.
func TestW8A3_P5_TwoModulesOfOnePackagePathAreRefused(t *testing.T) {
	gomod := "module example.test/m\n\ngo 1.25.0\n"
	root := writeTree(t, map[string]string{
		"a/go.mod": gomod, "a/m.go": "package m\n\nfunc F() {}\n",
		"b/go.mod": gomod, "b/m.go": "package m\n\nfunc F() int { return 1 }\n",
	})
	mods, err := ScanRoots(root)
	if err != nil || len(mods) != 2 {
		t.Fatalf("ScanRoots = %q, %v; want the two modules", mods, err)
	}
	progs := []*Program{loadT(t, mods[0]), loadT(t, mods[1])}
	var l Log
	_, err = SyncIncremental(&l, progs, "c1", SyncOptions{KeepDispatch: true})
	var le *LoadError
	if !errors.As(err, &le) {
		t.Fatalf("two modules of one path: %v, want a LoadError", err)
	}
	for _, want := range []string{"example.test/m", filepath.Join(root, "a"), filepath.Join(root, "b")} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %s", err, want)
		}
	}
	if l.Len() != 0 {
		t.Errorf("a refused sync appended %d records", l.Len())
	}
	// Either module alone, and one program given twice, hold each path once.
	if _, err := SyncIncremental(&l, progs[:1], "c2", SyncOptions{KeepDispatch: true}); err != nil {
		t.Errorf("one of the two modules alone: %v", err)
	}
	if err := onePackagePerPath([]*Program{progs[0], progs[0]}); err != nil {
		t.Errorf("one program named twice: %v, want no refusal", err)
	}
}

// TestW8A3_P12_ALineCommentMovesNoSymbol: a symbol is placed where its name
// is written. A //line comment above it can name any file of the tree and
// any line, and before it did place the symbol there (README.md:1), and it
// reordered two identical init functions, whose rank is their source order.
// Break: read the positions as the comments adjust them, and F is in
// README.md and the second init takes the first one's id.
func TestW8A3_P12_ALineCommentMovesNoSymbol(t *testing.T) {
	// F is written on line 4 of d.go, the two init functions on 7 and 10.
	root := writeTree(t, map[string]string{
		"go.mod":    "module example.com/d\n\ngo 1.25.0\n",
		"README.md": "notes\n",
		"d.go": "package d\n\n" +
			"//line README.md:1\n" +
			"func F() {}\n\n" +
			"//line z.go:1\n" +
			"func init() {}\n\n" +
			"//line a.go:1\n" +
			"func init() {}\n",
	})
	syms := Symbols(loadT(t, root))
	f, ok := symbolByID(syms, "func:example.com/d.F")
	if !ok || f.File != "d.go" || f.Line != 4 {
		t.Errorf("F placed at %q:%d (found %v), want d.go:4", f.File, f.Line, ok)
	}
	inits := 0
	for _, s := range syms {
		if !strings.HasPrefix(s.ID, "func:example.com/d.init#") {
			continue
		}
		inits++
		want := 7
		if strings.Contains(s.ID, "~") {
			want = 10
		}
		if s.File != "d.go" || s.Line != want {
			t.Errorf("%s placed at %q:%d, want d.go:%d", s.ID, s.File, s.Line, want)
		}
	}
	if inits != 2 {
		t.Errorf("%d init symbols, want the two", inits)
	}
}

// TestW8A3_P20_AGoModThatIsALinkIsAnError: the go tool takes a directory
// whose go.mod is a link as a module, so leaving it out of the scan roots,
// as before, wrote a graph that read as the whole tree's with one module
// missing. It is an error that names the file. A directory of that name is
// no go.mod and no error. Break: skip what is not a regular file, and the
// tree syncs without sub.
func TestW8A3_P20_AGoModThatIsALinkIsAnError(t *testing.T) {
	root := writeTree(t, map[string]string{
		"go.mod":         "module example.com/r\n",
		"real/go.mod.in": "module example.com/s\n",
		"sub/s.go":       "package s\n",
		"odd/go.mod/x":   "a directory named go.mod\n",
	})
	if got, err := ScanRoots(root); err != nil || len(got) != 1 || got[0] != root {
		t.Fatalf("ScanRoots = %q, %v; want the root alone", got, err)
	}
	link := filepath.Join(root, "sub", "go.mod")
	if err := os.Symlink(filepath.Join(root, "real", "go.mod.in"), link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if got, err := ScanRoots(root); err == nil || !strings.Contains(err.Error(), link) {
		t.Errorf("a module whose go.mod is a link: %q, %v; want an error naming %s", got, err, link)
	}
}

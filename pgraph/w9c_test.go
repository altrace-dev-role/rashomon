package pgraph

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The regression tests of the Wave IX audit of this package, one per finding,
// each named by the finding's id.

// linkOrSkip makes name in root a link to target.
func linkOrSkip(t *testing.T, root, name, target string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(name))); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
}

// TestW9C_C2_ATreeRefusedForALinkIsAnotherTreeOnceItIsGone: a go.mod that is
// a link is the tree's own refusal, a LoadError, which a hook remembers until
// the walk's digest moves. The walk counted a link as the bytes it leads to,
// so a real go.mod of those bytes in its place left the digest, and the
// refusal, where they were. Where a link points counts now, for a Go file's
// too, and an edit of the file it names still does. Break: return a plain
// error, or count the bytes alone, and this fails.
func TestW9C_C2_ATreeRefusedForALinkIsAnotherTreeOnceItIsGone(t *testing.T) {
	const gomod = "module example.com/s\n"
	root := writeTree(t, map[string]string{"go.mod": "module example.com/r\n", "real.txt": gomod, "sub/s.go": "package s\n"})
	linkOrSkip(t, root, "sub/go.mod", filepath.Join("..", "real.txt"))
	_, err := ScanRoots(root)
	var le *LoadError
	if !errors.As(err, &le) || !strings.Contains(err.Error(), filepath.Join(root, "sub", "go.mod")) {
		t.Fatalf("a go.mod that is a link: %v; want a LoadError naming it", err)
	}
	linked := walkOf(t, root)
	put(t, root, "real.txt", gomod+"\n")
	if walkOf(t, root) == linked {
		t.Error("an edit of the file go.mod links to left the digest where it was")
	}
	put(t, root, "real.txt", gomod)
	if walkOf(t, root) != linked {
		t.Error("the same link to the same bytes has another digest")
	}
	if err := os.Remove(filepath.Join(root, "sub", "go.mod")); err != nil {
		t.Fatal(err)
	}
	put(t, root, "sub/go.mod", gomod)
	if walkOf(t, root) == linked {
		t.Error("a file of the same bytes in the link's place left the digest, and so a remembered refusal, where it was")
	}
	if mods, err := ScanRoots(root); err != nil || len(mods) != 2 {
		t.Errorf("the repaired tree: %q, %v; want its two modules", mods, err)
	}
}

// TestW9C_L2_ASourceLinkLeadingOutIsTheTreesRefusal: a Go file that is a link
// out of the module fails the sync after the whole load. As a plain error it
// was never remembered, so every hook call loaded the tree again to fail
// again. Break: refuse it with fmt.Errorf, and it is no LoadError.
func TestW9C_L2_ASourceLinkLeadingOutIsTheTreesRefusal(t *testing.T) {
	out := writeTree(t, map[string]string{"x.go": "package m\n"})
	root := writeTree(t, map[string]string{"go.mod": "module example.com/m\n\ngo 1.25.0\n", "m.go": "package m\n"})
	linkOrSkip(t, root, "x.go", filepath.Join(out, "x.go"))
	_, err := LoadScanRoot(t.Context(), root, Config{})
	var le *LoadError
	if !errors.As(err, &le) || !strings.Contains(err.Error(), "outside the scan root") {
		t.Errorf("a Go file linked from outside: %v; want a LoadError that says it is outside the scan root", err)
	}
}

// TestW9C_L10_AGoModThatCannotBeLookedAtIsAnError: a directory that may be
// listed and not searched answers the look for its go.mod with permission
// denied, and the module was left out without a word. Only a go.mod that is
// not there is no module. Break: take every error of the Lstat for none, and
// the root alone comes back with no error.
func TestW9C_L10_AGoModThatCannotBeLookedAtIsAnError(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("no directory here can be listed and not searched")
	}
	root := writeTree(t, map[string]string{"go.mod": "module example.com/r\n", "sub/go.mod": "module example.com/s\n"})
	sub := filepath.Join(root, "sub")
	if err := os.Chmod(sub, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o700) })
	if mods, err := ScanRoots(root); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a go.mod that cannot be looked at: %q, %v; want permission denied", mods, err)
	}
}

// TestW9C_M2_AFileOfTwoPackagesHasOneOrder: two packages that compile one
// file, one through a link, have a line each for it in the digests, and the
// two come in package order whatever order they were found in. Break: sort by
// path alone, and two syncs of one tree may write two files.
func TestW9C_M2_AFileOfTwoPackagesHasOneOrder(t *testing.T) {
	sum := strings.Repeat("a", 64)
	a, b := digestLine{"m/a", "a/x.go", sum}, digestLine{"m/b", "a/x.go", sum}
	first, err := encodeDigests([]digestLine{a, b})
	if err != nil {
		t.Fatal(err)
	}
	second, err := encodeDigests([]digestLine{b, a})
	if err != nil || !bytes.Equal(first, second) {
		t.Errorf("one file of two packages encodes as\n%s\nand as\n%s (%v)", first, second, err)
	}
	if got, err := DecodeDigests(first); err != nil || got["m/a"]["a/x.go"] != sum || got["m/b"]["a/x.go"] != sum {
		t.Errorf("decoded %v (%v), want the file under both packages", got, err)
	}
}

// TestW9C_M2_AFileLinkedInItsOwnPackageHasOneLine: a file that declares init
// alone, or nothing, may stand beside a link to it in one package, which
// compiles both, each resolved to the one path. The line was written twice,
// and every reader refused the digests whole. Two sums for one path are no
// such pair, and are left for the reader to refuse. Break: write each line as
// it is given.
func TestW9C_M2_AFileLinkedInItsOwnPackageHasOneLine(t *testing.T) {
	root := writeTree(t, map[string]string{"go.mod": "module example.com/m\n\ngo 1.25.0\n", "a.go": "package m\n\nfunc init() {}\n"})
	linkOrSkip(t, root, "b.go", "a.go")
	p := loadDepsT(t, root)
	if len(p.pkgs) != 1 || len(p.pkgs[0].CompiledGoFiles) != 2 {
		t.Fatalf("premise: the package does not compile the file and its link")
	}
	b, err := EncodeDigests(root, []*Program{p})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDigests(b)
	if err != nil || len(got["example.com/m"]) != 1 || got["example.com/m"]["a.go"] == "" {
		t.Errorf("the digests\n%s\ndecode as %v (%v); want a.go once", b, got, err)
	}
	one, two := digestLine{"m", "a.go", strings.Repeat("a", 64)}, digestLine{"m", "a.go", strings.Repeat("b", 64)}
	if b, err = encodeDigests([]digestLine{one, two}); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeDigests(b); err == nil {
		t.Error("a path of two sums was written as one of them")
	}
}

// TestW9C_M15_ALinksLineIsBoundedBeforeItIsSplit: the decoder split the whole
// file at its newlines and each line at its tabs before it looked at either,
// so a file of nothing else cost sixteen times its size to refuse. A line is
// refused by its length, one of tabs by their count, and one of newlines at
// the first, and what the refusal allocates does not grow with the file.
// A line of four fields at their cap is a links line still. Break: split the
// file first, and the allocations are its size many times over.
func TestW9C_M15_ALinksLineIsBoundedBeforeItIsSplit(t *testing.T) {
	const size = 8 << 20
	for _, c := range []struct{ name, body, want string }{
		{"one long line", strings.Repeat("x", size), "links line 2 is over"},
		{"a line of tabs", strings.Repeat("\t", maxLinkBytes), "fields, want 4"},
		{"newlines", strings.Repeat("\n", size), "links line 2: 1 fields"},
	} {
		in := []byte(LinksHeader + "\n" + c.body + "\n")
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := DecodeLinks(in)
		runtime.ReadMemStats(&after)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v; want a refusal that says %q", c.name, err, c.want)
		}
		if got := after.TotalAlloc - before.TotalAlloc; got > size/8 {
			t.Errorf("%s: refused after %d bytes of allocation", c.name, got)
		}
	}
	full := strings.Repeat("x", MaxFieldBytes)
	in, err := EncodeLinks([]SymbolLink{{full, full, full, full}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeLinks(in); err != nil || len(got) != 1 {
		t.Errorf("four fields at their cap: %d links, %v; want the one", len(got), err)
	}
}

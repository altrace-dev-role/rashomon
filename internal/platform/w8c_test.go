package platform

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// linkAt makes a link at p to target, and skips the test where the platform
// makes none.
func linkAt(t *testing.T, target, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Skipf("no link can be made here: %v", err)
	}
}

// TestW8C_ALinkOutOfTheRootIsNoFileOfIt (Wave VIII-C M3): a path the digests
// name is one inside the root by its spelling (inTree), and a link a commit
// can carry, a -> ../sibling, spells one that is not: before, the sibling's
// Go files were listed and parsed for the package's boundary and hashed for
// its freshness, joined to the root and opened by path. The directory and
// each file are opened under the root, which follows no link out of it, at
// the last name or at a directory above it. A link that stays inside the root
// is followed, as it was.
func TestW8C_ALinkOutOfTheRootIsNoFileOfIt(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	const cgo = "package a\n\nimport \"C\"\n"
	put(t, filepath.Join(base, "sibling", "a.go"), []byte(cgo))
	put(t, filepath.Join(root, "in", "a.go"), []byte(cgo))
	put(t, filepath.Join(root, "mixed", "real.go"), []byte(cgo))
	linkAt(t, filepath.Join("..", "sibling"), filepath.Join(root, "out"))
	linkAt(t, "in", filepath.Join(root, "kept"))
	linkAt(t, filepath.Join("..", "..", "sibling", "a.go"), filepath.Join(root, "mixed", "far.go"))
	linkAt(t, "real.go", filepath.Join(root, "mixed", "near.go"))
	if b, err := os.ReadFile(filepath.Join(root, "out", "a.go")); err != nil || string(b) != cgo {
		t.Fatalf("premise: the link out of the root reads %q, %v by its path", b, err)
	}

	for dir, want := range map[string][]string{
		"out":   nil,
		"kept":  {"kept/a.go"},
		"in":    {"in/a.go"},
		"mixed": {"mixed/near.go", "mixed/real.go"},
	} {
		if got := CgoFiles(root, dir); !slices.Equal(got, want) {
			t.Errorf("the directory %q lists %v; want %v: a link is followed inside the root and nowhere else", dir, got, want)
		}
	}
	for rel, want := range map[string]bool{
		"out/a.go":      false,
		"mixed/far.go":  false,
		"kept/a.go":     true,
		"mixed/near.go": true,
		"in/a.go":       true,
	} {
		dg := &digests{files: map[string]string{rel: sumOf(cgo)}, byPkg: map[string][]string{pkgA: {rel}}}
		hashed := 0
		if got := fresh(root, dg, pkgA, nil, &hashed); got != want {
			t.Errorf("the digests vouch for %s: fresh = %v, want %v, though the bytes there match", rel, got, want)
		}
	}
}

// TestW8C_AFileOverTheSourceCapIsHashedWhole (Wave VIII-C M5): pgraph's sync
// hashes a Go file with no cap, so the digests may list one over
// maxSourceBytes. Before, this side refused to hash such a file, and its
// package read stale after every sync, whatever its bytes. It is streamed:
// the bytes the sync read are fresh, and a byte changed past the old cap is
// stale, so the whole file is what is hashed.
func TestW8C_AFileOverTheSourceCapIsHashedWhole(t *testing.T) {
	root := t.TempDir()
	big := append([]byte("package a\n\n// "), bytes.Repeat([]byte("x"), maxSourceBytes)...)
	big = append(big, '\n')
	if len(big) <= maxSourceBytes {
		t.Fatalf("premise: the file is %d bytes, not over the %d of one source read", len(big), maxSourceBytes)
	}
	p := filepath.Join(root, "a", "big.go")
	put(t, p, big)
	dg := &digests{files: map[string]string{"a/big.go": sumOf(string(big))}, byPkg: map[string][]string{pkgA: {"a/big.go"}}}
	hashed := 0
	if !fresh(root, dg, pkgA, nil, &hashed) || hashed != 1 {
		t.Errorf("a %d-byte Go file with the bytes the sync hashed: not fresh (%d hashed); want it hashed whole and fresh", len(big), hashed)
	}
	big[len(big)-2] = 'y'
	put(t, p, big)
	hashed = 0
	if fresh(root, dg, pkgA, nil, &hashed) {
		t.Errorf("a byte changed past the first %d: fresh; want stale, the whole file hashed", maxSourceBytes)
	}
}

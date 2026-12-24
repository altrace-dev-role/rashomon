package platform

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// outsidePaths are paths a file of the sync may name that are not ones inside
// the root: up from it, up from a directory of it, rooted, and with an empty
// part.
var outsidePaths = []string{"../sibling/a.go", "a/../../sibling/a.go", "/sibling/a.go", "a//a.go"}

// TestW8_ASnapshotNamesNoPathOutsideTheRoot (W8-Audit-3 X7): the digests and
// the symbols are files in the repository's tree, and a Snapshot's paths are
// read as files and directories of the root. One that names a path outside it
// is refused whole, by its own error, though the walk file vouches for every
// byte: before, ../sibling/a.go was a file of the Snapshot, its directory a
// unit of the graph, and the Go files there were listed and parsed.
func TestW8_ASnapshotNamesNoPathOutsideTheRoot(t *testing.T) {
	refused := func(t *testing.T, what, digests, symbols string) {
		t.Helper()
		root := snapSynced(t)
		put(t, digestsPath(root), []byte(digests))
		put(t, symbolsPath(root), []byte(symbols))
		putWalkAll(t, root, sumOf(symLog()), sumOf(digests), sumOf(symbols))
		s, err := ReadSnapshot(context.Background(), root)
		if err == nil || errors.Is(err, ErrUnvouched) || errors.Is(err, ErrNotSynced) || !reflect.DeepEqual(s, Snapshot{}) {
			t.Errorf("%s: got %d files, %d places, %v; want its own error and nothing", what, len(s.Files), len(s.Places), err)
		}
	}
	for _, rel := range outsidePaths {
		digests := symDigests() + "example.com/m/z\t" + rel + "\t" + sumOf("package z\n") + "\n"
		refused(t, "a digest of "+rel, digests, symPlaces(sumOf(digests)))

		symbols := strings.Replace(symPlaces(sumOf(symDigests())), "\ta/a.go\t", "\t"+rel+"\t", 1)
		if !strings.Contains(symbols, "\t"+rel+"\t") {
			t.Fatal("premise: the fixture's symbols place nothing in a/a.go")
		}
		refused(t, "a symbol placed in "+rel, symDigests(), symbols)
	}
	// The premise of the rows above: the same sync, rewritten and vouched for
	// the same way with every path inside the root, is read.
	root := snapSynced(t)
	digests := symDigests() + "example.com/m/z\tz/z.go\t" + sumOf("package z\n") + "\n"
	symbols := symPlaces(sumOf(digests))
	put(t, digestsPath(root), []byte(digests))
	put(t, symbolsPath(root), []byte(symbols))
	putWalkAll(t, root, sumOf(symLog()), sumOf(digests), sumOf(symbols))
	if s, err := ReadSnapshot(context.Background(), root); err != nil || !slices.Equal(s.Files["example.com/m/z"], []string{"z/z.go"}) {
		t.Errorf("a digest of z/z.go: files %v, %v; want it read", s.Files["example.com/m/z"], err)
	}
	// A symbol pgraph could not place has no file, and is read.
	symbols = strings.Replace(symPlaces(sumOf(symDigests())), "\ta/a.go\t", "\t\t", 1)
	root = snapSynced(t)
	put(t, symbolsPath(root), []byte(symbols))
	putWalkAll(t, root, sumOf(symLog()), sumOf(symDigests()), sumOf(symbols))
	if s, err := ReadSnapshot(context.Background(), root); err != nil || len(s.Places) != 13 {
		t.Errorf("a symbol with no file: %d places, %v; want the 13 read", len(s.Places), err)
	}
}

// TestW8_NoDirectoryOutsideTheRootIsListed (X7): the directory a package's
// boundary is read in is the directory of a path the digests name, and one
// that leaves the root is listed nowhere, though it holds a Go file that
// imports "C". The root's own directories are listed as before.
func TestW8_NoDirectoryOutsideTheRootIsListed(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	cgo := []byte("package a\n\nimport \"C\"\n")
	put(t, filepath.Join(root, "a", "a.go"), cgo)
	put(t, filepath.Join(root, "main.go"), cgo)
	put(t, filepath.Join(base, "sibling", "a.go"), cgo)
	for _, dir := range []string{"../sibling", "a/../../sibling", filepath.ToSlash(filepath.Join(base, "sibling"))} {
		if got := CgoFiles(root, dir); len(got) != 0 {
			t.Errorf("the directory %q lists %v; want nothing outside the root", dir, got)
		}
	}
	for dir, want := range map[string]string{"a": "a/a.go", ".": "main.go"} {
		if got := CgoFiles(root, dir); !slices.Equal(got, []string{want}) {
			t.Errorf("the directory %q lists %v; want %s", dir, got, want)
		}
	}
	if !inTree("a/b.go") || !inTree(".") || slices.ContainsFunc(outsidePaths, inTree) || inTree("") || inTree("..") {
		t.Errorf("inTree takes a path outside the root, or refuses one inside it")
	}
}

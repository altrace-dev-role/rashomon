package platform

import (
	"path/filepath"
	"testing"
)

// TestCRIT4_ADigestOutsideTheRootVouchesForNothing: the digests are a file in
// the repository's tree. A path they list that is not one inside the root is
// not hashed, and its package is stale, though the file it names is there and
// holds the listed bytes: a match would say so of a file that is no part of
// the repository. The other package keeps its hash.
func TestCRIT4_ADigestOutsideTheRootVouchesForNothing(t *testing.T) {
	for _, rel := range []string{"../outside.go", "a/../../outside.go", "/outside.go", "a//a.go"} {
		root, lp := synced(t)
		put(t, filepath.Join(filepath.Dir(root), "outside.go"), []byte("package a\n"))
		put(t, digestsPath(root), append(fixtureDigests(t), pkgA+"\t"+rel+"\t"+sumOf("package a\n")+"\n"...))
		vouchFor(t, root, lp)
		got := factsOf(Read(RunView{Root: root, WrittenPaths: []string{"a/a.go", "b/b.go"}, LogPath: lp}))
		if want := pkgA + "=stale " + pkgB + "=known"; got != want {
			t.Errorf("a digest of %s: %s, want %s", rel, got, want)
		}
	}
}

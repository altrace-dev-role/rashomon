package index

import (
	"os"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// MaxSiblingEntries caps the entries of a repository's parent Siblings
// reads: one listing, never more (SIBLINGS1).
const MaxSiblingEntries = 256

// Siblings is how many other git repositories sit beside the repository at
// root, for the line `rashomon graph index` prints on the run that writes
// an inferred configuration (SIBLINGS1): of the first MaxSiblingEntries
// entries one listing of root's parent returns, the directories other than
// root that hold a .git directory. A .git file is a worktree's or a
// submodule's pointer and is not counted, and no entry and no .git is
// followed through a link. It is 0, with no listing, when root holds no
// .git, when root has no parent, and when the parent holds graph.GraphFile:
// the repositories there are indexed together already. An unreadable
// parent counts 0. Nothing it reads is stored, and it returns no name.
func Siblings(root string) (parent string, n int) {
	parent = filepath.Dir(root)
	if parent == root {
		return parent, 0
	}
	if _, err := os.Lstat(filepath.Join(root, ".git")); err != nil {
		return parent, 0
	}
	if _, err := os.Lstat(filepath.Join(parent, filepath.FromSlash(graph.GraphFile))); err == nil {
		return parent, 0
	}
	d, err := os.Open(parent)
	if err != nil {
		return parent, 0
	}
	defer d.Close() //nolint:errcheck // a listing holds no write
	es, _ := d.ReadDir(MaxSiblingEntries)
	self := filepath.Base(root)
	for _, e := range es {
		if !e.IsDir() || e.Name() == self {
			continue
		}
		if fi, err := os.Lstat(filepath.Join(parent, e.Name(), ".git")); err == nil && fi.IsDir() {
			n++
		}
	}
	return parent, n
}

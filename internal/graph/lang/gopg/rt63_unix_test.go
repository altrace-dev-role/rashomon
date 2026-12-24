//go:build unix

package gopg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// TestRT63_L3_AGoModIsReadThroughTheRoot: the go.mod of each directory is
// read through the root the source's files are read through, so one that is
// a link out of the repository names no module, and the directory's packages
// are those of the module above it. Before, it was opened by its path, the
// link followed, and another tree's go.mod named this tree's packages. A
// go.mod that is a file of its directory names its module as before, and so
// does one that is a link to a file inside the repository. Break: read the
// go.mod by its path again, and the packages of out are example.org/outside's.
func TestRT63_L3_AGoModIsReadThroughTheRoot(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "go.mod")
	if err := os.WriteFile(outside, []byte("module example.org/outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := plant(t, map[string]string{
		"go.mod":      "module example.com/m\n",
		"own/go.mod":  "module example.com/own\n",
		"own/a.go":    "package own\n",
		"out/a.go":    "package out\n",
		"in/a.go":     "package in\n",
		"plain/a.go":  "package plain\n",
		"kept/go.txt": "module example.com/kept\n",
	})
	for link, to := range map[string]string{"out/go.mod": outside, "in/go.mod": filepath.Join("..", "kept", "go.txt")} {
		if err := os.Symlink(to, filepath.Join(root, filepath.FromSlash(link))); err != nil {
			t.Fatal(err)
		}
	}
	nodes, _, err := inProcess(t, root)
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{
		"own":   "example.com/own",
		"out":   "example.com/m/out",
		"in":    "example.com/kept",
		"plain": "example.com/m/plain",
	} {
		if got := nodes[graph.UnitID(Lang, dir)].Attrs["pkg"]; got != want {
			t.Errorf("the package of %s is %q; want %q", dir, got, want)
		}
	}
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGSYNC_ALinkedRashomonIsLeftAsItIs (screen 20, ruling 217 item 10):
// where .rashomon is a link and the folder it names holds the index and no
// graph.json, the hook's step writes no record and removes nothing, whether
// the link names a folder inside the repository or outside it, since the
// ruling says any link (qa's row (ii) reads the outside one through the
// hook). A second run finds the same state and does the same. os.Remove
// resolves every directory on its path, so without the guard the index in
// the folder the link names goes, and the record says the graph is off.
// Break: drop graphOff's look at .rashomon, or let it pass a link whose
// target stays inside the repository.
func TestGSYNC_ALinkedRashomonIsLeftAsItIs(t *testing.T) {
	for _, inside := range []bool{true, false} {
		name := "a-link-to-a-folder-outside-the-repository"
		if inside {
			name = "a-link-to-a-folder-inside-the-repository"
		}
		t.Run(name, func(t *testing.T) {
			root, _, rec := firstRunRepo(t, firstRunHeadA)
			idx, b, _ := firstRunIndex(t, root)
			link := filepath.Dir(idx)
			folder := filepath.Join(t.TempDir(), "rashomon-folder")
			if inside {
				folder = filepath.Join(root, "rashomon-folder")
			}
			if err := os.Rename(link, folder); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(folder, link); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(setupPath(root)); err != nil {
				t.Fatal(err)
			}
			kept := setupList(t, folder)
			for run := 1; run <= 2; run++ {
				if err := syncRoot(root, rec); err != nil {
					t.Fatalf("run %d: %v", run, err)
				}
				firstRunHas(t, filepath.Join(folder, filepath.Base(idx)), string(b))
				firstRunHas(t, rec, "")
				if got := setupList(t, folder); strings.Join(got, "\n") != strings.Join(kept, "\n") {
					t.Errorf("run %d: the folder the link names holds %q, want %q", run, got, kept)
				}
				if got, err := os.Readlink(link); err != nil || got != folder {
					t.Errorf("run %d: %s is the link %q (%v), want a link to %s", run, link, got, err, folder)
				}
			}
		})
	}
}

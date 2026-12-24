//go:build unix

package treestate

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// TestWalkOrderAndSkippedFolders holds the walk to what its doc says of
// order and of folders it cannot read, whatever lists the folders: files in
// depth-first name order; a dot folder, a pruned folder and a folder holding
// a marker not entered; a folder whose listing fails skipped and counted; a
// folder listed but not searched skipped once, the folder skipped inside it
// dropped with it; and no file of either listed. Written before the walk
// read its folders in batches (W8-A4 M5) and passing on both.
func TestWalkOrderAndSkippedFolders(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	root := t.TempDir()
	plantFiles(t, root,
		"a.go", "app/b.go", "app/sub/c.go", "app/z.go", "b.go",
		".cache/x.go", "gen/x.go", "venv/marker.cfg", "venv/x.go",
		"locked/x.go", "locked/sub/y.go",
		"nosearch/aa/x.go", "nosearch/b.go", "nosearch/c.go",
		"z.go")
	if err := os.Symlink(filepath.Join(root, "app"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for dir, mode := range map[string]os.FileMode{"locked": 0, "nosearch": 0o400} {
		p := filepath.Join(root, dir)
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o755) })
	}
	asker := &asideAsker{}
	f := Filter{
		Listed:  listEvery,
		Pruned:  func(rel string) bool { return rel == "gen" },
		Markers: []string{"marker.cfg"},
		Aside:   asker.answer,
	}
	w, ok := Walk(root, aKey, f, farDeadline, fixedNow)
	if !ok {
		t.Fatal("the walk is no table")
	}
	wantOrder := [][]string{{"a.go", "app/b.go", "app/sub/c.go", "app/z.go", "b.go", "z.go"}}
	if !reflect.DeepEqual(asker.asked, wantOrder) {
		t.Errorf("files in walk order %q, want %q", asker.asked, wantOrder)
	}
	mac := domainMAC(aKey, pathDomain)
	wantSkipped := []Key{keyed(mac, "locked"), keyed(mac, "nosearch")}
	slices.SortFunc(wantSkipped, func(a, b Key) int { return slices.Compare(a[:], b[:]) })
	if !slices.Equal(w.Skipped, wantSkipped) {
		t.Errorf("skipped %d folders %x, want locked and nosearch, each once", len(w.Skipped), w.Skipped)
	}

	// A file directly in the root that cannot be read: the root itself is
	// never a skipped folder, so there is no table.
	if err := os.Chmod(root, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
	if _, ok := Walk(root, aKey, f, farDeadline, fixedNow); ok {
		t.Error("a root that is listed but not searched gave a table")
	}
}

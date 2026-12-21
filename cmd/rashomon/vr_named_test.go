package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Part 9 of the table (rows T44 to T52) names repositories on the end line, and
// a predicate that looks for a repository's name needs a name no other word of
// the screen can match. vrArranged leaves the home work tree in a numbered
// temporary folder ("003"), which a line could contain for another reason, so
// these rows build the home as home-repo, beside sibling-repo. That also makes
// the table's literal line for T46 real: "../sibling-repo/file" climbs out of
// the home folder into the folder its sibling stands in.

// vrBase is a fresh temporary folder with its symbolic links resolved, under no
// git repository.
func vrBase(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return base
}

// vrRepo makes the work tree name under base, with a .git folder at its top as
// every work tree of these rows has, and returns its path.
func vrRepo(t *testing.T, base, name string) string {
	t.Helper()
	root := filepath.Join(base, name)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// vrArrangedHome is vrArranged with the two work trees side by side in one
// folder, the home named home-repo and the sibling sibling-repo, and history h.
func vrArrangedHome(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := newVR(t)
	base := vrBase(t)
	x.cwd = vrRepo(t, base, "home-repo")
	x.sibling = vrRepo(t, base, "sibling-repo")
	vrPython(t, x.cwd)
	vrPython(t, x.sibling)
	x.vrPyIndex()
	x.establish(h)
	return x
}

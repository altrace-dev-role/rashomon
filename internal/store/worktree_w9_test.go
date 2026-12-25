package store

import (
	"os"
	"path/filepath"
	"testing"
)

// TestW9_ARelativeRootIsLookedForFromTheWorkingDirectory: a relative
// RASHOMON_HOME names a root under the working directory, so the work tree the
// working directory sits in is found for it, above the directory as well as at
// it, and for a root that climbs out of a tree none is. Break: drop
// resolveExisting's filepath.Abs, and the walk up ends at "." with no .git
// above it asked for.
func TestW9_ARelativeRootIsLookedForFromTheWorkingDirectory(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if top, err := WorkTreeTop(base); err != nil || top != "" {
		t.Skipf("premise: the temporary directory is itself inside a work tree (%q, %v)", top, err)
	}
	project := filepath.Join(base, "project")
	sub := filepath.Join(project, "a", "b")
	for _, dir := range []string{filepath.Join(project, ".git"), sub} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ cwd, home, top string }{
		{project, "state", project},
		{sub, "state", project},
		{sub, filepath.Join("state", "rashomon"), project},
		{sub, ".", project},
		{sub, filepath.Join("..", "..", "..", "state"), ""},
		{base, "state", ""},
		{base, filepath.Join("project", "state"), project},
	} {
		t.Chdir(c.cwd)
		t.Setenv("RASHOMON_HOME", c.home)
		root, err := DefaultRoot()
		if err != nil || root != c.home {
			t.Fatalf("premise: DefaultRoot = %q, %v; want RASHOMON_HOME as given, %q", root, err, c.home)
		}
		if top, err := WorkTreeTop(root); err != nil || top != c.top {
			t.Errorf("in %s, WorkTreeTop(%q) = %q, %v; want %q", c.cwd, root, top, err, c.top)
		}
	}
}

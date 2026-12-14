package index

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// repoAt makes dir and, when git is true, a .git directory in it.
func repoAt(t *testing.T, dir string, git bool) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if git {
		if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSIBLINGS1_CountsTheGitRepositoriesBeside: of the entries of root's
// parent, Siblings counts the directories other than root that hold a .git
// directory, and returns the parent. Not counted: root, a directory with no
// .git, one whose .git is a file (a worktree's or a submodule's pointer) or
// a link, a link to a repository, and a file.
func TestSIBLINGS1_CountsTheGitRepositoriesBeside(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "self")
	repoAt(t, root, true)
	repoAt(t, filepath.Join(parent, "a"), true)
	repoAt(t, filepath.Join(parent, "b"), true)
	repoAt(t, filepath.Join(parent, "plain"), false)
	repoAt(t, filepath.Join(parent, "worktree"), false)
	if err := os.WriteFile(filepath.Join(parent, "worktree", ".git"), []byte("gitdir: ../a/.git/worktrees/w\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repoAt(t, filepath.Join(parent, "linkedgit"), false)
	if err := os.Symlink(filepath.Join(parent, "a", ".git"), filepath.Join(parent, "linkedgit", ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(parent, "a"), filepath.Join(parent, "link-to-a")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "notes.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, n := Siblings(root); got != parent || n != 2 {
		t.Errorf("Siblings = %q, %d; want %q, 2 (a and b)", got, n, parent)
	}
}

// TestSIBLINGS1_NoneWhereItMustNotLook: Siblings counts 0 where root holds
// no .git, where the parent holds graph.GraphFile (its repositories are
// indexed together already) and at a root with no parent; the same parent
// counts its repository once root holds .git, so each 0 is the rule's.
func TestSIBLINGS1_NoneWhereItMustNotLook(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "self")
	repoAt(t, root, false)
	repoAt(t, filepath.Join(parent, "a"), true)
	if _, n := Siblings(root); n != 0 {
		t.Errorf("root with no .git: %d, want 0", n)
	}
	repoAt(t, filepath.Join(root, ".git"), false)
	if _, n := Siblings(root); n != 1 {
		t.Errorf("root with .git: %d, want 1", n)
	}
	gf := filepath.Join(parent, filepath.FromSlash(graph.GraphFile))
	if err := os.MkdirAll(filepath.Dir(gf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gf, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, n := Siblings(root); n != 0 {
		t.Errorf("parent holding %s: %d, want 0", graph.GraphFile, n)
	}
	top := string(filepath.Separator)
	if p, n := Siblings(top); p != top || n != 0 {
		t.Errorf("Siblings(%q) = %q, %d; want %q, 0", top, p, n, top)
	}
}

// TestSIBLINGS1_OneListingOfAtMostTheCap: Siblings reads at most
// MaxSiblingEntries entries of the parent, so a parent of more repositories
// than that counts the cap, or one less when root is among the entries read.
func TestSIBLINGS1_OneListingOfAtMostTheCap(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "self")
	repoAt(t, root, true)
	for i := range MaxSiblingEntries + 20 {
		repoAt(t, filepath.Join(parent, "r"+strconv.Itoa(i)), true)
	}
	if _, n := Siblings(root); n < MaxSiblingEntries-1 || n > MaxSiblingEntries {
		t.Errorf("%d repositories beside root: counted %d, want %d or %d", MaxSiblingEntries+20, n, MaxSiblingEntries-1, MaxSiblingEntries)
	}
}

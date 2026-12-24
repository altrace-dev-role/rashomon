package baseline

import (
	"os"
	"path/filepath"
	"testing"
)

// TestKey_ABareGitFileIsNoRoot: a .git that is neither a directory nor a
// gitdir: pointer marks no work tree. `touch sub/.git` inside a repository
// would otherwise make sub a project of its own, and every file outside it
// no part of the session's project. The walk goes on to the repository above.
func TestKey_ABareGitFileIsNoRoot(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"empty":             "",
		"blank":             " \n",
		"other words":       "not a pointer\n",
		"a pointer to none": "gitdir: \n",
		"no space":          "gitdir:/elsewhere\n",
	} {
		t.Run(name, func(t *testing.T) {
			sub := filepath.Join(root, "sub-"+filepath.Base(t.Name()))
			deep := filepath.Join(sub, "pkg")
			if err := os.MkdirAll(deep, 0o700); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(sub, ".git"), body)
			for _, dir := range []string{sub, deep} {
				if got := Key(dir); got != root {
					t.Errorf("Key(%q) = %q, want the repository above, %q", dir, got, root)
				}
			}
		})
	}
}

// TestKey_APointerFileAndALinkedGitDirAreRoots is the positive twin: the
// forms git writes still root the key, a worktree's or a submodule's pointer
// whatever it names (TestKey_WorktreeGitFileCountsAsARoot) and a .git that is
// a link to a directory, both below a repository that would otherwise take
// them.
func TestKey_APointerFileAndALinkedGitDirAreRoots(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	pointer := filepath.Join(root, "worktree")
	put(t, filepath.Join(pointer, ".git"), "gitdir: ../.git/worktrees/w\n")
	if got := Key(pointer); got != pointer {
		t.Errorf("Key(%q) = %q, want the pointer file's own directory", pointer, got)
	}

	linked := filepath.Join(root, "linked")
	gitdir := filepath.Join(root, "elsewhere.git")
	for _, d := range []string{linked, gitdir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(gitdir, filepath.Join(linked, ".git")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if got := Key(linked); got != linked {
		t.Errorf("Key(%q) = %q, want the directory of the linked .git", linked, got)
	}

	dangling := filepath.Join(root, "dangling")
	if err := os.MkdirAll(dangling, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "gone"), filepath.Join(dangling, ".git")); err != nil {
		t.Fatal(err)
	}
	if got := Key(dangling); got != root {
		t.Errorf("Key(%q) = %q, want the repository above a .git link to nothing, %q", dangling, got, root)
	}
}

// TestKey_ABareGitFileOutsideAnyRepositoryKeepsTheDirectory: with no
// repository above, the directory is still its own project, as every
// directory outside one is.
func TestKey_ABareGitFileOutsideAnyRepositoryKeepsTheDirectory(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, ".git"), "")
	if above := KeyOf(filepath.Dir(dir)); above != filepath.Dir(dir) {
		t.Skipf("the temp directory lies in a repository at %s", above)
	}
	if got := Key(dir); got != dir {
		t.Errorf("Key(%q) = %q, want the directory itself", dir, got)
	}
}

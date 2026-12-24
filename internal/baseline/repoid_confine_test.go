package baseline

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// TestCRIT4_APointerNamesAGitDirectory: a .git file and a commondir file come
// with a clone. One that names a network share, which Windows opens by
// signing in to the host, is refused on every platform before anything is
// opened, as is a relative gitdir: that climbs to a place no git directory is
// named like; RepoID is then no id. The pointers git itself writes out of a
// directory are read: a submodule's, a relative worktree's, and a bare
// repository's worktree.
func TestCRIT4_APointerNamesAGitDirectory(t *testing.T) {
	for _, p := range []string{`\\host.example\share\x.git`, "//host.example/share/x.git", `\/host.example\share\.git`,
		"../../private", "..", "sub/../../other", "../main/.gitx"} {
		root := t.TempDir()
		put(t, filepath.Join(root, ".git"), "gitdir: "+p+"\n")
		g, c, err := GitDirsErr(root)
		if g != "" || c != "" || !errors.Is(err, ErrGitPointer) || !strings.Contains(err.Error(), filepath.Join(root, ".git")) {
			t.Errorf("gitdir: %s: GitDirsErr = %q, %q, %v; want a refusal naming the file", p, g, c, err)
		}
		if rid, eph := RepoID(root); rid != "" || !eph {
			t.Errorf("gitdir: %s: RepoID = %q, %v; want no id", p, rid, eph)
		}
	}
	for _, p := range []string{`\\host.example\share`, "//host.example/share"} {
		wt, files := gitTree(t)
		put(t, files["commondir"], p+"\n")
		if _, _, err := GitDirsErr(wt); !errors.Is(err, ErrGitPointer) || !strings.Contains(err.Error(), files["commondir"]) {
			t.Errorf("commondir %s: %v, want a refusal naming the file", p, err)
		}
	}
	for _, c := range []struct{ at, p string }{
		{"app/lib", "../../.git/modules/lib"},
		{"wt", "../main/.git/worktrees/wt"},
		{"wt", "../bare/worktrees/wt"},
		{"wt", "../bare.git/worktrees/wt"},
		{"app", "store"},
	} {
		top := t.TempDir()
		root := filepath.Join(top, filepath.FromSlash(c.at))
		put(t, filepath.Join(root, ".git"), "gitdir: "+c.p+"\n")
		want := filepath.Join(root, filepath.FromSlash(c.p))
		put(t, filepath.Join(want, "config"), "[remote \"origin\"]\n\turl = https://host.example/org/repo.git\n")
		if g, _, err := GitDirsErr(root); g != want || err != nil {
			t.Errorf("gitdir: %s from %s: GitDirsErr = %q, %v; want %q", c.p, c.at, g, err, want)
		}
		if rid, _ := RepoID(root); rid != treeOrigin {
			t.Errorf("gitdir: %s from %s: RepoID = %q, want %q", c.p, c.at, rid, treeOrigin)
		}
	}
}

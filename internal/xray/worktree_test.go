package xray

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
)

// A record under .git/worktrees is a line in a file, and names any directory
// its writer likes. The directory is a worktree of the repository only when
// its own .git file names the record back, which is the pair git writes: a
// record alone, one whose directory belongs to another repository, and one
// that names a repository's own .git directory each add nothing, so the
// sessions of that directory are not read as this project's.
func TestDiscoverTakesNoWorktreeOnTheRecordsWordAlone(t *testing.T) {
	home, base := t.TempDir(), t.TempDir()
	root := filepath.Join(base, "app")
	write := func(p, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	record := func(name, dir string) string {
		admin := filepath.Join(root, ".git", "worktrees", name)
		write(filepath.Join(admin, "gitdir"), filepath.Join(dir, ".git")+"\n")
		return admin
	}
	session := func(name, cwd string) {
		write(filepath.Join(home, ".claude", "projects", dashes(cwd), name+".jsonl"), fmt.Sprintf(claudeOf, cwd))
	}

	// Theirs: the record names a directory that holds no .git file at all.
	people := filepath.Join(base, "people", "ada")
	record("bare", people)
	session("no-git-file", people)

	// Another repository's worktree: its .git file names that repository.
	elsewhere := filepath.Join(base, "other-wt")
	record("stolen", elsewhere)
	write(filepath.Join(elsewhere, ".git"), "gitdir: "+filepath.Join(base, "other", ".git", "worktrees", "wt")+"\n")
	session("another-repository", elsewhere)

	// A whole repository: its .git is a directory, which names nothing back.
	whole := filepath.Join(base, "whole")
	record("dir", whole)
	write(filepath.Join(whole, ".git", "HEAD"), "ref: refs/heads/main\n")
	session("a-repository", whole)

	// A record that names no .git at all, only a directory to claim.
	write(filepath.Join(root, ".git", "worktrees", "above", "gitdir"), filepath.Join(base, "people")+"\n")

	// Ours, by a path from the worktree's own directory, as git may write it.
	linked := filepath.Join(base, "wt", "feature")
	admin := record("feature", linked)
	rel, err := filepath.Rel(linked, admin)
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(linked, ".git"), "gitdir: "+rel+"\n")
	session("linked", linked)
	session("main", root)

	got := found(t, home, root)
	for i := range got {
		got[i] = path.Base(got[i])
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"linked.jsonl", "main.jsonl"}) {
		t.Errorf("Discover = %v, want the repository's sessions and its own worktree's only", got)
	}
	if cs := checkouts(root); !slices.Contains(cs, linked) || slices.Contains(cs, people) || slices.Contains(cs, elsewhere) || slices.Contains(cs, whole) || slices.Contains(cs, base) {
		t.Errorf("checkouts = %v, want the repository and the worktree that names it back", cs)
	}
}

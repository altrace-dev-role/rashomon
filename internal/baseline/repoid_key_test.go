package baseline

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRepoIDOfKey_IsRepoIDOfTheKeysRoot: a caller that holds a root's project
// key reads the id RepoID reads from any directory of that project, in each
// form: an origin's url, a worktree whose config is its main checkout's, a
// repository with no origin and a directory in none.
func TestRepoIDOfKey_IsRepoIDOfTheKeysRoot(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin")
	put(t, filepath.Join(origin, ".git", "config"), "[remote \"origin\"]\n\turl = git@github.com:org/repo.git\n")
	wt := filepath.Join(base, "worktree")
	wtgit := filepath.Join(origin, ".git", "worktrees", "w")
	put(t, filepath.Join(wtgit, "commondir"), "../..\n")
	put(t, filepath.Join(wt, ".git"), "gitdir: "+wtgit+"\n")
	bare := filepath.Join(base, "no-origin")
	put(t, filepath.Join(bare, ".git", "config"), "[core]\n\tbare = false\n")
	none := filepath.Join(base, "none")

	for name, root := range map[string]string{"origin": origin, "worktree": wt, "no origin": bare, "no repository": none} {
		t.Run(name, func(t *testing.T) {
			deep := filepath.Join(root, "a", "b")
			if err := os.MkdirAll(deep, 0o755); err != nil {
				t.Fatal(err)
			}
			want, wantEph := RepoID(root)
			if want == "" {
				t.Fatalf("premise: RepoID(%q) is empty", root)
			}
			if name == "origin" || name == "worktree" {
				if want != "github.com/org/repo" || wantEph {
					t.Fatalf("premise: RepoID(%q) = %q, ephemeral %v; want the origin's id", root, want, wantEph)
				}
			}
			got, eph := RepoIDOfKey(Key(root))
			if got != want || eph != wantEph {
				t.Errorf("RepoIDOfKey(Key(%q)) = %q, %v; RepoID gives %q, %v", root, got, eph, want, wantEph)
			}
			// The key is not walked from: no repository's own directories are
			// read as the repository above them.
			if name == "no repository" {
				return
			}
			viaWalk, _ := RepoID(deep)
			atDeep, deepEph := RepoIDOfKey(deep)
			if viaWalk != want {
				t.Errorf("RepoID(%q) = %q, want the id of the repository above, %q", deep, viaWalk, want)
			}
			if atDeep == want || !deepEph {
				t.Errorf("RepoIDOfKey(%q) = %q, ephemeral %v: it walked up from what it was given", deep, atDeep, deepEph)
			}
		})
	}
	if rid, eph := RepoIDOfKey(""); rid != "" || !eph {
		t.Errorf("RepoIDOfKey(\"\") = %q, %v; want no id, ephemeral", rid, eph)
	}
}

// TestRepoIDOfKey_ARefusedReadIsNoID: a git file that is there and refused
// gives no id from the key either, never the path form (RepoID's rule).
func TestRepoIDOfKey_ARefusedReadIsNoID(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if rid, eph := RepoID(root); rid != "" || !eph {
		t.Fatalf("premise: RepoID over a config that is a directory = %q, %v; want no id", rid, eph)
	}
	if rid, eph := RepoIDOfKey(Key(root)); rid != "" || !eph {
		t.Errorf("RepoIDOfKey over a config that is a directory = %q, %v; want no id, ephemeral", rid, eph)
	}
}

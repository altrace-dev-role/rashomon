package main

import (
	"os"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/hook"
)

// The git-ignored arrangement of T10 case 3 and T43 case 2. The hook sets a
// listed file aside as git-ignored only where hook.gitIgnored, which fails
// closed, finds all of these: no GIT_ variable that can name another git
// folder, a git folder under the work tree whose HEAD names a ref, and an ignore
// rule that names the file. The fixture's .git is an empty folder, which that
// decision refuses (HEAD absent, so nothing is set aside), so a row about an
// ignored file must write the two files that make git's answer real, then look
// at the walk itself. A row whose file the product does not read as ignored
// tests nothing about ignored files.

// vrIgnoredFile is the git-ignored file of the two rows: a Python source in the
// home work tree's app folder, which the walk lists, and vrIgnoredBase is its
// name as a line may print it.
const (
	vrIgnoredFile = "app/local_settings.py"
	vrIgnoredBase = "local_settings.py"
)

// vrGitEnv are the variables under which the hook sets no file aside
// (internal/hook/gitignored.go, gitEnvNames).
var vrGitEnv = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_CEILING_DIRECTORIES"}

// vrGitIgnored makes rel, a file of the home work tree, one git ignores as the
// hook reads it, and fails the row as an arrangement unless the walk sets
// exactly that file aside.
func (x *vrFx) vrGitIgnored(rel string) {
	x.t.Helper()
	for _, name := range vrGitEnv {
		if _, present := os.LookupEnv(name); present {
			x.t.Fatalf("arrangement: %s is set, and the hook sets no file aside while it is", name)
		}
	}
	x.file(".git/HEAD", "ref: refs/heads/main\n")
	x.file(".gitignore", rel+"\n")
	x.file(rel, "SECRET = 'local'\n")
	x.vrAsideHolds(rel)
}

// vrAsideHolds fails the row as an arrangement unless the hook's own walk of
// the home work tree, as the post hook and the Stop take it, sets rel and no
// other file aside.
func (x *vrFx) vrAsideHolds(rel string) {
	x.t.Helper()
	w, _, ok := hook.TreeWalk(x.st.Key(), x.cwd, func() time.Time { return x.now }, 2*time.Second)
	if !ok {
		x.t.Fatalf("arrangement: the hook's walk of %s is no table", x.cwd)
	}
	if !slices.Equal(w.AsideRels, []string{rel}) {
		x.t.Fatalf("arrangement: the walk should set %s aside and no other file; it set aside %v (table %d rows)", rel, w.AsideRels, len(w.Table))
	}
}

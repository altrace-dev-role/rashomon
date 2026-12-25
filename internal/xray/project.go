package xray

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
)

// scope is the checkouts of one project, any of which a session can belong to,
// and what tells a path in one of them from a path in another project's.
type scope struct {
	// home is the person's home folder, as it is spelled.
	home string
	// roots are the repository and its linked worktrees, each as it is spelled
	// and with its links resolved (checkouts).
	roots []string
	// repos are the checkouts the roots are in, links resolved: a root can be a
	// directory of a repository and not the whole of it.
	repos []string
}

func scopeOf(home, root string) scope {
	pr := scope{home: home, roots: checkouts(filepath.Clean(root))}
	for _, r := range pr.roots {
		if k := baseline.Key(r); !slices.Contains(pr.repos, k) {
			pr.repos = append(pr.repos, k)
		}
	}
	return pr
}

// in is the root that path is in, spelled as path spells it, "" for none. A
// path is read as it is written and then with its links resolved: on macOS an
// agent may record /tmp/p for /private/tmp/p.
func (pr scope) in(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	if root := pr.at(path); root != "" {
		return root
	}
	root := pr.at(baseline.Resolve(path))
	if root == "" {
		return ""
	}
	return Spelled(path, root)
}

// at is the longest root that holds path as it is written, so that a linked
// worktree kept inside the repository is a checkout of its own. It is "" where
// a directory below that root and down to path is a checkout: a submodule or a
// vendored clone is another project, whose sessions are not this one's.
func (pr scope) at(path string) string {
	path = filepath.Clean(path)
	root := ""
	for _, r := range pr.roots {
		if len(r) > len(root) && under(path, r) {
			root = r
		}
	}
	for dir := path; root != "" && dir != root; dir = filepath.Dir(dir) {
		if baseline.IsCheckout(dir) {
			return ""
		}
	}
	return root
}

// elsewhere says that path is in another project: in a checkout on the disk
// that none of the roots is in. A path in no checkout says nothing, since it
// may be a scratch file, and neither does one in a home folder kept in git,
// which is the checkout of every file below it that has no other.
func (pr scope) elsewhere(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	repo := baseline.KeyOf(filepath.Clean(path))
	if !baseline.IsCheckout(repo) {
		return false
	}
	repo = baseline.Resolve(repo)
	return baseline.WideRoot(repo, baseline.Resolve(pr.home)) == "" && !slices.Contains(pr.repos, repo)
}

// namesake says that path is in a directory that is none of the roots and
// whose sessions f's agent keeps in the very folder f is in: my_app and my-app
// have one folder, so its name does not say which of them f is of.
func (pr scope) namesake(f File, path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	for dir := filepath.Clean(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if own, _ := f.Reader.Named(pr.home, f.Path, dir); !own || pr.in(dir) != "" {
			continue
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// Spelled is root, a directory with its links resolved, as path spells it: the
// directory path is or is in that resolves to root. It is root itself where
// path spells none.
func Spelled(path, root string) string {
	for dir := filepath.Clean(path); ; dir = filepath.Dir(dir) {
		if baseline.Resolve(dir) == root {
			return dir
		}
		if dir == filepath.Dir(dir) {
			return root
		}
	}
}

func under(p, root string) bool {
	return p == root || len(p) > len(root) && p[:len(root)] == root && p[len(root)] == filepath.Separator
}

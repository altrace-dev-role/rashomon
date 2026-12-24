package learn

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
)

// The ledger's scope (PF-HD11): a repository's origin, or the checkout.

// scopeClone is a new checkout whose remote named origin is url, none for "".
func scopeClone(t *testing.T, url string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "[core]\n\tbare = false\n"
	if url != "" {
		config += "[remote \"origin\"]\n\turl = " + url + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func scopeMkdir(t *testing.T, elem ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(elem...), 0o700); err != nil {
		t.Fatal(err)
	}
}

// checkoutDir is the name a build before the origin scope gave cwd's ledger.
func checkoutDir(cwd string) string { return dirName(baseline.Key(cwd)) }

// TestHD11_ClonesOfOneOriginShareALedger: every spelling of one origin gives
// one name, from a subdirectory too, and a row written from one clone is
// counted from another. Another repository's name differs.
func TestHD11_ClonesOfOneOriginShareALedger(t *testing.T) {
	root := t.TempDir()
	want := dirName("github.com/org/repo")
	var clones []string
	for _, url := range []string{
		"https://github.com/org/repo.git",
		"https://user:pw@GitHub.com/org/repo",
		"git@github.com:org/repo.git",
		"ssh://git@github.com:22/org/repo.git/",
	} {
		c := scopeClone(t, url)
		clones = append(clones, c)
		got := ProjectDir(root, c)
		if got != want {
			t.Errorf("origin %s: %q, want %q", url, got, want)
		}
		if err := projectElement(got); err != nil {
			t.Errorf("origin %s: %v", url, err)
		}
	}
	sub := filepath.Join(clones[0], "a", "b")
	scopeMkdir(t, sub)
	if got := ProjectDir(root, sub); got != want {
		t.Errorf("a subdirectory: %q, want %q", got, want)
	}
	if got := ProjectDir(root, scopeClone(t, "https://github.com/org/other.git")); got == want {
		t.Errorf("another repository has the same name, %q", got)
	}

	if err := AppendRow(root, ProjectDir(root, clones[0]), FileEpisodes, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if n, err := projectLearnBytes(root, ProjectDir(root, clones[2])); err != nil || n != 3 {
		t.Errorf("the other clone's ledger holds %d bytes, %v; want the 3 the first wrote", n, err)
	}
}

// TestHD11_AFileOriginIsItsPath: file:// and the bare absolute path of one
// repository are one name.
func TestHD11_AFileOriginIsItsPath(t *testing.T) {
	root, want := t.TempDir(), dirName("/srv/git/repo")
	for _, url := range []string{"file:///srv/git/repo.git", "/srv/git/repo.git", "/srv/git/repo/"} {
		if got := ProjectDir(root, scopeClone(t, url)); got != want {
			t.Errorf("origin %s: %q, want %q", url, got, want)
		}
	}
}

// TestHD11_AnOlderLedgerIsKept: a ledger under the checkout's name is still
// the project's while the origin has none, and a clone with none of its own
// takes the origin's name. Once the origin's is there, both clones read it.
func TestHD11_AnOlderLedgerIsKept(t *testing.T) {
	const url = "git@github.com:org/repo.git"
	root, origin := t.TempDir(), dirName("github.com/org/repo")
	old, fresh := scopeClone(t, url), scopeClone(t, url)
	scopeMkdir(t, root, DirLearn, checkoutDir(old))
	if got := ProjectDir(root, old); got != checkoutDir(old) {
		t.Errorf("with an older ledger: %q, want %q", got, checkoutDir(old))
	}
	if got := ProjectDir(root, fresh); got != origin {
		t.Errorf("a clone with no ledger: %q, want %q", got, origin)
	}
	scopeMkdir(t, root, DirLearn, origin)
	for _, c := range []string{old, fresh} {
		if got := ProjectDir(root, c); got != origin {
			t.Errorf("with the origin's ledger there: %q, want %q", got, origin)
		}
	}
}

// TestHD11_ABypassedLedgerIsNamed: the checkout's older ledger is named once
// the origin's is read in its place and only while it holds lessons; a clone
// that never had one, and a project with no origin, name none.
func TestHD11_ABypassedLedgerIsNamed(t *testing.T) {
	const url = "git@github.com:org/repo.git"
	root := t.TempDir()
	old, fresh, none := scopeClone(t, url), scopeClone(t, url), scopeClone(t, "")
	write := func(cwd, body string) string {
		dir := filepath.Join(root, DirLearn, checkoutDir(cwd))
		scopeMkdir(t, dir)
		if err := os.WriteFile(filepath.Join(dir, FileLessons), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	want := write(old, "{}")
	write(none, "{}")
	named := func(when, cwd, want string) {
		t.Helper()
		if got := BypassedLegacyDir(root, cwd); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	named("while it is the one read", old, "")
	scopeMkdir(t, root, DirLearn, dirName("github.com/org/repo"))
	named("with the origin's there", old, want)
	named("a clone with none", fresh, "")
	named("no origin", none, "")
	write(old, "")
	named("an empty file", old, "")
}

// TestHD11_NoOriginIsTheCheckout: a repository with no origin, one whose
// origin is a relative path, one whose config is refused and a directory in no
// repository keep the checkout's name, each its own.
func TestHD11_NoOriginIsTheCheckout(t *testing.T) {
	root := t.TempDir()
	refused := scopeClone(t, "")
	config := filepath.Join(refused, ".git", "config")
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	scopeMkdir(t, config) // a directory, which no read of a git file takes
	seen := map[string]string{}
	for name, cwd := range map[string]string{
		"no origin":       scopeClone(t, ""),
		"relative origin": scopeClone(t, "../sibling.git"),
		"refused config":  refused,
		"no repository":   t.TempDir(),
	} {
		got := ProjectDir(root, cwd)
		if got != checkoutDir(cwd) {
			t.Errorf("%s: %q, want the checkout's %q", name, got, checkoutDir(cwd))
		}
		if other, ok := seen[got]; ok {
			t.Errorf("%s and %s share %q", name, other, got)
		}
		seen[got] = name
	}
}

// TestHD11_SourcesLookUnderSources: files placed under the checkout's name are
// found there with no ledger beside them, and a ledger under the checkout's
// name is no reason to look for them there.
func TestHD11_SourcesLookUnderSources(t *testing.T) {
	const url = "git@github.com:org/repo.git"
	root, origin := t.TempDir(), dirName("github.com/org/repo")
	placed, ledger := scopeClone(t, url), scopeClone(t, url)
	scopeMkdir(t, root, DirSources, checkoutDir(placed))
	scopeMkdir(t, root, DirLearn, checkoutDir(ledger))
	if got := SourcesDir(root, placed); got != checkoutDir(placed) {
		t.Errorf("files under the older name: %q, want %q", got, checkoutDir(placed))
	}
	if got := SourcesDir(root, ledger); got != origin {
		t.Errorf("no files of its own: %q, want %q", got, origin)
	}
}

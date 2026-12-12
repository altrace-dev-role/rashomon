package purge

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/fold"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// fsRoot is the filesystem root of the volume t.TempDir is on: "/" on Unix,
// the drive's root on Windows.
func fsRoot(t *testing.T) (root, tmp string) {
	t.Helper()
	tmp = t.TempDir()
	return filepath.VolumeName(tmp) + string(filepath.Separator), tmp
}

// TestTRU29_CheckRootRefusesTheFilesystemRootHomeAndWhatEnclosesHome: the
// three roots no store can be, each refused by name, and the roots beside
// and below home that a store can be, each accepted -- including the one
// whose name only begins with home's.
func TestTRU29_CheckRootRefusesTheFilesystemRootHomeAndWhatEnclosesHome(t *testing.T) {
	top, tmp := fsRoot(t)
	home := filepath.Join(tmp, "home", "u")
	for _, c := range []struct {
		root, want string
	}{
		{top, "filesystem root"},
		{home, "is your home directory"},
		{filepath.Join(tmp, "home"), "encloses your home directory"},
		{tmp, "encloses your home directory"},
	} {
		err := CheckRoot(c.root, home)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("CheckRoot(%q, %q) = %v, want an error saying %q", c.root, home, err, c.want)
		}
	}
	for _, ok := range []string{
		filepath.Join(home, ".local", "state", "rashomon"),
		filepath.Join(tmp, "home", "u2"),
		filepath.Join(tmp, "elsewhere"),
	} {
		if err := CheckRoot(ok, home); err != nil {
			t.Errorf("CheckRoot(%q, %q) = %v, want nil", ok, home, err)
		}
	}
}

// TestTRU29_WorkTreeTopFindsAGitEntryOfEitherKind: a .git directory and a
// linked worktree's .git file both mark a top, found from any depth below
// it; with neither above, there is no work tree.
func TestTRU29_WorkTreeTopFindsAGitEntryOfEitherKind(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	linked := filepath.Join(tmp, "linked")
	plain := filepath.Join(tmp, "plain", "a")
	for _, d := range []string{filepath.Join(repo, ".git"), filepath.Join(repo, "a", "b"), filepath.Join(linked, "c"), plain} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(linked, ".git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := WorkTreeTop(filepath.Join(repo, "a", "b")); got != repo {
		t.Errorf("WorkTreeTop under a repository = %q, want %q", got, repo)
	}
	if got := WorkTreeTop(filepath.Join(linked, "c")); got != linked {
		t.Errorf("WorkTreeTop under a linked worktree = %q, want %q", got, linked)
	}
	if got := WorkTreeTop(plain); got != "" && !strings.HasPrefix(tmp, got) {
		t.Errorf("WorkTreeTop outside any work tree = %q, want none below %s", got, tmp)
	}
}

// TestTRU28_FilterCreatedDirsKeepsOnlyWhatWatchCreates: install.json is
// editable, so a created_dirs entry is removed only if it is the root, the
// configuration directory, or a parent of either -- and never home, a parent
// of home, a filesystem root or a relative path.
func TestTRU28_FilterCreatedDirsKeepsOnlyWhatWatchCreates(t *testing.T) {
	top, tmp := fsRoot(t)
	home := filepath.Join(tmp, "h")
	root := filepath.Join(home, ".local", "state", "rashomon")
	config := filepath.Join(home, ".claude")
	keep, refused := FilterCreatedDirs([]string{
		root, filepath.Join(home, ".local", "state"), filepath.Join(home, ".local"), config,
		home, tmp, top, filepath.Join(home, "Documents"), "relative", filepath.Join(root, "runs"),
	}, root, config, home)
	wantKeep := []string{root, filepath.Join(home, ".local", "state"), filepath.Join(home, ".local"), config}
	if !slices.Equal(keep, wantKeep) {
		t.Errorf("kept %q, want %q", keep, wantKeep)
	}
	if len(refused) != 6 {
		t.Errorf("refused %q, want the six that are not watch's to remove", refused)
	}
}

// storeAt lays out a store root holding one of each name rashomon writes,
// plus a file and a directory of the user's.
func storeAt(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "rashomon")
	for _, f := range []string{
		InstallMeta, InstallKey, "gaps.ndjson", "forgotten-hosts.ndjson", "pause", "recap.json",
		".install.json.tmp-123", "runs/s1/records.ndjson", "runs/s1/seq", "baseline/proj-0123456789ab.json",
		"consent.json", ".consent.json.tmp-1", "harnesses.json", ".harnesses.json.tmp-1",
		"harness_counts.json", "harness_counts.lock", ".harness_counts.json.rashomon-1",
		"recap.json.tmp", ".recap.json.tmp-1", "record_scope", ".record_scope.tmp-1",
		"steer_disclosure", ".steer_disclosure.tmp-1", "mine.txt", "other/x",
	} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestTRU28_PlanListsRashomonsNamesWithTheAnchorsLast: the plan holds every
// name rashomon writes, a directory after what is in it, install.json and
// then install.key at the end; the user's file and directory are foreign,
// and with them in it the root is not planned for removal.
func TestTRU28_PlanListsRashomonsNamesWithTheAnchorsLast(t *testing.T) {
	root := storeAt(t)
	p, err := Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	n := len(p.Files)
	if p.Files[n-2] != filepath.Join(root, InstallMeta) || p.Files[n-1] != filepath.Join(root, InstallKey) {
		t.Errorf("the plan does not end with install.json then install.key: %q", p.Files[n-2:])
	}
	at := func(rel string) int {
		return slices.Index(p.Files, filepath.Join(root, filepath.FromSlash(rel)))
	}
	for _, rel := range []string{"gaps.ndjson", "forgotten-hosts.ndjson", "pause", "recap.json", ".install.json.tmp-123",
		"runs/s1/records.ndjson", "runs/s1/seq", "runs/s1", "runs", "baseline/proj-0123456789ab.json", "baseline",
		"consent.json", ".consent.json.tmp-1", "harnesses.json", ".harnesses.json.tmp-1",
		"harness_counts.json", "harness_counts.lock", ".harness_counts.json.rashomon-1",
		"recap.json.tmp", ".recap.json.tmp-1", "record_scope", ".record_scope.tmp-1",
		"steer_disclosure", ".steer_disclosure.tmp-1"} {
		if at(rel) < 0 {
			t.Errorf("the plan does not list %s", rel)
		}
	}
	if !(at("runs/s1/seq") < at("runs/s1") && at("runs/s1") < at("runs")) {
		t.Errorf("a directory comes before what is in it: %q", p.Files)
	}
	wantForeign := []string{filepath.Join(root, "mine.txt"), filepath.Join(root, "other")}
	if !slices.Equal(p.Foreign, wantForeign) {
		t.Errorf("foreign = %q, want %q", p.Foreign, wantForeign)
	}
	if p.RemoveRoot {
		t.Errorf("the root is planned for removal while it holds the user's files")
	}
	if at("mine.txt") >= 0 || at("other/x") >= 0 {
		t.Errorf("the plan lists the user's files: %q", p.Files)
	}
}

// TestTRU28_ExecuteKeepsTheAnchorsWhenAPathCannotGo: a file written into a
// planned directory after the plan was made -- a live hook's -- keeps that
// directory, and so keeps install.json, install.key and the root, which is
// what lets the next purge accept the root and finish. Nothing unplanned is
// removed.
func TestTRU28_ExecuteKeepsTheAnchorsWhenAPathCannotGo(t *testing.T) {
	root := filepath.Join(t.TempDir(), "rashomon")
	for _, f := range []string{InstallMeta, InstallKey, "runs/s1/records.ndjson"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Build(root, []string{root}, "")
	if err != nil {
		t.Fatal(err)
	}
	late := filepath.Join(root, "runs", "s1", "spill.ndjson")
	if err := os.WriteFile(late, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	out := p.Execute()
	for _, kept := range []string{InstallMeta, InstallKey} {
		if _, err := os.Stat(filepath.Join(root, kept)); err != nil {
			t.Errorf("%s was removed although a planned path could not be: %v", kept, err)
		}
	}
	if _, err := os.Stat(late); err != nil {
		t.Errorf("a file the plan never named was removed: %v", err)
	}
	for _, want := range []string{filepath.Join(root, "runs", "s1"), filepath.Join(root, InstallMeta), root} {
		if !slices.Contains(out.Remaining, want) {
			t.Errorf("Remaining %q does not name %s", out.Remaining, want)
		}
	}
	if !slices.Contains(out.Removed, filepath.Join(root, "runs", "s1", "records.ndjson")) {
		t.Errorf("Removed %q does not name the file that went", out.Removed)
	}
}

// TestTRU28_ExecuteRemovesTheEmptyRootThenCreatedDirsDeepestFirst: once
// everything is gone, the root goes, then each created directory that is
// empty, innermost first; one that is not empty is left, and is not counted
// as a planned path that remains.
func TestTRU28_ExecuteRemovesTheEmptyRootThenCreatedDirsDeepestFirst(t *testing.T) {
	home := t.TempDir()
	state := filepath.Join(home, ".local", "state")
	root := filepath.Join(state, "rashomon")
	config := filepath.Join(home, ".claude")
	for _, d := range []string{root, config} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(root, InstallMeta), filepath.Join(root, InstallKey), filepath.Join(config, "keep.json")} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	created := []string{filepath.Join(home, ".local"), state, root, config}
	p, err := Build(root, created, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{root, state, filepath.Join(home, ".local"), config}; !slices.Equal(p.CreatedDirs[:3], want[:3]) {
		t.Errorf("created dirs are not deepest first: %q", p.CreatedDirs)
	}
	out := p.Execute()
	if len(out.Remaining) != 0 {
		t.Errorf("Remaining = %q, want none", out.Remaining)
	}
	for _, gone := range []string{root, state, filepath.Join(home, ".local")} {
		if _, err := os.Stat(gone); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(config, "keep.json")); err != nil {
		t.Errorf("a created directory that was not empty lost its contents: %v", err)
	}
	if !slices.Equal(out.Left, []string{config}) {
		t.Errorf("Left = %q, want the one created directory that was not empty", out.Left)
	}
}

// writeFiles creates each path, and its parents, holding a byte.
func writeFiles(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// TestTRU28_ACreatedDirThatIsNowASymlinkIsLeft: watch created the
// configuration directory, and the user has since replaced it with a link
// into a dotfiles repository. Removing the link would take Claude Code's
// configuration away, so it is never planned and never removed -- whether it
// was a link when the plan was made or became one afterwards.
func TestTRU28_ACreatedDirThatIsNowASymlinkIsLeft(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "rashomon")
	config := filepath.Join(home, ".claude")
	target := filepath.Join(home, "dotfiles", "claude")
	writeFiles(t, filepath.Join(root, InstallMeta), filepath.Join(root, InstallKey), filepath.Join(target, "settings.json"))
	if err := os.Symlink(target, config); err != nil {
		t.Skipf("symlinks are not available here: %v", err)
	}

	p, err := Build(root, []string{config, root}, "")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(p.CreatedDirs, config) || !slices.Equal(p.NotDirs, []string{config}) {
		t.Errorf("CreatedDirs = %q, NotDirs = %q; want the link only under NotDirs", p.CreatedDirs, p.NotDirs)
	}

	// The same directory, a real one when the plan is made and a link by
	// the time it is carried out.
	swapped := filepath.Join(home, ".config-dir")
	if err := os.Mkdir(swapped, 0o700); err != nil {
		t.Fatal(err)
	}
	p.CreatedDirs = append(p.CreatedDirs, swapped)
	if err := os.Remove(swapped); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "dotfiles"), swapped); err != nil {
		t.Fatal(err)
	}

	out := p.Execute()
	for _, link := range []string{config, swapped} {
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s is no longer the link it was: %v", link, err)
		}
	}
	if _, err := os.Stat(filepath.Join(target, "settings.json")); err != nil {
		t.Errorf("the link's target lost its contents: %v", err)
	}
	if !slices.Equal(out.NotDir, []string{swapped}) {
		t.Errorf("NotDir = %q, want the directory that became a link after the plan", out.NotDir)
	}
	if len(out.Remaining)+len(out.Stranded) != 0 {
		t.Errorf("Remaining = %q, Stranded = %q; a link left on purpose is not a planned path that remains", out.Remaining, out.Stranded)
	}
}

// TestTRU28_InstallKeyStaysWhileInstallJSONDoes: install.json that cannot
// be removed keeps install.key, and the root, so the next purge still
// accepts the root.
func TestTRU28_InstallKeyStaysWhileInstallJSONDoes(t *testing.T) {
	root := filepath.Join(t.TempDir(), "rashomon")
	// A directory with something in it, so os.Remove of it fails.
	writeFiles(t, filepath.Join(root, InstallMeta, "held"), filepath.Join(root, InstallKey))
	p, err := Build(root, []string{root}, "")
	if err != nil {
		t.Fatal(err)
	}
	out := p.Execute()
	if _, err := os.Stat(filepath.Join(root, InstallKey)); err != nil {
		t.Errorf("install.key was removed although install.json could not be: %v", err)
	}
	for _, want := range []string{filepath.Join(root, InstallMeta), filepath.Join(root, InstallKey), root} {
		if !slices.Contains(out.Remaining, want) {
			t.Errorf("Remaining %q does not name %s", out.Remaining, want)
		}
	}
	if len(out.Stranded) != 0 {
		t.Errorf("Stranded = %q; with both anchors kept a rerun finishes, so nothing is stranded", out.Stranded)
	}
}

// TestTRU28_WhatFailsAfterTheAnchorsIsStranded: once install.json and
// install.key are gone a rerun refuses the root, so a planned path that
// cannot be removed after them -- the binary here -- is stranded, not
// remaining: it has to be removed by hand.
func TestTRU28_WhatFailsAfterTheAnchorsIsStranded(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "rashomon")
	binary := filepath.Join(dir, "bin", "rashomon")
	// A directory with something in it stands in for a binary that cannot
	// be removed.
	writeFiles(t, filepath.Join(root, InstallMeta), filepath.Join(root, InstallKey), filepath.Join(binary, "held"))
	p, err := Build(root, []string{root}, binary)
	if err != nil {
		t.Fatal(err)
	}
	out := p.Execute()
	if len(out.Remaining) != 0 {
		t.Errorf("Remaining = %q; nothing a rerun could reach is left", out.Remaining)
	}
	if !slices.Equal(out.Stranded, []string{binary}) {
		t.Errorf("Stranded = %q, want the binary", out.Stranded)
	}
	if _, err := os.Stat(root); err == nil {
		t.Errorf("the root is still there")
	}
}

// TestTRU28_PurgeLeavesUserFilesInsideRunsAndBaseline: RASHOMON_HOME may name a
// directory the user already keeps things in, "runs" and "baseline" being
// ordinary names for them. Purge removes the entries rashomon writes in
// those two directories and nothing else: a file or directory of the user's
// there, beside or inside a run directory, is left with every directory
// above it, and the plan names it as foreign.
func TestTRU28_PurgeLeavesUserFilesInsideRunsAndBaseline(t *testing.T) {
	root := storeAt(t)
	mine := []string{
		"runs/notes.txt",            // a file beside the run directories
		"runs/s1/my-analysis.md",    // a file inside one of them
		"runs/experiment-7/log.csv", // a whole directory that is not a session's
		"baseline/mine.txt",
	}
	for _, f := range mine {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("user data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if o := p.Execute(); len(o.Remaining)+len(o.Stranded) > 0 {
		t.Errorf("a plan that leaves user files must still complete: remaining %q, stranded %q", o.Remaining, o.Stranded)
	}
	for _, f := range mine {
		abs := filepath.Join(root, filepath.FromSlash(f))
		if b, err := os.ReadFile(abs); err != nil || string(b) != "user data" {
			t.Errorf("purge removed %s, which rashomon did not write (%v)", f, err)
		}
		if !slices.Contains(p.Foreign, abs) {
			t.Errorf("the plan does not name %s as foreign: %q", f, p.Foreign)
		}
	}
	// What rashomon wrote beside them still goes.
	for _, gone := range []string{"runs/s1/records.ndjson", "runs/s1/seq", "baseline/proj-0123456789ab.json", "gaps.ndjson"} {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(gone))); err == nil {
			t.Errorf("purge left %s, which rashomon wrote", gone)
		}
	}
	if p.RemoveRoot {
		t.Errorf("the root is planned for removal while it holds the user's files")
	}
}

// TestTRU28_PurgeDoesNotTakeASymlinkAsRashomonsDirectory: a "runs" or "baseline"
// that is a link into the user's own tree was not made by rashomon. The
// files behind it are never touched, and the link is left as the user's.
func TestTRU28_PurgeDoesNotTakeASymlinkAsRashomonsDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "rashomon")
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	for _, d := range []string{root, filepath.Join(elsewhere, "run1")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(root, InstallMeta), filepath.Join(root, InstallKey),
		filepath.Join(elsewhere, "run1", "records.ndjson")} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(elsewhere, filepath.Join(root, "runs")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	p, err := Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	p.Execute()
	if _, err := os.Stat(filepath.Join(elsewhere, "run1", "records.ndjson")); err != nil {
		t.Errorf("purge removed a file behind a symlink: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "runs")); err != nil {
		t.Errorf("purge removed the user's symlink %s: %v", filepath.Join(root, "runs"), err)
	}
}

// TestTRU28_PurgeLeavesALinkNamedLikeOneOfItsFiles: a symlink or a directory at
// the name of a file rashomon writes is not a file rashomon wrote, at the
// store root and inside runs and baseline alike.
func TestTRU28_PurgeLeavesALinkNamedLikeOneOfItsFiles(t *testing.T) {
	root := filepath.Join(t.TempDir(), "rashomon")
	if err := os.MkdirAll(filepath.Join(root, "consent.json"), 0o700); err != nil { // an empty directory
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "users-gaps")
	for _, f := range []string{filepath.Join(root, InstallMeta), filepath.Join(root, InstallKey), target} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(target, filepath.Join(root, "gaps.ndjson")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	p, err := Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	p.Execute()
	for _, kept := range []string{"consent.json", "gaps.ndjson"} {
		if _, err := os.Lstat(filepath.Join(root, kept)); err != nil {
			t.Errorf("purge removed %s, which is not a regular file rashomon wrote: %v", kept, err)
		}
	}
}

// TestTRU28_PurgeLeavesALinkInsideARunDirectory: a link at the name of a run
// file, and a directory at the name of a baseline file, are the user's.
func TestTRU28_PurgeLeavesALinkInsideARunDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "rashomon")
	target := filepath.Join(t.TempDir(), "users-seq")
	for _, d := range []string{filepath.Join(root, "runs", "s1"), filepath.Join(root, "baseline", "proj-0123456789ab.json")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(root, InstallMeta), filepath.Join(root, InstallKey), target} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(target, filepath.Join(root, "runs", "s1", "seq")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	p, err := Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	p.Execute()
	for _, kept := range []string{"runs/s1/seq", "baseline/proj-0123456789ab.json", "runs/s1", "runs", "baseline"} {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(kept))); err != nil {
			t.Errorf("purge removed %s, which is not a regular file rashomon wrote: %v", kept, err)
		}
	}
}

// storeFileConsts returns every string constant internal/store declares with a
// File prefix -- the names the store writes -- keyed by constant name. They
// are read from the source, so a constant added tomorrow is found without
// anyone adding it here.
func storeFileConsts(t *testing.T) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, filepath.Join("..", "store"), func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				gd, ok := d.(*ast.GenDecl)
				if !ok || gd.Tok != token.CONST {
					continue
				}
				for _, spec := range gd.Specs {
					vs := spec.(*ast.ValueSpec)
					for i, id := range vs.Names {
						if !strings.HasPrefix(id.Name, "File") || i >= len(vs.Values) {
							continue
						}
						lit, ok := vs.Values[i].(*ast.BasicLit)
						if !ok || lit.Kind != token.STRING {
							continue
						}
						v, err := strconv.Unquote(lit.Value)
						if err != nil {
							t.Fatal(err)
						}
						found[id.Name] = v
					}
				}
			}
		}
	}
	return found
}

// TestTRU28_PurgeListsEveryNameItsWritersExport: a name a writer exports and
// purge's lists lack would be left behind as "foreign" -- every purge noisy,
// and nobody told. Every File* constant of internal/store is either an anchor,
// a root file or a run file in purge's lists, and the names fold and baseline
// export are owned where those packages write them. internal/store is read
// from its source, so a constant added there fails this test until purge lists
// it. A constant that begins a family of names stands for those names, each
// checked: its bare value is no file the store writes.
func TestTRU28_PurgeListsEveryNameItsWritersExport(t *testing.T) {
	consts := storeFileConsts(t)
	if len(consts) < 15 {
		t.Fatalf("found %d File constants in internal/store, fewer than the 17 it had: the scan is broken: %v", len(consts), consts)
	}
	families := map[string][]string{"FileFiredPrefix": store.FiredEvents(), "FileBlastReadPrefix": {"0123456789abcdef"},
		"FileNoticeKindPrefix": {"0123456789abcdef"}, "FileNoticeUnindexedPrefix": {"0123456789abcdef"},
		"FileNoticeUnreadPrefix": {"0123456789abcdef"}, "FileNoticeLastIndexPrefix": {"0123456789abcdef"},
		"FileNoticeOutsidePrefix": {"0123456789abcdef"}, "FileTreeStatePrefix": {"0123456789abcdef"},
		"FileNoticeHeldPrefix": {"0123456789abcdef"}}
	for name, v := range consts {
		if suffixes, ok := families[name]; ok {
			for _, s := range suffixes {
				if !ownTreeFile(v+s, true, 1) {
					t.Errorf("store.%s+%q is written by the store but purge does not list it", name, s)
				}
			}
			continue
		}
		anchor := v == InstallMeta || v == InstallKey
		if !anchor && !ownName(v) && !ownTreeFile(v, true, 1) {
			t.Errorf("store.%s = %q is written by the store but purge does not list it", name, v)
		}
	}

	run := func(name string) bool { return ownTreeFile(name, true, 1) }
	for _, name := range []string{fold.FileName, fold.MidFileName, fold.TempPrefix + "123456"} {
		if !run(name) {
			t.Errorf("fold writes %q in a run directory and purge does not list it", name)
		}
	}
	base := func(name string) bool { return ownTreeFile(name, false, 0) }
	for _, name := range []string{baseline.LockName, baseline.TempPrefix + "123456", "proj-0123456789ab" + baseline.FileExt} {
		if !base(name) {
			t.Errorf("baseline writes %q in its directory and purge does not list it", name)
		}
	}
	// Each belongs to its own directory only.
	if base(fold.FileName) || run(baseline.LockName) {
		t.Errorf("a run file is taken as a baseline file, or the reverse")
	}
}

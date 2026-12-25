package xray

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// realDir is a new folder with its links resolved: macOS keeps a test's under
// /var, a link to /private/var.
func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// checkout makes dir, and the root of a checkout where git is true.
func checkout(t *testing.T, dir string, git bool) string {
	t.Helper()
	made := dir
	if git {
		made = filepath.Join(dir, ".git")
	}
	if err := os.MkdirAll(made, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// viewed is an Antigravity session that looks at the paths, in order.
func viewed(paths ...string) string {
	var b strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&b, geminiOf, p)
	}
	return b.String()
}

const (
	codexDay  = ".codex/sessions/2026/12/22/rollout-"
	brainDir  = ".gemini/antigravity/brain/"
	brainFile = "/.system_generated/logs/transcript_full.jsonl"
)

// called is the word of each of found's lines that says which session it is: a rollout's end or an Antigravity conversation's folder.
func called(found []string) []string {
	var out []string
	for _, f := range found {
		_, f, _ = strings.Cut(f, " ")
		f = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(f, codexDay), brainDir), brainFile)
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".jsonl"))
	}
	slices.Sort(out)
	return out
}

// TestDiscover_APathInAnotherCheckoutDecides (W11-A1-H1, H2): a repository
// inside this one is another project, a linked worktree inside it is not, and
// a path is read without its dots. Of a file that records no directory the
// first path in a checkout says whose it is, and a path in none says nothing.
// Break: take the first root a path is under, or every directory below it, and
// the vendored repository's sessions are read as this one's; go on past a path
// in another checkout, and so are those of a project that read one file here.
func TestDiscover_APathInAnotherCheckoutDecides(t *testing.T) {
	base := realDir(t)
	app, other := checkout(t, filepath.Join(base, "app"), true), checkout(t, filepath.Join(base, "other"), true)
	checkout(t, filepath.Join(app, "sub"), false)
	lib := checkout(t, filepath.Join(app, "vendor", "lib"), true)
	inside := checkout(t, filepath.Join(app, "wt", "feature"), false)
	admin := checkout(t, filepath.Join(app, ".git", "worktrees", "feature"), false)
	for p, body := range map[string]string{filepath.Join(admin, "gitdir"): filepath.Join(inside, ".git"), filepath.Join(inside, ".git"): "gitdir: " + admin} {
		if err := os.WriteFile(p, []byte(body+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{}
	for name, cwd := range map[string]string{"own": app, "below": filepath.Join(app, "sub"), "nested": lib, "deeper": filepath.Join(lib, "pkg"),
		"worktree": inside, "dots": app + "/sub/../sub", "climbs": app + "/../other",
		"returns": other + "/../app/gone"} {
		files[codexDay+name+".jsonl"] = fmt.Sprintf(codexOf, cwd)
	}
	here, there, scratch := filepath.Join(app, "sub", "a.go"), filepath.Join(other, "b.go"), filepath.Join(base, "notes.txt")
	for name, paths := range map[string][]string{"g-here": {here, there}, "g-there": {there, here}, "g-scratch": {scratch, here},
		"g-nested": {filepath.Join(lib, "c.go"), here}, "g-relative": {"a.go", here}, "g-none": {scratch}} {
		files[brainDir+name+brainFile] = viewed(paths...)
	}
	home := agentsHome(t, files)
	want := []string{"below", "dots", "g-here", "g-relative", "g-scratch", "own", "returns", "worktree"}
	if got := called(found(t, home, app)); !slices.Equal(got, want) {
		t.Errorf("found %v\nwant  %v", got, want)
	}
	in, err := Discover(home, app, Query{})
	if err != nil || in.Others != len(files)-len(want) || in.Unread != 0 {
		t.Errorf("%d of other projects and %d unread, %v; want the %d left out counted", in.Others, in.Unread, err, len(files)-len(want))
	}
}

// A path in the repository a root is a part of is no other project's, and nor
// is one in a home folder kept in git for its dotfiles, which is the checkout
// of every file in it that has no other. Break: compare with the roots alone,
// or take any .git for a project's.
func TestDiscover_TheRepositoryAroundTheRootIsNoOtherProject(t *testing.T) {
	repo := checkout(t, filepath.Join(realDir(t), "repo"), true)
	api := checkout(t, filepath.Join(repo, "api"), false)
	home := agentsHome(t, map[string]string{brainDir + "g1" + brainFile: viewed(filepath.Join(repo, "web", "a.ts"), filepath.Join(api, "b.go"))})
	if got := called(found(t, home, api)); !slices.Equal(got, []string{"g1"}) {
		t.Errorf("found %v, want the session that read a file beside the root first", got)
	}
	home = agentsHome(t, nil)
	checkout(t, home, true)
	app := checkout(t, filepath.Join(home, "app"), true)
	p := filepath.Join(home, filepath.FromSlash(brainDir+"g2"+brainFile))
	checkout(t, filepath.Dir(p), false)
	if err := os.WriteFile(p, []byte(viewed(filepath.Join(home, "notes.txt"), filepath.Join(app, "b.go"))), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := called(found(t, home, app)); !slices.Equal(got, []string{"g2"}) {
		t.Errorf("found %v, want the session that read a file of the home folder first", got)
	}
}

// TestDiscover_AFolderTwoDirectoriesShareIsReadForItsPaths (W11-A1-H2): my_app
// and my-app have one Cursor folder, whose files record no directory. One whose
// first path is in the other directory is the other's; one whose paths say
// nothing is the folder's. Break: answer from the folder's name, and both
// projects' sessions are each one's.
func TestDiscover_AFolderTwoDirectoriesShareIsReadForItsPaths(t *testing.T) {
	base := realDir(t)
	app, twin := checkout(t, filepath.Join(base, "my_app"), true), checkout(t, filepath.Join(base, "my-app"), false)
	if dashes(app) != dashes(twin) {
		t.Fatal("premise: the two have folders of their own")
	}
	folder := ".cursor/projects/" + strings.TrimLeft(dashes(app), "-") + "/agent-transcripts/"
	home := agentsHome(t, map[string]string{
		folder + "ours.jsonl":     fmt.Sprintf(cursorOf, filepath.Join(app, "a.py")),
		folder + "theirs.jsonl":   fmt.Sprintf(cursorOf, filepath.Join(twin, "a.py")) + fmt.Sprintf(cursorOf, filepath.Join(app, "a.py")),
		folder + "relative.jsonl": fmt.Sprintf(cursorOf, "a.py"),
		folder + "outside.jsonl":  fmt.Sprintf(cursorOf, filepath.Join(base, "notes.txt")),
	})
	if got, want := called(found(t, home, app)), []string{"ours", "outside", "relative"}; !slices.Equal(got, want) {
		t.Errorf("of my_app: found %v, want %v", got, want)
	}
	if got, want := called(found(t, home, twin)), []string{"outside", "relative", "theirs"}; !slices.Equal(got, want) {
		t.Errorf("of my-app: found %v, want %v", got, want)
	}
}

// TestDiscover_ACwdThroughALinkIsRoots (W11-A1-M4): an agent records the
// directory it was started in, which can be a link's spelling of the root, and
// the session's own paths are spelled that way too. Break: compare the paths as
// they are written, and the session is no project's.
func TestDiscover_ACwdThroughALinkIsRoots(t *testing.T) {
	base := realDir(t)
	app, link := checkout(t, filepath.Join(base, "real", "app"), true), filepath.Join(base, "link")
	checkout(t, filepath.Join(app, "sub"), false)
	if err := os.Symlink(filepath.Join(base, "real"), link); err != nil {
		t.Fatal(err)
	}
	spelled := filepath.Join(link, "app")
	home := agentsHome(t, map[string]string{codexDay + "1.jsonl": fmt.Sprintf(codexOf, filepath.Join(spelled, "sub"))})
	for _, root := range []string{app, spelled} {
		in, err := Discover(home, root, Query{})
		if err != nil || len(in.Files) != 1 || in.Files[0].Root != spelled {
			t.Fatalf("Discover(%s) = %+v, %v; want the session, its root spelled %s", root, in, err, spelled)
		}
		s, err := LoadSession(in.Files[0])
		if err != nil || s.Root != spelled {
			t.Errorf("the session's root is %q, %v; want the checkout and not the directory below it", s.Root, err)
		}
	}
	if got := Spelled("/elsewhere", app); got != app {
		t.Errorf("Spelled of a path not in the root = %q, want the root", got)
	}
}

// TestDiscover_AsksOnlyForWhatTheQueryDoes: the sessions of an agent that is
// skipped are not listed, among those left out or anywhere.
func TestDiscover_AsksOnlyForWhatTheQueryDoes(t *testing.T) {
	home := agentsHome(t, map[string]string{codexDay + "1.jsonl": fmt.Sprintf(codexOf, "/w/app"), codexDay + "2.jsonl": fmt.Sprintf(codexOf, "/w/other"),
		brainDir + "g" + brainFile: viewed("/w/app/a")})
	in, err := Discover(home, "/w/app", Query{Skip: func(agent string) bool { return agent == "codex" }})
	if err != nil || len(in.Files) != 1 || in.Files[0].Reader.Agent != "gemini" || in.Others != 0 {
		t.Errorf("found %+v, %v; want the one session of the other agent and nothing counted", in, err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(home, filepath.FromSlash(codexDay+"1.jsonl")), old, old); err != nil {
		t.Fatal(err)
	}
	in, err = Discover(home, "/w/app", Query{Since: time.Now().Add(-24 * time.Hour)})
	if err != nil || len(in.Files) != 1 || in.Stale != 1 || in.Others != 1 {
		t.Errorf("found %+v, %v; want one session, one from before the window and one of another project", in, err)
	}
}

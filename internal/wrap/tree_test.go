package wrap

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// project is a folder with a .git that no git made: HEAD names main at sha a.
func project(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put(t, root, ".git/HEAD", "ref: refs/heads/main\n")
	put(t, root, ".git/refs/heads/main", sha('a')+"\n")
	put(t, root, ".git/config", "[core]\n")
	for p, s := range files {
		put(t, root, p, s)
	}
	return root
}

func sha(c byte) string {
	b := make([]byte, 40)
	for i := range b {
		b[i] = c
	}
	return string(b)
}

func put(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// ops is a difference without its private fields.
func ops(cs []Change) map[string]Change {
	out := map[string]Change{}
	for _, c := range cs {
		out[c.Path] = Change{Path: c.Path, Op: c.Op, Unsure: c.Unsure}
	}
	return out
}

func want(cs ...Change) map[string]Change { return ops(cs) }

func TestTree_WhatChanged(t *testing.T) {
	old := time.Now().Add(-time.Hour)
	for _, c := range []struct {
		name string
		do   func(t *testing.T, root string)
		want map[string]Change
	}{
		{"nothing", func(*testing.T, string) {}, want()},
		{"a new file", func(t *testing.T, r string) { put(t, r, "new.txt", "x") }, want(Change{Path: "new.txt", Op: Created})},
		{"a file changed and its time put back", func(t *testing.T, r string) {
			put(t, r, "a.txt", "ONE")
			must(t, os.Chtimes(filepath.Join(r, "a.txt"), old, old))
		}, want(Change{Path: "a.txt", Op: Modified})},
		{"a file only touched", func(t *testing.T, r string) { must(t, os.Chtimes(filepath.Join(r, "a.txt"), time.Now(), time.Now())) }, want()},
		{"a deletion", func(t *testing.T, r string) { must(t, os.Remove(filepath.Join(r, "a.txt"))) }, want(Change{Path: "a.txt", Op: Deleted})},
		{"a rename is a deletion and a creation", func(t *testing.T, r string) {
			must(t, os.Rename(filepath.Join(r, "a.txt"), filepath.Join(r, "b.txt")))
		}, want(Change{Path: "a.txt", Op: Deleted}, Change{Path: "b.txt", Op: Created})},
		{"a mode", func(t *testing.T, r string) { must(t, os.Chmod(filepath.Join(r, "a.txt"), 0o755)) }, want(Change{Path: "a.txt", Op: Modified})},
		{"a link turned elsewhere", func(t *testing.T, r string) {
			must(t, os.Remove(filepath.Join(r, "link")))
			must(t, os.Symlink("sub/c.txt", filepath.Join(r, "link")))
		}, want(Change{Path: "link", Op: Modified})},
		{"a file git ignores", func(t *testing.T, r string) { put(t, r, ".env", "KEY=2") }, want(Change{Path: ".env", Op: Modified})},
		{"a git hook and git's config", func(t *testing.T, r string) {
			put(t, r, ".git/hooks/pre-commit", "#!/bin/sh\n")
			put(t, r, ".git/config", "[user]\n")
		},
			want(Change{Path: ".git/hooks/pre-commit", Op: Created}, Change{Path: ".git/config", Op: Modified})},
		{"git's own files", func(t *testing.T, r string) { put(t, r, ".git/index", "x"); put(t, r, ".git/objects/aa/bb", "x") }, want()},
		{"a nested repository's own files", func(t *testing.T, r string) { put(t, r, "sub/.git/index", "x") }, want()},
		{"a path the caller leaves out", func(t *testing.T, r string) { put(t, r, "state/run.json", "x"); put(t, r, "states/x", "x") },
			want(Change{Path: "states/x", Op: Created})},
		{"a pipe is not opened", func(t *testing.T, r string) { mkfifo(t, filepath.Join(r, "pipe")) },
			want(Change{Path: "pipe", Op: Created})},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := project(t, map[string]string{"a.txt": "one", "sub/c.txt": "c", ".env": "KEY=1", ".gitignore": ".env\n"})
			must(t, os.Symlink("a.txt", filepath.Join(root, "link")))
			must(t, os.Chtimes(filepath.Join(root, "a.txt"), old, old))
			w := newWatch(Options{Root: root}, "")
			skip := []string{"state"}
			a := w.read(root, skip, Limits{}.orDefault(), time.Now)
			c.do(t, root)
			b := w.read(root, skip, Limits{}.orDefault(), time.Now)
			if a.Cut+b.Cut != "" || len(a.Files) == 0 {
				t.Fatalf("cut %q %q, %d files", a.Cut, b.Cut, len(a.Files))
			}
			if got := ops(diff(a, b)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("changes = %+v\nwant      %+v", got, c.want)
			}
			if same := a.Digest() == b.Digest(); same != (len(c.want) == 0) || a.Digest() == "" {
				t.Errorf("the tree's digest: same = %v with %d changes", same, len(c.want))
			}
		})
	}
}

func TestTree_NotReadWhole(t *testing.T) {
	big, old := "0123456789", time.Now().Add(-time.Hour)
	files := map[string]string{"big.txt": big, "a.txt": "a", "node_modules/m/x.js": "x", "vendor/kept/x.go": "x"}
	protect := declared("kept", spec.ProtectPath, func(r *spec.Rule) { r.Paths = []string{"vendor/kept/"} })
	for _, c := range []struct {
		name string
		do   func(root string)
		want map[string]Change
		gaps []string
	}{
		{"nothing seen is a gap", func(string) {}, want(), []string{"big.txt"}},
		{"another size is a change", func(r string) { put(t, r, "big.txt", big+"0") }, want(Change{Path: "big.txt", Op: Modified}), nil},
		{"another time alone is not known", func(r string) { must(t, os.Chtimes(filepath.Join(r, "big.txt"), old, old)) },
			want(Change{Path: "big.txt", Op: Modified, Unsure: true}), nil},
		{"a generated folder is left out", func(r string) { put(t, r, "node_modules/m/x.js", "y"); put(t, r, "vendor/v/x.go", "y") }, want(), []string{"big.txt"}},
		{"a generated folder a rule names is read", func(r string) { put(t, r, "vendor/kept/x.go", "y") },
			want(Change{Path: "vendor/kept/x.go", Op: Modified}), []string{"big.txt"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := project(t, files)
			w := newWatch(Options{Root: root, Spec: compiled(protect)}, "")
			lim := Limits{Bytes: 5}.orDefault()
			put(t, root, ".git/config", "x")
			a := w.read(root, []string{".git"}, lim, time.Now)
			c.do(root)
			b := w.read(root, []string{".git"}, lim, time.Now)
			if got := ops(diff(a, b)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("changes = %+v\nwant      %+v", got, c.want)
			}
			if got := gaps(a, b); !reflect.DeepEqual(got, c.gaps) {
				t.Errorf("gaps = %q, want %q", got, c.gaps)
			}
		})
	}
}

// A reading that stopped early has files missing from it. What only the other
// reading holds is not settled.
func TestTree_CutShort(t *testing.T) {
	root := project(t, map[string]string{"a": "1", "b": "1", "c": "1", "d": "1"})
	w := newWatch(Options{Root: root}, "")
	whole := w.read(root, []string{".git"}, Limits{}.orDefault(), time.Now)
	few := w.read(root, []string{".git"}, Limits{Files: 2}.orDefault(), time.Now)
	clock := time.Now()
	late := w.read(root, []string{".git"}, Limits{Time: time.Second}.orDefault(), func() time.Time { clock = clock.Add(2 * time.Second); return clock })
	if whole.Cut != "" || few.Cut == "" || late.Cut == "" || few.Cut == late.Cut {
		t.Fatalf("cut = %q, %q, %q", whole.Cut, few.Cut, late.Cut)
	}
	put(t, root, "a", "2")
	now := w.read(root, []string{".git"}, Limits{}.orDefault(), time.Now)
	got := ops(diff(few, now))
	if !reflect.DeepEqual(got, want(Change{Path: "a", Op: Modified}, Change{Path: "c", Op: Created, Unsure: true}, Change{Path: "d", Op: Created, Unsure: true})) {
		t.Errorf("from a short reading: %+v", got)
	}
	if got := ops(diff(whole, few)); !reflect.DeepEqual(got, want(Change{Path: "c", Op: Deleted, Unsure: true}, Change{Path: "d", Op: Deleted, Unsure: true})) {
		t.Errorf("to a short reading: %+v", got)
	}
}

// A folder whose names can be read and whose files cannot, and git's hooks when
// their names cannot: what was not read is not said to be as it was, so the
// reading is cut and a rule held by it is held in part. Break: drop the error of
// the file's own Info, or of the hooks' ReadDir.
func TestTree_AnUnsearchableFolderIsACut(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	code := declared("debug", spec.ForbidCode, func(r *spec.Rule) { r.Pattern, r.Paths = "DEBUG", []string{"src/"} })
	hooks := declared("hooks", spec.ProtectPath, func(r *spec.Rule) { r.Paths = []string{".git/hooks/"} })
	for _, c := range []struct {
		dir  string
		mode os.FileMode
	}{{"src", 0o444}, {".git/hooks", 0o111}} {
		root := project(t, map[string]string{"src/a.x": "one\n", ".git/hooks/pre-commit": "#!/bin/sh\n"})
		w := newWatch(Options{Root: root, Spec: compiled(code, hooks)}, "")
		a := w.read(root, nil, Limits{}.orDefault(), time.Now)
		if a.Cut != "" || len(a.Files) < 2 {
			t.Fatalf("%s: the first reading is cut %q, %d files", c.dir, a.Cut, len(a.Files))
		}
		put(t, root, c.dir+"/new.x", "DEBUG\n")
		dir := filepath.Join(root, c.dir)
		must(t, os.Chmod(dir, c.mode))
		b := w.read(root, nil, Limits{}.orDefault(), time.Now)
		must(t, os.Chmod(dir, 0o755))
		if b.Cut != cutFolder {
			t.Errorf("%s: the reading's cut is %q, want %q", c.dir, b.Cut, cutFolder)
		}
		for _, o := range w.judge(reading{by: disk, stop: 9, changes: diff(a, b), gaps: gaps(a, b), cut: b.Cut}) {
			if o.Verdict == gad.Held && !o.Partial {
				t.Errorf("%s: %s is said to be held whole", c.dir, o.Row)
			}
		}
	}
	// What is gone is not there to be read, and is no cut.
	root := project(t, nil)
	if got := newWatch(Options{Root: root}, "").read(root, nil, Limits{}.orDefault(), time.Now); got.Cut != "" {
		t.Errorf("a repository with no hooks folder is cut: %q", got.Cut)
	}
}

// The limits hold for a tree of folders alone and for one of generated files,
// of which no file is taken. Break: ask for them only where a file is.
func TestTree_LimitsHoldWithNoFileTaken(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"folders":   {"a/b/c/d/x": "", "e/f/x": "", "g/x": ""},
		"generated": {"node_modules/a": "", "node_modules/b": "", "node_modules/c": "", "node_modules/d": "", "node_modules/e": ""},
	} {
		root := project(t, files)
		if name == "folders" {
			for f := range files {
				must(t, os.Remove(filepath.Join(root, f)))
			}
		}
		w := newWatch(Options{Root: root}, "")
		clock, asked := time.Unix(0, 0), 0
		got := w.read(root, []string{".git"}, Limits{Time: 3 * time.Second}.orDefault(), func() time.Time {
			asked++
			clock = clock.Add(time.Second)
			return clock
		})
		if got.Cut != cutTime || asked > 6 || len(got.Files) != 0 {
			t.Errorf("%s: cut %q after %d looks at the clock, %d files", name, got.Cut, asked, len(got.Files))
		}
		if name == "folders" {
			if got := w.read(root, []string{".git"}, Limits{Files: 3}.orDefault(), time.Now); got.Cut != cutFiles || len(got.Dirs) != 3 {
				t.Errorf("a limit of 3: cut %q with %d folders", got.Cut, len(got.Dirs))
			}
		}
	}
}

// A file's own time is when it was last written. Where there is none in the
// run's window, or the file is gone, what is known is a time it was over by.
func TestTree_WhenAChangeCame(t *testing.T) {
	const ms = int64(1e6)
	at := func(t int64) File { return File{Digest: sum([]byte{byte(t)}), MTime: t * ms} }
	a := Tree{At: 100, Files: map[string]File{"written": at(5), "backdated": at(6), "gone": at(7), "d/gone": at(8), "e/gone": at(9)},
		Dirs: map[string]int64{".": 1, "d": 2, "e": 3}}
	b := Tree{At: 200, Files: map[string]File{"written": at(150), "backdated": at(4), "new": at(160), "d/moved": at(50), "e/moved": at(51)},
		Dirs: map[string]int64{".": 170, "d": 180, "e": 90}}
	type when struct {
		at   int64
		late bool
	}
	got := map[string]when{}
	for _, c := range diff(a, b) {
		got[c.Path] = when{c.at, c.late}
	}
	if want := map[string]when{"written": {150, false}, "new": {160, false}, "backdated": {200, true}, "gone": {170, true},
		"d/gone": {180, true}, "d/moved": {180, true}, "e/gone": {200, true}, "e/moved": {200, true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("times = %+v\nwant    %+v", got, want)
	}
	root := project(t, map[string]string{"sub/x": "1"})
	dirs := newWatch(Options{Root: root}, "").read(root, nil, Limits{}.orDefault(), time.Now).Dirs
	for _, d := range []string{".", "sub"} {
		fi, err := os.Stat(filepath.Join(root, d))
		must(t, err)
		if dirs[d] != fi.ModTime().UnixMilli() {
			t.Errorf("the folder %q reads as changed at %d, want %d", d, dirs[d], fi.ModTime().UnixMilli())
		}
	}
}

func TestTree_Head(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(root string)
		want string
	}{
		{"a branch", func(string) {}, sha('a')},
		{"a packed branch", func(r string) {
			must(t, os.Remove(filepath.Join(r, ".git/refs/heads/main")))
			put(t, r, ".git/packed-refs", "# pack-refs\n"+sha('b')+" refs/heads/main2\n"+sha('c')+" refs/heads/main\n^"+sha('d')+"\n")
		}, sha('c')},
		{"no branch", func(r string) { put(t, r, ".git/HEAD", sha('e')+"\n") }, sha('e')},
		{"no commit yet", func(r string) { must(t, os.Remove(filepath.Join(r, ".git/refs/heads/main"))) }, ""},
		{"not a name", func(r string) { put(t, r, ".git/HEAD", "ref: ../../etc/passwd\n") }, ""},
		{"no repository", func(r string) { must(t, os.RemoveAll(filepath.Join(r, ".git"))) }, ""},
	} {
		root := project(t, map[string]string{"a": "1"})
		c.do(root)
		if got := newWatch(Options{Root: root}, "").read(root, nil, Limits{}.orDefault(), time.Now).Head; got != c.want {
			t.Errorf("%s: head = %q, want %q", c.name, got, c.want)
		}
	}
}

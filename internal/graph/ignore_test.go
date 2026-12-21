package graph

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gitignore"
)

// ignoreForm is one way the ignore file is made; a nil ensure is SaveFile,
// which makes it beside the index it then saves.
type ignoreForm struct {
	name   string
	ensure func(*os.Root) error
}

// ignoreForms are the two ways the ignore file is made: through no link,
// for the writer of graph.json, and beside the files a replace writes, for
// the index save and the rows' write.
var ignoreForms = []ignoreForm{
	{"EnsureIgnore", EnsureIgnore},
	{"EnsureIgnoreBeside", EnsureIgnoreBeside},
}

// ignoreFormsAndSave are ignoreForms and SaveFile.
var ignoreFormsAndSave = append(ignoreForms[:len(ignoreForms):len(ignoreForms)], ignoreForm{"SaveFile", nil})

// ignoreRun runs form at root: its ensure on a root opened there, or the
// save of an empty index.
func ignoreRun(t *testing.T, form ignoreForm, root string) error {
	t.Helper()
	if form.ensure == nil {
		return SaveFile(root, NewStore(), Header{Repo: "r", Rev: HeaderRev{Commit: "C1"}})
	}
	return form.ensure(ignoreRoot(t, root))
}

// ignoreRoot opens dir as a root, closed when the test ends.
func ignoreRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() }) //nolint:errcheck // read in the test only
	return r
}

// ignoreHolds fails unless p is a regular file holding exactly IgnoreLines.
func ignoreHolds(t *testing.T, p string) {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() {
		t.Errorf("%s: %v (err %v); want a regular file", p, fi, err)
		return
	}
	if got, err := os.ReadFile(p); err != nil || string(got) != IgnoreLines {
		t.Errorf("%s holds %q (err %v); want %q", p, got, err, IgnoreLines)
	}
}

// ignoreNames is the names dir holds, in ReadDir's order; nil for none or
// no dir.
func ignoreNames(dir string) []string {
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return names
}

// TestIGN1_TheIgnoreFileIsMadeWhereNothingIs (screen 20, rulings 53, 77 and
// 217 item 6): with no .rashomon, each form makes the folder and the file,
// a regular file holding the three lines, graph.jsonl, knowledge/ and
// .*.tmp-*. Break: write the file without the temporaries' line, or skip
// it where .rashomon is missing.
func TestIGN1_TheIgnoreFileIsMadeWhereNothingIs(t *testing.T) {
	for _, form := range ignoreForms {
		t.Run(form.name, func(t *testing.T) {
			root := t.TempDir()
			if err := ignoreRun(t, form, root); err != nil {
				t.Fatalf("%s with no .rashomon: %v", form.name, err)
			}
			ignoreHolds(t, filepath.Join(root, filepath.FromSlash(IgnoreFile)))
			if got := ignoreNames(filepath.Join(root, ".rashomon")); strings.Join(got, " ") != ".gitignore" {
				t.Errorf(".rashomon holds %v; want only .gitignore (no temporary left)", got)
			}
		})
	}
}

// TestIGN2_ANameAlreadyThereIsLeftAsItIs: a file, a directory, a link to a
// file and a dangling link at .rashomon/.gitignore are each left as they
// were, and the call is no error, so the write after it goes on. The
// ruled words: "it never changes one that is there". Break: replace the
// file (ReplaceFile), or write through a link at the name.
func TestIGN2_ANameAlreadyThereIsLeftAsItIs(t *testing.T) {
	const mine = "graph.jsonl\n# the person's own line\n"
	for _, form := range ignoreForms {
		for _, at := range []string{"file", "directory", "link to a file", "dangling link"} {
			t.Run(form.name+"/"+at, func(t *testing.T) {
				root := t.TempDir()
				dir := filepath.Join(root, ".rashomon")
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				p := filepath.Join(dir, ".gitignore")
				target := filepath.Join(root, "theirs.txt")
				switch at {
				case "file":
					if err := os.WriteFile(p, []byte(mine), 0o644); err != nil {
						t.Fatal(err)
					}
				case "directory":
					if err := os.Mkdir(p, 0o755); err != nil {
						t.Fatal(err)
					}
				case "link to a file":
					if err := os.WriteFile(target, []byte(mine), 0o644); err != nil {
						t.Fatal(err)
					}
					writeSafeLink(t, target, p)
				case "dangling link":
					writeSafeLink(t, target, p)
				}
				before, err := os.Lstat(p)
				if err != nil {
					t.Fatal(err)
				}
				if err := form.ensure(ignoreRoot(t, root)); err != nil {
					t.Errorf("%s with a %s at the name = %v; want nil", form.name, at, err)
				}
				after, err := os.Lstat(p)
				if err != nil || after.Mode().Type() != before.Mode().Type() || !os.SameFile(before, after) {
					t.Errorf("the %s at the name is now %v (err %v); want it as it was", at, after, err)
				}
				switch at {
				case "file":
					if got, _ := os.ReadFile(p); string(got) != mine {
						t.Errorf("the person's file now holds %q; want %q", got, mine)
					}
				case "link to a file":
					if got, _ := os.ReadFile(target); string(got) != mine {
						t.Errorf("the link's target now holds %q; want %q", got, mine)
					}
				case "dangling link":
					if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
						t.Errorf("Lstat of the dangling link's target = %v; want nothing made there", err)
					}
				}
				if got := ignoreNames(dir); strings.Join(got, " ") != ".gitignore" {
					t.Errorf(".rashomon holds %v; want only .gitignore (no temporary left)", got)
				}
			})
		}
	}
}

// TestIGN3_SaveFileWritesTheIgnoreFileBesideTheIndex: the index save into a
// repository with no .rashomon leaves the ignore file and the index, and a
// second save leaves the ignore file as the first made it. Break: drop the
// EnsureIgnoreBeside call from SaveFile.
func TestIGN3_SaveFileWritesTheIgnoreFileBesideTheIndex(t *testing.T) {
	root := t.TempDir()
	for run := 1; run <= 2; run++ {
		if err := SaveFile(root, NewStore(), Header{Repo: "r", Rev: HeaderRev{Commit: "C1"}}); err != nil {
			t.Fatalf("save %d: %v", run, err)
		}
		ignoreHolds(t, filepath.Join(root, filepath.FromSlash(IgnoreFile)))
		if got := ignoreNames(filepath.Join(root, ".rashomon")); strings.Join(got, " ") != ".gitignore graph.jsonl" {
			t.Errorf("save %d: .rashomon holds %v; want .gitignore and graph.jsonl", run, got)
		}
	}
}

// TestIGN4_AFailedSaveKeepsTheIgnoreFile: where the index save then fails,
// here because a directory holding a file sits at graph.jsonl and the
// rename cannot take its name, the ignore file it made first stays (the
// ruled words: "which stays if that write is then refused or fails"), and
// the directory is as it was. A refused save, over the cap, is
// TestWS1_WC1's third subtest. Break: remove the ignore file on a failed
// save.
func TestIGN4_AFailedSaveKeepsTheIgnoreFile(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, filepath.FromSlash(GraphFile), "kept")
	if err := os.MkdirAll(filepath.Dir(in), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SaveFile(root, NewStore(), Header{Repo: "r", Rev: HeaderRev{Commit: "C1"}}); err == nil {
		t.Fatal("SaveFile over a directory at graph.jsonl = nil; want the rename's error")
	}
	ignoreHolds(t, filepath.Join(root, filepath.FromSlash(IgnoreFile)))
	if got, err := os.ReadFile(in); err != nil || string(got) != "kept\n" {
		t.Errorf("the directory at graph.jsonl now holds %q (err %v); want it as it was", got, err)
	}
	if got := ignoreNames(filepath.Join(root, ".rashomon")); strings.Join(got, " ") != ".gitignore graph.jsonl" {
		t.Errorf(".rashomon holds %v; want .gitignore and the directory graph.jsonl (no temporary left)", got)
	}
}

// TestIGN5_TheIgnoreFileFollowsTheLinkRuleOfItsWrite: the ignore file goes
// where the write after it goes. A .rashomon that is a relative link to a
// directory inside the root is the person's arrangement for the index and
// the rows (WS1 I10), so EnsureIgnoreBeside and SaveFile put the file in
// the directory the link names; the writer of graph.json goes through no
// link (SETUP1 R4), so EnsureIgnore refuses it and makes nothing there. An
// absolute link, a link out of the root and a .rashomon that is a regular
// file are refused by every form with one line naming root/.rashomon, and
// nothing is made where a link points, nor is the index saved. Break:
// follow a link in EnsureIgnore, or make the beside form go through no
// link (which breaks WS1 I10).
func TestIGN5_TheIgnoreFileFollowsTheLinkRuleOfItsWrite(t *testing.T) {
	t.Run("a relative link inside the root is followed beside the index", func(t *testing.T) {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, "elsewhere"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeSafeLink(t, "elsewhere", filepath.Join(root, ".rashomon"))
		if err := SaveFile(root, NewStore(), Header{Repo: "r", Rev: HeaderRev{Commit: "C1"}}); err != nil {
			t.Fatalf("SaveFile through a link inside the root: %v", err)
		}
		ignoreHolds(t, filepath.Join(root, "elsewhere", ".gitignore"))
		if got, err := os.Readlink(filepath.Join(root, ".rashomon")); err != nil || got != "elsewhere" {
			t.Errorf(".rashomon reads %q (err %v); want the link to elsewhere", got, err)
		}
	})
	t.Run("a relative link inside the root refuses the strict form", func(t *testing.T) {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, "elsewhere"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeSafeLink(t, "elsewhere", filepath.Join(root, ".rashomon"))
		writeSafeRefused(t, "EnsureIgnore", EnsureIgnore(ignoreRoot(t, root)), filepath.Join(root, ".rashomon"))
		if got := ignoreNames(filepath.Join(root, "elsewhere")); len(got) != 0 {
			t.Errorf("elsewhere holds %v after the strict form; want nothing", got)
		}
	})
	inside := func(root string) string { return filepath.Join(root, "elsewhere") }
	for _, c := range []struct {
		name   string
		target func(root, out string) string // what the link at .rashomon names
		where  func(root, out string) string // the directory nothing may be made in
	}{
		{"an absolute link inside the root", func(root, _ string) string { return inside(root) }, func(root, _ string) string { return inside(root) }},
		{"an absolute link out of the root", func(_, out string) string { return out }, func(_, out string) string { return out }},
		{"a relative link out of the root", func(root, out string) string {
			rel, err := filepath.Rel(root, out)
			if err != nil {
				panic(err)
			}
			return rel
		}, func(_, out string) string { return out }},
	} {
		for _, form := range ignoreFormsAndSave {
			t.Run(c.name+"/"+form.name, func(t *testing.T) {
				root, out := t.TempDir(), t.TempDir()
				if err := os.Mkdir(inside(root), 0o755); err != nil {
					t.Fatal(err)
				}
				writeSafeLink(t, c.target(root, out), filepath.Join(root, ".rashomon"))
				writeSafeRefused(t, form.name, ignoreRun(t, form, root), filepath.Join(root, ".rashomon"))
				if got := ignoreNames(c.where(root, out)); len(got) != 0 {
					t.Errorf("the directory the link names holds %v; want nothing", got)
				}
			})
		}
	}
	for _, form := range ignoreFormsAndSave {
		t.Run("a regular file at .rashomon/"+form.name, func(t *testing.T) {
			root := t.TempDir()
			p := filepath.Join(root, ".rashomon")
			if err := os.WriteFile(p, []byte("not a folder\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			writeSafeRefused(t, form.name, ignoreRun(t, form, root), p)
			if got, rerr := os.ReadFile(p); rerr != nil || string(got) != "not a folder\n" {
				t.Errorf(".rashomon now holds %q (err %v); want it as it was", got, rerr)
			}
			if got := ignoreNames(root); strings.Join(got, " ") != ".rashomon" {
				t.Errorf("the root holds %v; want only .rashomon", got)
			}
		})
	}
}

// TestIGN6_IgnoresKnowledgeReadsTheKnowledgeLine: the import's note is
// printed only where the ignore file holds the line knowledge/ (ruling 53):
// yes for the file the forms write and for that line with trailing spaces
// and a carriage return; no with the line removed, no file, a directory at
// the name, or no root. Break: answer yes where the file is missing, or
// match knowledge/ inside a longer line.
func TestIGN6_IgnoresKnowledgeReadsTheKnowledgeLine(t *testing.T) {
	write := func(t *testing.T, body string) string {
		t.Helper()
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, ".rashomon"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(IgnoreFile)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}
	made := t.TempDir()
	if err := EnsureIgnore(ignoreRoot(t, made)); err != nil {
		t.Fatal(err)
	}
	asDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(asDir, filepath.FromSlash(IgnoreFile)), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		root string
		want bool
	}{
		{"the file the forms write", made, true},
		{"the line with trailing spaces and a carriage return", write(t, "graph.jsonl\nknowledge/  \r\n"), true},
		{"the line removed", write(t, "graph.jsonl\n.*.tmp-*\n"), false},
		{"the line inside a longer one", write(t, "graph.jsonl\n/knowledge/\nknowledge/*.json\n"), false},
		{"no file", t.TempDir(), false},
		{"a directory at the name", asDir, false},
		{"no root", filepath.Join(t.TempDir(), "missing"), false},
	} {
		if got := IgnoresKnowledge(c.root); got != c.want {
			t.Errorf("%s: IgnoresKnowledge = %v; want %v", c.name, got, c.want)
		}
	}
}

// TestIGN7_TheLinesKeepWhatTheySayOutOfGit: read by the repository's own
// reading of git's ignore rules (internal/gitignore), the file placed at
// .rashomon leaves out of "git status" the index, the imported rows and
// the temporaries rootio leaves (.<name>.tmp-<random>, both the index's
// and the ignore file's own), and lists graph.json and the ignore file
// itself, which a team commits. Break: drop a line, or write a line that
// also covers graph.json.
func TestIGN7_TheLinesKeepWhatTheySayOutOfGit(t *testing.T) {
	rules, err := gitignore.Parse(".rashomon", []byte(IgnoreLines))
	if err != nil {
		t.Fatal(err)
	}
	set, err := gitignore.NewSet(nil, []*gitignore.Rules{rules})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		rel   string
		isDir bool
		want  bool
	}{
		{".rashomon/graph.jsonl", false, true},
		{".rashomon/knowledge", true, true},
		{".rashomon/knowledge/ledger.json", false, true},
		{".rashomon/.graph.jsonl.tmp-3k2j9a", false, true},
		{".rashomon/..gitignore.tmp-3k2j9a", false, true},
		{".rashomon/knowledge/.ledger.json.tmp-3k2j9a", false, true},
		{".rashomon/graph.json", false, false},
		{".rashomon/.gitignore", false, false},
	} {
		if got := set.Ignored(c.rel, c.isDir); got != c.want {
			t.Errorf("Ignored(%s, dir %v) = %v; want %v", c.rel, c.isDir, got, c.want)
		}
	}
	if !strings.HasSuffix(IgnoreLines, "\n") || strings.Count(IgnoreLines, "\n") != 3 {
		t.Errorf("IgnoreLines = %q; want three lines, each ended", IgnoreLines)
	}
}

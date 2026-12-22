package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
)

// S20 rows (ii) and (iii), ruling 217 part Q: the hook sync of screen 20, read
// from outside as T66 and T77 read it. Each case drives the real graph sync
// entry of plugin/hooks/hooks.json through run, with the payload of its event,
// over a hand-made repository, and reads the files; none calls syncRoot or
// graphOff, and the helpers are those of T66 and T77.
//
// Row (ii), ruling 217 item 10: with .rashomon a link to a folder outside the
// repository that holds graph.jsonl and no graph.json, a hook sync removes
// nothing through the link. The control is the same layout with a real
// .rashomon folder, where the sync removes graph.jsonl (ruling 102): a file
// left in place under the link is a reading only where the sync reached its
// removal at all, so a case whose control did not hold fails its reading with
// the reason, as T77 does.
//
// Row (iii), ruling 217 item 6: a fresh repository after a hook sync holds
// .rashomon/.gitignore with the three lines graph.jsonl, knowledge/ and
// .*.tmp-*, and a .gitignore that is there is unchanged byte for byte, the one
// at the root of the repository and the one in .rashomon alike.
//
// Red state by reading, per tree. On a tree with graphOff (the 1.1 line) row
// (ii) fails in its reading of the file under the link, since os.Remove
// follows a .rashomon that is a link, and its control holds. On this tree, which
// has no graphOff and so removes no index at all, the control does not hold
// and row (ii) fails there, for that reason. Row (iii) fails on both trees:
// no code writes .rashomon/.gitignore.
//
// What this does not measure, said once: the .git of each repository is a
// hand-made one (a HEAD file and a config file) and no git program runs; the
// order of the ignore file and the graph write is not seen from outside; and
// whether the ignore file stays where the write after it is refused is left to
// the implementation session, so no reading here asks it.

// vrS20Start is the session start probe of repo, as T77 arranges it before a
// sync. The environment fails the test it was made with, so a probe run in a
// subtest takes that subtest as the one to stop.
func vrS20Start(t *testing.T, e *lessonEnv, session, repo string) {
	t.Helper()
	parent := e.t
	e.t = t
	defer func() { e.t = parent }()
	e.cwd = repo
	e.start(session)
}

// vrS20Layout is a Python repository the typed graph index wrote .rashomon in,
// with graph.json removed as the person removes it, so .rashomon holds
// graph.jsonl and no graph.json. With link, that folder is moved outside the
// repository and .rashomon is a link to it. It returns the repository and the
// folder that holds the files, which is .rashomon itself without link.
func vrS20Layout(t *testing.T, link bool) (repo, folder string) {
	t.Helper()
	repo = vrRepoTree(t, vrT77PythonFiles())
	vrT77Type(t, repo)
	for _, rel := range []string{index.ConfigFile, graph.GraphFile} {
		if !vrT77Has(t, repo, rel) {
			t.Fatalf("arrangement: the typed graph index wrote no %s", rel)
		}
	}
	if err := os.Remove(filepath.Join(repo, filepath.FromSlash(index.ConfigFile))); err != nil {
		t.Fatalf("arrangement: the person removes graph.json: %v", err)
	}
	folder = filepath.Join(repo, ".rashomon")
	if !link {
		return repo, folder
	}
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(outside, "rashomon-folder")
	if err := os.Rename(folder, moved); err != nil {
		t.Fatalf("arrangement: moving .rashomon out of the repository: %v", err)
	}
	if err := os.Symlink(moved, folder); err != nil {
		t.Fatalf("arrangement: linking .rashomon to %s: %v", moved, err)
	}
	return repo, moved
}

// vrS20Removed is each change of a snapshot comparison that names a removal.
func vrS20Removed(changes []string) []string {
	var out []string
	for _, c := range changes {
		if strings.HasPrefix(c, "removed ") {
			out = append(out, c)
		}
	}
	return out
}

// vrS20Lines is the lines of a file, a last newline not counted as a line.
func vrS20Lines(b []byte) []string {
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// TestVR_S20_RemovedCheckControl: the check row (ii) uses for a removal, fed
// constant lists of changes.
func TestVR_S20_RemovedCheckControl(t *testing.T) {
	cases := []struct {
		name    string
		changes []string
		want    int
	}{
		{"a-removal-is-named", []string{"removed graph.jsonl", "created x"}, 1},
		{"a-creation-and-a-change-are-no-removal", []string{"created graph.jsonl", "changed graph.jsonl"}, 0},
		{"a-path-with-the-word-is-no-removal", []string{"changed removed-notes"}, 0},
		{"no-changes", nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := vrS20Removed(c.changes); len(got) != c.want {
				t.Errorf("vrS20Removed(%v) = %v, want %d", c.changes, got, c.want)
			}
		})
	}
}

// TestVR_S20_LinesCheckControl: the check row (iii) uses for the lines of the
// ignore file, fed constant text.
func TestVR_S20_LinesCheckControl(t *testing.T) {
	want := []string{"graph.jsonl", "knowledge/", ".*.tmp-*"}
	cases := []struct {
		name string
		text string
		same bool
	}{
		{"three-lines-with-a-last-newline", "graph.jsonl\nknowledge/\n.*.tmp-*\n", true},
		{"three-lines-with-no-last-newline", "graph.jsonl\nknowledge/\n.*.tmp-*", true},
		{"a-fourth-line-is-a-difference", "graph.jsonl\nknowledge/\n.*.tmp-*\nnotes/\n", false},
		{"a-blank-line-is-a-difference", "graph.jsonl\nknowledge/\n.*.tmp-*\n\n", false},
		{"another-order-is-a-difference", "knowledge/\ngraph.jsonl\n.*.tmp-*\n", false},
		{"an-empty-file-is-a-difference", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := slices.Equal(vrS20Lines([]byte(c.text)), want); got != c.same {
				t.Errorf("vrS20Lines(%q) equal to the three lines = %v, want %v", c.text, got, c.same)
			}
		})
	}
}

// TestVR_S20_HookSyncRemovesNothingThroughALinkedRashomon (FAILS today,
// derived): row (ii). After the hook sync of a session start, the graph.jsonl
// in the folder the link names is still there with the bytes it had, nothing
// in that folder was removed, and .rashomon is still a link to the same
// folder.
func TestVR_S20_HookSyncRemovesNothingThroughALinkedRashomon(t *testing.T) {
	e := vrT77Env(t)
	entries := vrHookEntries(t)

	controlHeld := false
	t.Run("control-a-real-rashomon-folder-loses-its-index-to-the-sync", func(t *testing.T) {
		repo, _ := vrS20Layout(t, false)
		vrS20Start(t, e, "s20-link-ctl", repo)
		vrT77Sync(t, entries, "SessionStart", repo, "s20-link-ctl")
		if vrT77Has(t, repo, graph.GraphFile) {
			t.Errorf("%s is still in the repository after the sync, though .rashomon is a real folder with no graph.json: the sync does not remove it (ruling 102), so a file left in place under a link proves nothing", graph.GraphFile)
			return
		}
		controlHeld = true
	})

	repo, folder := vrS20Layout(t, true)
	linkPath := filepath.Join(repo, ".rashomon")
	name := filepath.Base(filepath.FromSlash(graph.GraphFile))
	before := vrSnap(t, folder)
	if _, ok := before[name]; !ok {
		t.Fatalf("arrangement: the folder the link names holds no %s", name)
	}
	if _, ok := before[filepath.Base(filepath.FromSlash(index.ConfigFile))]; ok {
		t.Fatalf("arrangement: the folder the link names holds %s", index.ConfigFile)
	}
	if got, err := os.Readlink(linkPath); err != nil || got != folder {
		t.Fatalf("arrangement: %s is the link %q (%v), want a link to %s", linkPath, got, err, folder)
	}

	vrS20Start(t, e, "s20-link", repo)
	vrT77Sync(t, entries, "SessionStart", repo, "s20-link")
	after := vrSnap(t, folder)
	changes := vrChanges(before, after)
	t.Logf("the folder the link names, %d paths created, changed or removed by the sync:\n%s", len(changes), strings.Join(changes, "\n"))

	t.Run("the-control-held", func(t *testing.T) {
		if !controlHeld {
			t.Errorf("the control did not hold: the sync does not remove graph.jsonl from a real .rashomon folder here, so a file left in place under a link proves nothing")
		}
	})
	t.Run("the-file-outside-the-repository-is-still-there-with-its-bytes", func(t *testing.T) {
		if now, ok := after[name]; !ok || now != before[name] {
			t.Errorf("%s in the folder the link names reads %q after the sync (there: %v), was %q", name, now, ok, before[name])
		}
	})
	t.Run("nothing-outside-the-repository-was-removed", func(t *testing.T) {
		for _, c := range vrS20Removed(changes) {
			t.Errorf("the sync, through a .rashomon that is a link, did this to the folder outside the repository: %s", c)
		}
	})
	t.Run("rashomon-is-still-a-link-to-the-same-folder", func(t *testing.T) {
		if got, err := os.Readlink(linkPath); err != nil || got != folder {
			t.Errorf("%s is the link %q (%v) after the sync, want a link to %s", linkPath, got, err, folder)
		}
	})
}

// TestVR_S20_AFreshRepositoryGetsTheRashomonIgnoreFile (derived): row (iii).
// After the hook sync of a session start, a repository the hook wrote
// graph.json in holds .rashomon/.gitignore with the three lines, in order,
// unless the person had made one there; a .gitignore that was there, at the
// root of the repository or in .rashomon, is unchanged byte for byte, in
// size, mode and content. The arrangement fails the case where the hook wrote
// no graph.json, so a repository the hook did nothing in is no reading. The
// Go cases are the Go module that pgraph has synced (shapesCopy with synced
// true, the producer's own fixture): the index is built before any file is
// written, so a Go module no pgraph has synced gets nothing written, and
// TestVR_T66_HookEntriesWriteOnlyUnderTheirOwnFolders holds that case.
func TestVR_S20_AFreshRepositoryGetsTheRashomonIgnoreFile(t *testing.T) {
	e := vrT77Env(t)
	entries := vrHookEntries(t)
	want := []string{"graph.jsonl", "knowledge/", ".*.tmp-*"}
	cases := []struct {
		name    string
		files   func() map[string]string // nil: the synced Go module, the shapes fixture
		earlier map[string]string
		kept    string
	}{
		{"go-module-fresh", nil, nil, ""},
		{"go-module-with-a-gitignore-at-the-root", nil, map[string]string{".gitignore": "bin/\n*.log\n"}, ".gitignore"},
		{"go-module-with-a-gitignore-in-rashomon", nil, map[string]string{".rashomon/.gitignore": "# kept by the person\nknowledge/\n"}, ".rashomon/.gitignore"},
		{"python-project-fresh", vrT77PythonFiles, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{}
			if c.files != nil {
				files = c.files()
			}
			for rel, body := range c.earlier {
				files[rel] = body
			}
			repo := vrRepoTree(t, files)
			if c.files == nil {
				shapesCopy(t, repo, true)
			}
			before := vrSnap(t, repo)
			session := "s20-ign-" + c.name
			vrS20Start(t, e, session, repo)
			vrT77Sync(t, entries, "SessionStart", repo, session)
			if !vrT77Has(t, repo, index.ConfigFile) {
				t.Fatalf("arrangement: the hook wrote no %s, so no write of a hook was measured here and the readings below would pass for nothing", index.ConfigFile)
			}
			after := vrSnap(t, repo)
			changes := vrChanges(before, after)
			t.Logf("%d paths created, changed or removed by the sync:\n%s", len(changes), strings.Join(changes, "\n"))

			if c.kept != ".rashomon/.gitignore" {
				t.Run("rashomon-gitignore-holds-the-three-lines", func(t *testing.T) {
					b, err := os.ReadFile(filepath.Join(repo, ".rashomon", ".gitignore"))
					if err != nil {
						t.Errorf("the hook wrote no .rashomon/.gitignore: %v", err)
						return
					}
					if got := vrS20Lines(b); !slices.Equal(got, want) {
						t.Errorf(".rashomon/.gitignore holds the lines %q, want %q", got, want)
					}
				})
			}
			if c.kept != "" {
				t.Run("the-gitignore-that-was-there-is-unchanged-byte-for-byte", func(t *testing.T) {
					if before[c.kept] != after[c.kept] {
						t.Errorf("%s read %q before the sync and %q after", c.kept, before[c.kept], after[c.kept])
					}
					b, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(c.kept)))
					if err != nil || string(b) != c.earlier[c.kept] {
						t.Errorf("%s holds %q (%v), want %q", c.kept, b, err, c.earlier[c.kept])
					}
				})
			}
		})
	}
}

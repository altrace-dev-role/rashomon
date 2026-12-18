package purge

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// TestLearnKept_PurgeRemovesEveryFileLearningKeeps: the files learning writes
// (episodes.ndjson, labels.ndjson, effects.json, marks.json, requests/ and
// responses/ with the replacements a crash leaves) are written by the learn
// package itself, and with the text under sources/<project> at any depth they
// are rashomon's and gone after purge, the emptied folders with them. A file
// of a person's beside them, in requests/ and responses/ too, is foreign and
// stays, and so does a link and a file directly under sources/.
func TestLearnKept_PurgeRemovesEveryFileLearningKeeps(t *testing.T) {
	root := storeAt(t)
	const proj = "work_a-0123456789ab"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(learn.AppendRow(root, proj, learn.FileEpisodes, []byte(`{"key":"k"}`)))
	must(learn.AppendRow(root, proj, learn.FileLabels, []byte(`{"lesson_id":"a"}`)))
	must(learn.ReplaceKept(root, proj, learn.FileEffects, []byte(`{}`)))
	must(learn.ReplaceKept(root, proj, learn.FileMarks, []byte(`{}`)))
	must(learn.ReplaceKept(root, proj, "requests/a.json", []byte(`{}`)))
	must(learn.ReplaceKept(root, proj, "responses/a.json", []byte(`{}`)))
	base := filepath.Join("learn", proj)
	ours := []string{
		filepath.Join(base, learn.FileEpisodes), filepath.Join(base, learn.FileLabels),
		filepath.Join(base, learn.FileEffects), filepath.Join(base, learn.FileMarks),
		filepath.Join(base, "requests", "a.json"), filepath.Join(base, "responses", "a.json"),
		filepath.Join(base, "requests", ".b.json.tmp-123"), filepath.Join(base, "."+learn.FileMarks+".tmp-1"),
		"sources/" + proj + "/review.md", "sources/" + proj + "/tickets/2026/t-1.json",
	}
	mine := []string{filepath.Join(base, "requests", "notes.txt"), filepath.Join(base, "responses", "Notes.json"), "sources/loose.txt"}
	for _, f := range append(slices.Clone(ours[6:]), mine...) {
		p := filepath.Join(root, filepath.FromSlash(f))
		must(os.MkdirAll(filepath.Dir(p), 0o700))
		must(os.WriteFile(p, []byte("x"), 0o600))
	}
	link := filepath.Join(root, "sources", proj, "link")
	must(os.Symlink(filepath.Join(root, "sources", "loose.txt"), link))
	mine = append(mine, filepath.Join("sources", proj, "link"))

	p, err := Build(root, nil, "")
	must(err)
	for _, f := range ours {
		if !slices.Contains(p.Files, filepath.Join(root, filepath.FromSlash(f))) {
			t.Errorf("the plan does not list %s: %q", f, p.Files)
		}
	}
	for _, f := range mine {
		if abs := filepath.Join(root, filepath.FromSlash(f)); !slices.Contains(p.Foreign, abs) || slices.Contains(p.Files, abs) {
			t.Errorf("the plan does not name %s as foreign, or lists it as rashomon's: foreign %q", f, p.Foreign)
		}
	}
	p.Execute()
	for _, f := range ours {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f))); err == nil {
			t.Errorf("purge left %s", f)
		}
	}
	for _, f := range mine {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f))); err != nil {
			t.Errorf("purge removed %s (%v)", f, err)
		}
	}
}

// TestLearnKept_PurgeLeavesAFolderTheScreenDoesNotName: a folder in learn/<project>
// that is not requests or responses, and a dot folder under sources/, is not
// walked into by the learn rule alone: what is in them stays.
func TestLearnKept_PurgeLeavesAFolderTheScreenDoesNotName(t *testing.T) {
	root := storeAt(t)
	keep := []string{"learn/p-0123456789ab/other/x.json", "sources/.hidden/x.txt"}
	for _, f := range keep {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	p.Execute()
	for _, f := range keep {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f))); err != nil {
			t.Errorf("purge removed %s (%v)", f, err)
		}
	}
}

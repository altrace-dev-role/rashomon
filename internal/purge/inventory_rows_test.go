package purge

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/fold"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestTRU23c_EveryNamePurgeTakesHasAnInventoryRow is TRU23's walk the other
// way round. That walk covers the files the writers it drives make, so a
// writer it does not drive leaves a file with no row: the before count
// `rashomon audit --keep` keeps, seed.json, and its temporary file, and the
// install key's temporary file, all written since 1.0, had none until
// screen 22 (the 1.2 review of 12-21). Here every name purge takes by name
// must match an inventory row: the two anchors, topFiles, a name each of
// tempPrefixes starts, a channel-evidence marker, and in a run directory
// runFiles and a name each of runTempPrefixes starts. fold's three names are
// the one exception: nothing outside purge imports internal/fold, so nothing
// in this build writes them, and the test fails the day something does. The
// names purge takes inside its other folders, by each package's predicate,
// are TRU23's walk's to cover. Break: drop the seed.json row.
func TestTRU23c_EveryNamePurgeTakesHasAnInventoryRow(t *testing.T) {
	inv, err := disclose.Default()
	if err != nil {
		t.Fatal(err)
	}
	unwritten := map[string]bool{fold.FileName: true, fold.MidFileName: true, fold.TempPrefix + "1": true}
	root := append([]string{store.ChannelEvidencePrefix + "Stop"}, topFiles...)
	for _, p := range tempPrefixes {
		root = append(root, p+"1")
	}
	run := append([]string(nil), runFiles...)
	for _, p := range runTempPrefixes {
		run = append(run, p+"1")
	}
	var rels []string
	for _, n := range root {
		if !ownName(n) {
			t.Errorf("%s is not a name purge takes at the store root; the sample is wrong", n)
		}
		rels = append(rels, n)
	}
	for _, n := range run {
		if !ownTreeFile(n, true, 1) {
			t.Errorf("%s is not a name purge takes in a run directory; the sample is wrong", n)
		}
		if !unwritten[n] {
			rels = append(rels, path.Join(store.DirRuns, "s1", n))
		}
	}
	rels = append(rels, InstallMeta, InstallKey)
	for _, rel := range rels {
		if !inInventory(rel, inv.Files) {
			t.Errorf("purge takes %s, and no inventory row names it", rel)
		}
	}
	if len(rels) < len(topFiles)+len(runFiles) {
		t.Fatalf("checked %d names, fewer than topFiles and runFiles hold; the test is checking less than it says", len(rels))
	}

	// The exception's tripwire: a writer of fold's files outside purge.
	const foldImport = `"github.com/altrace-dev-role/rashomon/internal/fold"`
	for _, dir := range []string{filepath.Join("..", "..", "internal"), filepath.Join("..", "..", "cmd")} {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			if s := filepath.ToSlash(p); strings.Contains(s, "/internal/purge/") || strings.Contains(s, "/internal/fold/") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if strings.Contains(string(b), foldImport) {
				t.Errorf("%s imports internal/fold: its files now have a writer, so they need inventory rows and leave this test's exception", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// inInventory reports whether rel, a slash path under the store root, is
// described by one of rules, as TRU23's matchesAFileRule matches it: Base and
// Pattern joined by a slash, <session> standing for one path segment.
func inInventory(rel string, rules []disclose.FileRule) bool {
	for _, r := range rules {
		pattern := r.Pattern
		if r.Base != "" {
			pattern = r.Base + "/" + r.Pattern
		}
		if ok, _ := path.Match(strings.ReplaceAll(pattern, "<session>", "*"), rel); ok {
			return true
		}
	}
	return false
}

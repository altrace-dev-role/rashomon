//go:build unix || windows

package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestW9_ADamagedHarnessCountIsCountedFromNothing: a key the file holds as
// null, an entry with no days, and one whose days are null each decode to a
// nil a write would panic through, in a hook that is standing down. Each reads
// as nothing counted and is counted from there, by a stand-down and by a
// detection alone; another key held as null does not stop either. Break: drop
// recordHarness's check for a nil entry or for nil Days, and the write panics.
func TestW9_ADamagedHarnessCountIsCountedFromNothing(t *testing.T) {
	const key = "claude@cursor"
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	mismatch := func(root string) (bool, error) { return RecordHarnessMismatch(root, key, "s1", nil, now) }
	seen := func(root string) (bool, error) { return RecordHarnessSeen(root, key, "s1", now) }
	for name, doc := range map[string]string{
		"a null entry":          `{"v":1,"counts":{"claude@cursor":null}}`,
		"an entry with no days": `{"v":1,"counts":{"claude@cursor":{}}}`,
		"an entry of null days": `{"v":1,"counts":{"claude@cursor":{"days":null}}}`,
		"another null entry":    `{"v":1,"counts":{"claude@codex":null}}`,
		"null counts":           `{"v":1,"counts":null}`,
	} {
		for _, c := range []struct {
			call      string
			record    func(root string) (bool, error)
			stoodDown int
		}{{"RecordHarnessMismatch", mismatch, 1}, {"RecordHarnessSeen", seen, 0}} {
			t.Run(name+"/"+c.call, func(t *testing.T) {
				root := t.TempDir()
				if err := os.WriteFile(filepath.Join(root, FileHarnessCounts), []byte(doc), 0o600); err != nil {
					t.Fatal(err)
				}
				if n, err := HarnessSeenCount(root, key); n != 0 || err != nil {
					t.Errorf("HarnessSeenCount before = %d, %v; want 0, nil", n, err)
				}
				if counted, err := c.record(root); !counted || err != nil {
					t.Fatalf("%s = %v, %v; want it counted", c.call, counted, err)
				}
				if n, err := HarnessSeenCount(root, key); n != 1 || err != nil {
					t.Errorf("HarnessSeenCount after = %d, %v; want 1, nil", n, err)
				}
				day := readHarnessCountsFile(t, root).Counts[key].Days["2026-12-24"]
				if day.Seen != 1 || day.StoodDown != c.stoodDown {
					t.Errorf("the day reads %+v, want seen 1 and stood_down %d", day, c.stoodDown)
				}
			})
		}
	}
}

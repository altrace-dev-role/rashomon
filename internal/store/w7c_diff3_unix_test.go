//go:build unix

package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// TestW7C3_L3_ANamedPipeAtTheHarnessCountsIsNotWaitedOn: the three reads of
// harness_counts.json were os.ReadFile's, and a named pipe at the name held
// each for a writer: the report's two, and the hook's own as it stands down
// (recordHarness reads once with no lock and again under it). Each is refused
// at the open now. The report's reads say so, never zero; the hook's reads as
// a file never written, and its write puts a regular file in the pipe's place.
// Break: read with os.ReadFile in readHarnessCounts, HarnessSeenCount or
// HarnessTotals.
func TestW7C3_L3_ANamedPipeAtTheHarnessCountsIsNotWaitedOn(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, FileHarnessCounts)
	fifoAt(t, path)

	var seen int
	var totals []HarnessTotal
	var seenErr, totalsErr error
	returnsWithin(t, 2*time.Second, func() { seen, seenErr = HarnessSeenCount(root, "claude@cursor") })
	if seen != 0 || !errors.Is(seenErr, regfile.ErrNotRegular) {
		t.Errorf("HarnessSeenCount on a named pipe = %d, %v; want ErrNotRegular", seen, seenErr)
	}
	returnsWithin(t, 2*time.Second, func() { totals, totalsErr = HarnessTotals(root) })
	if totals != nil || !errors.Is(totalsErr, regfile.ErrNotRegular) {
		t.Errorf("HarnessTotals on a named pipe = %v, %v; want ErrNotRegular", totals, totalsErr)
	}
	var fresh harnessCounts
	returnsWithin(t, 2*time.Second, func() { fresh = readHarnessCounts(path) })
	if len(fresh.Counts) != 0 || len(fresh.Sessions) != 0 || fresh.V != harnessCountsVersion {
		t.Errorf("readHarnessCounts on a named pipe = %+v, want a fresh document", fresh)
	}

	var counted bool
	var err error
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	returnsWithin(t, 2*time.Second, func() {
		counted, err = RecordHarnessMismatch(root, "claude@cursor", "sess-1", []string{"cursor_version"}, now)
	})
	if err != nil || !counted {
		t.Fatalf("RecordHarnessMismatch over a named pipe = counted %v, %v; want it counted", counted, err)
	}
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("after the write the counts are not a regular file: %v, %v", fi, err)
	}
	if n, err := HarnessSeenCount(root, "claude@cursor"); err != nil || n != 1 {
		t.Errorf("HarnessSeenCount after the write = %d, %v; want 1", n, err)
	}
}

// TestW7C3_L3_HarnessCountsOverTheirCapAreNotRead: the writer keeps
// harness_counts.json under maxHarnessCountsBytes and the readers took any
// size whole. A file over the cap is the report's error, never a count, and
// the hook's fresh document; one at the cap reads.
// Break: read with os.ReadFile, or with a wider cap than the writer keeps.
func TestW7C3_L3_HarnessCountsOverTheirCapAreNotRead(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, FileHarnessCounts)
	const head, tail = `{"v":1,"counts":{"claude@cursor":{"days":{"2026-12-24":{"seen":3,"stood_down":2}}}},"sessions":["`, `"]}`
	sized := func(n int) {
		t.Helper()
		doc := head + strings.Repeat("a", n-len(head)-len(tail)) + tail
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	sized(maxHarnessCountsBytes)
	if n, err := HarnessSeenCount(root, "claude@cursor"); err != nil || n != 3 {
		t.Errorf("HarnessSeenCount of a file at its cap = %d, %v; want 3", n, err)
	}
	if totals, err := HarnessTotals(root); err != nil || len(totals) != 1 || totals[0].StoodDown != 2 {
		t.Errorf("HarnessTotals of a file at its cap = %v, %v; want the one key's sums", totals, err)
	}
	if hc := readHarnessCounts(path); len(hc.Sessions) != 1 || hc.Counts["claude@cursor"] == nil {
		t.Errorf("readHarnessCounts of a file at its cap kept %d sessions and %d keys, want 1 and 1", len(hc.Sessions), len(hc.Counts))
	}

	sized(maxHarnessCountsBytes + 1)
	if n, err := HarnessSeenCount(root, "claude@cursor"); n != 0 || !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("HarnessSeenCount of a file over its cap = %d, %v; want ErrOverCap", n, err)
	}
	if totals, err := HarnessTotals(root); totals != nil || !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("HarnessTotals of a file over its cap = %v, %v; want ErrOverCap", totals, err)
	}
	if hc := readHarnessCounts(path); len(hc.Sessions) != 0 || len(hc.Counts) != 0 {
		t.Errorf("readHarnessCounts read a file over its cap: %d sessions, %d keys", len(hc.Sessions), len(hc.Counts))
	}
}

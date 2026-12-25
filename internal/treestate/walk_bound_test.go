package treestate

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestWalkWithin_AFolderOverItsEntryBoundIsNoTable (W8-A4 M5): a walk reads
// maxDir entries of one folder at most, listed or not, and over that it is no
// table and holds nothing. The bound is each folder's own, not the walk's: a
// tree of eight entries walks under a bound of five. A folder the walk does
// not enter is not read, so its width ends nothing. Break: drop the count in
// the listing, and a folder of any width is read and sorted whole.
func TestWalkWithin_AFolderOverItsEntryBoundIsNoTable(t *testing.T) {
	root := t.TempDir()
	plantFiles(t, root, "a.go", "wide/f0.go", "wide/f1.go", "wide/f2.go", "wide/f3.go", "wide/f4.go", "z.go")
	notWide := func(rel string) bool { return !strings.HasPrefix(rel, "wide/") }
	pruned := func(relDir string) bool { return relDir == "wide" }
	for _, c := range []struct {
		name   string
		f      Filter
		maxDir int
		files  int // -1 for a walk that is no table
	}{
		{"a folder at the bound", Filter{Listed: listEvery}, 5, 7},
		{"a folder one entry over it", Filter{Listed: listEvery}, 4, -1},
		{"one over it with none of its files listed", Filter{Listed: notWide}, 4, -1},
		{"the root over it", Filter{Listed: listEvery}, 2, -1},
		{"a folder over it that is not entered", Filter{Listed: listEvery, Pruned: pruned}, 4, 2},
	} {
		w, ok := walkWithin(root, aKey, c.f, farDeadline, fixedNow, c.maxDir)
		if ok != (c.files >= 0) || ok && len(w.Table) != c.files || !ok && !reflect.DeepEqual(w, Walked{}) {
			t.Errorf("%s (bound %d): table %v with %d rows; want %d rows (-1: no table, and nothing held)", c.name, c.maxDir, ok, len(w.Table), c.files)
		}
	}
}

// TestWalkWithin_APassedDeadlineIsNoTable: a walk past its deadline is no
// table, however little it walked: the deadline is read the last time once
// the files are listed, and a walk that ends at the deadline itself is one.
func TestWalkWithin_APassedDeadlineIsNoTable(t *testing.T) {
	root := t.TempDir()
	plantFiles(t, root, "a.go", "app/b.go")
	for _, c := range []struct {
		name     string
		deadline time.Time
		table    bool
	}{
		{"the deadline is now", fixedNow(), true},
		{"it passed a nanosecond ago", fixedNow().Add(-time.Nanosecond), false},
		{"it passed an hour ago", fixedNow().Add(-time.Hour), false},
	} {
		w, ok := walkWithin(root, aKey, Filter{Listed: listEvery}, c.deadline, fixedNow, MaxDirEntries)
		if ok != c.table || ok && len(w.Table) != 2 || !ok && !reflect.DeepEqual(w, Walked{}) {
			t.Errorf("%s: table %v with %d rows, want table %v", c.name, ok, len(w.Table), c.table)
		}
	}
}

// plantFlat makes n empty files, f0000.go and on, in dir under root.
func plantFlat(t *testing.T, root, dir string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		if err := os.WriteFile(filepath.Join(root, dir, fmt.Sprintf("f%04d.go", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestWalkWithin_ThePassedDeadlineEndsTheWalkWhereItIs (W8-A4 M5): the
// deadline is read as the walk goes, not only once it is over. Among files
// it is read at every 256th entry walked, so of 300 files a walk past its
// deadline asks of 254 and no more (the root is the first entry). In a
// folder too wide for one batch it is read between two batches, before any
// file of the folder is walked: the clock is read once and no file is asked
// of. Premise: in time, each walk is a table of every file. Break: read the
// deadline only at the end, and each walk asks of every file first.
func TestWalkWithin_ThePassedDeadlineEndsTheWalkWhereItIs(t *testing.T) {
	for _, c := range []struct {
		name         string
		dir          string
		files        int
		asked, reads int // of a walk past its deadline
	}{
		{"300 files in the root", "", 300, 254, 1},
		{"a folder of over one batch", "wide", dirBatch + 76, 0, 1},
	} {
		root := t.TempDir()
		plantFlat(t, root, c.dir, c.files)
		asked, reads := 0, 0
		f := Filter{Listed: func(string) bool { asked++; return true }}
		now := func() time.Time { reads++; return fixedNow() }
		if w, ok := walkWithin(root, aKey, f, farDeadline, now, MaxDirEntries); !ok || len(w.Table) != c.files || asked != c.files {
			t.Fatalf("premise, %s: in time the walk is table %v of %d rows, %d files asked of; want all %d", c.name, ok, len(w.Table), asked, c.files)
		}
		asked, reads = 0, 0
		w, ok := walkWithin(root, aKey, f, fixedNow().Add(-time.Second), now, MaxDirEntries)
		if ok || !reflect.DeepEqual(w, Walked{}) {
			t.Errorf("%s: a walk past its deadline is table %v with %d rows, want no table", c.name, ok, len(w.Table))
		}
		if asked != c.asked || reads != c.reads {
			t.Errorf("%s: past its deadline the walk asked of %d files and read the clock %d times, want %d and %d",
				c.name, asked, reads, c.asked, c.reads)
		}
	}
}

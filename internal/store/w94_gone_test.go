package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestW94_ARunGoneSinceTheListingIsLeftOut: a run removed between the
// directory's read and its stat, as an eviction beside `forget` removes one,
// is not listed and fails nothing; the others are, oldest first. Break:
// return the stat's fs.ErrNotExist.
func TestW94_ARunGoneSinceTheListingIsLeftOut(t *testing.T) {
	dir := t.TempDir()
	at := time.Now().Add(-time.Hour)
	for i, name := range []string{"newer", "gone", "older"} {
		p := filepath.Join(dir, name)
		if err := os.Mkdir(p, dirMode); err != nil {
			t.Fatal(err)
		}
		mtime := at.Add(-time.Duration(i) * time.Minute)
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "gone")); err != nil {
		t.Fatal(err)
	}
	if got, err := dirsByTime(entries); err != nil || !slices.Equal(got, []string{"older", "newer"}) {
		t.Errorf("dirsByTime = %q, %v; want older, newer and no error", got, err)
	}
}

// TestW9_ARunGoneSinceTheListingIsNoErrorToEvict: a run removed between the
// listing of the runs and the sizing of it is in no plan and fails no
// eviction; the run beside it is planned. Break: count sizeRun's
// fs.ErrNotExist among the runs that could not be listed.
func TestW9_ARunGoneSinceTheListingIsNoErrorToEvict(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"gone", "kept"} {
		if err := os.Mkdir(filepath.Join(dir, name), dirMode); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "f"), []byte("hello"), fileMode); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "gone")); err != nil {
		t.Fatal(err)
	}
	plan := planOf(dir, entries)
	if len(plan.unlisted) != 0 || len(plan.cands) != 1 || plan.cands[0].name != "kept" || plan.total != 5 {
		t.Errorf("the plan is %+v; want kept alone, of 5 bytes, and no error", plan)
	}
}

// TestW94_AFileGoneSinceTheListingIsNotSized: a table's temporary name,
// renamed while the run is sized, takes up nothing and leaves the run in the
// eviction plan. A run whose files are all gone has the directory's own time,
// never the zero one, which would sort it as the store's oldest. Break:
// return the stat's fs.ErrNotExist, or fall back only where nothing was
// listed.
func TestW94_AFileGoneSinceTheListingIsNotSized(t *testing.T) {
	dir := t.TempDir()
	kept, gone := filepath.Join(dir, "kept"), filepath.Join(dir, "gone")
	for _, p := range []string{kept, gone} {
		if err := os.WriteFile(p, []byte("hello"), fileMode); err != nil {
			t.Fatal(err)
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if c, err := sizeFiles(dir, files); err != nil || c.size != 5 || c.mtime.IsZero() {
		t.Errorf("one file gone: size %d, time %v, %v; want 5 bytes and the kept file's time", c.size, c.mtime, err)
	}
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := sizeFiles(dir, files); err != nil || c.size != 0 || !c.mtime.Equal(fi.ModTime()) {
		t.Errorf("every file gone: size %d, time %v, %v; want 0 and the directory's %v", c.size, c.mtime, err, fi.ModTime())
	}
}

// TestW94_AMarkerThatCannotBeFilledIsTakenAway: a marker whose version could
// not be written is removed, since one left empty shadows its event until a
// probe passes and no newer version clears it. The write fails here on a
// descriptor opened to read only. Break: leave the file where the write
// fails.
func TestW94_AMarkerThatCannotBeFilledIsTakenAway(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := st.evidencePath("PostToolUse")
	if err := os.WriteFile(path, nil, fileMode); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if fillMarker(f, "2.1.280\n") {
		t.Fatal("premise: a write to a read-only descriptor succeeded")
	}
	if v, shadowed := st.ChannelEvidence("PostToolUse"); shadowed {
		t.Errorf("the failed marker still shadows, version %q", v)
	}
	if !st.TakeChannelEvidence("PostToolUse", "2.1.281") {
		t.Error("the next Stop could not write the marker")
	}
}

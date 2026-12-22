package main

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/platform"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// firstRunHeadA and firstRunHeadB are two detached HEADs: headCommit reads
// .git/HEAD as a file, so a test repository needs no git.
var (
	firstRunHeadA = strings.Repeat("a", 40) + "\n"
	firstRunHeadB = strings.Repeat("b", 40) + "\n"
)

// firstRunRepo is setupApp in a git root whose HEAD is head, a store root,
// and the root's first-run record in that store, its folder made.
func firstRunRepo(t *testing.T, head string) (root, st, rec string) {
	t.Helper()
	root = setupTree(t, setupApp, map[string]string{".git/HEAD": head})
	st = t.TempDir()
	rec = graph.FirstRunRecord(st, root)
	if err := os.MkdirAll(filepath.Dir(rec), 0o700); err != nil {
		t.Fatal(err)
	}
	return root, st, rec
}

// firstRunConfig writes setupConfig at root as a person would and is its
// path.
func firstRunConfig(t *testing.T, root string) string {
	t.Helper()
	cfg := setupPath(root)
	if err := os.MkdirAll(filepath.Dir(cfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte(setupConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfg
}

// firstRunIndex runs graph index over dir and is the index's path, bytes
// and file info, for setupSame.
func firstRunIndex(t *testing.T, dir string) (string, []byte, os.FileInfo) {
	t.Helper()
	if _, err := setupRun(dir); err != nil {
		t.Fatal(err)
	}
	idx := filepath.Join(dir, filepath.FromSlash(graph.GraphFile))
	b, err := os.ReadFile(idx)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(idx)
	if err != nil {
		t.Fatal(err)
	}
	return idx, b, fi
}

// firstRunHas fails the test unless p holds want; want "" means p is
// absent.
func firstRunHas(t *testing.T, p, want string) {
	t.Helper()
	b, err := os.ReadFile(p)
	switch {
	case want == "" && !errors.Is(err, fs.ErrNotExist):
		t.Errorf("%s is there (%q, %v), want it absent", p, b, err)
	case want != "" && (err != nil || string(b) != want):
		t.Errorf("%s holds %q, %v; want %q", p, b, err, want)
	}
}

// TestFIRSTRUN1_SyncWritesTheFileOnceAndRecordsIt: in a git root with no
// index and no configuration, the hook's step writes the inferred
// configuration, indexes it and records the write as new. Once the person
// removes .rashomon, the record stands for that choice and the next run
// writes nothing. Break: drop the record's write, or the check of it.
func TestFIRSTRUN1_SyncWritesTheFileOnceAndRecordsIt(t *testing.T) {
	root, _, rec := firstRunRepo(t, firstRunHeadA)
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(setupPath(root)); err != nil {
		t.Errorf("the first run wrote no configuration: %v", err)
	}
	if got := graph.FindIndex(root); got != root {
		t.Errorf("the first run's index is at %q, want %q", got, root)
	}
	firstRunHas(t, rec, firstRunNew)
	if err := os.RemoveAll(filepath.Dir(setupPath(root))); err != nil {
		t.Fatal(err)
	}
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	firstRunHas(t, setupPath(root), "")
	if got := graph.FindIndex(root); got != "" {
		t.Errorf("a run after the person removed .rashomon indexed %q", got)
	}
	firstRunHas(t, rec, firstRunNew)
}

// TestFIRSTRUN1_SyncRebuildsAtANewCommit: with an index at the root, a run
// at the commit it was built at leaves it as it was, and a run after HEAD
// moved builds it again at the new commit. Neither makes a record, which
// is for a file a hook wrote. Break: drop the commit compare, or rebuild
// on every run.
func TestFIRSTRUN1_SyncRebuildsAtANewCommit(t *testing.T) {
	root, _, rec := firstRunRepo(t, firstRunHeadA)
	idx, b, fi := firstRunIndex(t, root)
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	setupSame(t, idx, b, fi)
	head := filepath.Join(root, ".git", "HEAD")
	if err := os.WriteFile(head, []byte(firstRunHeadB), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	want := firstRunHeadB[:12]
	if _, h, err := graph.LoadFile(root); err != nil || h.Rev.Commit != want {
		t.Errorf("after HEAD moved the index is at %q, %v; want %q", h.Rev.Commit, err, want)
	}
	firstRunHas(t, rec, "")
}

// firstRunBreak appends a record no reader accepts to the index at idx,
// under root, fails the test unless graph.LoadFile now refuses the index,
// and is the index's bytes and file info after the break, for setupSame.
func firstRunBreak(t *testing.T, root, idx string) ([]byte, os.FileInfo) {
	t.Helper()
	f, err := os.OpenFile(idx, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, werr := f.WriteString("{\n")
	if cerr := f.Close(); werr != nil || cerr != nil {
		t.Fatal(werr, cerr)
	}
	if _, _, err := graph.LoadFile(root); err == nil {
		t.Fatal("precondition: graph.LoadFile reads the index with a broken record")
	}
	b, err := os.ReadFile(idx)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(idx)
	if err != nil {
		t.Fatal(err)
	}
	return b, fi
}

// TestGSYNC_ABrokenRecordWaitsForTheNextCommit: the hook reads only the
// index's header, so at the commit the index was built at a broken record
// is not its error: the run returns nil and leaves the file as it was, and
// the next reader's graph.LoadFile still refuses it. Break: syncRoot reads
// the index with graph.LoadFile again.
func TestGSYNC_ABrokenRecordWaitsForTheNextCommit(t *testing.T) {
	root, _, rec := firstRunRepo(t, firstRunHeadA)
	idx, _, _ := firstRunIndex(t, root)
	b, fi := firstRunBreak(t, root, idx)
	if err := syncRoot(root, rec); err != nil {
		t.Fatalf("a run at the indexed commit with a broken record: %v, want nil", err)
	}
	setupSame(t, idx, b, fi)
	if _, _, err := graph.LoadFile(root); err == nil {
		t.Error("after a run at the indexed commit graph.LoadFile reads the index; want it still refused")
	}
	firstRunHas(t, rec, "")
}

// TestGSYNC_TheNextCommitRepairsABrokenIndex: with a broken record in the
// index, a run after HEAD moved builds the index again from the sources,
// and the file then loads at the new commit. Before, graph.LoadFile
// refused the file and it stayed broken until a person ran graph index.
// Break: syncRoot reads the index with graph.LoadFile again.
func TestGSYNC_TheNextCommitRepairsABrokenIndex(t *testing.T) {
	root, _, rec := firstRunRepo(t, firstRunHeadA)
	idx, _, _ := firstRunIndex(t, root)
	firstRunBreak(t, root, idx)
	head := filepath.Join(root, ".git", "HEAD")
	if err := os.WriteFile(head, []byte(firstRunHeadB), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syncRoot(root, rec); err != nil {
		t.Fatalf("a run after HEAD moved, on a broken index: %v, want nil", err)
	}
	want := firstRunHeadB[:12]
	if _, h, err := graph.LoadFile(root); err != nil || h.Rev.Commit != want {
		t.Errorf("after HEAD moved the index is at %q, %v; want it loaded at %q", h.Rev.Commit, err, want)
	}
	firstRunHas(t, rec, "")
}

// TestGSYNC_AnIndexOverItsCapIsNotBuiltAgain: an index over
// graph.MaxGraphFileBytes whose header still reads is refused by the
// hook's stat, as graph.LoadFile refused it, so a run after HEAD moved
// starts no build and leaves the file as it was. The file is the real
// index grown past the cap, so its first line is a header
// graph.ReadIndexHeader accepts, and the stat is the only refusal left.
// Size and time are compared by a stat only: the test reads none of the
// 64 MiB. Break: drop the stat's size case.
func TestGSYNC_AnIndexOverItsCapIsNotBuiltAgain(t *testing.T) {
	root, _, rec := firstRunRepo(t, firstRunHeadA)
	idx, _, _ := firstRunIndex(t, root)
	size := int64(graph.MaxGraphFileBytes) + 1
	if err := os.Truncate(idx, size); err != nil {
		t.Fatal(err)
	}
	if h, err := graph.ReadIndexHeader(idx); err != nil || h.Rev.Commit != firstRunHeadA[:12] {
		t.Fatalf("precondition: the grown index's header reads %q, %v; want %q", h.Rev.Commit, err, firstRunHeadA[:12])
	}
	fi, err := os.Stat(idx)
	if err != nil {
		t.Fatal(err)
	}
	head := filepath.Join(root, ".git", "HEAD")
	if err := os.WriteFile(head, []byte(firstRunHeadB), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syncRoot(root, rec); !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("a run after HEAD moved, on an index over its cap: %v; want an error matching regfile.ErrOverCap", err)
	}
	now, err := os.Stat(idx)
	if err != nil || !os.SameFile(fi, now) || now.Size() != size || !now.ModTime().Equal(fi.ModTime()) {
		t.Errorf("the index over its cap is not the same file of %d bytes with the same time after the run (%v)", size, err)
	}
	firstRunHas(t, rec, "")
}

// TestFIRSTRUN1_SyncLeavesAnIndexAboveTheRoot: a git root inside a
// directory that holds an index is that index's to cover. The run writes
// no configuration at the root, records nothing and leaves the index as
// it was. Break: drop syncRoot's default case.
func TestFIRSTRUN1_SyncLeavesAnIndexAboveTheRoot(t *testing.T) {
	top := setupTree(t, setupApp, map[string]string{".git/HEAD": firstRunHeadA})
	idx, b, fi := firstRunIndex(t, top)
	root := filepath.Join(top, "src", "app")
	rec := graph.FirstRunRecord(t.TempDir(), root)
	if err := os.MkdirAll(filepath.Dir(rec), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	firstRunHas(t, setupPath(root), "")
	firstRunHas(t, rec, "")
	setupSame(t, idx, b, fi)
}

// TestFIRSTRUN1_SyncIndexesAPersonsConfiguration: a configuration the
// person wrote, with no index yet, is indexed as written, and no record is
// made: the hook did not write that file, so no session start says it did.
// Break: record every write, or skip a root that has a configuration.
func TestFIRSTRUN1_SyncIndexesAPersonsConfiguration(t *testing.T) {
	root, _, rec := firstRunRepo(t, firstRunHeadA)
	cfg := firstRunConfig(t, root)
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	if got := graph.FindIndex(root); got != root {
		t.Errorf("the person's configuration is not indexed: index at %q, want %q", got, root)
	}
	firstRunHas(t, cfg, setupConfig)
	firstRunHas(t, rec, "")
}

// TestFIRSTRUN1_TheLockLetsOneRunAtATime: a run takes the lock beside the
// record, in a folder it makes; a second run is refused while the lock is
// held, unlock removes it, a lock older than firstRunStale is an ended
// run's and is taken over, and a fresh one another run holds is refused
// and kept. Break: drop O_EXCL, the age check or the takeover.
func TestFIRSTRUN1_TheLockLetsOneRunAtATime(t *testing.T) {
	rec := filepath.Join(t.TempDir(), graph.FirstRunSubdir, "r")
	lock := rec + graph.FirstRunLockExt
	unlock, ok := firstRunLock(rec)
	if !ok {
		t.Fatal("the first run did not take a free lock")
	}
	if _, err := os.Lstat(lock); err != nil {
		t.Errorf("the lock a run holds is not there: %v", err)
	}
	if _, ok := firstRunLock(rec); ok {
		t.Error("a second run took the lock the first still holds")
	}
	unlock()
	firstRunHas(t, lock, "")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-firstRunStale - time.Minute)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	if unlock, ok = firstRunLock(rec); !ok {
		t.Fatal("a run did not take over a lock older than firstRunStale")
	}
	unlock()
	if err := os.WriteFile(lock, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := firstRunLock(rec); ok {
		t.Error("a run took a fresh lock another run holds")
	}
	firstRunHas(t, lock, "x")
}

// TestFIRSTRUN1_TheLineIsShownOnce: the block's line shows at the first
// session start after a hook wrote the file, from any folder of the
// repository, and the record is marked shown first. With no record, after
// that, and where the person has removed the file, no line shows. Break:
// drop the mark, or the check that the file is still there.
func TestFIRSTRUN1_TheLineIsShownOnce(t *testing.T) {
	root, st, rec := firstRunRepo(t, firstRunHeadA)
	cwd := filepath.Join(root, "src")
	if got := firstRunLine(st, cwd); got != "" {
		t.Errorf("with no record the line is %q, want none", got)
	}
	cfg := firstRunConfig(t, root)
	if err := os.WriteFile(rec, []byte(firstRunNew), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := firstRunLine(st, cwd); got != firstRunText {
		t.Errorf("the first session start after the write shows %q, want %q", got, firstRunText)
	}
	firstRunHas(t, rec, firstRunShown)
	if got := firstRunLine(st, cwd); got != "" {
		t.Errorf("the next session start shows %q again, want none", got)
	}
	if err := os.WriteFile(rec, []byte(firstRunNew), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}
	if got := firstRunLine(st, cwd); got != "" {
		t.Errorf("with the file removed the line is %q, want none", got)
	}
	firstRunHas(t, rec, firstRunNew)
}

// TestFIRSTRUN1_GitRootOf: the root is the nearest folder holding .git,
// a directory or a worktree's file, and never the home directory, which a
// hook does not index. Break: take only a .git directory, or drop the home
// check.
func TestFIRSTRUN1_GitRootOf(t *testing.T) {
	root := setupTree(t, setupApp, map[string]string{".git/HEAD": firstRunHeadA})
	if got, ok := gitRootOf(filepath.Join(root, "src", "app")); got != root || !ok {
		t.Errorf("gitRootOf(src/app) = %q, %v; want %q, true", got, ok, root)
	}
	wt := setupTree(t, map[string]string{".git": "gitdir: ../elsewhere\n", "d/x.txt": ""})
	if got, ok := gitRootOf(filepath.Join(wt, "d")); got != wt || !ok {
		t.Errorf("gitRootOf in a worktree = %q, %v; want %q, true", got, ok, wt)
	}
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	if got, ok := gitRootOf(filepath.Join(root, "src")); ok {
		t.Errorf("gitRootOf under a home that holds .git = %q, true; want false", got)
	}
}

// TestFIRSTRUN1_TheRecordsAreInTheInventory: the record and the lock of a
// run are each covered by exactly one of the inventory's file rows, the
// first-run row, so the consent screen names what the hook keeps. Break:
// drop firstRunFiles from the inventory, or add a row that matches either.
func TestFIRSTRUN1_TheRecordsAreInTheInventory(t *testing.T) {
	root, st, rec := firstRunRepo(t, firstRunHeadA)
	unlock, ok := firstRunLock(rec)
	if !ok {
		t.Fatal("the run did not take a free lock")
	}
	defer unlock()
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	inv, err := disclose.Default()
	if err != nil {
		t.Fatal(err)
	}
	names := setupList(t, filepath.Dir(rec))
	if len(names) != 2 {
		t.Fatalf("the records folder holds %q, want the record and its lock", names)
	}
	want := graph.StoreDir + "/" + graph.FirstRunSubdir + "/*"
	for _, name := range names {
		if !graph.IsFirstRunName(name) {
			t.Errorf("%q is not a first-run name", name)
		}
		rel, err := filepath.Rel(st, filepath.Join(filepath.Dir(rec), name))
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		var rows []string
		for _, r := range inv.Files {
			glob := r.Pattern
			if r.Base != "" {
				glob = r.Base + "/" + r.Pattern
			}
			if ok, _ := path.Match(strings.ReplaceAll(glob, "<session>", "*"), rel); ok {
				rows = append(rows, glob)
			}
		}
		if len(rows) != 1 || rows[0] != want {
			t.Errorf("%s is covered by the rows %q, want exactly %q", rel, rows, want)
		}
	}
}

// gsyncKept is the names .rashomon at root holds now, less the
// configuration and the index: what switching the graph off leaves as it
// was.
func gsyncKept(t *testing.T, root string) []string {
	t.Helper()
	var kept []string
	for _, name := range setupList(t, filepath.Dir(setupPath(root))) {
		if name != filepath.Base(setupPath(root)) && name != path.Base(graph.GraphFile) {
			kept = append(kept, name)
		}
	}
	return kept
}

// gsyncOffHolds fails the test unless the repository graph is off at root
// (ruling 93): no index any reader finds (graph.FindIndex), no
// .rashomon/graph.json, the record holding want, .rashomon holding kept and
// nothing else, and no brief for a prompt there.
func gsyncOffHolds(t *testing.T, root, st, rec, want string, kept []string) {
	t.Helper()
	if got := graph.FindIndex(root); got != "" {
		t.Errorf("an index is found at %q, want none", got)
	}
	firstRunHas(t, setupPath(root), "")
	firstRunHas(t, rec, want)
	if got := setupList(t, filepath.Dir(setupPath(root))); strings.Join(got, "\n") != strings.Join(kept, "\n") {
		t.Errorf(".rashomon holds %q, want %q", got, kept)
	}
	if _, ok := graphBriefWith(st, root, "s1", "p1", []byte("fix the app's main"), false, nil, nil, nil); ok {
		t.Error("a prompt there still gets a graph brief")
	}
}

// TestGSYNC_ARemovedFileSwitchesTheGraphOff (T77 case 1, rulings 93 and
// 101): the hook wrote .rashomon/graph.json and indexed it; the person
// removes that file and keeps the index. The next run removes the index and
// leaves the record as it was, so no reader finds a graph there. Break: drop
// graphOff, or its removal.
func TestGSYNC_ARemovedFileSwitchesTheGraphOff(t *testing.T) {
	root, st, rec := firstRunRepo(t, firstRunHeadA)
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	firstRunHas(t, rec, firstRunNew)
	kept := gsyncKept(t, root)
	if err := os.Remove(setupPath(root)); err != nil {
		t.Fatal(err)
	}
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	gsyncOffHolds(t, root, st, rec, firstRunNew, kept)
}

// TestGSYNC_AtANewCommitARemovedFileStaysRemoved (T77 case 2): as case 1,
// but HEAD moves before the run, and the hook runs twice: it writes no
// .rashomon/graph.json back and builds no index, where the compare at a new
// commit used to infer the file and build both. Break: drop graphOff, or
// read the file only after the commit compare.
func TestGSYNC_AtANewCommitARemovedFileStaysRemoved(t *testing.T) {
	root, st, rec := firstRunRepo(t, firstRunHeadA)
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	kept := gsyncKept(t, root)
	if err := os.Remove(setupPath(root)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte(firstRunHeadB), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := syncRoot(root, rec); err != nil {
			t.Fatal(err)
		}
		gsyncOffHolds(t, root, st, rec, firstRunNew, kept)
	}
}

// TestGSYNC_ATypedIndexWhoseFileIsRemovedStaysOff (T77 case 3, rulings 101
// and 103): a person typed graph index, which wrote .rashomon/graph.json and
// the index and no record, then removed the file. The run writes the record
// as shown and removes the index; two more runs, the second after HEAD
// moved, write neither file. graph index typed again turns the graph on,
// and no session start says the hook wrote the file. Break: drop the
// record's write in graphOff, and the next run indexes afresh and writes
// the file back.
func TestGSYNC_ATypedIndexWhoseFileIsRemovedStaysOff(t *testing.T) {
	root, st, rec := firstRunRepo(t, firstRunHeadA)
	firstRunIndex(t, root)
	firstRunHas(t, rec, "")
	kept := gsyncKept(t, root)
	if err := os.Remove(setupPath(root)); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if i == 2 {
			if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte(firstRunHeadB), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := syncRoot(root, rec); err != nil {
			t.Fatal(err)
		}
		gsyncOffHolds(t, root, st, rec, firstRunShown, kept)
	}
	if _, err := setupRun(root); err != nil {
		t.Fatal(err)
	}
	if got := graph.FindIndex(root); got != root {
		t.Errorf("graph index typed again left the index at %q, want %q", got, root)
	}
	if _, err := os.Lstat(setupPath(root)); err != nil {
		t.Errorf("graph index typed again wrote no configuration: %v", err)
	}
	if got := firstRunLine(st, root); got != "" {
		t.Errorf("the session start says %q, want nothing: no hook wrote the file", got)
	}
}

// TestGSYNC_ABranchWithoutTheFileSwitchesTheGraphOffUntilItIsBack (T77
// case 4, ruling 103): the person's committed .rashomon/graph.json is
// indexed, with no record. A checkout of a branch without the file moves
// HEAD: the run writes no .rashomon/graph.json and removes the index, where
// the compare at a new commit used to infer the file. Back on the first
// branch the file is there again and the run builds the index from it as
// written. Break: drop graphOff, or make the build from a present file
// wait on the record.
func TestGSYNC_ABranchWithoutTheFileSwitchesTheGraphOffUntilItIsBack(t *testing.T) {
	root, st, rec := firstRunRepo(t, firstRunHeadA)
	cfg := firstRunConfig(t, root)
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	if got := graph.FindIndex(root); got != root {
		t.Fatalf("the person's configuration is not indexed: index at %q, want %q", got, root)
	}
	kept := gsyncKept(t, root)
	head := filepath.Join(root, ".git", "HEAD")
	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(head, []byte(firstRunHeadB), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	gsyncOffHolds(t, root, st, rec, firstRunShown, kept)
	firstRunConfig(t, root)
	if err := os.WriteFile(head, []byte(firstRunHeadA), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syncRoot(root, rec); err != nil {
		t.Fatal(err)
	}
	want := firstRunHeadA[:12]
	if _, h, err := graph.LoadFile(root); err != nil || h.Rev.Commit != want {
		t.Errorf("back on the first branch the index is at %q, %v; want %q", h.Rev.Commit, err, want)
	}
	firstRunHas(t, cfg, setupConfig)
}

// TestFIRSTRUN1_AFailedRunLeavesNothingAndTheRunAfterTheSyncWritesFileIndexAndRecord:
// the Go module of the producer's own fixture at a git root, with no pgraph
// sync, then with it. The first run ends with the missing sync and leaves the
// root as it found it: no .rashomon folder, no configuration, no index, and no
// first-run record, which the hook makes only for a configuration it finds.
// The sync arrives, and the next run, the real builder over the real
// fixture, ends with the configuration, the index and the record that the file
// was written, as TestFIRSTRUN1_SyncWritesTheFileOnceAndRecordsIt has it for a
// run that builds at once. Break: write the configuration before the build,
// and the first run records a file that was never indexed.
func TestFIRSTRUN1_AFailedRunLeavesNothingAndTheRunAfterTheSyncWritesFileIndexAndRecord(t *testing.T) {
	root := filepath.Join(t.TempDir(), "r")
	shapesCopy(t, root, false)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte(firstRunHeadA), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := graph.FirstRunRecord(t.TempDir(), root)
	if err := os.MkdirAll(filepath.Dir(rec), 0o700); err != nil {
		t.Fatal(err)
	}
	before := setupList(t, root)
	if err := syncRoot(root, rec); !errors.Is(err, platform.ErrNotSynced) {
		t.Fatalf("the first run: syncRoot = %T; want a build that fails for want of a pgraph sync", err)
	}
	if now := setupList(t, root); !slices.Equal(now, before) {
		t.Errorf("after the failed run the root lists %v; want %v", now, before)
	}
	notSyncedNone(t, root)
	firstRunHas(t, rec, "")
	shapesSync(t, root)
	if err := syncRoot(root, rec); err != nil {
		t.Fatalf("the run after the sync: %v", err)
	}
	if _, err := os.Lstat(setupPath(root)); err != nil {
		t.Errorf("the run after the sync wrote no configuration: %v", err)
	}
	if got := graph.FindIndex(root); got != root {
		t.Errorf("the run after the sync indexed %q; want %q", got, root)
	}
	st, h, err := graph.LoadFile(root)
	if err != nil {
		t.Fatalf("no index after the run: %v", err)
	}
	if _, ok := st.Node("file:shape/shape.go", graph.RevCommit(h.Rev.Commit)); !ok {
		t.Errorf("the index lacks shape/shape.go, a file the sync covers")
	}
	firstRunHas(t, rec, firstRunNew)
}

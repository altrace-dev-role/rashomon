package rootio

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// raceAt makes mkdir, for the parent at, first run put, as a second writer
// that got there between the create's Lstat and its Mkdir, and then make the
// directory as it does; every other parent is made as it is. It returns the
// count of the parents the create asked for.
func raceAt(t *testing.T, at string, put func()) *int {
	t.Helper()
	asked := new(int)
	was := mkdir
	mkdir = func(r *os.Root, p string, perm fs.FileMode) error {
		*asked++
		if p == at {
			put()
		}
		return was(r, p, perm)
	}
	t.Cleanup(func() { mkdir = was })
	return asked
}

// deepName is a path with two parents to make, so a test can have one made
// by another writer and one by the create.
var deepName = filepath.Join(".rashomon", "rows", "graph.json")

// TestW73_L11_AParentMadeByAnotherWriterIsGoneThrough: a second writer makes
// the parent between the create's Lstat and its Mkdir, so the Mkdir fails
// with fs.ErrExist. The parent is a directory and no link, so the create
// goes through it, and name holds the whole file beside what the other
// writer put. Break: return the Mkdir's error as it is, and the create
// fails with "file exists" where nothing is at name.
func TestW73_L11_AParentMadeByAnotherWriterIsGoneThrough(t *testing.T) {
	dir := t.TempDir()
	asked := raceAt(t, ".rashomon", func() {
		if err := os.Mkdir(filepath.Join(dir, ".rashomon"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".rashomon", "theirs"), oldBytes, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if err := CreateFile(openRoot(t, dir), deepName, 0o644, roomy, writeNew); err != nil {
		t.Fatalf("CreateFile under a parent another writer made = %v; want the file written", err)
	}
	if *asked != 2 {
		t.Errorf("the create asked for %d parent(s); want 2, the one it lost and the one under it", *asked)
	}
	got, err := os.ReadFile(filepath.Join(dir, deepName))
	if err != nil || string(got) != string(newBytes) {
		t.Errorf("name holds %q, %v; want %q", got, err, newBytes)
	}
	if got := entries(t, filepath.Join(dir, ".rashomon")); !slices.Equal(got, []string{"rows", "theirs"}) {
		t.Errorf(".rashomon holds %v; want [rows theirs]", got)
	}
	if got := entries(t, filepath.Join(dir, ".rashomon", "rows")); !slices.Equal(got, []string{"graph.json"}) {
		t.Errorf("rows holds %v; want only graph.json", got)
	}
}

// TestW73_L11_ARefusalLeavesTheOtherWritersParent: the parent another writer
// made is not one the create made, so a create refused later removes the
// parent it made itself and leaves the other's, with what it held. Break:
// count the parent found at the second Lstat among the ones made, and the
// refusal removes the other writer's directory where it is empty (the
// second case; a directory holding a file refuses its own removal).
func TestW73_L11_ARefusalLeavesTheOtherWritersParent(t *testing.T) {
	was := publish
	publish = func(*os.Root, string, string) error { return errRefused }
	t.Cleanup(func() { publish = was })
	for _, c := range []struct {
		name string
		put  func(dir string)
		want []string
	}{
		{"holding a file", func(dir string) {
			if err := os.WriteFile(filepath.Join(dir, ".rashomon", "theirs"), oldBytes, 0o644); err != nil {
				t.Fatal(err)
			}
		}, []string{"theirs"}},
		{"empty", func(string) {}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			raceAt(t, ".rashomon", func() {
				if err := os.Mkdir(filepath.Join(dir, ".rashomon"), 0o755); err != nil {
					t.Fatal(err)
				}
				c.put(dir)
			})
			err := CreateFile(openRoot(t, dir), deepName, 0o644, roomy, writeNew)
			if !errors.Is(err, errRefused) {
				t.Fatalf("CreateFile with the link refused = %v; want that refusal", err)
			}
			if got := entries(t, dir); !slices.Equal(got, []string{".rashomon"}) {
				t.Errorf("the root lists %v; want the other writer's .rashomon left", got)
			}
			if got := entries(t, filepath.Join(dir, ".rashomon")); !slices.Equal(got, c.want) {
				t.Errorf(".rashomon holds %v; want %v: the parent the create made is removed, and no temporary", got, c.want)
			}
		})
	}
}

// TestW73_L11_ALinkPutAtAParentInTheRaceIsRefused: what the second writer
// put at the parent is a link to another directory of the root. The second
// Lstat reads it as a link, and the create is refused as it is for a link
// found at first; nothing is written through it. Break: go on after any
// fs.ErrExist without the second Lstat, and the file lands in other.
func TestW73_L11_ALinkPutAtAParentInTheRaceIsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "other"), 0o755); err != nil {
		t.Fatal(err)
	}
	raceAt(t, ".rashomon", func() { link(t, "other", filepath.Join(dir, ".rashomon")) })
	err := CreateFile(openRoot(t, dir), deepName, 0o644, roomy, writeNew)
	if !errors.Is(err, errLinkParent) {
		t.Fatalf("CreateFile through a link put in the race = %v; want the link refusal", err)
	}
	if got, err := os.Readlink(filepath.Join(dir, ".rashomon")); err != nil || got != "other" {
		t.Errorf("the link reads %q, %v; want other", got, err)
	}
	if got := entries(t, filepath.Join(dir, "other")); len(got) != 0 {
		t.Errorf("other holds %v; want nothing written through the link", got)
	}
}

// TestW73_L11_AFilePutAtAParentInTheRaceFailsTheCreate: what the second
// writer put is a file, which is no parent: the create fails with the
// Mkdir's error, matching fs.ErrExist, and the file is as it was.
func TestW73_L11_AFilePutAtAParentInTheRaceFailsTheCreate(t *testing.T) {
	dir := t.TempDir()
	raceAt(t, ".rashomon", func() {
		if err := os.WriteFile(filepath.Join(dir, ".rashomon"), oldBytes, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	err := CreateFile(openRoot(t, dir), deepName, 0o644, roomy, writeNew)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("CreateFile under a file put in the race = %v; want an error matching fs.ErrExist", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, ".rashomon")); err != nil || string(got) != string(oldBytes) {
		t.Errorf(".rashomon holds %q, %v; want the other writer's bytes", got, err)
	}
	if got := entries(t, dir); !slices.Equal(got, []string{".rashomon"}) {
		t.Errorf("the root lists %v; want only the other writer's file", got)
	}
}

// errPanic is what a test's write panics with.
var errPanic = errors.New("the write func panicked")

// panics runs f and returns what it panicked with, nil where it returned.
func panics(f func()) (v any) {
	defer func() { v = recover() }()
	f()
	return nil
}

// closed fails the test when f, a temporary's file, is still open.
func closed(t *testing.T, f *os.File) {
	t.Helper()
	if f == nil {
		t.Fatal("the write func was not handed the capped writer")
	}
	if _, err := f.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Stat of the temporary's file = %v; want os.ErrClosed: the descriptor is left open", err)
	}
}

// TestW73_L12_APanickingWriteLeavesNothingOfACreate: a write func that
// panics, bytes already in the temporary, goes on as that panic to the
// caller; the temporary's file is closed, the temporary is removed and so
// are the parents the create made, so the root lists what it listed before.
// Break: drop the deferred func, and .rashomon holds the temporary with its
// descriptor open.
func TestW73_L12_APanickingWriteLeavesNothingOfACreate(t *testing.T) {
	dir := t.TempDir()
	r := openRoot(t, dir)
	var f *os.File
	got := panics(func() {
		CreateFile(r, deepName, 0o644, roomy, func(w io.Writer) error { //nolint:errcheck // it panics
			f = w.(*capWriter).f
			if err := writeNew(w); err != nil {
				t.Fatal(err)
			}
			panic(errPanic)
		})
	})
	if got != any(errPanic) {
		t.Fatalf("the create panicked with %v; want the write's own panic", got)
	}
	closed(t, f)
	if got := entries(t, dir); len(got) != 0 {
		t.Errorf("the root lists %v after the panic; want what it listed before, nothing", got)
	}
	// The root is as usable as before: the same create then writes.
	if err := CreateFile(r, deepName, 0o644, roomy, writeNew); err != nil {
		t.Fatalf("CreateFile after the panic = %v; want the file written", err)
	}
	if got := entries(t, filepath.Join(dir, ".rashomon", "rows")); !slices.Equal(got, []string{"graph.json"}) {
		t.Errorf("rows holds %v; want only graph.json", got)
	}
}

// TestW73_L12_APanickingWriteLeavesAParentItDidNotMake: the parent that was
// there before the create stays after the panic, with what it held.
func TestW73_L12_APanickingWriteLeavesAParentItDidNotMake(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".rashomon"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := panics(func() {
		CreateFile(openRoot(t, dir), deepName, 0o644, roomy, func(io.Writer) error { panic(errPanic) }) //nolint:errcheck // it panics
	}); got != any(errPanic) {
		t.Fatalf("the create panicked with %v; want the write's own panic", got)
	}
	if got := entries(t, dir); !slices.Equal(got, []string{".rashomon"}) {
		t.Errorf("the root lists %v; want .rashomon, which was there before", got)
	}
	if got := entries(t, filepath.Join(dir, ".rashomon")); len(got) != 0 {
		t.Errorf(".rashomon holds %v; want nothing: rows was made by the create", got)
	}
}

// TestW73_L12_APanickingWriteLeavesNameAsItWasInAReplace: the same for
// ReplaceFile. name holds its old bytes, no temporary is beside it, and the
// temporary's file is closed. Break: drop the deferred func in replace.
func TestW73_L12_APanickingWriteLeavesNameAsItWasInAReplace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, setupName)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, oldBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	r := openRoot(t, dir)
	var f *os.File
	got := panics(func() {
		ReplaceFile(r, setupName, 0o644, roomy, func(w io.Writer) error { //nolint:errcheck // it panics
			f = w.(*capWriter).f
			if err := writeNew(w); err != nil {
				t.Fatal(err)
			}
			panic(errPanic)
		})
	})
	if got != any(errPanic) {
		t.Fatalf("the replace panicked with %v; want the write's own panic", got)
	}
	closed(t, f)
	if got, err := os.ReadFile(p); err != nil || string(got) != string(oldBytes) {
		t.Errorf("name holds %q, %v; want its old bytes", got, err)
	}
	if got := entries(t, filepath.Dir(p)); !slices.Equal(got, []string{"graph.json"}) {
		t.Errorf(".rashomon holds %v; want only graph.json, no temporary", got)
	}
	// A replace that returns sets done: its temporary is the file at name.
	if err := ReplaceFile(r, setupName, 0o644, roomy, writeNew); err != nil {
		t.Fatalf("ReplaceFile after the panic = %v; want the file replaced", err)
	}
	if got, err := os.ReadFile(p); err != nil || string(got) != string(newBytes) {
		t.Errorf("name holds %q, %v; want %q", got, err, newBytes)
	}
	noTemporary(t, filepath.Dir(p))
}

package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/altrace-ai/rashomon/internal/baseline"
	"github.com/altrace-ai/rashomon/internal/consent"
	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/graph/index"
	"github.com/altrace-ai/rashomon/internal/hookio"
	"github.com/altrace-ai/rashomon/internal/regfile"
	"github.com/altrace-ai/rashomon/internal/safe"
	"github.com/altrace-ai/rashomon/internal/store"
)

// A root's first-run record (graph.FirstRunRecord, FIRSTRUN1) holds
// firstRunNew until the block at session start has shown its line, then
// firstRunShown.
const (
	firstRunNew   = "new\n"
	firstRunShown = "shown\n"
	// firstRunStale is how old a root's lock is before a run takes it
	// over: the hook's 90 s timeout has ended its holder by then.
	firstRunStale = 2 * time.Minute
	// firstRunText is the block's line, the pm's words of 2026-11-29.
	firstRunText = "graph: rashomon wrote .rashomon/graph.json for this repository from the files it found; review it, then commit it."
)

// cmdGraphSync is the plugin's async hook at session start and at the end
// of each reply, `rashomon graph sync -hook` (FIRSTRUN1). No one waits for
// it, so it prints nothing and exits 0 on any failure.
func cmdGraphSync(stdin io.Reader) int {
	_ = safe.Guard(func() error { return graphSync(stdin) })
	return exitOK
}

// graphSync builds the repository graph of the git root at or above the
// payload's cwd, while the consent on file covers this build and the store
// is not paused, one run per root at a time (syncRoot).
func graphSync(stdin io.Reader) error {
	p, err := hookio.Intake(stdin)
	if err != nil {
		return err
	}
	var cwd string
	if err := p.Strs(hookio.Into(hookio.CWD, &cwd)); err != nil || !filepath.IsAbs(cwd) {
		return err
	}
	st, err := store.DefaultRoot()
	if err != nil {
		return err
	}
	if paused, _, err := store.Paused(st); err != nil || paused {
		return err
	}
	if ok, err := consent.ScopeCovered(st); err != nil || !ok {
		return err
	}
	root, ok := gitRootOf(cwd)
	if !ok {
		return nil
	}
	rec := graph.FirstRunRecord(st, root)
	unlock, ok := firstRunLock(rec)
	if !ok {
		return nil
	}
	defer unlock()
	return syncRoot(root, rec)
}

// syncRoot is graphSync's step under root's lock. With an index at root and
// .rashomon/graph.json beside it, it builds the graph again when HEAD's
// commit is not the one in the index's header (indexHeader), by the reader
// that header names (indexArgs); with the index
// and no .rashomon/graph.json, whoever wrote that file, it switches the graph
// off there (graphOff). With one above root, up to graph.MaxIndexDepth, it
// does nothing: that index spans root. With none, it runs `rashomon graph
// index root`, which writes the inferred .rashomon/graph.json where nothing
// is, and records a write; but where rec is there and that file is gone, the
// person or git removed it, and it does neither.
func syncRoot(root, rec string) error {
	cfg := filepath.Join(root, filepath.FromSlash(index.ConfigFile))
	switch graph.FindIndex(root) {
	case root:
		if _, err := os.Lstat(cfg); errors.Is(err, fs.ErrNotExist) {
			return graphOff(root, rec)
		} else if err != nil {
			return err
		}
		h, err := indexHeader(root)
		if err != nil {
			return err
		}
		commit, err := headCommit(root)
		if err != nil || commit == h.Rev.Commit {
			return err
		}
		return graphIndex(indexArgs(root, h), io.Discard)
	case "":
	default:
		return nil
	}
	if _, err := os.Lstat(cfg); err == nil {
		return graphIndex([]string{root}, io.Discard)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if _, err := os.Lstat(rec); err == nil {
		return nil
	}
	err := graphIndex([]string{root}, io.Discard)
	if _, lerr := os.Lstat(cfg); lerr == nil {
		err = errors.Join(err, os.WriteFile(rec, []byte(firstRunNew), 0o600))
	}
	return err
}

// graphOff switches the repository graph off at root, where the index is
// and no .rashomon/graph.json is beside it (rulings 93 and 101): where rec
// is not there it writes rec as shown, so no later run writes the file back
// and no session start says a hook wrote it, then it removes the index, so
// no reader finds it (graph.FindIndex). The record goes first: a removal
// that fails leaves the same state for the next run, where a record that
// failed after the removal would leave a root the next run indexes afresh.
// Where .rashomon is a link, to a folder inside the repository or outside
// it, it writes nothing and removes nothing (ruling 217 item 10), the rule
// graph index keeps for its own write: os.Remove resolves every directory
// on its path, so the removal would reach the folder the link names. With
// no record written, the next run finds the same state and does the same.
func graphOff(root, rec string) error {
	dir := filepath.Join(root, filepath.Dir(filepath.FromSlash(graph.GraphFile)))
	if fi, err := os.Lstat(dir); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if _, err := os.Lstat(rec); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(rec, []byte(firstRunShown), 0o600); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	err := os.Remove(filepath.Join(root, filepath.FromSlash(graph.GraphFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// indexHeader is the header of the index at root, from its first line
// (graph.ReadIndexHeader): syncRoot needs the commit the index was built at
// and nothing more, so no record is decoded. A record a reader would refuse
// therefore does not hold the index where it is: at the next commit the
// hook builds it again from the sources and graph.SaveFile replaces the
// file. One stat before the read refuses an index over
// graph.MaxGraphFileBytes, as graph.LoadFile refuses it (the error matches
// regfile.ErrOverCap): without it each new commit would start a full build
// whose write the cap refuses, leaving the same index for the next reply to
// build again.
func indexHeader(root string) (graph.Header, error) {
	idx := filepath.Join(root, filepath.FromSlash(graph.GraphFile))
	fi, err := os.Stat(idx)
	if err != nil {
		return graph.Header{}, err
	}
	if fi.Size() > graph.MaxGraphFileBytes {
		return graph.Header{}, &fs.PathError{Op: "stat", Path: idx,
			Err: &regfile.OverCapError{Size: fi.Size(), Max: graph.MaxGraphFileBytes}}
	}
	return graph.ReadIndexHeader(idx)
}

// gitRootOf is the nearest directory at or above dir whose .git marks a
// repository, by the one rule the session's project is keyed by
// (baseline.KeyOf: a directory, or a worktree's or a submodule's gitdir:
// file); false when none does, and when that directory is the home directory,
// under any name it has, or the file system's root, which a hook never
// indexes.
func gitRootOf(dir string) (string, bool) {
	// KeyOf gives back the directory it was asked from where it finds no
	// repository, so it is asked from a name that is never a repository's root.
	from := filepath.Join(dir, ".git")
	root := baseline.KeyOf(from)
	if root == from {
		return "", false
	}
	home, _ := os.UserHomeDir()
	return root, root != home && filepath.Dir(root) != root && !sameDir(root, home)
}

// sameDir is whether a and b are one directory on disk, whatever each is
// called: through a link, or in another case on a file system that folds it.
func sameDir(a, b string) bool {
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	return err == nil && os.SameFile(fa, fb)
}

// removeSame removes the file at path while it is still the one was
// describes. A file made since may have the inode of the one it replaced, so
// the time is compared too.
func removeSame(path string, was fs.FileInfo) {
	if now, err := os.Lstat(path); err == nil && os.SameFile(now, was) && now.ModTime().Equal(was.ModTime()) {
		_ = os.Remove(path)
	}
}

// firstRunLock takes root's lock, rec with graph.FirstRunLockExt added,
// made with O_EXCL; a lock older than firstRunStale is an ended run's and
// is taken over once. Each removal is of the lock that was looked at
// (removeSame): two runs that find one stale lock would else both take it,
// the second by removing the first's new one, and a run that outlived its own
// lock would remove its successor's. False when another run holds it or the
// folder cannot be made.
func firstRunLock(rec string) (unlock func(), ok bool) {
	if err := os.MkdirAll(filepath.Dir(rec), 0o700); err != nil {
		return nil, false
	}
	lock := rec + graph.FirstRunLockExt
	for range 2 {
		f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			mine, serr := f.Stat()
			_ = f.Close()
			if serr != nil {
				return func() {}, true // left to go stale: not known to be the one at the name
			}
			return func() { removeSame(lock, mine) }, true
		}
		fi, serr := os.Lstat(lock)
		if !errors.Is(err, fs.ErrExist) || serr != nil || time.Since(fi.ModTime()) < firstRunStale {
			return nil, false
		}
		removeSame(lock, fi)
	}
	return nil, false
}

// firstRunLine is the block's line at the first session start after a hook
// wrote the .rashomon/graph.json of cwd's git root, shown once: the record
// is marked shown before the line is returned. "" when the record is not
// new, when the file is gone again, or when the mark cannot be written.
func firstRunLine(st, cwd string) string {
	root, ok := gitRootOf(cwd)
	if !ok {
		return ""
	}
	rec := graph.FirstRunRecord(st, root)
	if b, err := os.ReadFile(rec); err != nil || string(b) != firstRunNew {
		return ""
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(index.ConfigFile))); err != nil {
		return ""
	}
	if os.WriteFile(rec, []byte(firstRunShown), 0o600) != nil {
		return ""
	}
	return firstRunText
}

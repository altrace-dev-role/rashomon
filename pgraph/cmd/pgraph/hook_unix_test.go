//go:build unix

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestPW1b_ASyncWaitsForTheLockAndWritesNothingUnderIt (review item 2 on
// #230): two syncs of one root at once can rename A's log, then B's log and
// digests, then A's digests, leaving digests that vouch for a log they were
// not written with. So every sync, a person's or the hook's, holds a lock on
// the root while it reads and writes, and one that cannot take it before its
// timeout writes nothing: the person's exits 1 saying so, the hook's exits 0
// with that line on stderr. The lock is on the root directory itself, so a
// sync that fails still leaves no .pgraph. Break: take no lock, and a sync
// writes under another's.
func TestPW1b_ASyncWaitsForTheLockAndWritesNothingUnderIt(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	if runtime.GOOS == "solaris" || runtime.GOOS == "aix" {
		t.Skip("no flock on " + runtime.GOOS + ": lock_other.go takes no lock there")
	}
	unlock, held, err := lockRoot(context.Background(), root)
	if err != nil || !held {
		t.Fatalf("lockRoot: held %v, %v; want the root's lock", held, err)
	}
	code, _, errs := sync(root, "-timeout", "300ms")
	if code != 1 || !strings.Contains(errs, "another sync") {
		t.Errorf("a person's sync under a held lock: exit %d, stderr %q; want 1 naming the other sync", code, errs)
	}
	code, out, errs := hookRun(t, payload(root), "-timeout", "300ms")
	if code != 0 || out != "" || !strings.Contains(errs, "another sync") {
		t.Errorf("the hook under a held lock: exit %d, %q %q; want 0 and the line on stderr", code, out, errs)
	}
	if _, err := os.Stat(filepath.Join(root, ".pgraph")); err == nil {
		t.Error("a sync wrote .pgraph under another's lock")
	}
	unlock()
	if code, _, errs := sync(root, "-timeout", "30s"); code != 0 {
		t.Errorf("after the lock is released: exit %d: %s", code, errs)
	}
}

// TestPW1b_ASyncThatRanOutOfTimeIsNotRemembered (W6-2): a refusal is kept in
// the walk file so that code that does not compile costs one load and not
// one per reply, and it holds until the tree changes. A sync that ran out of
// time says how long the machine took and nothing of the tree, so it leaves
// the walk file as it was, and the next hook loads the same tree again. The
// go command here answers nothing until it is ended, so the load outlasts
// any timeout. Break: write the refusal for every error, and one slow load
// keeps the hook off the tree until the next Go edit.
func TestPW1b_ASyncThatRanOutOfTimeIsNotRemembered(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := repo(t, smallModule)
	hook := func(what string, wantLoads int, extra ...string) string {
		t.Helper()
		before := loads
		code, out, errs := hookRun(t, payload(root), extra...)
		if code != 0 || out != "" {
			t.Fatalf("%s: exit %d, stdout %q", what, code, out)
		}
		if got := loads - before; got != wantLoads {
			t.Errorf("%s: %d loads, want %d", what, got, wantLoads)
		}
		return errs
	}
	if errs := hook("first hook", 1); errs != "" {
		t.Fatalf("first hook: stderr %q", errs)
	}
	dir := filepath.Join(root, ".pgraph")
	synced := read(t, filepath.Join(dir, walkFile))
	write(t, filepath.Join(root, "a", "later.go"), "package a\n\nfunc Later() {}\n")

	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nexec /bin/sleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	t.Setenv("PATH", bin)
	errs := hook("a load that outlasts its timeout", 1, "-timeout", "1s")
	t.Setenv("PATH", path)
	if !strings.Contains(errs, "(timed out)") || strings.Count(errs, "\n") != 1 {
		t.Fatalf("a load that outlasts its timeout: stderr %q; want the one line of a sync that timed out", errs)
	}
	if got := read(t, filepath.Join(dir, walkFile)); !bytes.Equal(got, synced) {
		t.Errorf("a sync that ran out of time rewrote the walk file:\n%s", got)
	}
	if last := readWalk(dir); last.refused {
		t.Errorf("a sync that ran out of time is remembered as a refusal of %s", last.walk)
	}
	if errs := hook("the same tree, given the time", 1); errs != "" {
		t.Errorf("the same tree, given the time: stderr %q", errs)
	}
	hook("then unchanged", 0)
}

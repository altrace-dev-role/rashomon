package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
	"github.com/altrace-dev-role/rashomon/test/perf/payload"
)

// TestCRIT5_APausedStopWritesAndSaysNothing: while recording is paused a Stop
// that would continue the turn routes nothing, prints nothing and leaves the
// store byte for byte as it was, no checkpoint, index or recap.json among it;
// a marker that does not read is a pause as well. The control, the same Stop
// once the pause is over, continues the turn.
func TestCRIT5_APausedStopWritesAndSaysNothing(t *testing.T) {
	e := newContinueEnv(t)
	e.edit("p1", "t1")
	if _, _, err := store.Pause(e.root, time.Now()); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(e.root, store.FileRecordingPaused)
	quiet := func(what string) {
		t.Helper()
		before := treeState(t, e.root)
		if got := e.stop("p1", "Done.", false); got != "" || len(e.routed) != 0 {
			t.Errorf("%s: the Stop printed %q and routed %d", what, got, len(e.routed))
		}
		if after := treeState(t, e.root); after != before {
			t.Errorf("%s: the Stop changed the store:\n%s\nwas:\n%s", what, after, before)
		}
	}
	quiet("paused")
	if err := os.WriteFile(marker, bytes.Repeat([]byte("1"), 64<<10), 0o600); err != nil {
		t.Fatal(err)
	}
	quiet("paused by a marker over its cap")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if got, want := e.stop("p1", "Done.", false), "continue Stop|"+untestedText+"|told the agent"; got != want {
		t.Errorf("control, no longer paused: printed %q, want %q", got, want)
	}
}

// TestCRIT5_AStopLeavesAnIndexItCouldNotRead: a project index that is there
// and does not decode is left as it is, since what one Stop saw is not the
// sessions the file held; a Stop with no index yet writes one.
func TestCRIT5_AStopLeavesAnIndexItCouldNotRead(t *testing.T) {
	now := time.Date(2026, 10, 31, 18, 0, 0, 0, time.UTC)
	root := t.TempDir()
	path := verify.IndexPath(root, baseline.Key(payload.CWD))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const cut = `{"project_key":"cut short`
	if err := os.WriteFile(path, []byte(cut), 0o600); err != nil {
		t.Fatal(err)
	}
	stopOnce(t, root, now)
	if b, err := os.ReadFile(path); err != nil || string(b) != cut {
		t.Errorf("the Stop wrote over an index it could not read: %q (%v)", b, err)
	}
	fresh := t.TempDir()
	stopOnce(t, fresh, now)
	if idx, err := verify.ReadIndex(verify.IndexPath(fresh, baseline.Key(payload.CWD))); err != nil || idx == nil || len(idx.Entries) == 0 {
		t.Errorf("control, no index yet: %+v (%v), want the run's families", idx, err)
	}
}
